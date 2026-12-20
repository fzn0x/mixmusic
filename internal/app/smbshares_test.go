package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/blockfile"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/smb"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeSMB is the SMB server of the test's, as the clients of its shares
// see it: the files of its folder, by their paths with slashes, which
// alice reads with sesame, and a guest too when guests is set. made keeps
// the configurations of the clients made; while fail is set, each call
// fails with it.
type fakeSMB struct {
	mu     sync.Mutex
	files  map[string][]byte
	made   []smb.Config
	fail   error
	guests bool
	closed atomic.Int32
	reads  atomic.Int32
}

func (f *fakeSMB) client(cfg smb.Config) (shareClient, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.made = append(f.made, cfg)
	return &fakeSMBClient{f, cfg}, nil
}

// configs are the configurations of the clients made.
func (f *fakeSMB) configs() []smb.Config {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.made)
}

type fakeSMBClient struct {
	f   *fakeSMB
	cfg smb.Config
}

// check is why a call of the client fails: the server's failure, or a
// sign-in it refuses.
func (c *fakeSMBClient) check() error {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	switch {
	case c.f.fail != nil:
		return c.f.fail
	case c.cfg.Address.Share != "music":
		return smb.ErrNoShare
	case c.cfg.Guest && !c.f.guests:
		return smb.ErrGuestRefused
	case !c.cfg.Guest && (c.cfg.User != "alice" || c.cfg.Password != "sesame"):
		return smb.ErrRefused
	}
	return nil
}

func (c *fakeSMBClient) Stat(ctx context.Context, p string) (localfiles.RemoteFile, error) {
	if err := c.check(); err != nil {
		return localfiles.RemoteFile{}, err
	}
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	if data, ok := c.f.files[p]; ok {
		return localfiles.RemoteFile{Path: p, Size: int64(len(data)), Modified: time.Unix(1700000000, 0), ETag: "v1"}, nil
	}
	for name := range c.f.files {
		if p == "" || strings.HasPrefix(name, p+"/") {
			return localfiles.RemoteFile{Path: p, Dir: true, Size: -1}, nil
		}
	}
	return localfiles.RemoteFile{}, fs.ErrNotExist
}

func (c *fakeSMBClient) List(ctx context.Context, p string) ([]localfiles.RemoteFile, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	seen := map[string]bool{}
	var out []localfiles.RemoteFile
	for name, data := range c.f.files {
		rest, ok := strings.CutPrefix(name, p+"/")
		if p == "" {
			rest, ok = name, true
		}
		if !ok {
			continue
		}
		first, _, dir := strings.Cut(rest, "/")
		full := path.Join(p, first)
		if seen[full] {
			continue
		}
		seen[full] = true
		if dir {
			out = append(out, localfiles.RemoteFile{Path: full, Dir: true, Size: -1})
		} else {
			out = append(out, localfiles.RemoteFile{Path: full, Size: int64(len(data)), Modified: time.Unix(1700000000, 0), ETag: "v1"})
		}
	}
	return out, nil
}

func (c *fakeSMBClient) Open(ctx context.Context, p string, size int64) (*blockfile.File, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	c.f.mu.Lock()
	data, ok := c.f.files[p]
	c.f.mu.Unlock()
	if !ok {
		return nil, fs.ErrNotExist
	}
	return blockfile.New(ctx, int64(len(data)), func(ctx context.Context, off, n int64) ([]byte, int64, error) {
		if err := c.check(); err != nil {
			return nil, -1, err
		}
		c.f.reads.Add(1)
		return data[min(off, int64(len(data))):min(off+n, int64(len(data)))], int64(len(data)), nil
	}, nil), nil
}

func (c *fakeSMBClient) Close() error {
	c.f.closed.Add(1)
	return nil
}

// smbApp is shareApp of the test's SMB server, holding a song of Gulls.
func smbApp(t *testing.T) (*App, *fakeKeeper, *fakeSMB) {
	t.Helper()
	a, keep := shareApp(t)
	f := &fakeSMB{files: map[string][]byte{"Gulls/03 Gulls at Noon.flac": testFLAC(t)}}
	a.shares.smb = f.client
	return a, keep, f
}

// keepShare adds n to the settings, as Settings does, and waits for the
// share's tracks.
func keepShare(t *testing.T, a *App, n settings.NetworkShare, want string) {
	t.Helper()
	st := a.settings.Get()
	st.NetworkShares = append(st.NetworkShares, n)
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.apply(a.settings.Get())
	l := &LocalFiles{a}
	waitLocal(t, "the share's tracks", func() bool { return slices.Contains(localTitles(a), want) && !l.Status().Scanning },
		func() any { return []any{localTitles(a), l.Status()} })
}

// TestSMBShare adds an SMB share (#925) by an address Windows' Explorer
// copies: it's kept as smb://, of the kind smb, its password in the
// credential store alone, and its client signs in as the user typed; its
// tracks show beside the computer's.
func TestSMBShare(t *testing.T) {
	a, keep, f := smbApp(t)
	l := &LocalFiles{a}
	a.startLocalFiles()
	waitLocal(t, "the computer's tracks", func() bool { return len(localTitles(a)) == 2 }, func() any { return localTitles(a) })
	n, err := l.AddShare(shareCtx(t), `\\NAS.local\music`, "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	if n.Kind != settings.ShareSMB || n.Address != "smb://nas.local/music" || n.User != "alice" || n.Guest || len(n.ID) != 16 {
		t.Errorf("the share = %+v", n)
	}
	if kept := string(keep.kept[shareSecret+n.ID]); !strings.Contains(kept, "sesame") {
		t.Errorf("the credential store keeps %q", kept)
	}
	keepShare(t, a, n, "03 Gulls at Noon")
	cfg := f.configs()[len(f.configs())-1]
	if cfg.User != "alice" || cfg.Password != "sesame" || cfg.Guest || cfg.Dial == nil ||
		cfg.Address != (smb.Address{Host: "nas.local", Port: smb.DefaultPort, Share: "music"}) {
		t.Errorf("the client's configuration: %+v", cfg)
	}
	if n.Name() != "nas.local/music" {
		t.Errorf("Name = %q", n.Name())
	}

	// Taken out, its client's connections end, and its password goes.
	closed := f.closed.Load()
	st := a.settings.Get()
	st.NetworkShares = nil
	a.settings.Set(st)
	a.apply(a.settings.Get())
	waitLocal(t, "the password forgotten", func() bool {
		keep.mu.Lock()
		defer keep.mu.Unlock()
		_, ok := keep.kept[shareSecret+n.ID]
		return !ok
	}, func() any { return keep.kept })
	if f.closed.Load() == closed {
		t.Error("the share's client wasn't closed")
	}
}

// TestSMBShareGuest adds a guest's share, which keeps no password, and
// whose client neither reads the credential store nor sends one; a guest's
// dials addresses of the local network alone.
func TestSMBShareGuest(t *testing.T) {
	a, keep, f := smbApp(t)
	f.guests = true
	l := &LocalFiles{a}
	a.startLocalFiles()
	n, err := l.AddShareAsGuest(shareCtx(t), "smb://nas.local/music")
	if err != nil {
		t.Fatal(err)
	}
	if !n.Guest || n.User != "" || n.Kind != settings.ShareSMB {
		t.Errorf("the share = %+v", n)
	}
	keep.mu.Lock()
	sets, gets := keep.sets, keep.gets
	keep.mu.Unlock()
	keepShare(t, a, n, "03 Gulls at Noon")
	keep.mu.Lock()
	if keep.sets != 0 || keep.gets != gets || len(keep.kept) != 0 {
		t.Errorf("a guest's share: %d secrets kept, %d read", keep.sets-sets, keep.gets-gets)
	}
	keep.mu.Unlock()
	for _, cfg := range f.configs() {
		if !cfg.Guest || cfg.Password != "" {
			t.Errorf("a guest's client: %+v", cfg)
		}
	}
	if err := l.SetSharePassword(shareCtx(t), n.ID, "sesame"); err == nil {
		t.Error("a guest's share took a password")
	}
	// Its dial: an address off the local network is a guest's refusal.
	if _, err := a.dialGuest(shareCtx(t), "tcp", "music.example.com:445"); !errors.Is(err, smb.ErrGuestOff) {
		t.Errorf("dialGuest off the local network = %v", err)
	}
	// A server that lets no guest in says so, of no password to change.
	f.guests = false
	if _, err := l.AddShareAsGuest(shareCtx(t), "smb://nas.local/music"); ErrorWords(err) != locales.ErrorShareGuestRefused("nas.local") {
		t.Errorf("a guest refused: %q", ErrorWords(err))
	}
	scanned(t, a)
	gulls := shareTrack(t, a, "03 Gulls at Noon")
	if why := l.ShareProblem(gulls.ID); why != locales.ErrorShareGuestRefused("nas.local") {
		t.Errorf("the guest's folder refused: %q", why)
	}
}

// TestSMBShareWords words each refusal of an SMB share as the windows
// say it, and as its folder's problem: a password refused, a user let in
// as a guest, no encryption off the local network, no share of the name,
// a server of no SMB 2 or 3, a guest off the local network.
func TestSMBShareWords(t *testing.T) {
	a, _, f := smbApp(t)
	l := &LocalFiles{a}
	ctx := shareCtx(t)
	for _, c := range []struct {
		address, user, password string
		fail                    error
		want                    string
	}{
		{"smb://nas.local", "alice", "sesame", nil, locales.ErrorShareSMBAddress()},
		{"smb://alice@nas.local/music", "alice", "sesame", nil, locales.ErrorShareSMBAddress()},
		{"smb://nas.local/music", "", "", nil, locales.ServerErrorPassword("nas.local")},
		{"smb://nas.local/music", "alice", "guess", nil, locales.ServerErrorPassword("nas.local")},
		{"smb://nas.local/films", "alice", "sesame", nil, locales.ErrorShareNoShare("nas.local")},
		{"smb://nas.local:4450/music", "alice", "sesame", smb.ErrGuestOnly, locales.ErrorShareGuestOnly("nas.local:4450")},
		{"smb://nas.example.com/music", "alice", "sesame", smb.ErrUnencrypted, locales.ErrorShareUnencrypted("nas.example.com")},
		{"smb://nas.local/music", "alice", "sesame", smb.ErrNoShare, locales.ErrorShareNoShare("nas.local")},
		{"smb://nas.local/music", "alice", "sesame", smb.ErrNotSMB, locales.ErrorShareNotSMB("nas.local")},
		{"smb://nas.local/music", "alice", "sesame", smb.ErrGuestOff, locales.ErrorShareGuestOff()},
		{"smb://nas.local/music", "alice", "sesame", &smb.ConnError{Err: errors.New("reset")}, locales.ServerErrorNoAnswer("nas.local")},
	} {
		f.mu.Lock()
		f.fail = c.fail
		f.mu.Unlock()
		if _, err := l.AddShare(ctx, c.address, c.user, c.password); ErrorWords(err) != c.want {
			t.Errorf("AddShare(%s, %s, %v) = %q, want %q", c.address, c.user, c.fail, ErrorWords(err), c.want)
		}
	}

}

// TestSMBShareProblems tells why an SMB share's folder can't be read, as
// a scan found it: off the local network unencrypted, a user let in as a
// guest, which isn't asked again on the timer, the share gone, the
// connection broken.
func TestSMBShareProblems(t *testing.T) {
	a, _, f := smbApp(t)
	l := &LocalFiles{a}
	a.startLocalFiles()
	n, err := l.AddShare(shareCtx(t), "smb://nas.example.com/music", "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	keepShare(t, a, n, "03 Gulls at Noon")
	gulls := shareTrack(t, a, "03 Gulls at Noon")
	for _, c := range []struct {
		err  error
		want string
	}{
		{smb.ErrUnencrypted, locales.ErrorShareUnencrypted("nas.example.com")},
		{smb.ErrGuestOnly, locales.ComputerShareRefused()},
		{smb.ErrNoShare, locales.ComputerShareGone()},
		{&smb.ConnError{Err: errors.New("reset")}, locales.ComputerShareUnreachable()},
	} {
		f.mu.Lock()
		f.fail = c.err
		f.mu.Unlock()
		scanned(t, a)
		if why := l.ShareProblem(gulls.ID); why != c.want {
			t.Errorf("of %v, the problem = %q, want %q", c.err, why, c.want)
		}
		if !l.Missing(gulls.ID) {
			t.Errorf("of %v, the track isn't greyed", c.err)
		}
	}
}

// TestSMBSharePassword checks a password typed again with the server
// before it's kept, in the words of an SMB share.
func TestSMBSharePassword(t *testing.T) {
	a, keep, f := smbApp(t)
	l := &LocalFiles{a}
	a.startLocalFiles()
	n, err := l.AddShare(shareCtx(t), "smb://nas.local/music", "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	keepShare(t, a, n, "03 Gulls at Noon")
	if err := l.SetSharePassword(shareCtx(t), n.ID, "guess"); ErrorWords(err) != locales.ServerErrorPassword("nas.local") {
		t.Errorf("a password refused: %q", ErrorWords(err))
	}
	if kept := string(keep.kept[shareSecret+n.ID]); !strings.Contains(kept, "sesame") {
		t.Errorf("the credential store keeps %q", kept)
	}
	f.mu.Lock()
	f.fail = smb.ErrUnencrypted
	f.mu.Unlock()
	if err := l.SetSharePassword(shareCtx(t), n.ID, "sesame"); ErrorWords(err) != locales.ErrorShareUnencrypted("nas.local") {
		t.Errorf("a server off the local network unencrypted: %q", ErrorWords(err))
	}
}

// TestSMBSharePlays plays a track of an SMB share from the share, read in
// blocks, and keeps the file read whole in the offline cache, as it is on
// the share, so that it plays once the share no longer answers; a guest
// refused says so, and a file gone from the share shows as missing.
func TestSMBSharePlays(t *testing.T) {
	a, _, f := smbApp(t)
	flacData := testFLAC(t)
	f.files["Gulls/04 Spring Rain.flac"] = flacData
	l := &LocalFiles{a}
	a.startLocalFiles()
	n, err := l.AddShare(shareCtx(t), "smb://nas.local/music", "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	keepShare(t, a, n, "04 Spring Rain")
	gulls, spring := shareTrack(t, a, "03 Gulls at Noon"), shareTrack(t, a, "04 Spring Rain")
	_, springNative, _ := media.ParseID(spring.ID)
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
	if l, ok := r.(interface{ Local() bool }); ok && l.Local() {
		t.Error("the share's audio is the computer's")
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(got, flacData) {
		t.Fatalf("read %d bytes of %d, %v", len(got), len(flacData), err)
	}
	e, _ := a.shareEntry(gulls.ID)
	cached, _, ok := a.cache.Find(shareCacheKey(e))
	if !ok {
		t.Fatal("the file read whole isn't in the offline cache")
	}
	// The cache's snapshot, which shareCached reads, catches up beside the
	// test when the file is kept as the cache's first scan runs.
	until(t, "the track to show as kept offline", func() bool { return a.shareCached(gulls.ID) })
	if data, err := os.ReadFile(cached); err != nil || !bytes.Equal(data, flacData) {
		t.Errorf("the cache keeps %d bytes, %v", len(data), err)
	}

	// The share doesn't answer: the cached track plays from the cache.
	f.mu.Lock()
	f.fail = &smb.ConnError{Err: errors.New("reset")}
	f.mu.Unlock()
	scanned(t, a)
	reads := f.reads.Load()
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
	if !bytes.Equal(got, flacData) || f.reads.Load() != reads {
		t.Errorf("the cached track read %d bytes, with %d reads of the share", len(got), f.reads.Load()-reads)
	}

	// A server that lets no guest in now, or a file the guest may not
	// read, says so once played, as the folder's problem does.
	f.mu.Lock()
	f.fail = errors.Join(smb.ErrGuestRefused, fs.ErrPermission)
	f.mu.Unlock()
	if _, err := a.openNative(ctx, schemeURL(streamScheme)+strings.TrimPrefix(sharePath, "/")+springNative, func() bool { return false }); ErrorWords(err) != locales.ErrorShareGuestRefused("nas.local") {
		t.Errorf("a guest refused = %q", ErrorWords(err))
	}

	// A file gone from the share since the scan shows as missing once
	// played.
	f.mu.Lock()
	f.fail = nil
	delete(f.files, "Gulls/04 Spring Rain.flac")
	f.mu.Unlock()
	if _, err := a.openNative(ctx, schemeURL(streamScheme)+strings.TrimPrefix(sharePath, "/")+springNative, func() bool { return false }); ErrorWords(err) != locales.ErrorShareFileMissing() {
		t.Errorf("a file gone = %q", ErrorWords(err))
	}
	if !l.Missing(spring.ID) {
		t.Error("the file gone isn't missing")
	}
}

// TestSMBNotice shows the license of go-smb2, which the binaries must
// give, in Settings › About › Licenses.
func TestSMBNotice(t *testing.T) {
	for _, n := range (&System{}).Notices() {
		if strings.HasPrefix(n.Name, "go-smb2") && strings.Contains(n.Text, "Copyright (c) 2016 Hiroshi Ioka") {
			return
		}
	}
	t.Error("no notice of go-smb2 with its license")
}

// TestKeepWholeBound holds nothing of a file of a share longer than the
// offline cache keeps, whatever size its listing told, rather than its
// whole in memory as it plays.
func TestKeepWholeBound(t *testing.T) {
	const size = 200 << 20
	f := blockfile.New(context.Background(), -1, func(ctx context.Context, off, n int64) ([]byte, int64, error) {
		return make([]byte, max(min(n, size-off), 0)), size, nil
	}, nil)
	kept := false
	k := &keepWhole{File: f, keep: func([]byte) { kept = true }}
	buf := make([]byte, 64<<10)
	for range 16 {
		if _, err := k.Read(buf); err != nil {
			t.Fatal(err)
		}
	}
	k.mu.Lock()
	held := len(k.data)
	k.mu.Unlock()
	k.Close()
	if held != 0 || kept {
		t.Errorf("held %d bytes of a file of %d, kept %v", held, size, kept)
	}
}

// TestShareConnClosed makes no client of a share once its connection
// closed, as it's taken out: a walk of it under way signs in no more.
func TestShareConnClosed(t *testing.T) {
	a, keep, f := smbApp(t)
	n := settings.NetworkShare{ID: "0123456789abcdef", Kind: settings.ShareSMB, Address: "smb://nas.local/music", User: "alice"}
	keep.Set(shareSecret+n.ID, []byte(`{"password":"sesame"}`))
	c := &shareConn{a: a, share: n}
	ctx := shareCtx(t)
	if _, err := c.Stat(ctx, ""); err != nil {
		t.Fatal(err)
	}
	made := len(f.configs())
	c.close()
	if _, err := c.List(ctx, ""); !errors.Is(err, errShareClosed) {
		t.Errorf("List of a share closed = %v", err)
	}
	if got := len(f.configs()); got != made {
		t.Errorf("%d clients made after the share closed", got-made)
	}
}
