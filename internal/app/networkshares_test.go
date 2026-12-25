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
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	xwebdav "golang.org/x/net/webdav"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/webdav"
	"github.com/fzn0x/mixmusic/locales"
)

// The songs here are made up, as in localfiles_test.go.

// shareServer is a WebDAV server of the test's that takes alice's sign-in
// with sesame alone, its files in memory under /dav/: of the Nextcloud
// kind when nextcloud is set, at remote.php/dav/files/alice/, with its
// pages elsewhere. gets counts the GETs of its files, and signed the
// requests with a sign-in; while down is set, it drops each request, and
// while noSizes is, its listings tell no sizes. While hold holds a
// channel, a listing waits for it to close, telling held first.
type shareServer struct {
	*httptest.Server
	fs            xwebdav.FileSystem
	gets, signed  atomic.Int32
	down, noSizes atomic.Bool
	hold          atomic.Pointer[chan struct{}]
	held          chan struct{}
}

func newShareServer(t *testing.T, nextcloud bool) *shareServer {
	t.Helper()
	if nextcloud {
		return newShareServerAt(t, "/cloud/remote.php/dav/files/alice")
	}
	return newShareServerAt(t, "/dav")
}

// newShareServerAt is newShareServer of the folders at prefixes, each
// holding the same files.
func newShareServerAt(t *testing.T, prefixes ...string) *shareServer {
	t.Helper()
	s := &shareServer{fs: xwebdav.NewMemFS(), held: make(chan struct{}, 16)}
	locks := xwebdav.NewMemLS()
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.down.Load() {
			panic(http.ErrAbortHandler)
		}
		// Each request dials anew, as a check of where it dials needs.
		w.Header().Set("Connection", "close")
		if _, _, ok := r.BasicAuth(); ok {
			s.signed.Add(1)
		}
		if h := s.hold.Load(); h != nil && r.Method == "PROPFIND" {
			s.held <- struct{}{}
			select {
			case <-*h:
			case <-r.Context().Done():
			}
		}
		i := slices.IndexFunc(prefixes, func(p string) bool { return strings.HasPrefix(r.URL.Path, p+"/") })
		if i < 0 {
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
		dav := &xwebdav.Handler{Prefix: prefixes[i], FileSystem: s.fs, LockSystem: locks}
		if r.Method == "PROPFIND" && s.noSizes.Load() {
			rec := httptest.NewRecorder()
			dav.ServeHTTP(rec, r)
			body := regexp.MustCompile(`<D:getcontentlength>[^<]*</D:getcontentlength>`).ReplaceAllString(rec.Body.String(), "")
			w.Header().Set("Content-Type", rec.Header().Get("Content-Type"))
			w.WriteHeader(rec.Code)
			io.WriteString(w, body)
			return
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
	if info := infoOf(t, a, gulls, nil); info.Share == nil || info.Share.Size != int64(len(flacData)) || info.File != nil || QualityOf(info).From != FromFile {
		t.Errorf("Track info of a file on the share: %+v, %+v", info, info.Share)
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
	if e, ok := a.shareEntry(gulls.ID); !ok {
		t.Fatal("the track's file isn't known")
	} else if _, _, ok := a.cache.Find(shareCacheKey(e)); !ok {
		t.Fatal("the file read whole isn't in the offline cache once the reader closed")
	}
	// A file that joins the cache while its first scan of its folder is
	// under way, as Prepare's shareCached starts it, shows in the cache's
	// snapshot once that scan runs again, in the background.
	until(t, "the file read whole in the offline cache's snapshot", func() bool { return a.shareCached(gulls.ID) })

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
	// Online, the other's failures are the network's, which the player
	// retries, not a file's (TestNetworkShareOffline).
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

// testFLAC is the test FLAC file.
func testFLAC(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestNetworkSharePlainRoams dials a share of plain http only at an
// address of the local network, as its name resolves for each
// connection: once it resolves elsewhere, as on another network, no
// request goes, with the password or without, and the folder says why;
// and never through a proxy, which would read the password.
func TestNetworkSharePlainRoams(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/Gulls/03 Gulls at Noon.flac", testFLAC(t))
	a, _ := shareApp(t)
	var moved atomic.Bool
	a.shares.resolve = func(context.Context, string) ([]netip.Addr, error) {
		if moved.Load() {
			return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	_, port, _ := strings.Cut(strings.TrimPrefix(srv.URL, "http://"), ":")
	a.startLocalFiles()
	addShare(t, a, "http://nas.test:"+port+"/dav/music", "03 Gulls at Noon")
	gulls := shareTrack(t, a, "03 Gulls at Noon")

	moved.Store(true)
	signed := srv.signed.Load()
	scanned(t, a)
	l := &LocalFiles{a}
	if got := l.ShareProblem(gulls.ID); got != locales.ServerErrorPlain() {
		t.Errorf("ShareProblem = %q, want the words of plain http", got)
	}
	if _, err := a.openNative(shareCtx(t), schemeURL(streamScheme)+"share/"+strings.TrimPrefix(gulls.ID, "file:"), func() bool { return false }); err == nil {
		t.Error("the track opened at an address off the local network")
	}
	if n := srv.signed.Load() - signed; n != 0 {
		t.Errorf("%d requests with the password went once the name resolved off the local network", n)
	}
	if tr, ok := a.shareTransport("http://nas.test/").(*http.Transport); !ok || tr.Proxy != nil {
		t.Error("a share of plain http may go through a proxy")
	}
}

// TestNetworkShareNoSizes reads a share whose listings tell no sizes, as
// some servers' don't: its files are read to their ends, not skipped as
// empty.
func TestNetworkShareNoSizes(t *testing.T) {
	srv := newShareServer(t, false)
	srv.noSizes.Store(true)
	srv.put(t, "music/03 Gulls at Noon.flac", testFLAC(t))
	a, _ := shareApp(t)
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/dav/music", "03 Gulls at Noon")
	tr := shareTrack(t, a, "03 Gulls at Noon")
	if tr.DurationMs <= 0 {
		t.Errorf("the track's length = %d ms", tr.DurationMs)
	}
	// It plays a part at a time, as it may be too long to hold whole.
	ctx := shareCtx(t)
	src, err := (&Player{a}).Prepare(ctx, tr)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, ok := r.(*webdav.File); !ok {
		t.Errorf("a file of a size untold plays from %T, not a part at a time", r)
	}
	if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, testFLAC(t)) {
		t.Errorf("read %d bytes, %v", len(got), err)
	}
}

// TestNetworkShareBack plays a track of a share the last scan didn't
// reach once it answers again, without a rescan, and has it scanned.
func TestNetworkShareBack(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/03 Gulls at Noon.flac", testFLAC(t))
	a, _ := shareApp(t)
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/dav/music", "03 Gulls at Noon")
	gulls := shareTrack(t, a, "03 Gulls at Noon")
	l := &LocalFiles{a}
	srv.down.Store(true)
	scanned(t, a)
	if l.ShareProblem(gulls.ID) == "" {
		t.Fatal("the share that doesn't answer has no problem")
	}
	srv.down.Store(false)
	src, err := (&Player{a}).Prepare(shareCtx(t), gulls)
	if err != nil {
		t.Fatalf("Prepare once the share answers = %v", err)
	}
	r, err := a.openNative(shareCtx(t), src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	waitLocal(t, "the share scanned again", func() bool { return l.ShareProblem(gulls.ID) == "" && !l.Missing(gulls.ID) },
		func() any { return l.ShareProblem(gulls.ID) })
}

// TestNetworkShareReset forgets the password of a share the settings no
// longer name, as when they're reset.
func TestNetworkShareReset(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/03 Gulls at Noon.flac", testFLAC(t))
	a, keep := shareApp(t)
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/dav/music", "03 Gulls at Noon")
	id := a.settings.Get().NetworkShares[0].ID
	if _, err := (&Preferences{a}).Reset(); err != nil {
		t.Fatal(err)
	}
	waitLocal(t, "the password forgotten", func() bool {
		keep.mu.Lock()
		defer keep.mu.Unlock()
		_, ok := keep.kept[shareSecret+id]
		return !ok
	}, func() any { return keep.kept })
	if err := (&LocalFiles{a}).SetSharePassword(shareCtx(t), id, "sesame"); err == nil {
		t.Error("a password was kept for a share taken out")
	}
	keep.mu.Lock()
	defer keep.mu.Unlock()
	if _, ok := keep.kept[shareSecret+id]; ok {
		t.Error("the password of a share taken out is kept again")
	}
}

// TestNextcloudShareByID finds the files of a Nextcloud user who signs in
// by another name than their ID, as an email, at Nextcloud's older
// address, which names no user.
func TestNextcloudShareByID(t *testing.T) {
	srv := newShareServerAt(t, "/cloud/remote.php/dav/files/u123", "/cloud/remote.php/webdav")
	srv.put(t, "Music/05 High Water.flac", testFLAC(t))
	a, _ := shareApp(t)
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/cloud", "05 High Water")
	n := a.settings.Get().NetworkShares[0]
	if n.Kind != "nextcloud" || n.Address != srv.URL+"/cloud/remote.php/webdav/" {
		t.Errorf("the share = %+v", n)
	}
	if name := n.Name(); name != strings.TrimPrefix(srv.URL, "http://")+"/cloud/alice" {
		t.Errorf("the share is named %q", name)
	}
}

// TestNetworkSharePlainMixed dials a share of plain http whose name
// resolves to a global IPv6 address beside its local one, as a NAS's
// .local name does, at the local one; one whose name resolves to no
// local address is refused, with no request.
func TestNetworkSharePlainMixed(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/03 Gulls at Noon.flac", testFLAC(t))
	a, _ := shareApp(t)
	_, port, _ := strings.Cut(strings.TrimPrefix(srv.URL, "http://"), ":")
	l := &LocalFiles{a}
	a.shares.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("2001:db8::10"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	if _, err := l.AddShare(shareCtx(t), "http://nas.local:"+port+"/dav/music", "alice", "sesame"); err != nil {
		t.Errorf("AddShare of a name of a global and a local address = %v", ErrorWords(err))
	}
	if srv.signed.Load() == 0 {
		t.Error("the server heard nothing")
	}
	a.shares.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
	}
	signed := srv.signed.Load()
	if _, err := l.AddShare(shareCtx(t), "http://nas.local:"+port+"/dav/music", "alice", "sesame"); ErrorWords(err) != locales.ServerErrorPlain() {
		t.Errorf("AddShare of a name of a global address alone = %v", ErrorWords(err))
	}
	if n := srv.signed.Load() - signed; n != 0 {
		t.Errorf("%d requests went to a name of no local address", n)
	}
}

// TestNetworkShareOffline plays a track of a share of the local network,
// as a NAS, while the internet is gone, once it answers, and skips it
// quietly, as a stream's, while it doesn't, as away from home.
func TestNetworkShareOffline(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/03 Gulls at Noon.flac", testFLAC(t))
	a, _ := shareApp(t)
	a.online = online.New(func(context.Context) error { return errors.New("no network") })
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/dav/music", "03 Gulls at Noon")
	gulls := shareTrack(t, a, "03 Gulls at Noon")
	ctx := shareCtx(t)
	if a.online.Check(ctx) || !a.offline() {
		t.Fatal("the network answers")
	}
	if !a.playsOffline(gulls) {
		t.Error("a track of a share of the local network doesn't play while the internet is gone")
	}
	p := &Player{a}
	if _, err := p.Prepare(ctx, gulls); err != nil {
		t.Errorf("Prepare while the internet is gone = %v", err)
	}
	srv.down.Store(true)
	if _, err := p.Prepare(ctx, gulls); !errors.Is(err, player.ErrOffline) {
		t.Errorf("Prepare while the share doesn't answer either = %v, want ErrOffline", err)
	}
}

// TestNetworkSharePasswordTakenOut keeps no password typed again for a
// share taken out while the server checked it, as by a reset.
func TestNetworkSharePasswordTakenOut(t *testing.T) {
	srv := newShareServer(t, false)
	srv.put(t, "music/03 Gulls at Noon.flac", testFLAC(t))
	a, keep := shareApp(t)
	a.startLocalFiles()
	addShare(t, a, srv.URL+"/dav/music", "03 Gulls at Noon")
	id := a.settings.Get().NetworkShares[0].ID
	release := make(chan struct{})
	srv.hold.Store(&release)
	done := make(chan error, 1)
	go func() { done <- (&LocalFiles{a}).SetSharePassword(shareCtx(t), id, "sesame") }()
	select {
	case <-srv.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the password wasn't checked")
	}
	if _, err := (&Preferences{a}).Reset(); err != nil {
		t.Fatal(err)
	}
	srv.hold.Store(nil)
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, errShareTakenOut) {
			t.Errorf("SetSharePassword of a share taken out meanwhile = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("SetSharePassword didn't return")
	}
	waitLocal(t, "no password kept", func() bool {
		keep.mu.Lock()
		defer keep.mu.Unlock()
		_, ok := keep.kept[shareSecret+id]
		return !ok
	}, func() any { return keep.kept })
}
