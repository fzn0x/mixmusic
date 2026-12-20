package localfiles

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// The songs here are made up, as in index_test.go.

// fakeShare is a network share in memory: its files by their paths, each
// with its ETag. down fails each call, and failRead the reads of a file.
type fakeShare struct {
	mu       sync.Mutex
	files    map[string]fakeRemote
	down     error
	failRead string
	opens    atomic.Int32
	// calls counts the calls of the share, each a request of a server.
	calls atomic.Int32
	// listed are the folders listed, which items lists as holding what
	// it says, whatever its paths; sizes are the sizes files were opened
	// with.
	listed []string
	items  map[string][]RemoteFile
	sizes  map[string]int64
}

type fakeRemote struct {
	data string
	etag string
}

func newShare(files map[string]string) *fakeShare {
	s := &fakeShare{files: map[string]fakeRemote{}}
	for p, data := range files {
		s.files[p] = fakeRemote{data: data, etag: `"1"`}
	}
	return s
}

// modified is when every file of the fake changed.
var modified = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func (s *fakeShare) set(p, data, etag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[p] = fakeRemote{data: data, etag: etag}
}

func (s *fakeShare) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = err
}

func (s *fakeShare) Stat(_ context.Context, p string) (RemoteFile, error) {
	s.calls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down != nil {
		return RemoteFile{}, s.down
	}
	if f, ok := s.files[p]; ok {
		return RemoteFile{Path: p, Size: int64(len(f.data)), Modified: modified, ETag: f.etag}, nil
	}
	for q := range s.files {
		if p == "" || strings.HasPrefix(q, p+"/") {
			return RemoteFile{Path: p, Dir: true, Size: -1}, nil
		}
	}
	return RemoteFile{}, fs.ErrNotExist
}

func (s *fakeShare) List(_ context.Context, p string) ([]RemoteFile, error) {
	s.calls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listed = append(s.listed, p)
	if s.down != nil {
		return nil, s.down
	}
	if items, ok := s.items[p]; ok {
		return items, nil
	}
	seen := map[string]bool{}
	var out []RemoteFile
	for q, f := range s.files {
		rest, ok := strings.CutPrefix(q, p+"/")
		if p == "" {
			rest, ok = q, true
		}
		if !ok {
			continue
		}
		name, _, deeper := strings.Cut(rest, "/")
		child := path.Join(p, name)
		if seen[child] {
			continue
		}
		seen[child] = true
		if deeper {
			out = append(out, RemoteFile{Path: child, Dir: true, Size: -1})
		} else {
			out = append(out, RemoteFile{Path: child, Size: int64(len(f.data)), Modified: modified, ETag: f.etag})
		}
	}
	slices.SortFunc(out, func(a, b RemoteFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (s *fakeShare) Open(_ context.Context, p string, size int64) (io.ReadSeekCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opens.Add(1)
	if s.sizes == nil {
		s.sizes = map[string]int64{}
	}
	s.sizes[p] = size
	f, ok := s.files[p]
	switch {
	case s.down != nil:
		return nil, s.down
	case !ok:
		return nil, fs.ErrNotExist
	case p == s.failRead:
		return failingFile{bytes.NewReader([]byte(f.data))}, nil
	}
	return nopCloser{bytes.NewReader([]byte(f.data))}, nil
}

type nopCloser struct{ *bytes.Reader }

func (nopCloser) Close() error { return nil }

// failingFile fails each read past its first bytes, as a share whose
// network fails as it's read.
type failingFile struct{ *bytes.Reader }

func (f failingFile) Read(b []byte) (int, error) {
	if int64(f.Len()) < f.Size()-2 {
		return 0, errors.New("connection reset by peer")
	}
	return f.Reader.Read(b[:min(len(b), 2)])
}

func (failingFile) Close() error { return nil }

// shareIndex is a test index that reads the share sh as the share of ID
// "nas1", named "nas.local/music", beside its own folder.
func shareIndex(t *testing.T, sh *fakeShare) (*testIndex, string) {
	t.Helper()
	ti := newIndex(t)
	ti.SetShares(map[string]ShareFolder{"nas1": {Share: sh, Name: "nas.local/music"}})
	return ti, ShareRoot("nas1")
}

// TestShareScan reads a network share as a folder of music (#925): its
// files over the network, with the cover beside them, as tracks of IDs
// that name no file of the computer, and a scan after reads only what its
// size, time or ETag tell changed.
func TestShareScan(t *testing.T) {
	sh := newShare(map[string]string{
		"Tides/01 Sea Song.flac": "Sea Song|Ana Reed|Tides|Ana Reed|1",
		"Tides/cover.jpg":        "a picture",
		"Hill.mp3":               "Hill|Bo Lane|Up||2",
		"notes.txt":              "not music",
		".hidden/x.mp3":          "Hidden|Nobody",
	})
	ti, root := shareIndex(t, sh)
	ti.write(t, "Here/1.mp3", "Slow Tide|Orin Vale", time.Hour)
	if n := ti.scan(t, ti.dir, root); n != 3 {
		t.Errorf("the scan read %d files, want 3", n)
	}
	if got := heldTitles(ti.Index); !slices.Equal(got, []string{"Hill", "Sea Song", "Slow Tide"}) {
		t.Fatalf("the tracks = %q", got)
	}
	st := ti.Status()
	if f := folderOf(st, root); f.Tracks != 2 || f.Problem != "" {
		t.Errorf("the share's folder = %+v", f)
	}
	var sea media.Track
	for _, tr := range ti.Tracks() {
		if tr.Title == "Sea Song" {
			sea = tr
		}
	}
	want := SharePath("nas1", "Tides/01 Sea Song.flac")
	if p, ok := SharePathOf(sea.ID); !ok || p != want {
		t.Errorf("SharePathOf(%s) = %q, %v, want %q", sea.ID, p, ok, want)
	}
	if !strings.HasPrefix(sea.ID, "file:share:") {
		t.Errorf("the track's ID = %s, want one of a share", sea.ID)
	}
	if p, ok := PathOf(sea.ID); ok {
		t.Errorf("PathOf(%s) = %q: a track of a share names a file of the computer", sea.ID, p)
	}
	if p, ok := ti.FileOf(sea.ID); ok {
		t.Errorf("FileOf(%s) = %q", sea.ID, p)
	}
	if len(sea.Artwork) == 0 {
		t.Error("the track has no cover, though one is beside it")
	}
	if ti.Missing(sea.ID) {
		t.Error("a track of a share that answers is missing")
	}
	if e, ok := ti.Entry(want); !ok || e.ETag != `"1"` {
		t.Errorf("the entry = %+v, %v", e, ok)
	}
	// The share's folder is named as its address, its folders as theirs.
	var names []string
	for _, f := range ti.Folders() {
		names = append(names, f.Name)
	}
	if !slices.Contains(names, "nas.local/music") || !slices.Contains(names, "Tides") {
		t.Errorf("the folders = %q", names)
	}

	// Nothing changed: nothing is read.
	opens := sh.opens.Load()
	if n := ti.scan(t, ti.dir, root); n != 0 || sh.opens.Load() != opens {
		t.Errorf("a scan of nothing changed read %d files, opened %d", n, sh.opens.Load()-opens)
	}
	// Its ETag alone tells it changed.
	sh.set("Hill.mp3", "Hill (Live)|Bo Lane|Up||2", `"2"`)
	if n := ti.scan(t, ti.dir, root); n != 1 {
		t.Errorf("a scan of a file of a new ETag read %d files, want 1", n)
	}
	if got := heldTitles(ti.Index); !slices.Contains(got, "Hill (Live)") {
		t.Errorf("the tracks = %q", got)
	}

	// The index keeps them as they were.
	again := ti.open(t, filepath.Join(filepath.Dir(ti.dir), "local-files.json"), filepath.Join(filepath.Dir(ti.dir), "cache", "local-art"))
	if e, ok := again.Entry(want); !ok || e.Title != "Sea Song" || e.ETag != `"1"` {
		t.Errorf("the entry kept = %+v, %v", e, ok)
	}
}

// folderOf is what st holds of the folder at path.
func folderOf(st Status, p string) Folder {
	for _, f := range st.Folders {
		if f.Path == p {
			return f
		}
	}
	return Folder{}
}

// TestShareProblems keeps the tracks of a share that doesn't answer,
// refuses the sign-in, or no longer has the folder, as an unplugged
// drive's, greyed, with why; and a file whose reading the network broke
// is read again the next time, not skipped.
func TestShareProblems(t *testing.T) {
	sh := newShare(map[string]string{"Hill.mp3": "Hill|Bo Lane|Up||2"})
	ti, root := shareIndex(t, sh)
	ti.scan(t, root)
	hill := TrackID(SharePath("nas1", "Hill.mp3"))
	for _, c := range []struct {
		err  error
		want string
	}{
		{errors.New("dial tcp: connection refused"), ProblemUnreachable},
		{ErrShareRefused, ProblemRefused},
		{fs.ErrNotExist, ProblemShareGone},
	} {
		sh.fail(c.err)
		ti.scan(t, root)
		if f := folderOf(ti.Status(), root); f.Problem != c.want {
			t.Errorf("of %v, the folder = %+v, want the problem %q", c.err, f, c.want)
		}
		if got := heldTitles(ti.Index); !slices.Equal(got, []string{"Hill"}) {
			t.Errorf("of %v, the tracks = %q", c.err, got)
		}
		if !ti.Missing(hill) || ti.ShareProblem(hill) != c.want {
			t.Errorf("of %v, the track is missing: %v, of %q", c.err, ti.Missing(hill), ti.ShareProblem(hill))
		}
	}
	sh.fail(nil)
	ti.scan(t, root)
	if ti.Missing(hill) || ti.ShareProblem(hill) != "" {
		t.Error("the track is missing once the share answers")
	}

	// The network fails as a new file is read: it isn't skipped as
	// broken, and the next scan reads it.
	sh.set("Shore.mp3", "Shore|Orin Vale", `"1"`)
	sh.failRead = "Shore.mp3"
	ti.scan(t, root)
	if _, ok := ti.Entry(SharePath("nas1", "Shore.mp3")); ok {
		t.Error("a file whose reading failed is in the index")
	}
	sh.failRead = ""
	ti.scan(t, root)
	if got := heldTitles(ti.Index); !slices.Equal(got, []string{"Hill", "Shore"}) {
		t.Errorf("the tracks = %q", got)
	}

	// A share the index wasn't given can't be reached; a track of it is
	// missing.
	ti.SetShares(nil)
	ti.scan(t, root)
	if f := folderOf(ti.Status(), root); f.Problem != ProblemUnreachable {
		t.Errorf("the folder of a share removed = %+v", f)
	}
	if !ti.Missing(hill) {
		t.Error("a track of a share removed isn't missing")
	}
}

// TestShareStaysInFolder takes only what a share lists in each folder:
// an item it names elsewhere, or beyond it, isn't one.
func TestShareStaysInFolder(t *testing.T) {
	sh := newShare(map[string]string{"Hill.mp3": "Hill|Bo Lane"})
	sh.items = map[string][]RemoteFile{"": {
		// Its size untold, it is read to its end.
		{Path: "Hill.mp3", Size: -1, ETag: `"1"`},
		{Path: "../secret.mp3", Size: 1},
		{Path: "a/../../b.mp3", Size: 1},
		{Path: "Deep/inside.mp3", Size: 1},
		{Path: "", Dir: true},
	}}
	ti, root := shareIndex(t, sh)
	ti.scan(t, root)
	if got := heldTitles(ti.Index); !slices.Equal(got, []string{"Hill"}) {
		t.Errorf("the tracks = %q", got)
	}
	if size := sh.sizes["Hill.mp3"]; size != -1 {
		t.Errorf("a file of a size untold was opened as of %d bytes", size)
	}
	for _, p := range sh.listed {
		if p != "" {
			t.Errorf("listed %q", p)
		}
	}
	for _, id := range []string{"file:share:", "file:share:!!", media.ID(media.SourceFile, sharePrefix+b64.EncodeToString([]byte("share:nas1/../x.mp3"))),
		media.ID(media.SourceFile, sharePrefix+b64.EncodeToString([]byte("/etc/passwd")))} {
		if p, ok := SharePathOf(id); ok {
			t.Errorf("SharePathOf(%s) = %q", id, p)
		}
	}
}

// TestShareNoCopies leaves the files of a share out of the songs with
// copies, and out of the files that stand in for a stream: they play from
// the share alone.
func TestShareNoCopies(t *testing.T) {
	sh := newShare(map[string]string{"Hill.mp3": "Hill|Bo Lane|Up||2"})
	ti, root := shareIndex(t, sh)
	ti.write(t, "Here/Hill.mp3", "Hill|Bo Lane|Up||2", time.Hour)
	ti.scan(t, ti.dir, root)
	if got := heldTitles(ti.Index); !slices.Equal(got, []string{"Hill", "Hill"}) {
		t.Errorf("the tracks = %q, want each file's", got)
	}
	for _, tr := range ti.Tracks() {
		if IsSong(tr.ID) {
			t.Errorf("%s is a song with copies", tr.ID)
		}
	}
	local := filepath.Join(ti.dir, "Here", "Hill.mp3")
	if p, ok := ti.Match(media.Track{Title: "Hill", Artists: []media.Ref{{Name: "Bo Lane"}}, DurationMs: 18000, Source: media.SourceYouTube}); !ok || p != local {
		t.Errorf("Match = %q, %v, want the computer's file", p, ok)
	}
	for _, p := range ti.Unmeasured() {
		if IsShare(p) {
			t.Errorf("%s is to be measured", p)
		}
	}
}

// TestWatchShare scans a share again on the timer of the folders on a
// network drive, which no system watch tells of, as its look answers.
func TestWatchShare(t *testing.T) {
	fastWatch(t, 50*time.Millisecond, time.Second)
	sh := newShare(map[string]string{"Hill.mp3": "Hill|Bo Lane"})
	ti, root := shareIndex(t, sh)
	ti.scan(t, root)
	n := &networkScans{}
	w := NewWatcher(ti.Index, WatcherOptions{Watch: func(string, Changes) (func(), error) {
		t.Error("a share is watched as a folder")
		return func() {}, nil
	}, RescanNetwork: n.scan, Offline: n.offline})
	t.Cleanup(w.Close)
	w.Set([]string{root})
	waitFor(t, "the share taken in", func() bool { return w.OnNetwork(root) }, func() any { return w.OnNetwork(root) })
	if why := w.Unwatched(root); why != "" {
		t.Errorf("Unwatched = %q, want nothing to tell", why)
	}
	w.Every(20 * time.Millisecond)
	waitFor(t, "a scan of the share", func() bool { return len(n.asked()) >= 2 }, func() any { return n.asked() })
	if got := n.asked()[0]; !slices.Equal(got, []string{root}) {
		t.Errorf("scanned %q", got)
	}
}

// TestShareRefusedHeld asks a share that refused the sign-in nothing more
// on the timer, whose stale password a server would count as guesses,
// until a rescan of all the folders, or the share given again, as with a
// password typed again; its folder tells why meanwhile, and other
// problems name their cause.
func TestShareRefusedHeld(t *testing.T) {
	sh := newShare(map[string]string{"Hill.mp3": "Hill|Bo Lane"})
	ti, root := shareIndex(t, sh)
	ti.scan(t, root)
	sh.fail(ErrShareRefused)
	ti.scan(t, root)
	calls := sh.calls.Load()
	for range 3 {
		if err := ti.ScanSome(context.Background(), []string{root}, []string{root}); err != nil {
			t.Fatal(err)
		}
	}
	if n := sh.calls.Load() - calls; n != 0 {
		t.Errorf("timed scans of a share that refused the sign-in asked it %d times", n)
	}
	if f := folderOf(ti.Status(), root); f.Problem != ProblemRefused {
		t.Errorf("the folder = %+v", f)
	}
	// A rescan asks it again.
	ti.scan(t, root)
	if n := sh.calls.Load() - calls; n == 0 {
		t.Error("a rescan didn't ask the share")
	}
	// Given again, as with a password typed again, the timer asks it.
	again := newShare(map[string]string{"Hill.mp3": "Hill|Bo Lane"})
	ti.SetShares(map[string]ShareFolder{"nas1": {Share: again, Name: "nas.local/music"}})
	if err := ti.ScanSome(context.Background(), []string{root}, []string{root}); err != nil {
		t.Fatal(err)
	}
	if f := folderOf(ti.Status(), root); f.Problem != "" || again.calls.Load() == 0 {
		t.Errorf("the share given again: %+v, asked %d times", f, again.calls.Load())
	}

	for err, want := range map[error]string{ErrShareCertificate: ProblemCertificate, ErrShareRedirect: ProblemRedirect, ErrSharePlain: ProblemPlain,
		ErrShareUnencrypted: ProblemUnencrypted, ErrShareGuestRefused: ProblemGuestRefused} {
		again.fail(errors.Join(err, errors.New("detail")))
		ti.scan(t, root)
		if f := folderOf(ti.Status(), root); f.Problem != want {
			t.Errorf("of %v, the problem = %q, want %q", err, f.Problem, want)
		}
	}
}
