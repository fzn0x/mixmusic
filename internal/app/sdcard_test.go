package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/phonefiles"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeCards is an Android phone's removable storage: the volumes mounted,
// and the room each folder has, as the test sets them.
type fakeCards struct {
	mu      sync.Mutex
	vols    []phonefiles.Volume
	room    map[string]int64 // by folder; 1 GB elsewhere
	changed func(root string, mounted bool)
	closed  bool
}

func (f *fakeCards) Volumes() ([]phonefiles.Volume, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]phonefiles.Volume(nil), f.vols...), nil
}

func (f *fakeCards) Free(path string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for dir, n := range f.room {
		if under(path, dir) {
			return n, nil
		}
	}
	return 1 << 30, nil
}

func (f *fakeCards) OnChange(changed func(root string, mounted bool)) io.Closer {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changed = changed
	return closerFunc(func() error {
		f.mu.Lock()
		f.closed = true
		f.mu.Unlock()
		return nil
	})
}

type closerFunc func() error

func (c closerFunc) Close() error { return c() }

// set has the card in or out, as Android tells it: in, a volume of the
// app's folder on root.
func (f *fakeCards) set(root string, in bool) {
	f.mu.Lock()
	f.vols = nil
	if in {
		f.vols = []phonefiles.Volume{{ID: "1234-ABCD", Name: "SanDisk SD card", Folder: filepath.Join(root, "Android", "data", "mixmusic", "files"), Free: 8 << 30, Size: 16 << 30}}
	}
	changed := f.changed
	f.mu.Unlock()
	if changed != nil {
		changed(root, in)
	}
}

// cardApp is an app with fake cards, and a card in at root, whose
// downloads hold tracks, downloaded.
func cardApp(t *testing.T, tracks ...media.Track) (a *App, f *fakeCards, root string) {
	t.Helper()
	dir := t.TempDir()
	root = filepath.Join(dir, "storage", "1234-ABCD")
	f = &fakeCards{room: map[string]int64{}}
	f.set(root, true)
	if err := os.MkdirAll(f.vols[0].Folder, 0o755); err != nil {
		t.Fatal(err)
	}
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), DownloadsDir: filepath.Join(dir, "data", "downloads"), Builtin: builtin.FS, Cards: f})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.downloads.Close() })
	audio, err := os.ReadFile(filepath.Join("..", "..", "webm", "testdata", "stereo-cues-front.webm"))
	if err != nil {
		t.Fatal(err)
	}
	a.downloads.Close()
	a.downloads = downloads.Open(a.defaultDownloads(), downloads.Options{Fetcher: webmFetcher{audio}})
	a.downloads.Add(tracks, "best")
	a.downloads.Start()
	for deadline := time.Now().Add(20 * time.Second); a.downloads.Status().Tracks < len(tracks); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the downloads didn't finish: %+v", a.downloads.Status())
		}
	}
	a.downloads.Flush()
	a.watchCards()
	t.Cleanup(a.stopCards)
	a.readCards()
	return a, f, root
}

// TestDownloadPlaces offers this device and the card in, each with its
// room, and none where there's no card (#1440).
func TestDownloadPlaces(t *testing.T) {
	a, f, root := cardApp(t)
	d := &Downloads{a}
	places := d.Places()
	if len(places) != 2 || places[0].Card != "" || !places[0].Here || places[0].Free != 1<<30 ||
		places[1].Card != "SanDisk SD card" || places[1].Here || places[1].Free != 8<<30 ||
		places[1].Folder != filepath.Join(root, "Android", "data", "mixmusic", "files", "downloads") {
		t.Errorf("places %+v", places)
	}
	f.set(root, false)
	a.readCards()
	if places := d.Places(); places != nil {
		t.Errorf("without a card: %+v", places)
	}
	// A computer, an iPhone or an iPad has no cards to read.
	dir := t.TempDir()
	computer, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { computer.downloads.Close() })
	if places := (&Downloads{computer}).Places(); places != nil {
		t.Errorf("on a computer: %+v", places)
	}
}

// TestDownloadsMoveToCard moves the downloads to the card, hidden from the
// media library, and back to this device, which the settings keep as "".
func TestDownloadsMoveToCard(t *testing.T) {
	a, _, root := cardApp(t, ytTrack("aaaaaaaaaaa"))
	d := &Downloads{a}
	card := d.Places()[1]
	got, err := d.MoveTo(context.Background(), card, nil)
	if err != nil || got != card.Folder || d.Folder() != card.Folder {
		t.Fatalf("MoveTo = %q, %v; in %s", got, err, d.Folder())
	}
	k, ok := a.downloads.Lookup("yt:aaaaaaaaaaa")
	if !ok || !strings.HasPrefix(k.Path, card.Folder) {
		t.Errorf("on the card: %+v, %v", k, ok)
	}
	if _, err := os.Stat(filepath.Join(root, "Android", "data", "mixmusic", "files", ".nomedia")); err != nil {
		t.Errorf("the card's folder isn't hidden from the media library: %v", err)
	}
	if places := d.Places(); !places[1].Here || places[0].Here {
		t.Errorf("places %+v", places)
	}
	got, err = d.MoveTo(context.Background(), d.Places()[0], nil)
	if err != nil || got != "" || d.Folder() != d.Default() {
		t.Errorf("back: %q, %v; in %s", got, err, d.Folder())
	}
	if _, ok := a.downloads.Lookup("yt:aaaaaaaaaaa"); !ok {
		t.Error("the download didn't come back")
	}
}

// TestDownloadsMoveNoRoom leaves the downloads where they are when the
// card hasn't room for them, and the room a move leaves.
func TestDownloadsMoveNoRoom(t *testing.T) {
	a, f, _ := cardApp(t, ytTrack("bbbbbbbbbbb"))
	d := &Downloads{a}
	card := d.Places()[1]
	f.mu.Lock()
	f.room[card.Folder] = cardSpare
	f.mu.Unlock()
	_, err := d.MoveTo(context.Background(), card, nil)
	var room *NoRoomError
	if !errors.As(err, &room) || room.Free != cardSpare || room.Need != a.downloads.Status().Bytes+cardSpare || a.downloads.Status().Bytes == 0 {
		t.Fatalf("MoveTo: %v (%+v)", err, room)
	}
	if d.Folder() != d.Default() {
		t.Errorf("moved to %s", d.Folder())
	}
}

// TestCardOutAndBack holds the downloads on a card ejected, closing what
// it has open there, and takes them back as it mounts again, with nothing
// deleted or downloaded again.
func TestCardOutAndBack(t *testing.T) {
	a, f, root := cardApp(t, ytTrack("ccccccccccc"))
	d := &Downloads{a}
	card := d.Places()[1]
	if _, err := d.MoveTo(context.Background(), card, nil); err != nil {
		t.Fatal(err)
	}
	k, _ := a.downloads.Lookup("yt:ccccccccccc")
	// The offline cache, merged with the downloads, on the card too.
	audio := filepath.Join(card.Folder, "audio")
	a.cache.SetDir(audio, card.Folder, true)
	if err := os.WriteFile(filepath.Join(audio, "ddddddddddd.webm"), []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.cache.Has("ddddddddddd") {
		t.Fatal("the cache holds nothing")
	}

	f.set(root, false) // ejected
	a.readCards()
	if st := a.downloads.Status(); st.HoldKind != downloads.HoldFolder {
		t.Errorf("ejected: %+v", st)
	}
	if _, ok := a.downloads.Lookup("yt:ccccccccccc"); ok {
		t.Error("a download plays from a card ejected")
	}
	if a.cache.Has("ddddddddddd") {
		t.Error("the cache plays from a card ejected")
	}
	places := d.Places()
	if len(places) != 2 || places[0].Here || !places[1].Away || !places[1].Here {
		t.Errorf("ejected, places %+v", places)
	}
	if _, err := d.MoveTo(context.Background(), places[1], nil); err == nil {
		t.Error("moved to a card that isn't in")
	}
	for _, p := range []string{k.Path, filepath.Join(audio, "ddddddddddd.webm")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("the card lost %s: %v", p, err)
		}
	}

	f.set(root, true) // mounted again, which the app takes in beside it
	cardsUntil(t, "the downloads back", func() bool {
		_, ok := a.downloads.Lookup("yt:ccccccccccc")
		return ok && a.cache.Has("ddddddddddd")
	})
	a.readCards()
	if got, ok := a.downloads.Lookup("yt:ccccccccccc"); !ok || got.Path != k.Path {
		t.Errorf("mounted, the download is %+v, %v", got, ok)
	}
	if !a.cache.Has("ddddddddddd") {
		t.Error("mounted, the cache lost its track")
	}
	if places := d.Places(); len(places) != 2 || !places[1].Here || places[1].Away {
		t.Errorf("mounted, places %+v", places)
	}
}

// TestCardMountsAfterStart takes back the downloads on a card that mounts
// after MixMusic started, as some seconds after the phone does, with no
// broadcast to tell it: watchCards checks as it starts.
func TestCardMountsAfterStart(t *testing.T) {
	a, f, root := cardApp(t, ytTrack("eeeeeeeeeee"))
	d := &Downloads{a}
	card := d.Places()[1]
	if _, err := d.MoveTo(context.Background(), card, nil); err != nil {
		t.Fatal(err)
	}
	a.stopCards()
	a.downloads.Close()
	out := root + "-out"
	if err := os.Rename(root, out); err != nil {
		t.Fatal(err)
	}
	// The next start: the card isn't mounted yet.
	a.openDownloads(card.Folder)
	if st := a.downloads.Status(); st.HoldKind != downloads.HoldFolder {
		t.Fatalf("opened before the card: %+v", st)
	}
	if err := os.Rename(out, root); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.changed = nil
	f.mu.Unlock()
	a.watchCards()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		if _, ok := a.downloads.Lookup("yt:eeeeeeeeeee"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the downloads on the card didn't come back: %+v", a.downloads.Status())
		}
	}
}

// TestMergedCacheKeepsHeldDownloads has an offline cache merged with
// downloads whose index can't be read, as a later MixMusic's, prune none
// of them as it fills (#1440).
func TestMergedCacheKeepsHeldDownloads(t *testing.T) {
	a, _, _ := cardApp(t, ytTrack("aaaaaaaaaaa"), ytTrack("bbbbbbbbbbb"))
	dir := a.downloads.Folder()
	a.downloads.Close()
	idx := filepath.Join(dir, "index.json")
	data, err := os.ReadFile(idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idx, []byte(strings.Replace(string(data), `"version":1`, `"version":9`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	a.downloads = downloads.Open(dir, downloads.Options{Fetcher: webmFetcher{}, Exists: true})
	if a.downloads.Status().Problem == "" {
		t.Fatal("a later MixMusic's index was read")
	}
	audio := filepath.Join(dir, "audio")
	before, _ := os.ReadDir(audio)
	if len(before) != 2 {
		t.Fatalf("the downloads hold %d files", len(before))
	}
	a.cache.SetDir(audio, dir, true)
	a.cache.SetLimit(100)
	a.cache.Put("ccccccccccc", "audio/webm", make([]byte, 90))
	a.cache.Clear()
	for _, e := range before {
		if _, err := os.Stat(filepath.Join(audio, e.Name())); err != nil {
			t.Errorf("the cache deleted the download %s", e.Name())
		}
	}
}

// TestEjectStopsMove stops a move of the downloads to the card, or off
// it, as the card ejects: the move takes back what it did, and says the
// card went (#1440).
func TestEjectStopsMove(t *testing.T) {
	for _, off := range []bool{false, true} {
		a, f, root := cardApp(t, ytTrack("aaaaaaaaaaa"), ytTrack("bbbbbbbbbbb"))
		d := &Downloads{a}
		places := d.Places()
		from, to := places[0], places[1]
		if off {
			if _, err := d.MoveTo(context.Background(), to, nil); err != nil {
				t.Fatal(err)
			}
			from, to = to, from
			a.readCards()
		}
		var once sync.Once
		_, err := d.MoveTo(context.Background(), to, func(done, total int64) {
			if done > 0 {
				once.Do(func() { f.set(root, false) })
			}
		})
		if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrCardWent) {
			t.Errorf("off the card %v: MoveTo = %v", off, err)
		}
		if d.Folder() != from.Folder {
			t.Errorf("off the card %v: the downloads are in %s", off, d.Folder())
		}
		st := a.downloads.Status()
		if off != (st.HoldKind == downloads.HoldFolder) {
			t.Errorf("off the card %v: %+v", off, st)
		}
		if !off {
			if k, ok := a.downloads.Lookup("yt:aaaaaaaaaaa"); !ok || !strings.HasPrefix(k.Path, from.Folder) {
				t.Errorf("the download is %+v, %v", k, ok)
			}
		}
	}
}

// TestEjectStopsCacheCopy has the offline cache, on this device, copy no
// track into the downloads on a card that ejects (#1440).
func TestEjectStopsCacheCopy(t *testing.T) {
	a, f, root := cardApp(t)
	d := &Downloads{a}
	if _, err := d.MoveTo(context.Background(), d.Places()[1], nil); err != nil {
		t.Fatal(err)
	}
	if !a.cache.Put("ccccccccccc", "audio/webm", []byte("cached here")) {
		t.Fatal("the cache took nothing")
	}
	f.set(root, false)
	dst := filepath.Join(d.Folder(), "audio", "ccccccccccc.webm")
	if _, err := a.cache.Take("ccccccccccc", dst); err == nil {
		t.Error("the cache handed a track to a card that ejects")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Error("the cache put a track on a card that ejects")
	}
}

// TestEjectStopsCacheMerge stops the offline cache's move into the
// downloads on a card, as Merge with downloads turns on, or back out of
// them, as the card ejects: the move takes back what it did, and says the
// card went (#1440).
func TestEjectStopsCacheMerge(t *testing.T) {
	for _, out := range []bool{false, true} {
		a, f, root := cardApp(t)
		d, sys := &Downloads{a}, &System{a}
		if _, err := d.MoveTo(context.Background(), d.Places()[1], nil); err != nil {
			t.Fatal(err)
		}
		if out {
			if _, err := sys.SetCacheMerged(context.Background(), true, nil); err != nil {
				t.Fatal(err)
			}
			s := a.settings.Get()
			s.CacheWithDownloads = true
			if err := a.settings.Set(s); err != nil {
				t.Fatal(err)
			}
			a.readCards()
		}
		for _, id := range []string{"ccccccccccc", "ddddddddddd"} {
			if !a.cache.Put(id, "audio/webm", []byte("cached "+id)) {
				t.Fatal("the cache took nothing")
			}
		}
		from := a.cache.Folder()
		var once sync.Once
		_, err := sys.SetCacheMerged(context.Background(), !out, func(done, total int64) {
			if done > 0 {
				once.Do(func() { f.set(root, false) })
			}
		})
		if !errors.Is(err, ErrCardWent) {
			t.Errorf("out of the downloads %v: SetCacheMerged = %v", out, err)
		}
		if a.cache.Folder() != from {
			t.Errorf("out of the downloads %v: the cache is in %s", out, a.cache.Folder())
		}
		for _, id := range []string{"ccccccccccc", "ddddddddddd"} {
			if _, err := os.Stat(filepath.Join(from, id+".webm")); err != nil {
				t.Errorf("out of the downloads %v: %v", out, err)
			}
		}
		if !out {
			if _, tracks := a.cache.Usage(); tracks != 2 {
				t.Errorf("the cache holds %d tracks", tracks)
			}
		}
		if out {
			continue
		}
		entries, _ := os.ReadDir(filepath.Join(d.Folder(), "audio"))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "ccccccccccc") || strings.HasPrefix(e.Name(), "ddddddddddd") {
				t.Errorf("the cache left %s on the card", e.Name())
			}
		}
	}
}

// cardsUntil waits for ok, failing the test after a few seconds.
func cardsUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't happen", what)
		}
	}
}

// TestOtherMountKeepsEjectHold keeps the downloads of a card ejected held
// as another card or drive mounts, and takes them back as theirs does.
func TestOtherMountKeepsEjectHold(t *testing.T) {
	a, f, root := cardApp(t, ytTrack("eeeeeeeeeee"))
	d := &Downloads{a}
	if _, err := d.MoveTo(context.Background(), d.Places()[1], nil); err != nil {
		t.Fatal(err)
	}
	f.set(root, false) // ejected, its folder there still as Android unmounts it
	usb := filepath.Join(filepath.Dir(root), "5678-EF01")
	a.cardMounted(usb, a.cardEjects(usb), a.downloads.Aways()) // a USB drive
	if _, ok := a.downloads.Lookup("yt:eeeeeeeeeee"); ok {
		t.Error("another drive's mount took back the downloads of a card ejected")
	}
	a.cardMounted(root, a.cardEjects(root), a.downloads.Aways())
	if _, ok := a.downloads.Lookup("yt:eeeeeeeeeee"); !ok {
		t.Errorf("mounted, the downloads are held: %+v", a.downloads.Status())
	}
}

// TestLateMountKeepsEject keeps the holds of a card ejected after it
// mounted, though the mount is handled after the eject, as of a USB drive
// that comes and goes: the downloads and the offline cache merged with
// them read nothing of it (#1440).
func TestLateMountKeepsEject(t *testing.T) {
	a, f, root := cardApp(t, ytTrack("ggggggggggg"))
	d, sys := &Downloads{a}, &System{a}
	if _, err := d.MoveTo(context.Background(), d.Places()[1], nil); err != nil {
		t.Fatal(err)
	}
	if _, err := sys.SetCacheMerged(context.Background(), true, nil); err != nil {
		t.Fatal(err)
	}
	if !a.cache.Put("hhhhhhhhhhh", "audio/webm", []byte("cached here")) {
		t.Fatal("the cache took nothing")
	}
	f.set(root, false)
	// The mount Android told, handled late.
	mounted, aways := a.cardEjects(root), a.downloads.Aways()
	f.set(root, false) // ejected again meanwhile
	a.cardMounted(root, mounted, aways)
	if _, ok := a.downloads.Lookup("yt:ggggggggggg"); ok {
		t.Error("a late mount took back the downloads of a card ejected since")
	}
	// The downloads held own every file, so Usage counts none either way:
	// Has asks the cache's own hold.
	if a.cache.Has("hhhhhhhhhhh") {
		t.Error("a late mount took back the cache on a card ejected since")
	}
	a.cardMounted(root, a.cardEjects(root), a.downloads.Aways())
	if _, ok := a.downloads.Lookup("yt:ggggggggggg"); !ok {
		t.Errorf("mounted, the downloads are held: %+v", a.downloads.Status())
	}
	if !a.cache.Has("hhhhhhhhhhh") {
		t.Error("mounted, the cache finds nothing on the card")
	}
}

// TestUnmergeWhileCardOut keeps the offline cache merged with the
// downloads on a card that's out: moved out then, it would find no file
// there, and leave them on the card, of neither (#1440).
func TestUnmergeWhileCardOut(t *testing.T) {
	a, f, root := cardApp(t)
	d, sys := &Downloads{a}, &System{a}
	if _, err := d.MoveTo(context.Background(), d.Places()[1], nil); err != nil {
		t.Fatal(err)
	}
	if _, err := sys.SetCacheMerged(context.Background(), true, nil); err != nil {
		t.Fatal(err)
	}
	if !a.cache.Put("hhhhhhhhhhh", "audio/webm", []byte("cached here")) {
		t.Fatal("the cache took nothing")
	}
	was := a.cache.Folder()
	f.set(root, false)
	if _, err := sys.SetCacheMerged(context.Background(), false, nil); err == nil {
		t.Error("unmerged with the card out")
	}
	if got := a.cache.Folder(); got != was {
		t.Errorf("the cache moved to %s, from %s on the card that's out", got, was)
	}
	if _, err := os.Stat(filepath.Join(was, "hhhhhhhhhhh.webm")); err != nil {
		t.Errorf("the cached file went: %v", err)
	}
}

// TestDownloadsProblemWords says, for the offline cache merged with the
// downloads, on a phone that the card of the downloads isn't in, or that
// its own folder can't be reached, with no path, and on a computer the
// folder (#1440).
func TestDownloadsProblemWords(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	dir := filepath.Join("storage", "1234-ABCD", "downloads")
	card := downloads.Status{HoldKind: downloads.HoldFolder, HoldArgs: []string{dir}, Folder: dir, Chosen: true}
	unreadable := downloads.Status{HoldKind: downloads.HoldFolder, HoldArgs: []string{dir, "a later version"}, Folder: dir, Chosen: true}
	onPhone = true
	if got := downloadsProblem(card); got != locales.DownloadsHoldCardOut() {
		t.Errorf("on a phone: %q", got)
	}
	if got := downloadsProblem(unreadable); strings.Contains(got, dir) {
		t.Errorf("on a phone, unreadable: %q", got)
	}
	card.Chosen = false
	if got := downloadsProblem(card); got != locales.DownloadsHoldUnreachableDevice() || strings.Contains(got, "storage") {
		t.Errorf("on a phone, its own folder: %q", got)
	}
	onPhone = false
	card.Chosen = true
	if got := downloadsProblem(card); got != locales.DownloadsHoldUnreachable(dir) {
		t.Errorf("on a computer: %q", got)
	}
}

// TestUnreadableProblemNoPath shows no path on a phone for an index the
// system can't read, whose error names the file (#1401, #1440).
func TestUnreadableProblemNoPath(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	dir := filepath.Join(t.TempDir(), "storage", "1234-ABCD", "Android", "data", "mixmusic", "files", "downloads")
	if err := os.MkdirAll(filepath.Join(dir, "index.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := downloads.Open(dir, downloads.Options{Exists: true})
	defer m.Close()
	st := m.Status()
	if len(st.HoldArgs) < 2 || !strings.Contains(st.HoldArgs[1], "storage") {
		t.Fatalf("the index reads, or its error names no file: %+v", st)
	}
	onPhone = true
	if got := downloadsProblem(st); strings.Contains(got, "storage") {
		t.Errorf("on a phone: %q", got)
	}
}

// TestChosenFolder tells the downloads on a card from those in the
// device's own folder.
func TestChosenFolder(t *testing.T) {
	a, _, _ := cardApp(t, ytTrack("fffffffffff"))
	a.downloads.Close()
	a.openDownloads("")
	d := &Downloads{a}
	if a.downloads.Status().Chosen {
		t.Error("the device's own folder is chosen")
	}
	if _, err := d.MoveTo(context.Background(), d.Places()[1], nil); err != nil {
		t.Fatal(err)
	}
	if !a.downloads.Status().Chosen {
		t.Error("the card's folder isn't chosen")
	}
}
