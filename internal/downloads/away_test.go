package downloads

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestAwayAndBack holds the downloads while their folder's card is away,
// deleting nothing, and takes them back with what was asked for meanwhile
// (#1440).
func TestAwayAndBack(t *testing.T) {
	dir := t.TempDir()
	f := &fetcher{}
	m := open(t, dir, Options{Fetcher: f, Exists: true})
	m.Add([]media.Track{yt("aaaaaaaaaaa", "Kept")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:aaaaaaaaaaa") == Done })
	kept, _ := m.Lookup("yt:aaaaaaaaaaa")

	m.SetAway(true)
	st := m.Status()
	if st.HoldKind != HoldFolder || st.Problem == "" {
		t.Errorf("away: %+v", st)
	}
	if _, ok := m.Lookup("yt:aaaaaaaaaaa"); ok {
		t.Error("a download plays from a card that's away")
	}
	if _, err := os.Stat(kept.Path); err != nil {
		t.Errorf("the download's file went: %v", err)
	}
	// Asked for while away, it waits.
	m.Add([]media.Track{yt("bbbbbbbbbbb", "Later")}, "best")
	if k := kind(m, "yt:bbbbbbbbbbb"); k != Waiting {
		t.Errorf("a track asked for while away is %v", k)
	}
	// The folder's still there while the card ejects: Reach leaves it
	// away until SetAway says it's back.
	m.Reach()
	if _, ok := m.Lookup("yt:aaaaaaaaaaa"); ok {
		t.Error("Reach took back a card that's away")
	}

	m.SetAway(false)
	if st := m.Status(); st.Problem != "" {
		t.Errorf("back: %+v", st)
	}
	if k, ok := m.Lookup("yt:aaaaaaaaaaa"); !ok || k.Path != kept.Path {
		t.Errorf("back, the download is %+v, %v", k, ok)
	}
	until(t, "the download asked for while away", func() bool { return kind(m, "yt:bbbbbbbbbbb") == Done })
	n := 0
	for _, c := range f.asked() {
		if c.video == "aaaaaaaaaaa" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("downloaded %d times: %+v", n, f.asked())
	}
	m.Flush()
	idx, _, err := readIndex(dir)
	if err != nil || idx.Tracks["yt:aaaaaaaaaaa"] == nil || idx.Tracks["yt:bbbbbbbbbbb"] == nil {
		t.Errorf("the index keeps %v, %v", idx, err)
	}
}

// TestReachFolderGoesAndComesBack holds the downloads once their folder
// can't be reached, as a card taken out without an eject, and takes them
// back as it can again, with nothing downloaded again.
func TestReachFolderGoesAndComesBack(t *testing.T) {
	root := t.TempDir()
	dir, out := filepath.Join(root, "card"), filepath.Join(root, "out")
	f := &fetcher{}
	m := open(t, dir, Options{Fetcher: f})
	m.Add([]media.Track{yt("ccccccccccc", "Card")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:ccccccccccc") == Done })
	m.Flush()

	if err := os.Rename(dir, out); err != nil {
		t.Fatal(err)
	}
	m.Reach()
	if st := m.Status(); st.HoldKind != HoldFolder || len(st.HoldArgs) != 1 || st.HoldArgs[0] != dir {
		t.Errorf("gone: %+v", st)
	}
	if _, ok := m.Lookup("yt:ccccccccccc"); ok {
		t.Error("a download plays from a folder that's gone")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("the folder was made again")
	}

	if err := os.Rename(out, dir); err != nil {
		t.Fatal(err)
	}
	m.Reach()
	if _, ok := m.Lookup("yt:ccccccccccc"); !ok {
		t.Errorf("back, the download is missing: %+v", m.Status())
	}
	if n := len(f.asked()); n != 1 {
		t.Errorf("downloaded %d times", n)
	}
}

// TestReachAfterOpen takes the downloads back once the folder, missing as
// MixMusic opened them, mounts, as a card does some seconds after the
// phone starts.
func TestReachAfterOpen(t *testing.T) {
	root := t.TempDir()
	dir, later := filepath.Join(root, "card"), filepath.Join(root, "later")
	f := &fetcher{}
	before := Open(later, Options{Fetcher: f})
	before.Add([]media.Track{yt("ddddddddddd", "Before")}, "best")
	before.Start()
	until(t, "the download", func() bool { return kind(before, "yt:ddddddddddd") == Done })
	before.Close()

	m := open(t, dir, Options{Fetcher: f, Exists: true})
	m.Start()
	if st := m.Status(); st.HoldKind != HoldFolder {
		t.Fatalf("opened away: %+v", st)
	}
	if err := os.Rename(later, dir); err != nil {
		t.Fatal(err)
	}
	m.Reach()
	if _, ok := m.Lookup("yt:ddddddddddd"); !ok {
		t.Errorf("mounted, the download is missing: %+v", m.Status())
	}
	if n := len(f.asked()); n != 1 {
		t.Errorf("downloaded %d times", n)
	}
}

// closingWriter is an answer whose first write has the card go, as one
// ejected while a song plays from it.
type closingWriter struct {
	header http.Header
	body   bytes.Buffer
	first  func()
}

func (w *closingWriter) Header() http.Header { return w.header }
func (w *closingWriter) WriteHeader(int)     {}
func (w *closingWriter) Write(p []byte) (int, error) {
	if w.first != nil {
		w.first()
		w.first = nil
	}
	return w.body.Write(p)
}

// TestAwayClosesServed closes a download's file as it's served once its
// card goes, as Android ends an app that keeps files open on a card it
// unmounts.
func TestAwayClosesServed(t *testing.T) {
	m := open(t, t.TempDir(), Options{Fetcher: &fetcher{}})
	m.Add([]media.Track{yt("eeeeeeeeeee", "Playing")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:eeeeeeeeeee") == Done })
	w := &closingWriter{header: http.Header{}}
	w.first = func() { m.SetAway(true) }
	m.Serve(w, httptest.NewRequest("GET", "/yt/eeeeeeeeeee", nil), "eeeeeeeeeee")
	if w.body.Len() >= len(webmAudio) {
		t.Errorf("served %d bytes of %d after the card went", w.body.Len(), len(webmAudio))
	}
	m.mu.Lock()
	open := len(m.serving)
	m.mu.Unlock()
	if open != 0 {
		t.Errorf("%d files stay open", open)
	}
	if m.Serve(httptest.NewRecorder(), httptest.NewRequest("GET", "/yt/eeeeeeeeeee", nil), "eeeeeeeeeee") {
		t.Error("served from a card that's away")
	}
}

// TestMoveOffAwayFolder moves the downloads off a card that isn't in: its
// files and index stay on it, and new downloads go where they moved.
func TestMoveOffAwayFolder(t *testing.T) {
	card, here := t.TempDir(), filepath.Join(t.TempDir(), "downloads")
	m := open(t, card, Options{Fetcher: &fetcher{}, Exists: true})
	m.Add([]media.Track{yt("fffffffffff", "On the card")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:fffffffffff") == Done })
	m.Flush()
	kept, _ := m.Lookup("yt:fffffffffff")

	m.SetAway(true)
	got, err := m.Move(context.Background(), here, true, nil)
	if err != nil || got != here || m.Folder() != here {
		t.Fatalf("Move = %q, %v; in %s", got, err, m.Folder())
	}
	if st := m.Status(); st.Problem != "" {
		t.Errorf("moved: %+v", st)
	}
	for _, p := range []string{kept.Path, filepath.Join(card, "index.json")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("the card lost %s: %v", p, err)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(here, "audio")); len(entries) != 0 {
		t.Errorf("moved files of a card that's away: %v", entries)
	}
	m.Add([]media.Track{yt("ggggggggggg", "Here")}, "best")
	until(t, "a download here", func() bool { return kind(m, "yt:ggggggggggg") == Done })
	if k, _ := m.Lookup("yt:ggggggggggg"); filepath.Dir(filepath.Dir(k.Path)) != here {
		t.Errorf("downloaded to %s", k.Path)
	}
}

// TestAwayKeepsPart keeps the part of a download under way as its card
// goes, which the download goes on from once it's back.
func TestAwayKeepsPart(t *testing.T) {
	dir := t.TempDir()
	f := &fetcher{hold: 1000, holding: make(chan string, 2)}
	m := open(t, dir, Options{Fetcher: f, Exists: true})
	m.Add([]media.Track{yt("hhhhhhhhhhh", "Under way")}, "best")
	m.Start()
	<-f.holding
	m.SetAway(true)
	until(t, "the download to stop", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.jobs) == 0
	})
	part := filepath.Join(dir, "audio", ".hhhhhhhhhhh.part")
	if _, err := os.Stat(part); err != nil {
		t.Fatalf("the part went with the card: %v", err)
	}
	f.mu.Lock()
	f.hold = 0
	f.mu.Unlock()
	m.SetAway(false)
	until(t, "the download", func() bool { return kind(m, "yt:hhhhhhhhhhh") == Done })
	if got := f.asked(); got[len(got)-1].from != 1000 {
		t.Errorf("downloads %+v", got)
	}
}

// TestHeldFolderOwnsItsFiles has every file of a folder whose index is
// unknown count as a download's, as one of a card away, or one a later
// MixMusic wrote: an offline cache merged with them deletes none (#1440).
func TestHeldFolderOwnsItsFiles(t *testing.T) {
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: &fetcher{}, Exists: true})
	if m.OwnsAudioFile("zzzzzzzzzzz.webm") {
		t.Error("a file no download keeps is a download's")
	}
	m.SetAway(true)
	if !m.OwnsAudioFile("zzzzzzzzzzz.webm") || !m.OwnsAudioFile("cached.mp3") {
		t.Error("a file of a card away isn't a download's")
	}
	later := t.TempDir()
	os.WriteFile(filepath.Join(later, "index.json"), []byte(`{"version": 9}`), 0o644)
	m = open(t, later, Options{Fetcher: &fetcher{}, Exists: true})
	if m.Status().Problem == "" || !m.OwnsAudioFile("zzzzzzzzzzz.webm") {
		t.Errorf("a file of a later MixMusic's downloads isn't a download's: %+v", m.Status())
	}
}

// TestAwayServesNothing serves nothing of a card that ejects, though its
// folder is there still while Android unmounts it.
func TestAwayServesNothing(t *testing.T) {
	m := open(t, t.TempDir(), Options{Fetcher: &fetcher{}})
	m.Add([]media.Track{yt("iiiiiiiiiii", "Ejecting")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:iiiiiiiiiii") == Done })
	f, err := os.Open(m.Snapshot().files["iiiiiiiiiii"])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m.mu.Lock()
	m.away = true
	m.mu.Unlock()
	if done := m.openServed(f); done != nil {
		t.Error("a file of a card that ejects is served")
	}
}

// TestAwayClosesOpenFile closes the file Automix reads a download from as
// its card ejects, and opens none of a card away (#1440).
func TestAwayClosesOpenFile(t *testing.T) {
	m := open(t, t.TempDir(), Options{Fetcher: &fetcher{}})
	m.Add([]media.Track{yt("jjjjjjjjjjj", "Measured")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:jjjjjjjjjjj") == Done })
	f, ok := m.OpenFile("jjjjjjjjjjj")
	if !ok {
		t.Fatal("the download doesn't open")
	}
	defer f.Close()
	m.SetAway(true)
	if _, err := f.Read(make([]byte, 16)); err == nil {
		t.Error("a download's file stays open on a card that ejects")
	}
	if _, ok := m.OpenFile("jjjjjjjjjjj"); ok {
		t.Error("a download opens on a card away")
	}
}

// TestAwayTakesNoCover writes no cover on a card that ejects as it comes.
func TestAwayTakesNoCover(t *testing.T) {
	dir := t.TempDir()
	asked, release := make(chan struct{}, 1), make(chan struct{})
	art := func(ctx context.Context, url string) ([]byte, error) {
		select {
		case asked <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return []byte("\xff\xd8\xff\xe0 a cover"), nil
	}
	m := open(t, dir, Options{Fetcher: &fetcher{}, Art: art})
	m.Add([]media.Track{yt("kkkkkkkkkkk", "Covered")}, "best")
	m.Start()
	<-asked
	m.SetAway(true)
	close(release)
	m.Close()
	if entries, _ := os.ReadDir(filepath.Join(dir, "art")); len(entries) != 0 {
		t.Errorf("a cover went on a card that ejects: %v", entries)
	}
}

// TestAskedWhileAwaySurvivesRestart keeps the tracks asked for while the
// card is out on the device across a restart, until the card is back,
// whose index takes them over (#1440). Nothing else changes meanwhile: a
// pause chosen then would have the index written all the same.
func TestAskedWhileAwaySurvivesRestart(t *testing.T) {
	root := t.TempDir()
	card, pending := filepath.Join(root, "card"), filepath.Join(root, "data", "downloads-waiting.json")
	before := Open(card, Options{Fetcher: &fetcher{}})
	before.Add([]media.Track{yt("lllllllllll", "On the card")}, "best")
	before.Start()
	until(t, "the download", func() bool { return kind(before, "yt:lllllllllll") == Done })
	before.Close()
	out := card + "-out"
	if err := os.Rename(card, out); err != nil {
		t.Fatal(err)
	}

	m := Open(card, Options{Fetcher: &fetcher{}, Exists: true, Pending: pending})
	m.Start()
	m.Add([]media.Track{yt("mmmmmmmmmmm", "Asked while away")}, "best")
	m.Close() // Android ends MixMusic in the background
	if _, err := os.Stat(pending); err != nil {
		t.Fatalf("nothing kept what was asked for: %v", err)
	}

	m = open(t, card, Options{Fetcher: &fetcher{}, Exists: true, Pending: pending})
	if k := kind(m, "yt:mmmmmmmmmmm"); k != Waiting {
		t.Errorf("restarted with the card out, the track is %v", k)
	}
	if err := os.Rename(out, card); err != nil {
		t.Fatal(err)
	}
	m.Reach()
	if k := kind(m, "yt:mmmmmmmmmmm"); k != Waiting {
		t.Errorf("back, the track asked for while away is %v", k)
	}
	if _, ok := m.Lookup("yt:lllllllllll"); !ok {
		t.Errorf("back: %+v", m.Status())
	}
	m.Close() // a quit, with the downloads held still
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("what was asked for stays on the device: %v", err)
	}
	idx, _, _ := readIndex(card)
	if idx.Tracks["yt:mmmmmmmmmmm"] == nil {
		t.Errorf("the card's index lacks what was asked for: %+v", idx)
	}
}

// TestAskedWhileAwayJoinsOnMount writes what was asked for while the card
// was out to its index once it is back in, before the device's file of it
// goes: a quit then, with the downloads held, as paused or offline, loses
// nothing (#1440).
func TestAskedWhileAwayJoinsOnMount(t *testing.T) {
	root := t.TempDir()
	card, pending := filepath.Join(root, "card"), filepath.Join(root, "data", "downloads-waiting.json")
	if err := os.MkdirAll(card, 0o755); err != nil {
		t.Fatal(err)
	}
	m := Open(card, Options{Fetcher: &fetcher{}, Exists: true, Pending: pending})
	m.SetAway(true)
	m.Add([]media.Track{yt("ppppppppppp", "Asked while away")}, "best")
	m.Flush() // as the save timer does
	if _, err := os.Stat(pending); err != nil {
		t.Fatalf("nothing kept what was asked for: %v", err)
	}
	m.SetAway(false)
	if k := kind(m, "yt:ppppppppppp"); k != Waiting {
		t.Errorf("back, the track asked for while away is %v", k)
	}
	m.Close()
	idx, _, err := readIndex(card)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Tracks["yt:ppppppppppp"] == nil {
		_, kept := os.Stat(pending)
		t.Errorf("the card's index lacks the track asked for while away, and the device's file of it: %v", kept)
	}
}

// TestPauseWhileAwaySurvivesRestart keeps the pause chosen while the card
// is out across a restart, and writes it to the card's index once it's
// back.
func TestPauseWhileAwaySurvivesRestart(t *testing.T) {
	root := t.TempDir()
	card, pending := filepath.Join(root, "card"), filepath.Join(root, "data", "downloads-waiting.json")
	m := Open(card, Options{Fetcher: &fetcher{}, Exists: true, Pending: pending})
	m.SetPaused(true)
	m.Close()
	m = open(t, card, Options{Fetcher: &fetcher{}, Exists: true, Pending: pending})
	if !m.Status().Paused {
		t.Errorf("restarted with the card out: %+v", m.Status())
	}
	if err := os.MkdirAll(card, 0o755); err != nil {
		t.Fatal(err)
	}
	m.Reach()
	m.Close()
	if idx, _, _ := readIndex(card); !idx.Paused {
		t.Errorf("the card's index isn't paused: %+v", idx)
	}
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the pause stays on the device: %v", err)
	}
}

// TestPauseWhileAwayStands resumes the downloads once the card is back
// when the user resumed them while it was out, though its index says
// paused.
func TestPauseWhileAwayStands(t *testing.T) {
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: &fetcher{}, Exists: true, Pending: filepath.Join(t.TempDir(), "waiting.json")})
	m.SetPaused(true)
	m.Flush()
	m.SetAway(true)
	m.SetPaused(false)
	m.SetAway(false)
	if m.Status().Paused {
		t.Error("the resume chosen while the card was out was lost")
	}
}

// TestAwayWritesNothing writes nothing on a card that ejects, which
// Android unmounts as it does: what changed since the index was last
// written is written once the card is back.
func TestAwayWritesNothing(t *testing.T) {
	defer func(was time.Duration) { saveAfter = was }(saveAfter)
	saveAfter = time.Hour
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: &fetcher{}, Exists: true})
	m.Add([]media.Track{yt("nnnnnnnnnnn", "Kept")}, "best")
	m.Flush()
	m.SetPaused(true)
	m.SetAway(true)
	if idx, _, _ := readIndex(dir); idx.Paused {
		t.Error("the index was written on a card that ejects")
	}
	m.SetAway(false)
	if idx, _, _ := readIndex(dir); !idx.Paused || idx.Tracks["yt:nnnnnnnnnnn"] == nil {
		t.Errorf("back, the card's index lacks what changed as it went: %+v", idx)
	}
	if !m.Status().Paused {
		t.Errorf("back: %+v", m.Status())
	}
}

// TestUnsavedKeepsLaterIndex leaves the index a later MixMusic wrote to the
// card while it was out as it is, though what changed here just before the
// eject waits to be written: that version's downloads aren't replaced by
// this one's.
func TestUnsavedKeepsLaterIndex(t *testing.T) {
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: &fetcher{}, Exists: true})
	m.Add([]media.Track{yt("uuuuuuuuuuu", "Added before the eject")}, "best")
	m.SetAway(true) // before the save timer writes it
	later := []byte(`{"version":99,"tracks":{}}` + "\n")
	path := filepath.Join(dir, "index.json")
	if err := os.WriteFile(path, later, 0o644); err != nil {
		t.Fatal(err)
	}
	m.SetAway(false)
	if got, _ := os.ReadFile(path); string(got) != string(later) {
		t.Errorf("the later version's index was written over: %s", got)
	}
	if st := m.Status(); st.HoldKind != HoldFolder {
		t.Errorf("an index of a later version is taken: %+v", st)
	}
}

// TestBackAfterKeepsLaterAway keeps the downloads held once their folder
// went again after Aways counted, as of a card ejected again while its
// mount was handled, and takes them back after the newest (#1440).
func TestBackAfterKeepsLaterAway(t *testing.T) {
	dir := t.TempDir()
	f := &fetcher{}
	m := open(t, dir, Options{Fetcher: f, Exists: true})
	m.Add([]media.Track{yt("aaaaaaaaaaa", "Kept")}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, "yt:aaaaaaaaaaa") == Done })

	m.SetAway(true)
	mounted := m.Aways() // the mount, handled late
	m.SetAway(true)      // ejected again meanwhile: away already
	m.BackAfter(mounted)
	if st := m.Status(); st.HoldKind != HoldFolder {
		t.Errorf("a late mount lifted the hold of an eject after it: %+v", st)
	}
	if _, ok := m.Lookup("yt:aaaaaaaaaaa"); ok {
		t.Error("a late mount took back the downloads of a card ejected since")
	}
	m.BackAfter(m.Aways())
	if st := m.Status(); st.Problem != "" {
		t.Errorf("back: %+v", st)
	}
	if _, ok := m.Lookup("yt:aaaaaaaaaaa"); !ok {
		t.Error("back, the download is gone")
	}
}
