package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// fakeAlbumClips are the plugins' sources of both kinds of clips a test
// gives, as the plugins' host would.
type fakeAlbumClips struct {
	songs  []SongClipSource
	albums []AlbumClipSource
}

func (f fakeAlbumClips) SongClipSources() []SongClipSource   { return f.songs }
func (f fakeAlbumClips) AlbumClipSources() []AlbumClipSource { return f.albums }

// fakeAlbumSource gives rs, or err, for every album, and counts what it
// was asked.
type fakeAlbumSource struct {
	key   string
	mu    sync.Mutex
	asked []ClipQuery
	rs    []ClipRendition
	err   error
}

func (f *fakeAlbumSource) Key() string { return f.key }

func (f *fakeAlbumSource) AlbumClips(_ context.Context, q ClipQuery) ([]ClipRendition, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, q)
	return f.rs, f.err
}

func (f *fakeAlbumSource) asks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

// showClips turns moving covers and plugins' clips on or off.
func showClips(t *testing.T, a *App, on bool) {
	t.Helper()
	set := a.settings.Get()
	set.MovingCovers, set.SongClips = on, on
	if _, err := (&Preferences{a}).Set(set); err != nil {
		t.Fatal(err)
	}
}

// TestAlbumClip loops an album's clip a plugin gives: asked of the album
// of the track, with its title, artists, album and length, the rendition
// fetched whole and kept, asked once of an album, again once forgotten,
// and a source that has none leaves the next to answer.
func TestAlbumClip(t *testing.T) {
	a, srv := clipApp(t, nil)
	none := &fakeAlbumSource{key: "none@1.0.0/a", err: ErrNoClip}
	loops := &fakeAlbumSource{key: "loops@1.0.0/a", rs: []ClipRendition{
		{URL: srv.URL + "/wide.mp4", Codec: "avc1", Width: 1080, Bitrate: 2_000_000},
		{URL: srv.URL + "/narrow.mp4", Codec: "avc1", Width: 480, Bitrate: 800_000},
	}}
	showClips(t, a, true)
	p := &Player{a}
	if p.HasClips() {
		t.Error("clips before the plugins")
	}
	a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{none, loops}})
	if !p.HasClips() || p.ClipSources() != "album:none@1.0.0/a\nalbum:loops@1.0.0/a" {
		t.Errorf("clips %v of %q", p.HasClips(), p.ClipSources())
	}
	ctx := context.Background()
	clip, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 400})
	if err != nil {
		t.Fatal(err)
	}
	if clip.Song || !clip.Loop || clip.MimeType != "video/mp4" || !strings.HasPrefix(clip.Src, schemeURL(streamScheme)+"moving-cover/") {
		t.Errorf("the clip is %+v", clip)
	}
	if _, ok := a.clips.Path(strings.TrimPrefix(clip.Src, schemeURL(streamScheme)+"moving-cover/")); !ok {
		t.Error("the store keeps no file of it")
	}
	if got := loops.asked[0]; got.Title != "Kites" || got.Album != "Paper" || got.Length.Seconds() != 211 || len(got.Artists) != 1 || got.Artists[0] != "Ada  Field" {
		t.Errorf("asked %+v", got)
	}
	for range 2 {
		if again, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 400}); err != nil || again.Src != clip.Src {
			t.Errorf("again: %+v, %v", again, err)
		}
	}
	if none.asks() != 1 || loops.asks() != 1 {
		t.Errorf("asked %d and %d times", none.asks(), loops.asks())
	}
	p.ForgetMovingCover(clipTrack())
	if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 400}); err != nil || none.asks() != 2 || loops.asks() != 2 {
		t.Errorf("found again: %v, asked %d and %d times", err, none.asks(), loops.asks())
	}

	// A clip that didn't play is asked again, of another rendition, once.
	again, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 400, Failed: clip.Src})
	if err != nil || again.Src == clip.Src {
		t.Errorf("after a failure: %+v, %v", again, err)
	}

	// An episode has no album's clip.
	episode := clipTrack()
	episode.ID = "yt:episode0001"
	episode.Episode = &media.Episode{Show: media.Ref{Name: "A show"}}
	asked := loops.asks()
	if _, err := p.MovingCover(ctx, episode, CoverClipOptions{Px: 400}); !errors.Is(err, ErrNoClip) || loops.asks() != asked {
		t.Errorf("an episode: %v, %d asks more", err, loops.asks()-asked)
	}
}

// TestAlbumClipOff asks no plugin while moving covers or plugins' clips
// are off, nor with data saver on, and a clip that failed to come leaves
// the next source to answer.
func TestAlbumClipOff(t *testing.T) {
	a, srv := clipApp(t, nil)
	down := &fakeAlbumSource{key: "down@1.0.0/a", err: errors.New("its service is down")}
	loops := &fakeAlbumSource{key: "loops@1.0.0/a", rs: []ClipRendition{{URL: srv.URL + "/loop.mp4", Codec: "avc1", Width: 720}}}
	a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{down, loops}})
	p := &Player{a}
	ctx := context.Background()

	showClips(t, a, false)
	if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || p.HasClips() || down.asks()+loops.asks() != 0 {
		t.Errorf("moving covers off: %v, clips %v, %d asks", err, p.HasClips(), down.asks()+loops.asks())
	}
	set := a.settings.Get()
	set.MovingCovers, set.SongClips = true, false
	if _, err := (&Preferences{a}).Set(set); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || down.asks()+loops.asks() != 0 {
		t.Errorf("plugins' clips off: %v, %d asks", err, down.asks()+loops.asks())
	}

	showClips(t, a, true)
	setSaver(t, a, true)
	if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || down.asks()+loops.asks() != 0 {
		t.Errorf("data saver: %v, %d asks", err, down.asks()+loops.asks())
	}
	setSaver(t, a, false)
	if clip, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); err != nil || clip.Src == "" || down.asks() != 1 {
		t.Errorf("a source that failed leaves the next: %+v, %v, %d asks", clip, err, down.asks())
	}

	// A source that fails alone tells why, and the cover stays.
	a2, _ := clipApp(t, nil)
	showClips(t, a2, true)
	a2.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{down}})
	if _, err := (&Player{a2}).MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); err == nil || errors.Is(err, ErrNoClip) {
		t.Errorf("a failing source: %v", err)
	}
}

// TestAlbumClipsKeptWithMovingCoversOff keeps offering the store of clips
// while moving covers are off, and asks no plugin.
func TestAlbumClipsKeptWithMovingCoversOff(t *testing.T) {
	a, srv := clipApp(t, nil)
	loops := &fakeAlbumSource{key: "loops@1.0.0/a", rs: []ClipRendition{{URL: srv.URL + "/loop.mp4", Codec: "avc1", Width: 720}}}
	a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{loops}})
	set := a.settings.Get()
	set.MovingCovers, set.SongClips = false, true
	if _, err := (&Preferences{a}).Set(set); err != nil {
		t.Fatal(err)
	}
	p := &Player{a}
	if !p.HasClips() {
		t.Error("the store of clips isn't offered with moving covers off")
	}
	if _, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || loops.asks() != 0 {
		t.Errorf("moving covers off: %v, %d asks", err, loops.asks())
	}
}

// hitCounter serves a clip at /loop.mp4 and counts its requests, and
// answers /gone with 404 and /big with a clip over the limit's length.
func hitCounter(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/gone":
			http.NotFound(w, r)
		case "/busy":
			http.Error(w, "busy", http.StatusTooManyRequests)
		case "/down":
			http.Error(w, "down", http.StatusServiceUnavailable)
		case "/redirect":
			http.Redirect(w, r, "http://"+r.Host+"/loop.mp4", http.StatusFound)
		default:
			w.Write([]byte("clip of " + r.URL.Path))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// TestAlbumClipFailureIsTheAlbums keeps that an album's clip didn't play,
// or came not, for the album: no other song of it asks the plugin or
// downloads the clip again.
func TestAlbumClipFailureIsTheAlbums(t *testing.T) {
	ctx := context.Background()
	other := clipTrack()
	other.ID, other.Title = "yt:clip0000002", "Paper planes"

	t.Run("the clip that didn't play, asked once more", func(t *testing.T) {
		a, _ := clipApp(t, nil)
		srv, hits := hitCounter(t)
		src := &fakeAlbumSource{key: "hevc@1.0.0/a", rs: []ClipRendition{{URL: srv.URL + "/loop.mp4", Codec: "hvc1", Width: 720}}}
		showClips(t, a, true)
		a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
		p := &Player{a}
		clip, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600})
		if err != nil || hits.Load() != 1 {
			t.Fatalf("first: %v, %d hits", err, hits.Load())
		}
		// The page couldn't play it: its only rendition is tried, and the album has none.
		if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600, Failed: clip.Src}); !errors.Is(err, ErrNoClip) {
			t.Fatalf("after a failure: %v", err)
		}
		asks, got := src.asks(), hits.Load()
		if _, err := p.MovingCover(ctx, other, CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || src.asks() != asks || hits.Load() != got {
			t.Errorf("another song of the album: %v, %d asks, %d hits more", err, src.asks()-asks, hits.Load()-got)
		}
		// Find the moving cover again asks anew.
		p.ForgetMovingCover(other)
		if _, err := p.MovingCover(ctx, other, CoverClipOptions{Px: 600}); err != nil || src.asks() != asks+1 {
			t.Errorf("found again: %v, %d asks", err, src.asks()-asks)
		}
	})

	t.Run("a clip the page couldn't play twice", func(t *testing.T) {
		a, _ := clipApp(t, nil)
		srv, hits := hitCounter(t)
		src := &fakeAlbumSource{key: "loops@1.0.0/a", rs: []ClipRendition{
			{URL: srv.URL + "/one.mp4", Codec: "avc1", Width: 720}, {URL: srv.URL + "/two.mp4", Codec: "avc1", Width: 1080}}}
		showClips(t, a, true)
		a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
		p := &Player{a}
		first, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600})
		if err != nil {
			t.Fatal(err)
		}
		second, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600, Failed: first.Src})
		if err != nil || second.Src == first.Src {
			t.Fatalf("the other rendition: %+v, %v", second, err)
		}
		p.BreakMovingCover(clipTrack(), second.Src)
		asks, got := src.asks(), hits.Load()
		if _, err := p.MovingCover(ctx, other, CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || src.asks() != asks || hits.Load() != got {
			t.Errorf("another song of the album: %v, %d asks, %d hits more", err, src.asks()-asks, hits.Load()-got)
		}
	})

	t.Run("a clip its host refuses", func(t *testing.T) {
		a, _ := clipApp(t, nil)
		srv, hits := hitCounter(t)
		src := &fakeAlbumSource{key: "gone@1.0.0/a", rs: []ClipRendition{{URL: srv.URL + "/gone", Codec: "avc1", Width: 720}}}
		showClips(t, a, true)
		a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
		p := &Player{a}
		if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) {
			t.Fatalf("a missing clip: %v", err)
		}
		got := hits.Load()
		if _, err := p.MovingCover(ctx, other, CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || hits.Load() != got || src.asks() != 1 {
			t.Errorf("another song of the album: %v, %d hits more, %d asks", err, hits.Load()-got, src.asks())
		}
	})

	t.Run("a host that is busy or down isn't the album having none", func(t *testing.T) {
		for _, path := range []string{"/busy", "/down"} {
			a, _ := clipApp(t, nil)
			srv, hits := hitCounter(t)
			src := &fakeAlbumSource{key: "busy@1.0.0/a", rs: []ClipRendition{{URL: srv.URL + path, Codec: "avc1", Width: 720}}}
			showClips(t, a, true)
			a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
			p := &Player{a}
			if _, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); err == nil || errors.Is(err, ErrNoClip) {
				t.Fatalf("%s: %v", path, err)
			}
			got := hits.Load()
			if _, err := p.MovingCover(ctx, other, CoverClipOptions{Px: 600}); err == nil || errors.Is(err, ErrNoClip) || hits.Load() != got+1 || src.asks() != 2 {
				t.Errorf("%s, the next song of the album: %v, %d hits more, %d asks", path, err, hits.Load()-got, src.asks())
			}
		}
	})

	t.Run("a rendition that is gone leaves the next", func(t *testing.T) {
		a, _ := clipApp(t, nil)
		srv, hits := hitCounter(t)
		src := &fakeAlbumSource{key: "stale@1.0.0/a", rs: []ClipRendition{
			{URL: srv.URL + "/gone", Codec: "avc1", Width: 720}, {URL: srv.URL + "/loop.mp4", Codec: "avc1", Width: 1080}}}
		showClips(t, a, true)
		a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
		p := &Player{a}
		clip, err := p.MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600})
		if err != nil || hits.Load() != 2 || src.asks() != 1 {
			t.Fatalf("the album's clip: %v, %d hits, %d asks", err, hits.Load(), src.asks())
		}
		if again, err := p.MovingCover(ctx, other, CoverClipOptions{Px: 600}); err != nil || again.Src != clip.Src || hits.Load() != 2 {
			t.Errorf("another song of the album: %+v, %v, %d hits", again, err, hits.Load())
		}
	})

	t.Run("a redirect to an address that isn't https", func(t *testing.T) {
		a, _ := clipApp(t, nil)
		srv, _ := hitCounter(t)
		src := &fakeAlbumSource{key: "loops@1.0.0/a", rs: []ClipRendition{{URL: srv.URL + "/redirect", Codec: "avc1", Width: 720}}}
		showClips(t, a, true)
		a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
		if _, err := (&Player{a}).MovingCover(ctx, clipTrack(), CoverClipOptions{Px: 600}); err == nil || !strings.Contains(err.Error(), "isn't https") {
			t.Errorf("a redirect to http: %v", err)
		}
	})
}

// slowAlbumSource answers once released, and counts what it was asked.
type slowAlbumSource struct {
	fakeAlbumSource
	release chan struct{}
	started chan struct{}
}

func (f *slowAlbumSource) AlbumClips(ctx context.Context, q ClipQuery) ([]ClipRendition, error) {
	select {
	case f.started <- struct{}{}:
	default:
	}
	select {
	case <-f.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return f.fakeAlbumSource.AlbumClips(ctx, q)
}

// TestAlbumClipAskedOnce asks a plugin once of the album whose songs come
// at once, and downloads its clip once.
func TestAlbumClipAskedOnce(t *testing.T) {
	a, _ := clipApp(t, nil)
	srv, hits := hitCounter(t)
	src := &slowAlbumSource{release: make(chan struct{}), started: make(chan struct{}, 1)}
	src.key = "loops@1.0.0/a"
	src.rs = []ClipRendition{{URL: srv.URL + "/loop.mp4", Codec: "avc1", Width: 720}}
	showClips(t, a, true)
	a.SetSongClips(fakeAlbumClips{albums: []AlbumClipSource{src}})
	p := &Player{a}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	other := clipTrack()
	other.ID = "yt:clip0000002"
	var wg sync.WaitGroup
	results := make([]string, 2)
	for i, tr := range []media.Track{clipTrack(), other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := p.MovingCover(ctx, tr, CoverClipOptions{Px: 600})
			if err != nil {
				results[i] = err.Error()
				return
			}
			results[i] = c.Src
		}()
		if i == 0 {
			<-src.started
		}
	}
	// The second waits behind the first until the source is released.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		a.clipFlight.mu.Lock()
		n := a.clipFlight.waiting
		a.clipFlight.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second song never waited for the first's ask")
		}
	}
	close(src.release)
	wg.Wait()
	if results[0] == "" || results[0] != results[1] || src.asks() != 1 || hits.Load() != 1 {
		t.Errorf("results %q, %d asks, %d hits", results, src.asks(), hits.Load())
	}
}
