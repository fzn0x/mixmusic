package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// raisedApp is an app whose yt-dlp finds another file of a song for each
// quality: of "s" at data saver, "n" at Normal, and "B" as the user's account.
type raisedApp struct {
	*App
	// runs counts yt-dlp's runs, but those of data saver, and begun them all.
	runs, begun atomic.Int32
	// hold is the quality whose runs wait until let is called, and later how
	// long after a run YouTube serves what it found: both set before any.
	hold  string
	let   func()
	later time.Duration
	// holdAudio has the other half of YouTube's audio wait for let too, asked
	// counted.
	holdAudio bool
	asked     atomic.Int32
	lost      atomic.Bool // the network
	refuses   atomic.Bool // YouTube, any audio
	aac       atomic.Bool // YouTube has "a" of a song in AAC, signed out
	// files are what YouTube gives, by "saver", "normal", "best" and "aac".
	files map[string][]byte
}

// halfWriter answers with the first half of what it's given, and with the other
// once wait returns.
type halfWriter struct {
	http.ResponseWriter
	wait func()
}

func (w halfWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b[:len(b)/2])
	if err != nil {
		return n, err
	}
	w.ResponseWriter.(http.Flusher).Flush()
	w.wait()
	m, err := w.ResponseWriter.Write(b[n:])
	return n + m, err
}

const raisedSong = "raisedaaaaa"

func newRaisedApp(t *testing.T, held stream.Quality, fn func(*settings.Settings)) *raisedApp {
	t.Helper()
	files := map[string][]byte{"saver": bytes.Repeat([]byte("s"), 4000), "normal": bytes.Repeat([]byte("n"), 5000), "best": bytes.Repeat([]byte("B"), 6000), "aac": bytes.Repeat([]byte("a"), 5500)}
	released := make(chan struct{})
	n := &raisedApp{let: sync.OnceFunc(func() { close(released) }), files: files}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.refuses.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if n.asked.Add(1); n.holdAudio {
			w = halfWriter{w, func() { <-released }}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(files[strings.TrimPrefix(r.URL.Path, "/")]))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(n.let)
	r := stream.NewResolver(nil, "")
	r.Session = func() []*http.Cookie {
		return []*http.Cookie{{Name: "LOGIN_INFO", Value: "made-up-login"}, {Name: "SAPISID", Value: "made-up-sapisid"}}
	}
	r.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		name, ext, codec := "normal", "webm", "opus"
		selector := args[slices.Index(args, "-f")+1]
		switch {
		case r.Quality() == stream.QualitySaver:
			name = "saver"
		case slices.Contains(args, "--cookies"):
			name, ext = "best", "m4a"
		case n.aac.Load() && strings.Index(selector, "mp4a.40.2") < strings.Index(selector, "opus"):
			name, ext, codec = "aac", "m4a", "mp4a.40.2"
		}
		n.begun.Add(1)
		if name != "saver" {
			n.runs.Add(1)
		}
		if name == n.hold {
			select {
			case <-released:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return fmt.Appendf(nil, `{"url": "%s/%s?expire=%d", "ext": "%s", "acodec": %q, "filesize": %d, "available_at": %d}`,
			srv.URL, name, time.Now().Add(6*time.Hour).Unix(), ext, codec, len(files[name]), time.Now().Add(n.later).Unix()), nil
	}
	dir := t.TempDir()
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{resolver: r, library: lib, cache: stream.NewCache(filepath.Join(dir, "audio"), 1<<30), matcher: match.New(nil, nil),
		proxy: stream.NewProxy(r), settings: testSettings(t, fn)}
	a.proxy.Cache, a.proxy.Upgrades, a.proxy.Closed = a.cache, a.playsBetter, a.songClosed
	a.opts.CacheDir, a.opts.Controls = dir, noControls
	a.openSung()
	a.online = online.New(func(context.Context) error {
		if n.lost.Load() {
			return context.DeadlineExceeded
		}
		return nil
	})
	a.opts.DataDir, a.opts.DownloadsDir = dir, filepath.Join(t.TempDir(), "downloads")
	a.artStore = artwork.NewStore(filepath.Join(dir, "artwork"), 1<<20)
	a.openDownloads("")
	saved := aheadGap
	aheadGap = 0
	t.Cleanup(func() {
		n.let()
		n.settled(t)
		a.downloads.Close()
		a.artStore.Close()
		// The proxy keeps a song, or drops it, after the engine has its last
		// byte: the folder went from under the file it renames.
		a.cache.SetLimit(0)
		eventually(t, "the end of the songs served", func() bool {
			left, _ := filepath.Glob(filepath.Join(a.cache.Folder(), ".mixcache-*"))
			return len(left) == 0
		})
		a.cache.Close()
		aheadGap = saved
	})
	n.App = a
	n.follow()
	if held != "" {
		n.keeps(raisedSong, files[string(held)], held)
	}
	return n
}

// keeps has the cache hold data as the audio of key, found in the quality q.
func (n *raisedApp) keeps(key string, data []byte, q stream.Quality) {
	c := n.cache.BeginIn(key, "audio/webm", int64(len(data)), q)
	c.Write(data)
	c.Commit()
}

// prepares readies the song, as the one that plays now or the next one.
func (n *raisedApp) prepares(t *testing.T, now bool) PlaybackSource {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if now {
		ctx = player.PlayingNow(ctx)
	}
	src, err := (&Player{n.App}).PrepareStream(ctx, ytTrack(raisedSong))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// follow has the streams follow the settings, as apply does.
func (n *raisedApp) follow() {
	s := n.settings.Get()
	n.resolver.SetAsAccount(s.AudioAsAccount)
	n.applyQuality(s)
	n.followQuality(s)
}

// choose changes the settings.
func (n *raisedApp) choose(t *testing.T, fn func(*settings.Settings)) {
	t.Helper()
	if err := n.settings.Update(func(s *settings.Settings) error { fn(s); return nil }); err != nil {
		t.Fatal(err)
	}
	n.follow()
}

// settled waits until nothing is fetched ahead.
func (n *raisedApp) settled(t *testing.T) {
	t.Helper()
	eventually(t, "the end of the fetches", func() bool {
		f := &n.keptOffline.ahead
		f.mu.Lock()
		defer f.mu.Unlock()
		return !f.running
	})
}

// hears has the song play, or wait paused, as the player tells, at each of at.
func (n *raisedApp) hears(playing bool, at ...time.Duration) {
	track := ytTrack(raisedSong)
	for _, pos := range at {
		playerServices{n.App}.Report(player.Now{Track: &track, Playing: playing, Position: pos})
	}
}

// tenSeconds are the positions the player tells as heardAfter of a song plays,
// from from on.
func tenSeconds(from time.Duration) (at []time.Duration) {
	for d := time.Duration(0); d <= heardAfter; d += time.Second {
		at = append(at, from+d)
	}
	return at
}

// waits counts the songs heard whose better audio is still to be fetched.
func (n *raisedApp) waits() int {
	f := &n.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.heard)
}

// opens has the engine open src, which plays until it's closed.
func (n *raisedApp) opens(t *testing.T, src PlaybackSource) audio.Source {
	t.Helper()
	r, err := n.openNative(context.Background(), src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// plays is the first letter of what the engine reads of src, all of it.
func (n *raisedApp) plays(t *testing.T, src PlaybackSource) string {
	t.Helper()
	r := n.opens(t, src)
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil || len(data) == 0 {
		t.Fatalf("the engine read %d bytes: %v", len(data), err)
	}
	return string(data[:1])
}

// betterWait has a song wait no longer than d for its better audio.
func betterWait(t *testing.T, d time.Duration) {
	was := surroundWait
	surroundWait = d
	t.Cleanup(func() { surroundWait = was })
}

func quality(q settings.Quality, asAccount bool) func(*settings.Settings) {
	return func(s *settings.Settings) {
		s.Quality, s.AudioAsAccount, s.Surround, s.SkipAI = q, asAccount, false, false
	}
}

// TestRaisedQualityIsHeard plays a song the cache keeps at data saver in the
// quality chosen since, which then takes the copy's place there (#1606).
func TestRaisedQualityIsHeard(t *testing.T) {
	n := newRaisedApp(t, stream.QualitySaver, quality(settings.QualityNormal, false))
	for _, now := range []bool{false, true} {
		if src := n.prepares(t, now); src.Cached || src.URL != streamURL(raisedSong) {
			t.Fatalf("it is prepared as %+v", src)
		}
	}
	src := n.prepares(t, false)
	now := playerSource(src)
	if info := infoOf(t, n.App, ytTrack(raisedSong), &now); info.File != nil || info.Stream == nil {
		t.Errorf("Track info tells of the file %+v and the stream %+v", info.File, info.Stream)
	}
	if got := n.plays(t, src); got != "n" {
		t.Errorf("it plays %q", got)
	}
	eventually(t, "the better copy", func() bool { return n.cache.QualityOf(raisedSong) == stream.QualityNormal })
	if src := n.prepares(t, false); !src.Cached {
		t.Errorf("the next play is prepared as %+v", src)
	}
	if n.hears(true, tenSeconds(0)...); n.runs.Load() != 1 || n.waits() != 0 {
		t.Errorf("yt-dlp ran %d times, and %d songs wait for their better audio", n.runs.Load(), n.waits())
	}
}

// TestBetterAudioOnceHeard starts a song asked to play now at once, from the
// lower copy or the stream found signed out, and keeps its better audio, found
// as the account, once the song was heard and plays no more.
func TestBetterAudioOnceHeard(t *testing.T) {
	for _, tt := range []struct {
		name string
		held stream.Quality
		// starts is what it plays, and later how long YouTube holds the
		// account's audio back, which was found before when found is set.
		starts        string
		cached, found bool
		later         time.Duration
	}{
		{name: "from the copy", held: stream.QualityNormal, starts: "n", cached: true},
		{name: "signed out", held: stream.QualitySaver, starts: "n"},
		{name: "from the copy, the better not served yet", held: stream.QualityNormal, starts: "n", cached: true, found: true, later: time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			betterWait(t, 10*time.Second)
			n := newRaisedApp(t, tt.held, quality(settings.QualityBest, true))
			if n.later = tt.later; tt.found {
				if _, err := n.resolver.Resolve(context.Background(), raisedSong); err != nil {
					t.Fatal(err)
				}
			} else {
				n.hold = "best"
			}
			src := n.prepares(t, true)
			if src.Cached != tt.cached {
				t.Fatalf("it is prepared as %+v", src)
			}
			if tt.cached && !tt.found && n.begun.Load() != 0 {
				t.Error("it waits for a search that can't find it better")
			}
			if tt.found {
				if _, copied := n.proxy.Copy(raisedSong); !copied {
					t.Error("it waits for YouTube to serve its better audio")
				}
				return
			}
			song := n.opens(t, src)
			if tt.cached {
				if _, err := io.ReadAll(song); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				n.hears(true, tenSeconds(0)...)
			}
			if n.waits() != 1 {
				t.Errorf("%d songs wait for their better audio", n.waits())
			}
			n.let()
			n.fetchAhead(nil) // the queue has no more
			n.settled(t)
			now := playerSource(src)
			if info := infoOf(t, n.App, ytTrack(raisedSong), &now); (info.File != nil) != tt.cached || n.cache.QualityOf(raisedSong) != tt.held {
				t.Errorf("while it plays, the cache holds %q, and Track info tells of the file %+v", n.cache.QualityOf(raisedSong), info.File)
			}
			if data, err := io.ReadAll(song); err != nil || !tt.cached && string(data[:1]) != tt.starts {
				t.Errorf("it plays %d bytes: %v", len(data), err)
			}
			song.Close()
			eventually(t, "the better copy", func() bool { return n.cache.QualityOf(raisedSong) == stream.QualityBest })
			n.settled(t)
			if got := (&Downloads{n.App}).Cached(); len(got) != 1 || n.waits() != 0 {
				t.Errorf("the cache lists %+v, and %d songs still wait", got, n.waits())
			}
			if src := n.prepares(t, true); !src.Cached || n.plays(t, src) != "B" {
				t.Errorf("the next play is prepared as %+v", src)
			}
		})
	}
	short := tenSeconds(time.Minute)[:10]
	for _, tt := range []struct {
		name  string
		hears func(*testing.T, *raisedApp)
		waits int
	}{
		{"from its middle", func(_ *testing.T, n *raisedApp) { n.hears(true, tenSeconds(time.Minute)...) }, 1},
		{"twice", func(t *testing.T, n *raisedApp) {
			n.hears(true, tenSeconds(0)...)
			n.prepares(t, true)
			n.hears(true, tenSeconds(0)...)
		}, 1},
		{"skipped", func(_ *testing.T, n *raisedApp) { n.hears(true, short...) }, 0},
		{"skipped after a seek", func(_ *testing.T, n *raisedApp) { n.hears(true, 0, time.Second, time.Minute, 61*time.Second) }, 0},
		{"paused", func(_ *testing.T, n *raisedApp) { n.hears(false, tenSeconds(0)...) }, 0},
		{"another", func(_ *testing.T, n *raisedApp) {
			other := ytTrack("raisedbbbbb")
			for _, pos := range tenSeconds(0) {
				playerServices{n.App}.Report(player.Now{Track: &other, Playing: true, Position: pos})
			}
		}, 0},
		{"while the song before is found", func(t *testing.T, n *raisedApp) {
			n.hears(true, 0)
			// What was asked for before is found only now.
			ctx := player.PlayingNow(context.Background())
			n.keeps("raisedbbbbb", []byte("low"), stream.QualityNormal)
			if _, err := (&Player{n.App}).PrepareStream(ctx, ytTrack("raisedbbbbb")); err != nil {
				t.Fatal(err)
			}
			n.hears(true, tenSeconds(0)...)
		}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := newRaisedApp(t, stream.QualityNormal, quality(settings.QualityBest, true))
			n.prepares(t, true)
			// It plays till the end, so that nothing is fetched meanwhile.
			song := n.opens(t, PlaybackSource{URL: streamURL(raisedSong)})
			defer song.Close()
			if tt.hears(t, n); n.waits() != tt.waits {
				t.Errorf("%d songs wait for their better audio", n.waits())
			}
		})
	}
}

// TestBetterAudioThatDidNotCome plays the copy of a song whose better stream
// YouTube then refuses, and fetches that audio once the song was heard and plays
// no more.
func TestBetterAudioThatDidNotCome(t *testing.T) {
	n := newRaisedApp(t, stream.QualitySaver, quality(settings.QualityNormal, false))
	src := n.prepares(t, true)
	if src.Cached {
		t.Fatalf("it is prepared as %+v", src)
	}
	n.refuses.Store(true)
	song := n.opens(t, src)
	defer song.Close()
	if data, err := io.ReadAll(song); err != nil || string(data[:1]) != "s" {
		t.Fatalf("it plays %d bytes: %v", len(data), err)
	}
	n.refuses.Store(false)
	if n.hears(true, tenSeconds(0)...); n.waits() != 1 {
		t.Errorf("%d songs wait for their better audio", n.waits())
	}
	song.Close()
	eventually(t, "the better copy", func() bool { return n.cache.QualityOf(raisedSong) == stream.QualityNormal })
}

// TestBetterAudioThatStillComes fetches nothing more for a song that plays in
// its better audio, which the cache holds only once it came whole.
func TestBetterAudioThatStillComes(t *testing.T) {
	n := newRaisedApp(t, stream.QualitySaver, quality(settings.QualityNormal, false))
	n.holdAudio = true
	song := n.opens(t, n.prepares(t, true))
	defer song.Close()
	if n.hears(true, tenSeconds(0)...); n.waits() != 0 || n.cache.QualityOf(raisedSong) != stream.QualitySaver {
		t.Errorf("%d songs wait for their better audio, and the cache holds %q", n.waits(), n.cache.QualityOf(raisedSong))
	}
}

// TestSongTwiceInARow plays a song that comes after itself from its lower copy
// again while that plays, so that it isn't replaced meanwhile, and in its better
// audio again when it plays in that.
func TestSongTwiceInARow(t *testing.T) {
	for _, copied := range []bool{true, false} {
		t.Run(fmt.Sprintf("from the copy %v", copied), func(t *testing.T) {
			n := newRaisedApp(t, stream.QualitySaver, quality(settings.QualityNormal, false))
			// The better audio takes the copy's place once it came whole.
			n.holdAudio = true
			first := PlaybackSource{URL: streamURL(raisedSong)}
			if !copied {
				first = n.prepares(t, false)
			}
			song := n.opens(t, first)
			defer song.Close()
			start := make([]byte, 1)
			if _, err := io.ReadFull(song, start); err != nil || (start[0] == 's') != copied {
				t.Fatalf("it starts with %q: %v", start, err)
			}
			if src := n.prepares(t, false); src.Cached != copied {
				t.Errorf("after itself, it is prepared as %+v", src)
			}
			if n.runs.Load() > 1 {
				t.Errorf("yt-dlp ran %d times", n.runs.Load())
			}
		})
	}
}

// TestLowerCopyPlays plays the copy of a lower quality the cache keeps where
// the better audio isn't to be had: over a metered connection, without the
// network, on a cast device, while YouTube is slow, or where a lower one was
// chosen.
func TestLowerCopyPlays(t *testing.T) {
	normal := quality(settings.QualityNormal, false)
	for _, tt := range []struct {
		name   string
		held   stream.Quality
		set    func(*settings.Settings)
		turn   func(*testing.T, *raisedApp)
		starts string
		runs   int32
	}{
		{name: "metered", held: stream.QualitySaver, set: normal, turn: func(_ *testing.T, n *raisedApp) { n.setMetered(true) }, starts: "s"},
		{name: "offline", held: stream.QualitySaver, set: normal, turn: func(t *testing.T, n *raisedApp) {
			n.lost.Store(true)
			n.online.Check(context.Background())
			eventually(t, "being offline", n.offline)
		}, starts: "s"},
		{name: "on a cast device", held: stream.QualitySaver, set: normal, turn: func(_ *testing.T, n *raisedApp) { n.cast.remote.Store(true) }, starts: "s"},
		{name: "slow", held: stream.QualitySaver, set: normal, turn: func(_ *testing.T, n *raisedApp) { n.hold = "normal" }, starts: "s", runs: 1},
		{name: "Normal, signed out", held: stream.QualityNormal, set: quality(settings.QualityBest, false), starts: "n"},
		{name: "lowered", held: stream.QualityNormal, set: quality(settings.QualitySaver, false), starts: "n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			betterWait(t, 30*time.Millisecond)
			n := newRaisedApp(t, tt.held, tt.set)
			if tt.turn != nil {
				tt.turn(t, n)
			}
			for _, now := range []bool{false, true} {
				src := n.prepares(t, now)
				if got := n.plays(t, src); got != tt.starts || !playerSource(src).Cached {
					t.Errorf("prepared as %+v, it plays %q", src, got)
				}
			}
			if runs := n.runs.Load(); runs != tt.runs {
				t.Errorf("yt-dlp ran %d times", runs)
			}
		})
	}
	t.Run("cast as better audio plays", func(t *testing.T) {
		n := newRaisedApp(t, stream.QualityNormal, quality(settings.QualityBest, true))
		if src := n.prepares(t, false); src.Cached {
			t.Fatalf("it is prepared as %+v", src)
		}
		n.cast.remote.Store(true)
		// The better audio is in MP4.
		if got := n.castContentType(raisedSong, false); got != "audio/webm" {
			t.Errorf("the device is told %q", got)
		}
		rec := httptest.NewRecorder()
		n.proxy.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, stream.Path(raisedSong), nil))
		if got := rec.Header().Get("Content-Type"); got != "audio/webm" {
			t.Errorf("the device gets %q", got)
		}
	})
}

// TestLowerCopyInTheLanguage keeps playing a dub the cache holds at a lower
// quality, when the search for its better audio finds the original alone.
func TestLowerCopyInTheLanguage(t *testing.T) {
	n := newRaisedApp(t, "", func(s *settings.Settings) {
		quality(settings.QualityNormal, false)(s)
		s.AudioLanguage = "es"
	})
	dub := stream.AudioKey(raisedSong, "es")
	n.keeps(dub, []byte("spanish"), stream.QualitySaver)
	for range 2 { // the second once the original is known
		if src := n.prepares(t, false); src.URL != streamIn(dub, stream.QualitySaver, "audio/webm") || !src.Cached || n.plays(t, src) != "s" {
			t.Errorf("it is prepared as %+v", src)
		}
	}
	n.fetchAhead([]media.Track{ytTrack(raisedSong)})
	n.settled(t)
	if n.cache.Has(raisedSong) || n.cache.QualityOf(dub) != stream.QualitySaver {
		t.Errorf("the cache holds the original: %v, and the dub in %q", n.cache.Has(raisedSong), n.cache.QualityOf(dub))
	}
	eventually(t, "the cache's list", func() bool { return n.cache.Snapshot().Has(dub) })
	if key, _ := n.trackCacheKeys(ytTrack(raisedSong), nil, n.cache.Snapshot(), n.settings.Get()); key != dub {
		t.Errorf("the lists look for %q", key)
	}
}

// TestFetchAheadLeavesACopyThatPlays drops the better audio fetched ahead of a
// song whose lower copy may not go any more, as its stream is found or later.
func TestFetchAheadLeavesACopyThatPlays(t *testing.T) {
	for _, tt := range []struct {
		name  string
		turn  func(*testing.T, *raisedApp)
		holds stream.Quality
	}{
		{"nothing", func(*testing.T, *raisedApp) {}, stream.QualityNormal},
		{"it plays", func(t *testing.T, n *raisedApp) {
			song := n.opens(t, PlaybackSource{URL: streamURL(raisedSong)})
			t.Cleanup(func() { song.Close() })
		}, stream.QualitySaver},
		{"casting", func(_ *testing.T, n *raisedApp) { n.cast.remote.Store(true) }, stream.QualitySaver},
		{"metered", func(_ *testing.T, n *raisedApp) { n.setMetered(true) }, stream.QualitySaver},
	} {
		for _, found := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, found %v", tt.name, found), func(t *testing.T) {
				n := newRaisedApp(t, stream.QualitySaver, quality(settings.QualityNormal, false))
				under := &n.runs
				if n.holdAudio = found; found {
					under = &n.asked
				} else {
					n.hold = "normal"
				}
				n.fetchAhead([]media.Track{ytTrack(raisedSong)})
				eventually(t, "the fetch", func() bool { return under.Load() > 0 })
				tt.turn(t, n)
				n.let()
				n.settled(t)
				if got := n.cache.QualityOf(raisedSong); got != tt.holds {
					t.Errorf("the cache holds %q", got)
				}
			})
		}
	}
}

// TestQualityRaisedDuringAFetch fetches a song again whose fetch ahead, under
// way as the quality was raised, was in the one before.
func TestQualityRaisedDuringAFetch(t *testing.T) {
	n := newRaisedApp(t, "", quality(settings.QualitySaver, false))
	n.hold = "saver"
	n.fetchAhead([]media.Track{ytTrack(raisedSong)})
	eventually(t, "the fetch", func() bool { return n.begun.Load() > 0 })
	n.choose(t, quality(settings.QualityNormal, false))
	n.let()
	eventually(t, "the better copy", func() bool { return n.cache.QualityOf(raisedSong) == stream.QualityNormal })
}

// TestFetchAheadFollowsTheQuality fetches the songs ahead again once a better
// quality is chosen, and leaves them as they are once a lower one is.
func TestFetchAheadFollowsTheQuality(t *testing.T) {
	n := newRaisedApp(t, "", quality(settings.QualitySaver, false))
	tracks := []media.Track{ytTrack("raisedbbbbb"), ytTrack("raisedccccc")}
	all := func(q stream.Quality) func() bool {
		return func() bool {
			return n.cache.QualityOf("raisedbbbbb") == q && n.cache.QualityOf("raisedccccc") == q
		}
	}
	n.fetchAhead(tracks)
	eventually(t, "the songs at data saver", all(stream.QualitySaver))
	n.choose(t, quality(settings.QualityNormal, false))
	eventually(t, "the songs at Normal", all(stream.QualityNormal))
	n.settled(t)
	runs := n.runs.Load()
	n.choose(t, quality(settings.QualitySaver, false))
	n.choose(t, quality(settings.QualityNormal, false))
	n.settled(t)
	if !all(stream.QualityNormal)() || n.runs.Load() != runs {
		t.Errorf("after a lower quality and back, yt-dlp ran %d times, not %d", n.runs.Load(), runs)
	}
	if _, count := n.cache.Usage(); count != 2 {
		t.Errorf("the cache tells of %d songs", count)
	}
}
