package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	xwebdav "golang.org/x/net/webdav"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/webdav"
	"github.com/fzn0x/mixmusic/locales"
)

// The songs here are made up, as in localfiles_test.go.

// shareServer is a WebDAV server of the test's that takes alice's sign-in
// with sesame alone, its files in memory under /dav/: of the
// Nextcloud kind when nextcloud is set, at remote.php/dav/files/alice/,
// with its pages elsewhere. gets counts the GETs of its files.
type shareServer struct {
	*httptest.Server
	fs   xwebdav.FileSystem
	gets atomic.Int32
}

func newShareServer(t *testing.T, nextcloud bool) *shareServer {
	t.Helper()
	s := &shareServer{fs: xwebdav.NewMemFS()}
	prefix := "/dav"
	if nextcloud {
		prefix = "/cloud/remote.php/dav/files/alice"
	}
	dav := &xwebdav.Handler{Prefix: prefix, FileSystem: s.fs, LockSystem: xwebdav.NewMemLS()}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, prefix+"/") {
			io.WriteString(w, "<html>the server's pages</html>")
			return
		}
		if user, pass, ok := r.BasicAuth(); !ok || user != "alice" || pass != "sesame" {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			s.gets.Add(1)
		}
		dav.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

// put writes a file of the server's, at name in its folder.
func (s *shareServer) put(t *testing.T, name string, data []byte) {
	t.Helper()
	ctx := context.Background()
	parts := strings.Split(name, "/")
	for i := range parts[:len(parts)-1] {
		if err := s.fs.Mkdir(ctx, "/"+strings.Join(parts[:i+1], "/"), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	f, err := s.fs.OpenFile(ctx, "/"+name, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.Write(data)
	f.Close()
}

// shareApp is localApp with its credential store, and the resolver of the
// addresses of plain http, the test's: music.example.com is off the local
// network.
func shareApp(t *testing.T) (*App, *fakeKeeper) {
	t.Helper()
	a, _ := localApp(t)
	keep := newKeeper()
	a.opts.ShareSecrets = keep
	a.shares.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
	}
	return a, keep
}

func shareCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// addShare adds the share the test found to the settings, as Settings
// does, and waits for its tracks.
func addShare(t *testing.T, a *App, address string, want string) {
	t.Helper()
	l := &LocalFiles{a}
	n, err := l.AddShare(shareCtx(t), address, "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	st := a.settings.Get()
	st.NetworkShares = append(st.NetworkShares, n)
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.apply(a.settings.Get())
	waitLocal(t, "the share's tracks", func() bool { return slices.Contains(localTitles(a), want) && !l.Status().Scanning },
		func() any { return []any{localTitles(a), l.Status()} })
}

// shareTrack is the track of the share titled title.
func shareTrack(t *testing.T, a *App, title string) media.Track {
	t.Helper()
	for _, tr := range (&LocalFiles{a}).Tracks() {
		if tr.Title == title && localfiles.IsShareTrack(tr.ID) {
			return tr
		}
	}
	t.Fatalf("no track %q of a share: %q", title, localTitles(a))
	return media.Track{}
}

// TestNetworkShare adds a WebDAV folder of music (#925): its password goes
// to the credential store alone, its tracks show beside the computer's,
// and play from the share, the whole file going to the offline cache, so
// that it plays, and shows, once the share no longer answers, which the
// others of it don't.
func TestNetworkShare(t *testing.T) {
	flacData, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	srv := newShareServer(t, false)
	srv.put(t, "music/Gulls/03 Gulls at Noon.flac", flacData)
	srv.put(t, "music/Gulls/04 Spring Rain.flac", flacData)
	a, keep := shareApp(t)
	l := &LocalFiles{a}
	a.startLocalFiles()
	waitLocal(t, "the computer's tracks", func() bool { return len(localTitles(a)) == 2 }, func() any { return localTitles(a) })
	addShare(t, a, srv.URL+"/dav/music", "03 Gulls at Noon")
	n := a.settings.Get().NetworkShares[0]
	if n.Kind != "webdav" || n.Address != srv.URL+"/dav/music/" || n.User != "alice" || len(n.ID) != 16 {
		t.Errorf("the share = %+v", n)
	}
	if kept := string(keep.kept[shareSecret+n.ID]); !strings.Contains(kept, "sesame") {
		t.Errorf("the credential store keeps %q", kept)
	}
	if data, _ := os.ReadFile(filepath.Join(a.opts.DataDir, "settings.json")); bytes.Contains(data, []byte("sesame")) {
		t.Error("the settings keep the password")
	}
	if got := localTitles(a); !slices.Equal(got, []string{"01 Slow Tide", "02 Low Water", "03 Gulls at Noon", "04 Spring Rain"}) {
		t.Errorf("the tracks = %q", got)
	}

	// It plays from the share, and the file read whole joins the cache.
	gulls := shareTrack(t, a, "03 Gulls at Noon")
	ctx := shareCtx(t)
	p := &Player{a}
	src, err := p.Prepare(ctx, gulls)
	if err != nil || src.Cached || !strings.Contains(src.URL, "share/") {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if l, ok := r.(interface{ Local() bool }); !ok || l.Local() {
		t.Error("the share's audio is the computer's")
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(got, flacData) {
		t.Fatalf("read %d bytes of %d, %v", len(got), len(flacData), err)
	}
	if !a.shareCached(gulls.ID) {
		t.Error("the file read whole isn't in the offline cache")
	}

	// The share is gone: the cached track plays from the cache and shows,
	// the other is greyed, and doesn't play, as the share can't be reached.
	spring := shareTrack(t, a, "04 Spring Rain")
	srv.Close()
	scanned(t, a)
	if l.Missing(gulls.ID) || !l.Missing(spring.ID) {
		t.Errorf("missing: the cached track %v, the other %v", l.Missing(gulls.ID), l.Missing(spring.ID))
	}
	if why := l.ShareProblem(spring.ID); why != locales.ComputerShareUnreachable() {
		t.Errorf("ShareProblem = %q", why)
	}
	gets := srv.gets.Load()
	src, err = p.Prepare(ctx, gulls)
	if err != nil || !src.Cached {
		t.Fatalf("Prepare of the cached track = %+v, %v", src, err)
	}
	r, err = a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	got, _ = io.ReadAll(r)
	r.Close()
	if !bytes.Equal(got, flacData) || srv.gets.Load() != gets {
		t.Errorf("the cached track read %d bytes, with %d requests of the share", len(got), srv.gets.Load()-gets)
	}
	var down *player.SourceDown
	if _, err := p.Prepare(ctx, spring); !errors.As(err, &down) || down.Message != locales.ComputerShareUnreachable() || !down.Down(spring) || down.Down(gulls) {
		t.Errorf("Prepare of the other = %v", err)
	}
	if !a.playsOffline(gulls) || a.playsOffline(spring) {
		t.Errorf("plays offline: the cached track %v, the other %v", a.playsOffline(gulls), a.playsOffline(spring))
	}
}

// TestNetworkShareRefusals refuses an address of plain http off the
// local network, a password the server refuses, and an address of no
// WebDAV folder, each in the windows' words; a password changed rewrites
// the credential store's alone, and one forgotten leaves it.
func TestNetworkShareRefusals(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/a.flac", []byte("flac"))
	a, keep := shareApp(t)
	l := &LocalFiles{a}
	ctx := shareCtx(t)
	for _, c := range []struct {
		address, password, want string
	}{
		{"http://music.example.com/dav", "sesame", locales.ServerErrorPlain()},
		{srv.URL + "/dav/music", "guess", locales.ServerErrorPassword(strings.TrimPrefix(srv.URL, "http://"))},
		{srv.URL + "/pages", "sesame", locales.ErrorShareNotWebDAV(strings.TrimPrefix(srv.URL, "http://"))},
		{"ftp://nas.local/music", "sesame", locales.ServerErrorAddress()},
	} {
		if _, err := l.AddShare(ctx, c.address, "alice", c.password); ErrorWords(err) != c.want {
			t.Errorf("AddShare(%s) = %v, want %q", c.address, ErrorWords(err), c.want)
		}
	}
	if len(keep.kept) != 0 {
		t.Errorf("the credential store keeps %q", keep.kept)
	}

	n, err := l.AddShare(ctx, srv.URL+"/dav/music", "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	st := a.settings.Get()
	st.NetworkShares = []settings.NetworkShare{n}
	a.settings.Set(st)
	a.apply(a.settings.Get())
	if err := l.SetSharePassword(ctx, n.ID, "guess"); !errors.Is(err, webdav.ErrRefused) {
		t.Errorf("SetSharePassword of a wrong password = %v", err)
	}
	keep.kept["other"] = []byte("kept")
	if err := l.SetSharePassword(ctx, n.ID, "sesame"); err != nil {
		t.Fatal(err)
	}
	if string(keep.kept["other"]) != "kept" || keep.sets != 2 {
		t.Errorf("a password changed wrote %d secrets, the other is %q", keep.sets, keep.kept["other"])
	}
	if err := l.ForgetShare(n.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := keep.kept[shareSecret+n.ID]; ok {
		t.Error("the password of a share taken out is kept")
	}
}

// TestNextcloudShare finds the user's files of a Nextcloud at its own
// address, which isn't a WebDAV folder itself.
func TestNextcloudShare(t *testing.T) {
	flacData, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	srv := newShareServer(t, true)
	srv.put(t, "Music/05 High Water.flac", flacData)
	a, _ := shareApp(t)
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/cloud/index.php/apps/files/", "05 High Water")
	n := a.settings.Get().NetworkShares[0]
	if n.Kind != "nextcloud" || n.Address != srv.URL+"/cloud/remote.php/dav/files/alice/" {
		t.Errorf("the share = %+v", n)
	}
	if name := n.Name(); name != strings.TrimPrefix(srv.URL, "http://")+"/cloud/alice" {
		t.Errorf("the share is named %q", name)
	}
}

// TestShareProblemWords tells the index the cause of a share's problem,
// as its client tells it, and names it in the window's words: a
// certificate, a redirect, a sign-in refused.
func TestShareProblemWords(t *testing.T) {
	for _, c := range []struct {
		err, as error
		problem string
		want    string
	}{
		{webdav.ErrCertificate, localfiles.ErrShareCertificate, localfiles.ProblemCertificate, locales.ErrorShareCertificate("nas.local")},
		{webdav.ErrRedirect, localfiles.ErrShareRedirect, localfiles.ProblemRedirect, locales.ErrorShareRedirect("nas.local")},
		{webdav.ErrRefused, localfiles.ErrShareRefused, localfiles.ProblemRefused, locales.ComputerShareRefused()},
	} {
		if !errors.Is(shareErr(c.err), c.as) {
			t.Errorf("%v isn't told as %v", c.err, c.as)
		}
		if got := ShareProblemWords(c.problem, "nas.local"); got != c.want {
			t.Errorf("the problem %q says %q, want %q", c.problem, got, c.want)
		}
	}
	if got := ShareProblemWords(localfiles.ProblemPlain, "nas.local"); got != locales.ServerErrorPlain() {
		t.Errorf("plain http says %q", got)
	}
}
