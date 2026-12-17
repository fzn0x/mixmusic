package downloads

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// episode is an episode of YouTube Music, as its show's page lists it.
func episode(video, title, show, day string) media.Track {
	t := yt(video, title)
	t.Episode = &media.Episode{Show: media.Ref{ID: "yt:MPSPshow", Name: show}, Released: day}
	return t
}

// TestDownloadsEpisode downloads an episode on the queue songs use, keeps
// it as an episode across a restart, with the file of its details beside
// its audio, which goes with the audio when the download is removed (#683).
func TestDownloadsEpisode(t *testing.T) {
	dir := t.TempDir()
	e := episode("eeeeeeeeeee", "Chapter one", "The Show", "2026-10-30")
	m := open(t, dir, Options{Fetcher: &fetcher{}})
	m.Start()
	if n := m.Add([]media.Track{e}, "best"); n != 1 {
		t.Fatalf("added %d episodes", n)
	}
	until(t, "the download", func() bool { return kind(m, e.ID) == Done })
	path, ok := m.Snapshot().DetailsFile("eeeeeeeeeee")
	if want := filepath.Join(dir, "audio", "eeeeeeeeeee"+detailsExt); !ok || path != want {
		t.Fatalf("the details are kept at %q, %v, want %q", path, ok, want)
	}
	if _, ok := m.Snapshot().DetailsFile("bbbbbbbbbbb"); ok {
		t.Error("a video not downloaded has a file of details")
	}
	if err := os.WriteFile(path, []byte(`{"description": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Close()

	again := open(t, dir, Options{Fetcher: &fetcher{}})
	got, ok := again.Snapshot().Track(e.ID)
	if !ok || got.Episode == nil || got.Episode.Show.Name != "The Show" || got.Episode.Released != "2026-10-30" {
		t.Fatalf("the episode after a restart: %+v, %v", got, ok)
	}
	again.Remove(e.ID)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the details stayed with the download removed: %v", err)
	}
}

// TestWriteDetails writes an episode's details beside its audio while the
// downloads hold it, and nothing once it is removed, or the downloads
// closed: details that load as the download goes don't stay behind it.
func TestWriteDetails(t *testing.T) {
	dir := t.TempDir()
	e := episode("eeeeeeeeeee", "Chapter one", "The Show", "2026-10-30")
	m := open(t, dir, Options{Fetcher: &fetcher{}})
	m.Start()
	m.Add([]media.Track{e}, "best")
	until(t, "the download", func() bool { return kind(m, e.ID) == Done })
	path := filepath.Join(dir, "audio", "eeeeeeeeeee"+detailsExt)
	if held, err := m.WriteDetails("eeeeeeeeeee", []byte(`{}`)); !held || err != nil {
		t.Fatalf("writing the details of a download: %v, %v", held, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the details weren't written: %v", err)
	}
	if held, _ := m.WriteDetails("bbbbbbbbbbb", []byte(`{}`)); held {
		t.Error("details written of a video not downloaded")
	}

	m.Remove(e.ID)
	if held, _ := m.WriteDetails("eeeeeeeeeee", []byte(`{}`)); held {
		t.Error("details written of a download removed")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the details stayed with the download removed: %v", err)
	}

	m.Add([]media.Track{e}, "best")
	until(t, "the download again", func() bool { return kind(m, e.ID) == Done })
	m.Close()
	if held, _ := m.WriteDetails("eeeeeeeeeee", []byte(`{}`)); held {
		t.Error("details written once the downloads closed")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("details written once the downloads closed: %v", err)
	}
}
