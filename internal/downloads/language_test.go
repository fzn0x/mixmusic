package downloads

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestDownloadsInTheirLanguage fetches each download in the settings'
// Audio language as it was added (#663), and keeps its audio by the audio
// key of its video and that language, apart from the original's, through
// a start of the downloads again; the lyrics are of the video.
func TestDownloadsInTheirLanguage(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	lang := "es"
	language := func() string {
		mu.Lock()
		defer mu.Unlock()
		return lang
	}
	var done []string
	f := &fetcher{}
	o := Options{Fetcher: f, Language: language, Done: func(_ media.Track, video string) {
		mu.Lock()
		done = append(done, video)
		mu.Unlock()
	}}
	m := open(t, dir, o)
	m.Add([]media.Track{yt("aaaaaaaaaaa", "Spanish")}, "best")
	mu.Lock()
	lang = ""
	mu.Unlock()
	m.Add([]media.Track{yt("bbbbbbbbbbb", "Original")}, "best")
	m.Start()
	until(t, "the downloads", func() bool { return m.Status().Tracks == 2 })
	for _, c := range []struct{ track, key, file string }{
		{"yt:aaaaaaaaaaa", "aaaaaaaaaaa.es", "aaaaaaaaaaa.es.webm"},
		{"yt:bbbbbbbbbbb", "bbbbbbbbbbb", "bbbbbbbbbbb.webm"},
	} {
		k, ok := m.Lookup(c.track)
		if !ok || k.Audio != c.key || k.Video != c.key[:11] || filepath.Base(k.Path) != c.file || !m.Snapshot().HasVideo(c.key) {
			t.Errorf("%s: %+v, %v", c.track, k, ok)
		}
		if _, err := os.Stat(filepath.Join(dir, "audio", c.file)); err != nil {
			t.Errorf("%s: %v", c.track, err)
		}
	}
	if m.Snapshot().HasVideo("aaaaaaaaaaa") {
		t.Error("the Spanish audio is kept as the original's")
	}
	until(t, "the lyrics asked for", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(done) == 2
	})
	for _, v := range done {
		if v != "aaaaaaaaaaa" && v != "bbbbbbbbbbb" {
			t.Errorf("the lyrics of %q", v)
		}
	}
	m.Close()

	again := open(t, dir, Options{Fetcher: f})
	if k, ok := again.Lookup("yt:aaaaaaaaaaa"); !ok || k.Audio != "aaaaaaaaaaa.es" {
		t.Errorf("after a start again: %+v, %v", k, ok)
	}
}
