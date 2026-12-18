package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/stream"
)

func waitAppCache(t *testing.T, sys *System, desc string, want func(*stream.CacheSnapshot) bool) *stream.CacheSnapshot {
	t.Helper()
	if s := sys.CacheSnapshot(); want(s) {
		return s
	}
	ch := make(chan struct{}, 1)
	stop := sys.WatchCache(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	defer stop()
	deadline := time.After(5 * time.Second)
	for {
		if s := sys.CacheSnapshot(); want(s) {
			return s
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for app cache snapshot: %s", desc)
		}
	}
}

func waitDownloads(t *testing.T, dl *downloads.Manager, desc string, want func(*downloads.Snapshot) bool) *downloads.Snapshot {
	t.Helper()
	if s := dl.Snapshot(); want(s) {
		return s
	}
	ch := make(chan struct{}, 1)
	stop := dl.Watch(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	defer stop()
	deadline := time.After(5 * time.Second)
	for {
		if s := dl.Snapshot(); want(s) {
			return s
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for downloads snapshot: %s", desc)
		}
	}
}

func TestCacheSnapshotSyncsWithMergedPromotion(t *testing.T) {
	audio, err := os.ReadFile(filepath.Join("..", "..", "webm", "testdata", "stereo-cues-front.webm"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a, err := New(Options{
		DataDir:      filepath.Join(dir, "data"),
		CacheDir:     filepath.Join(dir, "cache"),
		DownloadsDir: filepath.Join(dir, "downloads"),
		Builtin:      builtin.FS,
		Version:      "test",
		ProblemWait:  -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)

	sys := &System{a}
	prefs := &Preferences{a}

	s := prefs.Get()
	s.CacheWithDownloads = true
	s.CacheSizeMB = settings.UnlimitedCache
	if _, err := prefs.Set(s); err != nil {
		t.Fatal(err)
	}

	const vid = "eeeeeeeeeee"
	cp := a.cache.Begin(vid, "audio/webm", int64(len(audio)))
	if cp == nil {
		t.Fatal("Begin returned nil")
	}
	if sys.CacheSnapshot().Has(vid) {
		t.Fatal("uncommitted track should not appear in CacheSnapshot")
	}
	if _, err := cp.Write(audio); err != nil {
		t.Fatal(err)
	}
	cp.Commit()
	waitAppCache(t, sys, "committed track", func(s *stream.CacheSnapshot) bool {
		return s.Has(vid)
	})

	// Promote the cached file in place into Downloads.
	tr := media.Track{ID: "yt:" + vid, Title: "Cached Song", Source: media.SourceYouTube}
	if n := a.downloads.Add([]media.Track{tr}, "saver"); n != 1 {
		t.Fatalf("Add = %d, want 1", n)
	}
	a.downloads.Start()
	waitDownloads(t, a.downloads, "download promoted", func(s *downloads.Snapshot) bool {
		return s.State(tr.ID).Kind == downloads.Done
	})
	waitAppCache(t, sys, "promoted track removed", func(s *stream.CacheSnapshot) bool {
		return !s.Has(vid)
	})
}

type steppedFetcher struct {
	audio   []byte
	started chan struct{}
	tick    chan int64
	finish  chan struct{}
}

func (f *steppedFetcher) Download(ctx context.Context, _ string, resume func(stream.Stream) (int64, error), w io.Writer, progress func(done, size int64)) (stream.Stream, error) {
	st := stream.Stream{URL: "https://example.com/a?itag=251&lmt=1", MimeType: "audio/webm", Size: int64(len(f.audio))}
	from, err := resume(st)
	if err != nil {
		return st, err
	}
	close(f.started)
	for {
		select {
		case <-ctx.Done():
			return st, ctx.Err()
		case n := <-f.tick:
			progress(n, st.Size)
		case <-f.finish:
			_, err = w.Write(f.audio[from:])
			return st, err
		}
	}
}

func TestOpenDownloadsWatcherLifecycleAndProgress(t *testing.T) {
	audio, err := os.ReadFile(filepath.Join("..", "..", "webm", "testdata", "stereo-cues-front.webm"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a, err := New(Options{
		DataDir:      filepath.Join(dir, "data"),
		CacheDir:     filepath.Join(dir, "cache"),
		DownloadsDir: filepath.Join(dir, "downloads-1"),
		Builtin:      builtin.FS,
		Version:      "test",
		ProblemWait:  -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)

	prefs := &Preferences{a}
	sys := &System{a}
	s := prefs.Get()
	s.CacheWithDownloads = true
	s.CacheSizeMB = settings.UnlimitedCache
	if _, err := prefs.Set(s); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(a.cache.Folder(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cache.Folder(), "zzzzzzzzzzz.webm"), audio, 0o644); err != nil {
		t.Fatal(err)
	}

	var (
		scans   atomic.Int32
		gateMu  sync.Mutex
		entered chan struct{}
		release chan struct{}
	)
	scanCh := make(chan int32, 32)
	a.cache.SetProtected(func(_, name string) bool {
		if name == "zzzzzzzzzzz.webm" {
			n := scans.Add(1)
			select {
			case scanCh <- n:
			default:
			}
			gateMu.Lock()
			en, rel := entered, release
			entered, release = nil, nil
			gateMu.Unlock()
			if en != nil {
				en <- struct{}{}
				<-rel
			}
		}
		return false
	})
	waitScanAtLeast := func(want int32) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for scans.Load() < want {
			select {
			case <-scanCh:
			case <-deadline:
				t.Fatalf("timed out waiting for scan count >= %d (got %d)", want, scans.Load())
			}
		}
	}
	// flushCache guarantees every in-flight cache scan has finished before
	// returning. Writing marker and invalidating while a scan is paused after
	// os.ReadDir forces runScan to loop into one final scan that publishes
	// marker and exits with no pending scan left behind.
	flushCache := func(marker string) {
		t.Helper()
		en := make(chan struct{}, 1)
		rel := make(chan struct{})
		gateMu.Lock()
		entered, release = en, rel
		gateMu.Unlock()
		a.cache.Invalidate()
		select {
		case <-en:
		case <-time.After(5 * time.Second):
			gateMu.Lock()
			entered, release = nil, nil
			gateMu.Unlock()
			close(rel)
			t.Fatalf("timed out waiting for scan before flushing %s", marker)
		}
		if err := os.WriteFile(filepath.Join(a.cache.Folder(), marker+".webm"), audio, 0o644); err != nil {
			close(rel)
			t.Fatal(err)
		}
		a.cache.Invalidate()
		close(rel)
		waitAppCache(t, sys, "flush "+marker, func(s *stream.CacheSnapshot) bool {
			return s.Has(marker)
		})
		for {
			select {
			case <-scanCh:
			default:
				return
			}
		}
	}

	_ = sys.CacheSnapshot()
	waitScanAtLeast(1)

	// Reopening downloads cancels the previous manager's watcher.
	dl1 := a.downloads
	t.Cleanup(dl1.Close)
	a.openDownloads(filepath.Join(dir, "downloads-2"))
	dl2 := a.downloads
	t.Cleanup(dl2.Close)
	// Drain the cold-start scan and any invalidation queued by dl1's startup
	// SetMetered calls before openDownloads detached dl1's watcher.
	flushCache("mmmarker000")

	before := scans.Load()
	dl1Seen := make(chan struct{}, 1)
	stop1 := dl1.Watch(func() {
		if dl1.Snapshot().Status().Paused {
			select {
			case dl1Seen <- struct{}{}:
			default:
			}
		}
	})
	defer stop1()
	dl1.SetPaused(true)
	select {
	case <-dl1Seen:
	case <-time.After(5 * time.Second):
		t.Fatal("dl1 observer did not fire")
	}
	stop1()
	if scans.Load() != before {
		t.Fatalf("cancelled dl1 watcher triggered cache scan: %d -> %d", before, scans.Load())
	}

	// Give the new manager a structural change to verify it still invalidates.
	dl2.SetPaused(true)
	waitScanAtLeast(before + 1)

	// Progress ticks leave Snapshot().Version() unchanged and do not invalidate.
	f := &steppedFetcher{
		audio:   audio,
		started: make(chan struct{}),
		tick:    make(chan int64),
		finish:  make(chan struct{}),
	}
	dl3 := downloads.Open(filepath.Join(dir, "downloads-3"), downloads.Options{Fetcher: f, Cache: a.cache})
	t.Cleanup(dl3.Close)
	tr := ytTrack("ddddddddddd")
	dl3.Add([]media.Track{tr}, "best")
	dl3.Start()
	select {
	case <-f.started:
	case <-time.After(5 * time.Second):
		t.Fatal("download did not start")
	}
	// Attach once running so initial Add/pick/resume version bumps are already
	// in lastVersion, then drain dl2's scan before sending progress ticks.
	verBefore := dl3.Snapshot().Version()
	a.watchDownloads(dl3)
	flushCache("mmmarker001")
	beforeProgress := scans.Load()

	sendTick := func(n int64, want float64, desc string) {
		t.Helper()
		notified := make(chan struct{}, 1)
		stop := dl3.Watch(func() {
			if dl3.Snapshot().State(tr.ID).Progress >= want {
				select {
				case notified <- struct{}{}:
				default:
				}
			}
		})
		defer stop()
		f.tick <- n
		select {
		case <-notified:
		case <-time.After(5 * time.Second):
			t.Fatalf("progress tick did not notify dl3 watchers: %s", desc)
		}
	}
	sendTick(10, float64(10)/float64(len(audio))-1e-9, "first tick")
	sendTick(int64(len(audio)/2), 0.45, "second tick")
	if dl3.Snapshot().Version() != verBefore {
		t.Fatalf("progress tick changed downloads Version: %d -> %d", verBefore, dl3.Snapshot().Version())
	}
	// Wait briefly to confirm no async scan was scheduled by either tick.
	select {
	case n := <-scanCh:
		t.Fatalf("progress tick triggered cache scan: %d -> %d", beforeProgress, n)
	case <-time.After(100 * time.Millisecond):
	}

	// Completing the download bumps Version() and triggers invalidation.
	close(f.finish)
	waitDownloads(t, dl3, "dl3 done", func(s *downloads.Snapshot) bool {
		return s.State(tr.ID).Kind == downloads.Done
	})
	waitScanAtLeast(beforeProgress + 1)

	// stopDownloadsWatch stops further invalidations on dl3.
	a.stopDownloadsWatch()
	flushCache("mmmarker002")
	dl3Paused := make(chan struct{}, 1)
	stop3 := dl3.Watch(func() {
		if dl3.Snapshot().Status().Paused {
			select {
			case dl3Paused <- struct{}{}:
			default:
			}
		}
	})
	defer stop3()
	dl3.SetPaused(true)
	select {
	case <-dl3Paused:
	case <-time.After(5 * time.Second):
		t.Fatal("dl3 pause did not notify")
	}
	select {
	case n := <-scanCh:
		t.Fatalf("stopped watcher triggered cache scan: %d", n)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestTrackCacheKeysVariants(t *testing.T) {
	dir := t.TempDir()
	a, err := New(Options{
		DataDir:      filepath.Join(dir, "data"),
		CacheDir:     filepath.Join(dir, "cache"),
		DownloadsDir: filepath.Join(dir, "downloads"),
		Builtin:      builtin.FS,
		Version:      "test",
		ProblemWait:  -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)

	sys := &System{a}
	cacheDir := a.cache.Folder()
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"aaaaaaaaaaa.es-US.webm",
		"aaaaaaaaaaa.5.1.m4a",
		"aaaaaaaaaaa.aac.m4a",
		"bbbbbbbbbbb.webm",
	} {
		if err := os.WriteFile(filepath.Join(cacheDir, name), []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.cache.Invalidate()
	snap := waitAppCache(t, sys, "seeded variants", func(s *stream.CacheSnapshot) bool {
		return s.Has("bbbbbbbbbbb")
	})

	trA := ytTrack("aaaaaaaaaaa")
	trB := ytTrack("bbbbbbbbbbb")
	base := settings.Default()

	cases := []struct {
		name       string
		track      media.Track
		now        *player.Source
		set        settings.Settings
		wantAudio  string
		wantCache  string
		wantCached bool
	}{
		{"default misses variant-only", trA, nil, base, "aaaaaaaaaaa", "aaaaaaaaaaa", false},
		{"default hits stereo original", trB, nil, base, "bbbbbbbbbbb", "bbbbbbbbbbb", true},
		{"surround hits 5.1", trA, nil, func() settings.Settings { s := base; s.Surround = true; return s }(), "aaaaaaaaaaa", "aaaaaaaaaaa.5.1", true},
		{"surround misses stereo-only", trB, nil, func() settings.Settings { s := base; s.Surround = true; return s }(), "bbbbbbbbbbb", "bbbbbbbbbbb.5.1", false},
		{"language es hits es-US", trA, nil, func() settings.Settings { s := base; s.AudioLanguage = "es"; return s }(), "aaaaaaaaaaa.es-US", "aaaaaaaaaaa.es-US", true},
		{"language es misses original-only", trB, nil, func() settings.Settings { s := base; s.AudioLanguage = "es"; return s }(), "bbbbbbbbbbb.es", "bbbbbbbbbbb.es", false},
		{"language fr misses es-US", trA, nil, func() settings.Settings { s := base; s.AudioLanguage = "fr"; return s }(), "aaaaaaaaaaa.fr", "aaaaaaaaaaa.fr", false},
		{"active dubbed source", trA, &player.Source{Mode: player.ModeStream, URL: streamURL("aaaaaaaaaaa.es-US"), Track: trA}, base, "aaaaaaaaaaa.es-US", "aaaaaaaaaaa.es-US", true},
		{"active surround without SurroundURL checks stereo", trB, &player.Source{Mode: player.ModeStream, URL: streamURL("bbbbbbbbbbb"), Track: trB}, func() settings.Settings { s := base; s.Surround = true; return s }(), "bbbbbbbbbbb", "bbbbbbbbbbb", true},
		{"active surround with SurroundURL checks 5.1", trB, &player.Source{Mode: player.ModeStream, URL: streamURL("bbbbbbbbbbb"), SurroundURL: surroundStreamURL("bbbbbbbbbbb"), Track: trB}, func() settings.Settings { s := base; s.Surround = true; return s }(), "bbbbbbbbbbb", "bbbbbbbbbbb.5.1", false},
		{"active signed-out ignored", trB, &player.Source{Mode: player.ModeStream, URL: signedOutURL("bbbbbbbbbbb"), Track: trB}, base, "", "", false},
		{"active live ignored", trB, &player.Source{Mode: player.ModeStream, URL: streamURL("bbbbbbbbbbb"), Track: trB, Live: true}, base, "", "", false},
		{"active connect ignored", trB, &player.Source{Mode: player.ModeConnect, Track: trB}, base, "", "", false},
		{"active spotify SDK ignored", trB, &player.Source{Mode: player.ModeSpotify, Track: trB}, base, "", "", false},
		{"local file ignored", media.Track{ID: "file:1", Source: media.SourceFile}, nil, base, "", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotA, gotC := sys.TrackCacheKeys(tc.track, tc.now, snap, tc.set)
			if gotA != tc.wantAudio || gotC != tc.wantCache || snap.Has(gotC) != tc.wantCached {
				t.Errorf("TrackCacheKeys = (%q, %q) cached=%v; want (%q, %q) cached=%v",
					gotA, gotC, snap.Has(gotC), tc.wantAudio, tc.wantCache, tc.wantCached)
			}
		})
	}
}

// TestMatchesVersion counts the matches learned: a new one moves it, and
// TrackCacheKeys then reads the recording matched; a System with no app
// says 0.
func TestMatchesVersion(t *testing.T) {
	if v := (*System)(nil).MatchesVersion(); v != 0 {
		t.Errorf("no System: version %d, want 0", v)
	}
	dir := t.TempDir()
	a, err := New(Options{
		DataDir:     filepath.Join(dir, "data"),
		CacheDir:    filepath.Join(dir, "cache"),
		Builtin:     builtin.FS,
		Version:     "test",
		ProblemWait: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	sys := &System{a}

	sp := media.Track{ID: "spotify:one", Source: media.SourceSpotify, Title: "One"}
	before := sys.MatchesVersion()
	if _, key := sys.TrackCacheKeys(sp, nil, nil, settings.Settings{}); key != "" {
		t.Fatalf("an unmatched track has the cache key %q", key)
	}
	if err := a.matcher.Known.Set(map[string]media.Track{sp.ID: {ID: "yt:ccccccccccc", Source: media.SourceYouTube}}); err != nil {
		t.Fatal(err)
	}
	if after := sys.MatchesVersion(); after == before {
		t.Errorf("a match learned left the version at %d", after)
	}
	if _, key := sys.TrackCacheKeys(sp, nil, nil, settings.Settings{}); key != "ccccccccccc" {
		t.Errorf("the matched track has the cache key %q, want ccccccccccc", key)
	}
}

// TestSourcesVersion counts what TrackCacheKeys reads of the music server
// and of plugins: a sign-in and a sign-out, a plugin's source as it comes
// and goes, and a stream it found each move it; a System with no app says
// 0.
func TestSourcesVersion(t *testing.T) {
	if v := (*System)(nil).SourcesVersion(); v != 0 {
		t.Errorf("no System: version %d, want 0", v)
	}
	a := newQuietApp(t, nil)
	sys := &System{a}
	moved := func(what string, do func()) {
		t.Helper()
		before := sys.SourcesVersion()
		do()
		if after := sys.SourcesVersion(); after == before {
			t.Errorf("%s left the version at %d", what, after)
		}
	}
	moved("a sign-in to the server", func() {
		a.startServer(serverCredentials{Server: "http://127.0.0.1:1", User: "alice", Password: "sesame"})
	})
	moved("a sign-out", func() {
		if _, err := (&Accounts{a}).ServerLogout(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
	var remove func()
	moved("a plugin's source coming", func() { remove = a.AddMusicSource(archiveSource(nil, nil)) })
	moved("a stream found", func() {
		a.musicPlugins.keep(media.Track{ID: archiveID("one"), Source: archive}, "one", sources.Stream{}, true)
	})
	moved("a plugin's source going", func() { remove() })
}
