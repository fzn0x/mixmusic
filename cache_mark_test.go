package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

func TestCacheMarkStates(t *testing.T) {
	// Empty shell shows no offline marks.
	empty := newTestShell(t)
	empty.loads["album:al-empty"] = &loaded[media.Album]{done: true, value: media.Album{
		ID: "al-empty", Title: "Empty", Source: media.SourceYouTube, Tracks: keptTracks,
	}}
	et := tester(t, empty)
	show(empty, et, "/album/al-empty")
	if empty.kept.Any() || empty.cacheSnap.Any() || et.HasText(locales.DownloadsMarkCached()) || et.HasText(locales.DownloadsMarkDone()) {
		t.Fatalf("unexpected offline marks on empty cache/downloads: %q", et.Texts())
	}

	// Shell with one downloaded track (yt:aaaaaaaaaaa), one cached track
	// (yt:ccccccccccc), and two matched Spotify tracks sharing those recordings.
	dlDir := seedDownloads(t, keptTracks[0])
	cacheDir := filepath.Join(t.TempDir(), "cache")
	if err := os.MkdirAll(filepath.Join(cacheDir, "audio"), 0o755); err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile(filepath.Join("webm", "testdata", "stereo-cues-front.webm"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "audio", "ccccccccccc.webm"), audio, 0o644); err != nil {
		t.Fatal(err)
	}
	// Seed a duplicate file for the downloaded video to verify Done takes precedence.
	if err := os.WriteFile(filepath.Join(cacheDir, "audio", "aaaaaaaaaaa.webm"), audio, 0o644); err != nil {
		t.Fatal(err)
	}
	matches := map[string]media.Track{
		"sp:dlmatch0001": testTrack("yt:aaaaaaaaaaa", "Teardrop", "Massive Attack", "Mezzanine", media.SourceYouTube),
		"sp:ccmatch0001": testTrack("yt:ccccccccccc", "Risingson", "Massive Attack", "Mezzanine", media.SourceYouTube),
	}
	mdata, err := json.Marshal(matches)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "matches.json"), mdata, 0o644); err != nil {
		t.Fatal(err)
	}

	s := newTestShellOf(t, func(o *app.Options) {
		o.DownloadsDir = dlDir
		o.CacheDir = cacheDir
	})
	cachedTrack := testTrack("yt:ccccccccccc", "Risingson", "Massive Attack", "Mezzanine", media.SourceYouTube)
	uncachedTrack := testTrack("yt:ddddddddddd", "Inertia Creeps", "Massive Attack", "Mezzanine", media.SourceYouTube)
	spDownloaded := testTrack("sp:dlmatch0001", "Teardrop (Spotify)", "Massive Attack", "Mezzanine", media.SourceSpotify)
	spCached := testTrack("sp:ccmatch0001", "Risingson (Spotify)", "Massive Attack", "Mezzanine", media.SourceSpotify)

	s.loads["album:al-mix"] = &loaded[media.Album]{done: true, value: media.Album{
		ID: "al-mix", Title: "Mezzanine", Source: media.SourceYouTube,
		Tracks: []media.Track{keptTracks[0], cachedTrack, uncachedTrack, spDownloaded, spCached},
	}}

	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/album/al-mix")

	countLabel := func(want string) int {
		n := 0
		for _, txt := range tt.Texts() {
			if txt == want {
				n++
			}
		}
		return n
	}
	if got := countLabel(locales.DownloadsMarkDone()); got != 2 {
		t.Errorf("Downloaded marks = %d, want 2 (yt + matched Spotify); texts=%q", got, tt.Texts())
	}
	if got := countLabel(locales.DownloadsMarkCached()); got != 2 {
		t.Errorf("Cached marks = %d, want 2 (yt + matched Spotify); texts=%q", got, tt.Texts())
	}

	// Merged-mode setting switches cached tooltip/label wording.
	s.set.CacheWithDownloads = true
	tt.Frame()
	if got := countLabel(locales.DownloadsMarkCachedMerged()); got != 2 {
		t.Errorf("Merged cached marks = %d, want 2; texts=%q", got, tt.Texts())
	}
	s.set.CacheWithDownloads = false

	// Clearing the cache notifies WatchCache and removes cached marks while
	// leaving downloads intact.
	var watched atomic.Int32
	stop := s.svc.System.WatchCache(func() { watched.Add(1) })
	t.Cleanup(stop)
	if err := s.svc.System.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if watched.Load() == 0 {
		t.Error("ClearCache did not notify WatchCache")
	}
	tt.Frame()
	if got := countLabel(locales.DownloadsMarkCached()); got != 0 {
		t.Errorf("Cached marks after ClearCache = %d, want 0", got)
	}
	if got := countLabel(locales.DownloadsMarkDone()); got != 2 {
		t.Errorf("Downloaded marks after ClearCache = %d, want 2", got)
	}
}

func TestCacheMarkLiveWriting(t *testing.T) {
	s := newTestShell(t)
	cache := stream.NewCache(t.TempDir(), 1<<20)
	tr := testTrack("yt:fffffffffff", "Dissolved Girl", "Massive Attack", "Mezzanine", media.SourceYouTube)

	cp := cache.Begin("fffffffffff", "audio/webm", 10)
	if cp == nil {
		t.Fatal("Begin returned nil")
	}
	t.Cleanup(cp.Abort)

	var snap *stream.CacheSnapshot
	render := func() []string {
		s.cacheSnap = snap
		tt := ui.NewTester(func(c *ui.Context) {
			s.downloadMark(c, "mark", tr, false)
		}, 120, 40)
		tt.Frame()
		return tt.Texts()
	}

	snap = cache.Snapshot()
	if texts := render(); len(texts) != 1 || texts[0] != locales.DownloadsMarkCaching() {
		t.Fatalf("at Begin: texts = %q, want [%q]", texts, locales.DownloadsMarkCaching())
	}

	cp.Write([]byte("0123456789"))
	cp.Commit()
	snap = cache.Snapshot()
	if texts := render(); len(texts) != 1 || texts[0] != locales.DownloadsMarkCached() {
		t.Fatalf("after Commit: texts = %q, want [%q]", texts, locales.DownloadsMarkCached())
	}
}
