package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// aheadApp is an app whose streams come from a server of the test's, of
// size bytes each, but those of held videos, which it holds until the
// request ends, telling holding.
func aheadApp(t *testing.T, size int, held string, holding chan<- string) *App {
	t.Helper()
	data := bytes.Repeat([]byte{7}, size)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		video := strings.TrimPrefix(r.URL.Path, "/")
		if video == held {
			holding <- video
			<-r.Context().Done()
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	r := stream.NewResolver(nil, "")
	r.Run = func(_ context.Context, args ...string) ([]byte, error) {
		video := args[len(args)-1]
		if i := strings.LastIndex(video, "="); i >= 0 {
			video = video[i+1:]
		}
		return fmt.Appendf(nil, `{"url": "%s/%s?expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
			srv.URL, video, time.Now().Add(6*time.Hour).Unix(), size), nil
	}
	cacheDir := t.TempDir()
	a := &App{resolver: r, cache: stream.NewCache(filepath.Join(cacheDir, "audio"), 1<<30), matcher: match.New(nil, nil),
		proxy: stream.NewProxy(r), settings: testSettings(t)}
	a.opts.CacheDir = cacheDir
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{Fetcher: a.proxy})
	t.Cleanup(a.downloads.Close)
	saved := aheadGap
	aheadGap = 0
	t.Cleanup(func() { aheadGap = saved })
	return a
}

// TestFetchAheadIntoCache fetches the tracks after the next one whole into
// the offline cache, one at a time, recording each for the cache's list
// (#550).
func TestFetchAheadIntoCache(t *testing.T) {
	a := aheadApp(t, 3000, "", nil)
	tracks := []media.Track{ytTrack("aheadaaaaaa"), ytTrack("aheadbbbbbb")}
	a.fetchAhead(tracks)
	eventually(t, "the tracks fetched", func() bool { return a.cache.Has("aheadaaaaaa") && a.cache.Has("aheadbbbbbb") })
	for _, tr := range tracks {
		if !a.playsOffline(tr) {
			t.Errorf("%s doesn't play offline", tr.ID)
		}
	}
	if got := (&Downloads{a}).Cached(); len(got) != 2 {
		t.Errorf("the cache lists %+v", got)
	}
}

// TestFetchAheadStops stops a fetch the queue no longer needs, keeping
// nothing of it.
func TestFetchAheadStops(t *testing.T) {
	holding := make(chan string, 1)
	a := aheadApp(t, 3000, "aheadcccccc", holding)
	a.fetchAhead([]media.Track{ytTrack("aheadcccccc")})
	select {
	case <-holding:
	case <-time.After(5 * time.Second):
		t.Fatal("the fetch didn't start")
	}
	a.fetchAhead(nil)
	eventually(t, "the fetch stopped", func() bool {
		f := &a.keptOffline.ahead
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.current == "" && !f.running
	})
	if a.cache.Has("aheadcccccc") {
		t.Error("a fetch stopped was kept")
	}
	entries, _ := os.ReadDir(a.cache.Folder())
	if len(entries) != 0 {
		t.Errorf("the cache's folder holds %d files", len(entries))
	}
}

// TestFetchAheadAsked fetches none ahead on a metered connection unless
// the settings allow it, the next one alone with the cache off, and else
// as many as the settings ask.
func TestFetchAheadAsked(t *testing.T) {
	a := aheadApp(t, 10, "", nil)
	s := playerServices{a}
	set := func(fn func(*settings.Settings)) {
		t.Helper()
		if err := a.settings.Update(func(cur *settings.Settings) error {
			fn(cur)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	set(func(st *settings.Settings) { st.FetchAhead = 6 })
	if n := s.Ahead(); n != 6 {
		t.Errorf("%d ahead", n)
	}
	a.metered.Store(true)
	if n := s.Ahead(); n != 0 {
		t.Errorf("%d ahead on a metered connection", n)
	}
	set(func(st *settings.Settings) { st.FetchAheadOnMetered = true })
	if n := s.Ahead(); n != 6 {
		t.Errorf("%d ahead on a metered connection allowed", n)
	}
	set(func(st *settings.Settings) { st.CacheSizeMB = 0 })
	if n := s.Ahead(); n != 1 {
		t.Errorf("%d ahead with the cache off", n)
	}
}

// TestFetchAheadFailsOnce tries a track whose fetch fails once while it's
// wanted: it loads at its turn, and the fetches stop.
func TestFetchAheadFailsOnce(t *testing.T) {
	a := aheadApp(t, 3000, "", nil)
	var asked atomic.Int32
	found := a.resolver.Run
	a.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		if strings.Contains(args[len(args)-1], "aheadfailed") {
			asked.Add(1)
			return nil, errors.New("ERROR: [youtube] aheadfailed: Video unavailable")
		}
		return found(ctx, args...)
	}
	a.fetchAhead([]media.Track{ytTrack("aheadfailed"), ytTrack("aheadgooood")})
	eventually(t, "the fetches ended", func() bool {
		f := &a.keptOffline.ahead
		f.mu.Lock()
		defer f.mu.Unlock()
		return !f.running
	})
	if !a.cache.Has("aheadgooood") || a.cache.Has("aheadfailed") {
		t.Error("the track after the one that failed wasn't fetched")
	}
	n := asked.Load()
	if n == 0 {
		t.Fatal("the track that fails was never asked for")
	}
	time.Sleep(50 * time.Millisecond)
	if asked.Load() != n {
		t.Error("the track that failed was tried again")
	}
}
