package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

func waitShellCache(t *testing.T, s *shell, desc string, want func(*stream.CacheSnapshot) bool) *stream.CacheSnapshot {
	t.Helper()
	if snap := s.svc.System.CacheSnapshot(); want(snap) {
		return snap
	}
	ch := make(chan struct{}, 1)
	stop := s.svc.System.WatchCache(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	defer stop()
	deadline := time.After(5 * time.Second)
	for {
		if snap := s.svc.System.CacheSnapshot(); want(snap) {
			return snap
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for shell cache snapshot: %s", desc)
		}
	}
}

func waitLocalCache(t *testing.T, c *stream.Cache, desc string, want func(*stream.CacheSnapshot) bool) *stream.CacheSnapshot {
	t.Helper()
	if snap := c.Snapshot(); want(snap) {
		return snap
	}
	ch := make(chan struct{}, 1)
	stop := c.Watch(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	defer stop()
	deadline := time.After(5 * time.Second)
	for {
		if snap := c.Snapshot(); want(snap) {
			return snap
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for local cache snapshot: %s", desc)
		}
	}
}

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
	waitShellCache(t, s, "initial scan", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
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
	s.setPref(func(st *settings.Settings) { st.CacheWithDownloads = true })
	tt.Frame()
	if got := countLabel(locales.DownloadsMarkCachedMerged()); got != 2 {
		t.Errorf("Merged cached marks = %d, want 2; texts=%q", got, tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.CacheWithDownloads = false })

	// Clearing the cache updates asynchronously and removes cached marks while
	// leaving downloads intact.
	if err := s.svc.System.ClearCache(); err != nil {
		t.Fatal(err)
	}
	waitShellCache(t, s, "cleared", func(snap *stream.CacheSnapshot) bool {
		return !snap.Has("ccccccccccc")
	})
	tt.Frame()
	if got := countLabel(locales.DownloadsMarkCached()); got != 0 {
		t.Errorf("Cached marks after ClearCache = %d, want 0", got)
	}
	if got := countLabel(locales.DownloadsMarkDone()); got != 2 {
		t.Errorf("Downloaded marks after ClearCache = %d, want 2", got)
	}
}

func TestCacheMarkColumnReservation(t *testing.T) {
	measureAfter := func(draw func(c *ui.Context)) float32 {
		t.Helper()
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Row(c).Gap(6).Children(func() {
				if draw != nil {
					draw(c)
				}
				ui.Text(c, "after")
			})
		}, 200, 40)
		tt.Frame()
		r, ok := tt.Find("after")
		if !ok {
			t.Fatal("missing sentinel text")
		}
		return r.X
	}

	baseline := measureAfter(nil)
	cached := testTrack("yt:ccccccccccc", "Risingson", "Massive Attack", "Mezzanine", media.SourceYouTube)
	uncached := testTrack("yt:ddddddddddd", "Inertia Creeps", "Massive Attack", "Mezzanine", media.SourceYouTube)

	// Without downloads, only cached rows take mark width.
	cacheOnly := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	snap := waitLocalCache(t, c, "cached track", func(s *stream.CacheSnapshot) bool {
		return s.Has("ccccccccccc")
	})
	cacheOnly.cacheSnap = snap

	if x := measureAfter(func(ctx *ui.Context) { cacheOnly.downloadMark(ctx, "m", uncached, false) }); x != baseline {
		t.Errorf("uncached row reserved width without downloads: after.X=%v, baseline=%v", x, baseline)
	}
	if x := measureAfter(func(ctx *ui.Context) { cacheOnly.downloadMark(ctx, "m", cached, false) }); x <= baseline {
		t.Errorf("cached row did not draw mark: after.X=%v, baseline=%v", x, baseline)
	}
	if x := measureAfter(func(ctx *ui.Context) {
		cacheOnly.downloadMarkWith(ctx, "m", uncached, false, offlineMarkOptions{reserve: true})
	}); x <= baseline {
		t.Errorf("reserved uncached row did not keep mark width: after.X=%v, baseline=%v", x, baseline)
	}

	// Columnar lists reserve room without downloads only when a row is cached.
	uncached2 := testTrack("yt:fffffffffff", "Exchange", "Massive Attack", "UncachedTwo", media.SourceYouTube)
	if cacheOnly.downloadMarkRoom("room-a", []media.Track{uncached, uncached2}, "", false) {
		t.Errorf("downloadMarkRoom returned true for all-uncached list")
	}
	if !cacheOnly.downloadMarkRoom("room-b", []media.Track{uncached, cached}, "", false) {
		t.Errorf("downloadMarkRoom returned false for list containing cached track")
	}
	albumCached := testTrack("yt:ccccccccccc", "Risingson", "Massive Attack", "AlbumCached", media.SourceYouTube)
	albumUncached := testTrack("yt:ddddddddddd", "Inertia Creeps", "Massive Attack", "AlbumUncached", media.SourceYouTube)
	albumPlain := testTrack("yt:fffffffffff", "Exchange", "Massive Attack", "AlbumPlain", media.SourceYouTube)
	measureAlbumX := func(key string, list []media.Track, label string) float32 {
		t.Helper()
		tt := ui.NewTester(func(ctx *ui.Context) {
			cacheOnly.trackList(ctx, key, list, trackListOptions{album: true})
		}, 900, 300)
		tt.Frame()
		tt.Frame()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing album text %q", label)
		}
		return r.X
	}
	xMixedCached := measureAlbumX("mix", []media.Track{albumCached, albumUncached}, "AlbumCached")
	xMixedUncached := measureAlbumX("mix", []media.Track{albumCached, albumUncached}, "AlbumUncached")
	xPlain := measureAlbumX("plain", []media.Track{albumUncached, albumPlain}, "AlbumPlain")
	if xMixedCached != xMixedUncached {
		t.Errorf("cache-only trackList album columns misaligned: cached.X=%v uncached.X=%v", xMixedCached, xMixedUncached)
	}
	if xPlain <= xMixedUncached {
		t.Errorf("all-uncached trackList reserved mark column: plain.X=%v mixed.X=%v", xPlain, xMixedUncached)
	}

	// With downloads, rows still reserve the column so icons stay aligned.
	dlDir := seedDownloads(t, keptTracks[0])
	withDL := newTestShellOf(t, func(o *app.Options) { o.DownloadsDir = dlDir })
	withDL.cacheSnap = snap

	xDone := measureAfter(func(ctx *ui.Context) { withDL.downloadMark(ctx, "m", keptTracks[0], false) })
	xCached := measureAfter(func(ctx *ui.Context) { withDL.downloadMark(ctx, "m", cached, false) })
	xUncached := measureAfter(func(ctx *ui.Context) { withDL.downloadMark(ctx, "m", uncached, false) })
	if xDone <= baseline || xCached != xDone || xUncached != xDone {
		t.Errorf("download column misaligned: baseline=%v done=%v cached=%v uncached=%v", baseline, xDone, xCached, xUncached)
	}
	if x := measureAfter(func(ctx *ui.Context) { withDL.downloadMarkInline(ctx, "m", uncached, false) }); x != baseline {
		t.Errorf("inline mark reserved width for uncached row: after.X=%v, baseline=%v", x, baseline)
	}
}

func TestCacheMarkNoWritingRingAndVariants(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)

	trF := testTrack("yt:fffffffffff", "Dissolved Girl", "Massive Attack", "Mezzanine", media.SourceYouTube)
	trE := testTrack("yt:eeeeeeeeeee", "Exchange", "Massive Attack", "Mezzanine", media.SourceYouTube)
	trG := testTrack("yt:ggggggggggg", "Black Milk", "Massive Attack", "Mezzanine", media.SourceYouTube)

	render := func(tr media.Track, inline bool) []string {
		tt := ui.NewTester(func(ctx *ui.Context) {
			if inline {
				s.downloadMarkInline(ctx, "mark", tr, false)
			} else {
				s.downloadMark(ctx, "mark", tr, false)
			}
		}, 120, 40)
		tt.Frame()
		return tt.Texts()
	}

	// An open capture shows no caching ring.
	cp := c.Begin(stream.SurroundKey("fffffffffff"), "audio/mp4", 4)
	if cp == nil {
		t.Fatal("Begin returned nil")
	}
	t.Cleanup(cp.Abort)
	s.cacheSnap = c.Snapshot()
	if texts := render(trF, false); len(texts) != 0 {
		t.Fatalf("at Begin: texts = %q, want empty", texts)
	}

	cp.Write([]byte("data"))
	cp.Commit()
	c.Put(stream.AudioKey("eeeeeeeeeee", "es-US"), "audio/webm", []byte("data"))
	c.Put(stream.AACKey("ggggggggggg"), "audio/mp4", []byte("data"))
	s.cacheSnap = waitLocalCache(t, c, "variants committed", func(snap *stream.CacheSnapshot) bool {
		return snap.Has(stream.SurroundKey("fffffffffff")) &&
			snap.Has(stream.AudioKey("eeeeeeeeeee", "es-US")) &&
			snap.Has(stream.AACKey("ggggggggggg"))
	})

	// Under default settings (original audio, surround off), none match.
	for _, tr := range []media.Track{trF, trE, trG} {
		if texts := render(tr, false); len(texts) != 0 {
			t.Errorf("default settings showed mark for variant-only %s: %q", tr.ID, texts)
		}
	}

	// Surround enabled matches .5.1 only.
	s.setPref(func(st *settings.Settings) { st.Surround = true })
	if texts := render(trF, false); len(texts) != 1 || texts[0] != locales.DownloadsMarkCached() {
		t.Errorf("surround enabled on .5.1: texts = %q, want [%q]", texts, locales.DownloadsMarkCached())
	}
	if texts := render(trE, false); len(texts) != 0 {
		t.Errorf("surround enabled on stereo .es-US: texts = %q, want empty", texts)
	}
	s.setPref(func(st *settings.Settings) { st.Surround = false })

	// Audio language es matches .es-US, while fr does not.
	s.setPref(func(st *settings.Settings) { st.AudioLanguage = "es" })
	if texts := render(trE, false); len(texts) != 1 || texts[0] != locales.DownloadsMarkCached() {
		t.Errorf("language es on .es-US: texts = %q, want [%q]", texts, locales.DownloadsMarkCached())
	}
	s.setPref(func(st *settings.Settings) { st.AudioLanguage = "fr" })
	if texts := render(trE, false); len(texts) != 0 {
		t.Errorf("language fr on .es-US: texts = %q, want empty", texts)
	}
	s.setPref(func(st *settings.Settings) { st.AudioLanguage = "" })

	// Player bar inline mark follows the actively playing source variant.
	s.setPlay(player.State{
		Queue:  []player.Item{{UID: "1", Track: trE}},
		Index:  0,
		Source: &player.Source{Mode: player.ModeStream, URL: "http://stream.localhost/yt/eeeeeeeeeee.es-US", Track: trE},
	})
	if texts := render(trE, true); len(texts) != 1 || texts[0] != locales.DownloadsMarkCached() {
		t.Errorf("inline active .es-US source: texts = %q, want [%q]", texts, locales.DownloadsMarkCached())
	}
}
