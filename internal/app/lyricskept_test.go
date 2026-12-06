package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/lyrics"
)

// keptApp is the app of newLyricsSources, whose downloads, in the folder
// it returns, and offline cache are the test's, which looks up the lyrics
// to keep without waiting between them.
func keptApp(t *testing.T) (*lyricsSources, *App, string) {
	t.Helper()
	ls := newLyricsSources(t)
	a := ls.c.a
	a.opts.CacheDir = t.TempDir()
	a.cache = stream.NewCache(filepath.Join(a.opts.CacheDir, "audio"), 1<<30)
	saved, savedFill := keepGap, fillAfter
	keepGap, fillAfter = 0, 0
	t.Cleanup(func() { keepGap, fillAfter = saved, savedFill })
	dir := filepath.Join(t.TempDir(), "downloads")
	a.downloads = downloads.Open(dir, downloads.Options{Fetcher: webmFetcher{webmOf(t)}, Done: a.downloadDone})
	t.Cleanup(func() { a.downloads.Close() })
	return ls, a, dir
}

// webmOf is the audio of a short WebM file.
func webmOf(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "webm", "testdata", "stereo-cues-front.webm"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestDownloadKeepsLyrics keeps a song's lyrics beside its download once
// it's done (#550), synced and with their source, and reads them before
// the network, after a restart too.
func TestDownloadKeepsLyrics(t *testing.T) {
	ls, a, dir := keptApp(t)
	ls.unison = status(http.StatusOK, unisonSynced)
	a.downloads.Add([]media.Track{aSong}, "best")
	a.downloads.Start()
	path := filepath.Join(dir, "audio", "abcdefghijk.lyrics.json")
	eventually(t, "the lyrics kept", func() bool { return a.lyricsKept("abcdefghijk") })
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lyrics aren't beside the download: %v", err)
	}

	asked := ls.unisonAsks.Load()
	ls.unison, ls.lrclib = status(http.StatusBadGateway, unisonDown), status(http.StatusBadGateway, "")
	a.lyricsMemo = newMemo[lyrics.Lyrics](4)
	a.downloads.Close()
	a.downloads = downloads.Open(dir, downloads.Options{Fetcher: webmFetcher{webmOf(t)}})
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || !l.Synced || l.Source != "Unison" || l.SourceURL == "" || l.Lines[0].Text != "From Unison" {
		t.Fatalf("after a restart, without the sources: %+v, %v", l, err)
	}
	if n := ls.unisonAsks.Load(); n != asked {
		t.Errorf("the sources were asked %d more times for lyrics kept", n-asked)
	}
}

// TestDownloadLyricsNone marks a song whose sources have no lyrics, so
// that the songs downloaded before are looked up once; one without a
// word is looked up as they're filled in.
func TestDownloadLyricsNone(t *testing.T) {
	ls, a, dir := keptApp(t)
	a.downloads.Add([]media.Track{aSong}, "best")
	a.downloads.Start()
	eventually(t, "the lyrics looked up", func() bool { return a.lyricsKept("abcdefghijk") })
	if f, ok := readKept(filepath.Join(dir, "audio", "abcdefghijk.lyrics.json")); !ok || !f.None || f.Lyrics != nil {
		t.Fatalf("the file holds %+v", f)
	}
	asked := ls.unisonAsks.Load()
	a.fillDownloadsLyrics()
	time.Sleep(50 * time.Millisecond)
	if n := ls.unisonAsks.Load(); n != asked {
		t.Errorf("a song whose sources had none was asked for again %d times", n-asked)
	}

	os.Remove(filepath.Join(dir, "audio", "abcdefghijk.lyrics.json"))
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	a.fillDownloadsLyrics()
	eventually(t, "the lyrics filled in", func() bool {
		l, ok := a.keptLyrics(aSong)
		return ok && l.Source == "LRCLIB"
	})
}

// TestCacheKeepsLyrics keeps the lyrics of a track of the offline cache
// in its record as they load, and reads them offline; the cache's list
// holds it, and a record whose audio went goes.
func TestCacheKeepsLyrics(t *testing.T) {
	ls, a, _ := keptApp(t)
	if err := os.MkdirAll(a.cache.Folder(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cache.Folder(), "abcdefghijk.webm"), webmOf(t), 0o644); err != nil {
		t.Fatal(err)
	}
	a.recordCached("abcdefghijk", aSong)
	ls.unison = status(http.StatusOK, unisonSynced)
	if _, err := ls.c.Lyrics(context.Background(), aSong); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the lyrics kept", func() bool { return a.lyricsKept("abcdefghijk") })

	ls.unison, ls.lrclib = status(http.StatusBadGateway, unisonDown), status(http.StatusBadGateway, "")
	a.lyricsMemo = newMemo[lyrics.Lyrics](4)
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "Unison" || !l.Synced {
		t.Errorf("without the sources: %+v, %v", l, err)
	}

	gone := filepath.Join(a.recordsDir(), "zzzzzzzzzzz.json")
	a.recordCached("zzzzzzzzzzz", ytTrack("zzzzzzzzzzz"))
	if got := (&Downloads{a}).Cached(); len(got) != 1 || got[0].ID != aSong.ID {
		t.Errorf("the cache lists %+v", got)
	}
	if _, err := os.Stat(gone); err != nil {
		t.Errorf("a record waiting for its audio went: %v", err)
	}
	old := time.Now().Add(-2 * recordGrace)
	os.Chtimes(gone, old, old)
	(&Downloads{a}).Cached()
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Errorf("a record of audio that never came stayed: %v", err)
	}
}
