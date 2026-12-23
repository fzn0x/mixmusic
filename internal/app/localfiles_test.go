package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// localApp is an app in a folder of its own, with a folder of music,
// whose index the test scans: its two tracks are FLAC of the flac
// package's testdata, of made-up tags.
func localApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	music := filepath.Join(dir, "music")
	if err := os.MkdirAll(filepath.Join(music, "Shore"), 0o755); err != nil {
		t.Fatal(err)
	}
	flacData, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Shore/01 Slow Tide.flac", "Shore/02 Low Water.flac"} {
		if err := os.WriteFile(filepath.Join(music, filepath.FromSlash(name)), flacData, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	st := a.settings.Get()
	st.LocalFiles = settings.LocalFiles{MusicFolders: []string{music}}
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	return a, music
}

// scanned scans the app's folders, and waits for the scan to end.
func scanned(t *testing.T, a *App) {
	t.Helper()
	l := &LocalFiles{a}
	v := l.Version()
	l.Rescan()
	deadline := time.Now().Add(10 * time.Second)
	for l.Status().Scanning || l.Version() == v {
		if time.Now().After(deadline) {
			t.Fatalf("the scan didn't end: %+v", l.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestNewScansNothing leaves the index alone until the app starts: tests
// of the app, and a new install, write no index.
func TestNewScansNothing(t *testing.T) {
	a, _ := localApp(t)
	a.apply(a.settings.Get())
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(a.opts.DataDir, "local-files.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an index before the start: %v", err)
	}
}

// TestLocalTracksPlay plays a track of the index from its file, without
// the network, which the engine opens, and one whose file is gone not at
// all, as missing from then on.
func TestLocalTracksPlay(t *testing.T) {
	a, music := localApp(t)
	scanned(t, a)
	l := &LocalFiles{a}
	tracks := l.Tracks()
	if len(tracks) != 2 || tracks[0].Source != media.SourceFile || tracks[0].Title != "01 Slow Tide" {
		t.Fatalf("tracks %+v", tracks)
	}
	src, err := (&Player{a}).Prepare(context.Background(), tracks[0])
	if err != nil || src.Mode != PlaybackStream || !src.Cached || !strings.Contains(src.URL, "/file/") {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	if !a.playsOffline(tracks[0]) {
		t.Error("a track on this computer doesn't play offline")
	}
	f, err := a.openNative(context.Background(), src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil || string(head) != "fLaC" {
		t.Errorf("the engine read %q, %v", head, err)
	}
	f.Close()
	os.Remove(filepath.Join(music, "Shore", "02 Low Water.flac"))
	if _, err := (&Player{a}).PrepareStream(context.Background(), tracks[1]); !errors.Is(err, errFileMissing) {
		t.Errorf("a file gone: %v", err)
	}
	if !l.Missing(tracks[1].ID) || l.Missing(tracks[0].ID) {
		t.Error("the file gone isn't missing, or the other is")
	}
	// A rescan drops it.
	scanned(t, a)
	if n := len(l.Tracks()); n != 1 {
		t.Errorf("%d tracks after the rescan", n)
	}
}

// TestLocalTracksGoNowhere sends a track on this computer to no service:
// no recording of it on YouTube Music, no radio, no cast device, and no
// scrobble without an artist.
func TestLocalTracksGoNowhere(t *testing.T) {
	a, _ := localApp(t)
	scanned(t, a)
	tr := (&LocalFiles{a}).Tracks()[0]
	if _, err := a.matcher.Match(context.Background(), tr); err == nil {
		t.Error("a track on this computer was matched")
	}
	if _, ok := a.matcher.Matched(tr); ok {
		t.Error("a track on this computer has a match")
	}
	if _, err := (&Catalog{a}).Radio(context.Background(), tr); err == nil {
		t.Error("a radio of a track on this computer started")
	}
	src, _ := (&Player{a}).Prepare(context.Background(), tr)
	if _, _, err := videoOf(src.URL); !errors.Is(err, errLocalCast) {
		t.Errorf("cast: %v", err)
	}
	if id, _ := lastfmTrack(NowPlaying{Track: &tr, DurationMs: 200}); id != "" {
		t.Error("a track of no artist scrobbles")
	}
	// Nor are its lyrics looked for: the network here goes nowhere.
	if _, err := (&Catalog{a}).Lyrics(context.Background(), tr); err == nil || err.Error() != "No lyrics found for this track." {
		t.Errorf("the lyrics of a track of no artist: %v", err)
	}
	named := tr
	named.Artists = []media.Ref{{Name: "Ada Field"}}
	if id, lt := lastfmTrack(NowPlaying{Track: &named, DurationMs: 200}); id == "" || lt.Artist != "Ada Field" {
		t.Error("a track of an artist doesn't scrobble, as the settings ask")
	}
}

// TestLocalOpen reads files the user opens, and the music of a folder
// dropped, in the order of their names, but what doesn't play.
func TestLocalOpen(t *testing.T) {
	a, music := localApp(t)
	junk := filepath.Join(music, "notes.mp3")
	os.WriteFile(junk, []byte("not music"), 0o644)
	got := (&LocalFiles{a}).Open([]string{music, filepath.Join(music, "nothing.flac")})
	if len(got.Tracks) != 2 || got.Skipped != 1 || got.Tracks[0].Title != "01 Slow Tide" {
		t.Errorf("opened %+v", got)
	}
	if p, ok := localfiles.PathOf(got.Tracks[1].ID); !ok || filepath.Base(p) != "02 Low Water.flac" {
		t.Errorf("the second names %q", p)
	}
}

// TestLocalCatalog opens the pages of an album and an artist of the
// index, and of none.
func TestLocalCatalog(t *testing.T) {
	a, music := localApp(t)
	scanned(t, a)
	l := &LocalFiles{a}
	if len(l.Albums()) != 0 {
		t.Errorf("albums of untagged files: %+v", l.Albums())
	}
	// Untagged, the files have no album: one that does is one opened.
	if _, err := (&Catalog{a}).Album(context.Background(), "file:album:eA"); err == nil {
		t.Error("an album the index doesn't hold")
	}
	if _, err := (&Catalog{a}).Artist(context.Background(), "file:artist:eA"); err == nil {
		t.Error("an artist the index doesn't hold")
	}
	_ = music
}

// TestLocalNotices shows the licenses of the decoders of the music on this
// computer that MixMusic didn't write: go-mp3's and jfreymuth/vorbis's.
func TestLocalNotices(t *testing.T) {
	for _, want := range []struct{ name, text string }{
		{"go-mp3", "Apache License"},
		{"jfreymuth/vorbis", "Copyright (c) 2016 Johann Freymuth"},
	} {
		found := false
		for _, n := range (&System{}).Notices() {
			if strings.HasPrefix(n.Name, want.name) {
				found = strings.Contains(n.Text, want.text)
			}
		}
		if !found {
			t.Errorf("no notice of %s with its license", want.name)
		}
	}
}

// TestLocalControlsCover hands the system's media controls the cover of a
// track on this computer, from the cover the index keeps: its bytes, for
// Windows and macOS, and a file of them, for MPRIS.
func TestLocalControlsCover(t *testing.T) {
	a, music := localApp(t)
	cover := pngCover(16)
	if err := os.WriteFile(filepath.Join(music, "Shore", "cover.png"), cover, 0o644); err != nil {
		t.Fatal(err)
	}
	scanned(t, a)
	tr := (&LocalFiles{a}).Tracks()[0]
	info := controlsInfo(NowPlaying{Track: &tr, DurationMs: 200}, time.Now())
	if len(tr.Artwork) != 1 || info.Artwork != tr.Artwork[0].URL {
		t.Fatalf("the controls show %q of %+v", info.Artwork, tr.Artwork)
	}
	changed := make(chan struct{}, 4)
	cc := a.newControlsCovers(func() { changed <- struct{}{} })
	if data, _ := cc.get(info.Artwork); data != nil {
		t.Fatal("a cover before it loaded")
	}
	await(t, changed)
	if data, _ := cc.get(info.Artwork); !bytes.Equal(data, cover) {
		t.Fatalf("the controls got %d bytes, not the cover's %d", len(data), len(cover))
	}
	files, changedFiles := testCovers(a.coverBytes, t.TempDir())
	files.get(info.Artwork)
	await(t, changedFiles)
	_, file := files.get(info.Artwork)
	if b, err := os.ReadFile(file); err != nil || !bytes.Equal(b, cover) || filepath.Ext(file) != ".png" {
		t.Errorf("the cover's file %q: %v", file, err)
	}
}

// TestScansEndAtTheLastFolders scans the folders of the settings as they
// changed last, however close together the changes came: a scan starts
// beside its caller, and one asked for before may start after it.
func TestScansEndAtTheLastFolders(t *testing.T) {
	a, music := localApp(t)
	other := t.TempDir()
	for i := range 100 {
		want := []string{music, other}
		a.scanLocalFiles([]string{music}, true)
		a.scanLocalFiles(want, true)
		a.localScans.wg.Wait()
		var got []string
		for _, f := range a.localFiles.Status().Folders {
			got = append(got, f.Path)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("round %d: the folders %q were scanned last, not %q", i, got, want)
		}
	}
}

// TestScansFollowAChange has the folders change as a scan runs, of them all
// or of those on a network drive: the index ends at the new ones, after one
// scan more.
func TestScansFollowAChange(t *testing.T) {
	for _, network := range []bool{false, true} {
		a, music := localApp(t)
		want := []string{music, t.TempDir()}
		a.scanLocalFiles(want[:1], true)
		a.localScans.wg.Wait()
		began, changed := make(chan struct{}), make(chan struct{})
		var once sync.Once
		cancel := a.localFiles.Watch(func() {
			if a.localFiles.Status().Scanning {
				once.Do(func() {
					close(began)
					<-changed
				})
			}
		})
		if network {
			a.scanNetworkFolders(want[:1])
			<-began
			a.localScans.mu.Lock()
			a.localScans.folders = want
			a.localScans.mu.Unlock()
		} else {
			a.scanLocalFiles(want[:1], true)
			<-began
			version := a.localFiles.Version()
			defer func() {
				if n := a.localFiles.Version() - version; n != 2 {
					t.Errorf("%d scans, of the folders before the change and after it, not 2", n)
				}
			}()
			a.scanLocalFiles(want, true)
			// Its scan is asked for before the one that runs goes on.
			time.Sleep(50 * time.Millisecond)
		}
		close(changed)
		a.localScans.wg.Wait()
		cancel()
		if got := a.localFiles.Status().Folders; len(got) != 2 {
			t.Errorf("on a network drive %v: the folders scanned last are %+v, not %q", network, got, want)
		}
	}
}
