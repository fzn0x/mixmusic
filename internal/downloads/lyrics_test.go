package downloads

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestDownloadsLyrics tells the app of each download done, keeps the file
// of its lyrics beside its audio, and removes it with the audio (#550).
func TestDownloadsLyrics(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	done := map[string]string{}
	m := open(t, dir, Options{Fetcher: &fetcher{}, Done: func(t media.Track, video string) {
		mu.Lock()
		defer mu.Unlock()
		done[t.ID] = video
	}})
	a := yt("aaaaaaaaaaa", "One")
	m.Add([]media.Track{a}, "best")
	m.Start()
	until(t, "the download and its word", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return done[a.ID] == "aaaaaaaaaaa"
	})
	path, ok := m.Snapshot().LyricsFile("aaaaaaaaaaa")
	if want := filepath.Join(dir, "audio", "aaaaaaaaaaa"+lyricsExt); !ok || path != want {
		t.Fatalf("the lyrics are kept at %q, %v, want %q", path, ok, want)
	}
	if _, ok := m.Snapshot().LyricsFile("bbbbbbbbbbb"); ok {
		t.Error("a video not downloaded has a file of lyrics")
	}
	if err := os.WriteFile(path, []byte(`{"lines": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Remove(a.ID)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the lyrics stayed with the download removed: %v", err)
	}
}

// TestWriteLyrics writes a song's lyrics beside its audio while the
// downloads hold it, and nothing once it is removed: lyrics that load as
// the download goes don't stay behind it.
func TestWriteLyrics(t *testing.T) {
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: &fetcher{}})
	a := yt("aaaaaaaaaaa", "One")
	m.Add([]media.Track{a}, "best")
	m.Start()
	until(t, "the download", func() bool { return kind(m, a.ID) == Done })
	path := filepath.Join(dir, "audio", "aaaaaaaaaaa"+lyricsExt)
	if held, err := m.WriteLyrics("aaaaaaaaaaa", []byte(`{}`)); !held || err != nil {
		t.Fatalf("writing the lyrics of a download: %v, %v", held, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lyrics weren't written: %v", err)
	}
	m.Remove(a.ID)
	if held, _ := m.WriteLyrics("aaaaaaaaaaa", []byte(`{}`)); held {
		t.Error("lyrics written of a download removed")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the lyrics stayed with the download removed: %v", err)
	}
}
