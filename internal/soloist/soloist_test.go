package soloist

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
)

// fake is how a fake Soloist goes, which it reads at the end of its program:
// the tests' own program, with that added. No test downloads Spotify's.
type fake struct {
	Version string
	Built   int64
	// Crash has it end by itself before it answers, and Mute never answer.
	// Fails has setup-api-key fail.
	Crash, Mute, Fails bool
}

// fakeMark starts what program adds.
const fakeMark = "\nA fake Soloist: "

// program returns the program of a build that goes as f does.
func (f fake) program(t *testing.T) []byte {
	t.Helper()
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	how, _ := json.Marshal(f)
	return append(append(self, fakeMark...), how...)
}

// isFake tells whether this program is a fake Soloist, and how it goes.
func isFake() (f fake, ok bool) {
	file, err := os.Open(os.Args[0])
	if err != nil {
		return f, false
	}
	defer file.Close()
	if _, err := file.Seek(-256, io.SeekEnd); err != nil {
		return f, false
	}
	end, _ := io.ReadAll(file)
	_, how, ok := bytes.Cut(end, []byte(fakeMark))
	return f, ok && json.Unmarshal(how, &f) == nil
}

func TestMain(m *testing.M) {
	if f, ok := isFake(); ok {
		os.Exit(f.run(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// run acts as Soloist does.
func (f fake) run(args []string) int {
	flags := map[string]string{}
	for i := 0; i+1 < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			flags[args[i]] = args[i+1]
		}
	}
	if args[0] == "--version" {
		fmt.Printf("soloist %s build %d (20261225) (gf827bc67b2) (%s/%s)\n", f.Version, f.Built, runtime.GOOS, runtime.GOARCH)
		return 0
	}
	if time.Now().After(time.Unix(f.Built, 0).Add(lifetime)) {
		fmt.Fprintln(os.Stderr, "this build expired")
		return exitExpired
	}
	data := flags["--data-dir"]
	key := filepath.Join(data, "credentials", "api_key")
	if args[0] == "setup-api-key" {
		line, _ := io.ReadAll(os.Stdin)
		if f.Fails {
			fmt.Fprintf(os.Stderr, "can't save %s", line)
			return 1
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(key), 0o755), os.WriteFile(key, bytes.TrimSpace(line), 0o644)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("API key saved.")
		return 0
	}
	if kept, err := os.ReadFile(key); err != nil {
		fmt.Fprintln(os.Stderr, "API key setup is incomplete")
		return 1
	} else if f.Crash {
		fmt.Fprintf(os.Stderr, "assertion failed, with %s\n", kept)
		return 3
	}
	lock := filepath.Join(data, "locked-by")
	if owner, err := os.ReadFile(lock); err == nil {
		if pid, _ := strconv.Atoi(string(owner)); runs(pid) {
			fmt.Fprintln(os.Stderr, "another session is running for data directory")
			return 1
		}
	}
	pid := []byte(strconv.Itoa(os.Getpid()))
	argv, _ := json.Marshal(args)
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, syscall.SIGTERM)
	// The port last, as that tells that it answers.
	files := []struct {
		name string
		data []byte
	}{{"locked-by", pid}, {"soloist.pid", pid}, {"args", argv}, {"ws.addr", []byte("127.0.0.1")}, {"ws.port", []byte("40479")}}
	if f.Mute {
		files = files[:3]
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(data, file.name), file.data, 0o644); err != nil {
			panic(err)
		}
	}
	select {
	case <-asked:
	case <-time.After(time.Minute):
	}
	for _, file := range files {
		_ = os.Remove(filepath.Join(data, file.name))
	}
	return 0
}

// runs tells whether the program numbered pid does.
func runs(pid int) bool {
	path, err := programOf(pid)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// spotify is a fake of Spotify's server, with one build at a time.
type spotify struct {
	t *testing.T

	mu     sync.Mutex
	tag    string
	data   []byte
	heads  int
	loads  int
	status int
	// stalls has a download stop halfway, until the one who asked leaves.
	stalls bool
}

func (s *spotify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	tag, data, status, stalls := s.tag, s.data, s.status, s.stalls
	if status == 0 && r.Method == http.MethodHead {
		s.heads++
	} else if status == 0 {
		s.loads++
	}
	s.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("ETag", tag)
	if r.Method == http.MethodHead {
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if stalls {
		_, _ = w.Write(data[:len(data)/2])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	_, _ = w.Write(data)
}

// goes has the server answer with status, or stall its downloads.
func (s *spotify) goes(status int, stalls bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.stalls = status, stalls
}

// has puts the build f there, as the archive of this system.
func (s *spotify) has(tag string, f fake) {
	s.t.Helper()
	s.puts(tag, archiveOf(s.t, map[string][]byte{"CHANGELOG.md": []byte("# Changes"), "extra.dll": []byte("MZ"), program(): f.program(s.t)}))
}

func (s *spotify) puts(tag string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tag, s.data = tag, data
}

// asked returns how often it was asked for the tag and for the build.
func (s *spotify) asked() [2]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return [2]int{s.heads, s.loads}
}

// archiveOf packs files as Spotify does for this system, uncompressed.
func archiveOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if goos == "windows" {
		zw := zip.NewWriter(&buf)
		for name, data := range files {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(data)
		}
		zw.Close()
		return buf.Bytes()
	}
	gz, _ := gzip.NewWriterLevel(&buf, gzip.NoCompression)
	tw := tar.NewWriter(gz)
	for name, data := range files {
		if err := tw.WriteHeader(&tar.Header{Name: "./" + name, Typeflag: tar.TypeReg, Mode: 0o555, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(data)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// key is the listener's made-up key.
const key = "made-up-key-5f2e"

// newManager returns a Manager in a folder of its own, on a computer Spotify
// has a build for, with a fake of its server.
func newManager(t *testing.T) (*Manager, *spotify) {
	t.Helper()
	set(t, &goarch, map[string]string{"darwin": "arm64"}[runtime.GOOS])
	if goarch == "" {
		goarch = "amd64"
	}
	set(t, &verify, func(context.Context, string) error { return nil })
	set(t, &idleStop, time.Minute)
	s := &spotify{t: t}
	srv := httptest.NewTLSServer(s)
	t.Cleanup(srv.Close)
	set(t, &buildsURL, srv.URL+"/")
	dir := t.TempDir()
	m := &Manager{
		Dir: filepath.Join(dir, "soloist"), Cache: filepath.Join(dir, "cache"), Name: "MixMusic",
		Key: func() (string, error) { return key, nil }, HTTP: srv.Client(),
	}
	t.Cleanup(m.Stop)
	return m, s
}

// set sets a variable of the package for the test.
func set[T any](t *testing.T, v *T, to T) {
	t.Helper()
	was := *v
	*v = to
	t.Cleanup(func() { *v = was })
}

// logged returns what was logged since.
func logged(t *testing.T) func() string {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	log.SetOutput(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	}))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// daysOld is the time of a build made n days ago.
func daysOld(n int) int64 { return time.Now().Add(-time.Duration(n) * 24 * time.Hour).Unix() }

func install(t *testing.T, m *Manager) {
	t.Helper()
	if err := m.Install(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
}

func version(t *testing.T, m *Manager) string {
	t.Helper()
	st, err := m.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st.Version
}

func use(t *testing.T, m *Manager) *Session {
	t.Helper()
	s, err := m.Use(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// ended waits until Soloist does.
func ended(t *testing.T, s *Session) {
	t.Helper()
	select {
	case <-s.Ended:
	case <-time.After(20 * time.Second):
		t.Fatal("Soloist goes on")
	}
}

// TestPlatforms has a build for the systems Spotify has one for, and tells the
// others so.
func TestPlatforms(t *testing.T) {
	for _, c := range []struct {
		os, arch string
		phone    bool
		want     string
	}{
		{"windows", "amd64", false, "soloist_release_windows_x86_64.zip"},
		{"windows", "arm64", false, ""},
		{"darwin", "arm64", false, "soloist_release_osx_arm64.tar.gz"},
		{"darwin", "amd64", false, ""},
		{"linux", "amd64", false, "soloist_release_x86_64.tar.gz"},
		{"linux", "arm64", false, "soloist_release_arm64.tar.gz"},
		{"linux", "arm64", true, ""},
		{"android", "arm64", true, ""},
		{"ios", "arm64", true, ""},
	} {
		set(t, &goos, c.os)
		set(t, &goarch, c.arch)
		m := &Manager{Dir: t.TempDir(), Phone: c.phone}
		name, err := m.archive()
		if name != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s/%s: %q, %v", c.os, c.arch, name, err)
		}
		if st, err := m.Status(); st.Supported != (c.want != "") || err != nil {
			t.Errorf("%s/%s: %+v, %v", c.os, c.arch, st, err)
		}
		if c.want != "" {
			continue
		}
		if _, err := m.Use(t.Context()); !errors.Is(err, ErrNoBuild) {
			t.Errorf("%s/%s: using it: %v", c.os, c.arch, err)
		}
	}
}

// TestInstall installs a build, tells its version and its last day, and
// removes all of it. Asking for the status alone leaves nothing behind.
func TestInstall(t *testing.T) {
	m, s := newManager(t)
	if st, err := m.Status(); st != (Status{Supported: true}) || err != nil {
		t.Errorf("before: %+v, %v", st, err)
	}
	if _, err := os.Stat(m.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("looking made a folder: %v", err)
	}
	if _, err := m.Use(t.Context()); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("using it: %v", err)
	}
	if updated, err := m.Update(t.Context()); updated || err != nil || s.asked() != [2]int{} {
		t.Errorf("an update nobody asked for: %v, %v, asked %v", updated, err, s.asked())
	}
	built := daysOld(3)
	s.has(`"one"`, fake{Version: "2.1.1.14", Built: built})
	var last, total int64
	if err := m.Install(t.Context(), func(done, all int64) { last, total = done, all }); err != nil {
		t.Fatal(err)
	}
	if last != int64(len(s.data)) || total != last {
		t.Errorf("the progress ended at %d of %d, of %d", last, total, len(s.data))
	}
	want := Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: time.Unix(built, 0).Add(lifetime).UTC()}
	if st, err := m.Status(); st != want || err != nil {
		t.Errorf("after: %+v, %v, want %+v", st, err, want)
	}
	// Nothing lies beside the program, which it could load.
	if here, _ := filepath.Glob(filepath.Join(m.builds(), "*", "*")); len(here) != 1 || filepath.Base(here[0]) != program() {
		t.Errorf("installed %q", here)
	}
	// Another start of MixMusic finds it.
	again := &Manager{Dir: m.Dir}
	if st, _ := again.Status(); st != want {
		t.Errorf("at the next start: %+v", st)
	}
	use(t, m).Release()
	if err := m.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{m.builds(), m.data(), m.Cache} {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stays: %v", dir, err)
		}
	}
	if st, _ := m.Status(); st.Installed {
		t.Errorf("removed: %+v", st)
	}
}

// TestRefuses keeps the build here when a download isn't one to run.
func TestRefuses(t *testing.T) {
	m, s := newManager(t)
	s.has(`"good"`, fake{Version: "1", Built: daysOld(10)})
	install(t, m)
	good := fake{Version: "2", Built: daysOld(1)}.program(t)
	old := fake{Version: "0", Built: daysOld(91)}.program(t)
	for name, c := range map[string]struct {
		data   []byte
		status int
		signed error
		want   error
	}{
		"an error":         {status: http.StatusNotFound},
		"no archive":       {data: []byte("<html>")},
		"no program":       {data: archiveOf(t, map[string][]byte{"README": nil})},
		"a path out of it": {data: archiveOf(t, map[string][]byte{"../" + program(): good})},
		"in a folder":      {data: archiveOf(t, map[string][]byte{"bin/" + program(): good})},
		"two of them":      {data: archiveOf(t, map[string][]byte{"./" + program(): good, program(): good})},
		"one that ended":   {data: archiveOf(t, map[string][]byte{program(): old}), want: ErrExpired},
		"another's":        {data: s.data, signed: ErrNotSpotifys, want: ErrNotSpotifys},
	} {
		t.Run(name, func(t *testing.T) {
			set(t, &verify, func(context.Context, string) error { return c.signed })
			s.goes(c.status, false)
			s.puts(`"bad"`, c.data)
			if err := m.Install(t.Context(), nil); err == nil || c.want != nil && !errors.Is(err, c.want) {
				t.Errorf("installing it: %v", err)
			}
			if v := version(t, m); v != "1" {
				t.Errorf("version %q is here", v)
			}
			if left, _ := filepath.Glob(filepath.Join(m.builds(), "*")); len(left) != 1 {
				t.Errorf("left: %q", left)
			}
		})
	}
}

// TestOnlyHTTPS follows no redirect off HTTPS.
func TestOnlyHTTPS(t *testing.T) {
	m, _ := newManager(t)
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("asked without HTTPS") }))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	defer srv.Close()
	set(t, &buildsURL, srv.URL+"/")
	if _, err := m.latestTag(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "without HTTPS") {
		t.Errorf("the redirect: %v", err)
	}
}

// TestUse starts Soloist with folders of its own and the key off its command
// line, once for all who need it, and stops it a while after the last.
func TestUse(t *testing.T) {
	m, s := newManager(t)
	set(t, &idleStop, 50*time.Millisecond)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	a := use(t, m)
	b := use(t, m)
	if a.Addr != "127.0.0.1:40479" || b.p != a.p {
		t.Errorf("sessions %+v and %+v", a, b)
	}
	if a.Started().IsZero() || !b.Started().Equal(a.Started()) || time.Since(a.Started()) > time.Minute {
		t.Errorf("started at %v and %v", a.Started(), b.Started())
	}
	args, err := os.ReadFile(filepath.Join(m.data(), "args"))
	if err != nil {
		t.Fatal(err)
	}
	var argv []string
	_ = json.Unmarshal(args, &argv)
	if got := strings.Join(argv, " "); strings.Contains(got, key) || !strings.Contains(got, "--ws 127.0.0.1:0") || !strings.Contains(got, "--device-name MixMusic") || !strings.Contains(got, m.Cache) {
		t.Errorf("started with %q", argv)
	}
	if kept, _ := os.ReadFile(filepath.Join(m.data(), "credentials", "api_key")); string(kept) != key {
		t.Errorf("it got the key %q", kept)
	}
	a.Release()
	a.Release()
	time.Sleep(200 * time.Millisecond)
	select {
	case <-b.Ended:
		t.Fatal("it stopped while needed")
	default:
	}
	b.Release()
	ended(t, b)
	// It starts again for the next.
	c := use(t, m)
	if c.p == b.p {
		t.Error("the stopped one is used again")
	}
	c.Release()
}

// TestUseAgainWhileIdle keeps Soloist for the next track that comes before it
// stops, and starts it anew for one that comes as it does.
func TestUseAgainWhileIdle(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	a := use(t, m)
	a.Release()
	b := use(t, m)
	if b.p != a.p {
		t.Error("it started again while idle")
	}
	m.mu.Lock()
	b.p.stopped = ErrStopped
	m.mu.Unlock()
	go func() {
		time.Sleep(50 * time.Millisecond)
		proc.End(b.p.cmd.Process, stopPatience, b.p.ended)
	}()
	if c := use(t, m); c.p == b.p {
		t.Error("the one that stops is used")
	}
}

// TestNoKey starts nothing without a key, or with one that can't be.
func TestNoKey(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	m.Key = func() (string, error) { return "", ErrNoKey }
	if _, err := m.Use(t.Context()); !errors.Is(err, ErrNoKey) {
		t.Errorf("without a key: %v", err)
	}
	for _, bad := range []string{"", "a b", "a\n", "clé", strings.Repeat("a", 4097)} {
		m.Key = func() (string, error) { return bad, nil }
		if _, err := m.Use(t.Context()); !errors.Is(err, ErrBadKey) || !errors.Is(CheckKey(bad), ErrBadKey) {
			t.Errorf("the key %q: %v", bad, err)
		}
	}
	if err := CheckKey(strings.Repeat("a", 4096)); err != nil {
		t.Errorf("a long key: %v", err)
	}
}

// TestNewKey ends a Soloist that runs with the last key, starts the next with the
// new one, and forgets both, with the sign-in, while the build stays.
func TestNewKey(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	a := use(t, m)
	m.Key = func() (string, error) { return "another-key", nil }
	m.NewKey()
	ended(t, a)
	a.Release()
	b := use(t, m)
	if kept, _ := os.ReadFile(filepath.Join(m.data(), "credentials", "api_key")); string(kept) != "another-key" {
		t.Errorf("it runs with the key %q", kept)
	}
	if err := m.Forget(); err != nil {
		t.Fatal(err)
	}
	ended(t, b)
	b.Release()
	if _, err := os.Stat(m.data()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("its data stays: %v", err)
	}
	if v := version(t, m); v != "1" {
		t.Errorf("version %q is here", v)
	}
}

// TestSignedIn keeps that a Spotify app signed Soloist in, as MixMusic saw,
// until it forgets Soloist's data, or removes Soloist.
func TestSignedIn(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	signed := func() bool {
		t.Helper()
		st, err := m.Status()
		if err != nil {
			t.Fatal(err)
		}
		return st.SignedIn
	}
	if signed() {
		t.Error("signed in once installed")
	}
	if changed, err := m.SawSignIn(true); !changed || err != nil || !signed() {
		t.Errorf("seen signed in: %v, %v", changed, err)
	}
	if changed, err := m.SawSignIn(true); changed || err != nil {
		t.Errorf("seen signed in again: %v, %v", changed, err)
	}
	if err := m.Forget(); err != nil {
		t.Fatal(err)
	}
	if signed() {
		t.Error("signed in once its data is forgotten")
	}
	if _, err := m.SawSignIn(true); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(); err != nil {
		t.Fatal(err)
	}
	install(t, m)
	if signed() {
		t.Error("signed in once removed and installed again")
	}
}

// TestRestart ends a Soloist that failed to play for all who use it, without
// counting it against the build, starts another for the next use, and leaves
// that one running when the first is restarted once more.
func TestRestart(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	a := use(t, m)
	b := use(t, m)
	a.Restart()
	ended(t, b)
	c := use(t, m)
	defer c.Release()
	if c.p == a.p {
		t.Fatal("the restarted one is used again")
	}
	a.Restart()
	a.Release()
	b.Release()
	select {
	case <-c.Ended:
		t.Error("restarting the one before ended the new one")
	case <-time.After(200 * time.Millisecond):
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, _ := m.kept(); st.Current.Failures != 0 {
		t.Errorf("a restart counts %d failures", st.Current.Failures)
	}
}

// TestFailures drops a build that fails twice before a track played for the one
// before, which Update leaves in place, whatever tag the dropped one has. No
// key is ever told.
func TestFailures(t *testing.T) {
	for name, c := range map[string]struct {
		how  fake
		says string
	}{
		"it ends":            {fake{Crash: true}, "assertion failed, with …"},
		"it doesn't answer":  {fake{Mute: true}, "doesn't answer"},
		"it refuses the key": {fake{Fails: true}, "can't save …"},
	} {
		t.Run(name, func(t *testing.T) {
			m, s := newManager(t)
			said := logged(t)
			s.has(`"one"`, fake{Version: "1", Built: daysOld(20)})
			install(t, m)
			good := use(t, m)
			good.Played()
			good.Release()
			m.Stop()
			c.how.Version, c.how.Built = "2", daysOld(2)
			s.has(`"two"`, c.how)
			set(t, &now, func() time.Time { return time.Now().Add(8 * 24 * time.Hour) })
			if updated, err := m.Update(t.Context()); !updated || err != nil || version(t, m) != "2" {
				t.Fatalf("the update: %v, %v, version %s", updated, err, version(t, m))
			}
			if c.how.Mute {
				set(t, &startTimeout, 5*time.Second)
			}
			back := use(t, m)
			defer back.Release()
			if v := version(t, m); v != "1" || back.p.build.Version != "1" {
				t.Errorf("version %s runs, and %s is kept", back.p.build.Version, v)
			}
			if out := said(); strings.Contains(out, key) || !strings.Contains(out, c.says) {
				t.Errorf("logged: %s", out)
			}
			if !c.how.Crash {
				return // the rest goes alike
			}
			loads := s.asked()[1]
			for i, want := range []int{0, 1, 0} {
				if i == 1 { // another of their servers may give it another tag
					s.puts(`"two again"`, s.data)
				}
				set(t, &now, func() time.Time { return time.Now().Add(time.Duration(16+8*i) * 24 * time.Hour) })
				if updated, err := m.Update(t.Context()); updated || err != nil || version(t, m) != "1" {
					t.Errorf("the dropped build comes back: %v, %v", updated, err)
				}
				if got := s.asked()[1] - loads; got != want {
					t.Errorf("look %d: downloaded %d times, want %d", i, got, want)
				}
				loads = s.asked()[1]
			}

			// The next is good, and the one that never played isn't kept for it.
			s.has(`"three"`, fake{Version: "3", Built: daysOld(1)})
			install(t, m)
			m.mu.Lock()
			st, _ := m.kept()
			m.mu.Unlock()
			if st.Current.Version != "3" || st.Previous.Version != "1" {
				t.Errorf("kept %+v", st)
			}
		})
	}
}

// TestEndsWell counts no failure of a Soloist that something else asked to end,
// as a system that shuts down does.
func TestEndsWell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing asks a program without a window there")
	}
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	a := use(t, m)
	defer a.Release()
	if err := a.p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	ended(t, a)
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, _ := m.kept(); st.Current.Failures != 0 || !errors.Is(a.p.err, errEnded) {
		t.Errorf("it failed %d times, by %v", st.Current.Failures, a.p.err)
	}
}

// TestCrashesAlone tells why the only build doesn't start, without the key, and
// why the newer one doesn't, for which one that failed as well doesn't take over.
func TestCrashesAlone(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1), Crash: true})
	install(t, m)
	_, err := m.Use(t.Context())
	if err == nil || !strings.Contains(err.Error(), "assertion failed") || strings.Contains(err.Error(), key) {
		t.Errorf("using it: %v", err)
	}
	s.has(`"two"`, fake{Version: "2", Built: daysOld(0), Fails: true})
	install(t, m)
	if _, err := m.Use(t.Context()); err == nil || !strings.Contains(err.Error(), "can't save …") {
		t.Errorf("with a key it can't keep: %v", err)
	}
}

// TestExpired changes a build past its 90 days for a newer one as it is
// needed, and tells when there is none.
func TestExpired(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(89)})
	install(t, m)
	set(t, &now, func() time.Time { return time.Now().Add(48 * time.Hour) })
	if st, _ := m.Status(); !st.Expired {
		t.Errorf("two days later: %+v", st)
	}
	if _, err := m.Use(t.Context()); !errors.Is(err, ErrExpired) {
		t.Errorf("with no newer one: %v", err)
	}
	s.has(`"two"`, fake{Version: "2", Built: daysOld(1)})
	b := use(t, m)
	defer b.Release()
	if b.p.build.Version != "2" {
		t.Errorf("version %s runs", b.p.build.Version)
	}
}

// TestExpiredDuringUpdate has a track that needs a newer build take the one an
// update gets, without another download.
func TestExpiredDuringUpdate(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(89)})
	install(t, m)
	set(t, &now, func() time.Time { return time.Now().Add(48 * time.Hour) })
	s.has(`"two"`, fake{Version: "2", Built: daysOld(1)})
	loads := s.asked()[1]
	if err := m.installing.take(t.Context()); err != nil {
		t.Fatal(err)
	}
	used := make(chan *Session, 1)
	go func() {
		b, err := m.Use(t.Context())
		if err != nil {
			t.Error(err)
		}
		used <- b
	}()
	time.Sleep(50 * time.Millisecond) // it waits, or comes after: both are fine
	err := m.install(t.Context(), nil, true)
	m.installing.give()
	if err != nil {
		t.Error(err)
	}
	if b := <-used; b == nil || b.p.build.Version != "2" || s.asked()[1] != loads+1 {
		t.Errorf("session %+v, after %d downloads", b, s.asked()[1]-loads)
	}
}

// TestExpiredByItself takes Soloist's word that it expired over the
// computer's clock.
func TestExpiredByItself(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(91)})
	set(t, &now, func() time.Time { return time.Now().Add(-10 * 24 * time.Hour) })
	install(t, m)
	loads := s.asked()[1]
	if _, err := m.Use(t.Context()); !errors.Is(err, ErrExpired) || s.asked()[1] != loads+1 {
		t.Errorf("using it: %v, asked %v", err, s.asked())
	}
}

// TestUpdate looks once a week, once a day in the last 30 days, and downloads
// only what is new, while the one that runs goes on.
func TestUpdate(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(0)})
	install(t, m)
	base := time.Now()
	at := func(day float64) (bool, [2]int) {
		t.Helper()
		set(t, &now, func() time.Time { return base.Add(time.Duration(day * float64(24*time.Hour))) })
		before := s.asked()
		updated, err := m.Update(t.Context())
		if err != nil {
			t.Errorf("day %v: %v", day, err)
		}
		after := s.asked()
		return updated, [2]int{after[0] - before[0], after[1] - before[1]}
	}
	for _, c := range []struct {
		day   float64
		heads int
	}{{0, 1}, {1, 0}, {6.9, 0}, {7, 1}, {13, 0}, {14.1, 1}, {59, 1}, {60.5, 1}, {61, 0}, {61.6, 1}, {40, 1}} {
		if updated, asked := at(c.day); updated || asked != [2]int{c.heads, 0} {
			t.Errorf("day %v: updated %v, asked %v", c.day, updated, asked)
		}
	}
	run := use(t, m)
	defer run.Release()
	s.has(`"two"`, fake{Version: "2", Built: daysOld(-1)})
	if updated, asked := at(50); !updated || asked != [2]int{1, 1} || version(t, m) != "2" {
		t.Errorf("a new build: updated %v, asked %v, version %s", updated, asked, version(t, m))
	}
	if again := use(t, m); again.p != run.p {
		t.Error("the update stopped the one that runs")
	}
	// Another address of theirs may give the same build another tag.
	s.puts(`"two again"`, s.data)
	if updated, asked := at(58); updated || asked != [2]int{1, 1} {
		t.Errorf("the same build: updated %v, asked %v", updated, asked)
	}
	if updated, asked := at(66); updated || asked != [2]int{1, 0} {
		t.Errorf("the same tag: updated %v, asked %v", updated, asked)
	}
	// Nor does an older one take its place.
	s.has(`"old"`, fake{Version: "0", Built: daysOld(3)})
	if updated, asked := at(74); updated || asked != [2]int{1, 1} || version(t, m) != "2" {
		t.Errorf("an older build: updated %v, asked %v, version %s", updated, asked, version(t, m))
	}
	s.goes(http.StatusBadGateway, false)
	set(t, &now, func() time.Time { return base.Add(80 * 24 * time.Hour) })
	if updated, err := m.Update(t.Context()); updated || err == nil {
		t.Errorf("no answer: %v, %v", updated, err)
	}
}

// TestUpdateAgain tries a download that failed again the next day, not only the
// next week.
func TestUpdateAgain(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	base := time.Now()
	s.puts(`"two"`, []byte("half of it"))
	if updated, err := m.Update(t.Context()); updated || err == nil {
		t.Fatalf("a broken download: %v, %v", updated, err)
	}
	s.has(`"two"`, fake{Version: "2", Built: daysOld(0)})
	for _, c := range []struct {
		day  float64
		want string
	}{{0.5, "1"}, {1, "2"}} {
		set(t, &now, func() time.Time { return base.Add(time.Duration(c.day * float64(25*time.Hour))) })
		if _, err := m.Update(t.Context()); err != nil || version(t, m) != c.want {
			t.Errorf("day %v: %v, version %s", c.day, err, version(t, m))
		}
	}
}

// TestStalledDownload has a download that doesn't go on keep nobody waiting: not
// a track, nor one that ends before a newer build came, nor a removal, nor
// MixMusic as it quits.
func TestStalledDownload(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	stalled := func(load func() error) chan error {
		t.Helper()
		loads, done := s.asked()[1], make(chan error, 1)
		go func() { done <- load() }()
		for range 500 {
			if s.asked()[1] > loads {
				return done
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("nothing was downloaded")
		return nil
	}
	ends := func(what string, done chan error, want error) {
		t.Helper()
		select {
		case err := <-done:
			if !errors.Is(err, want) {
				t.Errorf("%s: %v, want %v", what, err, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s goes on", what)
		}
	}
	s.has(`"two"`, fake{Version: "2", Built: daysOld(0)})
	s.goes(0, true)
	update := func() error { _, err := m.Update(context.Background()); return err }
	first := stalled(update)
	use(t, m).Release()
	m.Stop()
	ends("the update, as MixMusic quits,", first, ErrStopped)

	set(t, &now, func() time.Time { return time.Now().Add(100 * 24 * time.Hour) })
	second := stalled(update)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := m.Use(ctx); !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrExpired) {
		t.Errorf("a track that waits for it: %v", err)
	}
	removed := make(chan error, 1)
	go func() { removed <- m.Remove() }()
	ends("the removal", removed, nil)
	ends("the update, once Soloist is removed,", second, ErrStopped)
	if st, err := m.Status(); st.Installed || err != nil {
		t.Errorf("removed: %+v, %v", st, err)
	}
}

// TestLeftover ends a Soloist that another run of MixMusic left, which holds
// the data folder, and no other program that has its number.
func TestLeftover(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	left := use(t, m)
	next := &Manager{Dir: m.Dir, Cache: m.Cache, Name: m.Name, Key: m.Key, HTTP: m.HTTP}
	t.Cleanup(next.Stop)
	n := use(t, next)
	ended(t, left)
	n.Release()
	next.Stop()
	if err := os.WriteFile(filepath.Join(m.data(), "soloist.pid"), []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
	use(t, next).Release()
}

// TestMute gives up on a Soloist that doesn't answer, and ends it.
func TestMute(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1), Mute: true})
	install(t, m)
	set(t, &startTimeout, time.Second)
	if _, err := m.Use(t.Context()); err == nil || !strings.Contains(err.Error(), "doesn't answer") {
		t.Errorf("using it: %v", err)
	}
	set(t, &startTimeout, time.Minute)
	onceOn := func(do func()) {
		for range 1000 {
			time.Sleep(20 * time.Millisecond)
			m.mu.Lock()
			on := m.proc != nil
			m.mu.Unlock()
			if on {
				do()
				return
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	go onceOn(cancel)
	if _, err := m.Use(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("until its context ends: %v", err)
	}
	// Quitting ends one on its way.
	go onceOn(m.Stop)
	if _, err := m.Use(t.Context()); !errors.Is(err, ErrStopped) {
		t.Errorf("stopped on its way: %v", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc != nil || m.uses != 0 {
		t.Errorf("left %v, needed by %d", m.proc, m.uses)
	}
	if st, _ := m.kept(); st.Current.Failures != 1 {
		t.Errorf("%d failures are counted, not the one that took too long", st.Current.Failures)
	}
}

// TestSwept removes the builds nobody needs at the next install, but never one
// that runs.
func TestSwept(t *testing.T) {
	m, s := newManager(t)
	for i := range 4 {
		s.has(strconv.Itoa(i), fake{Version: strconv.Itoa(i), Built: daysOld(10 - i)})
		install(t, m)
	}
	dirs, _ := filepath.Glob(filepath.Join(m.builds(), "*"))
	if len(dirs) > 3 {
		t.Errorf("%d builds stay", len(dirs))
	}
}
