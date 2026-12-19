package app

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// fakeSongClips are the sources of songs' clips a test gives, as the
// plugins' host would.
type fakeSongClips []SongClipSource

func (f fakeSongClips) SongClipSources() []SongClipSource { return f }

func (f fakeSongClips) AlbumClipSources() []AlbumClipSource { return nil }

// fakeSongSource gives clip, or err, for every song, and counts what it
// was asked.
type fakeSongSource struct {
	key   string
	mu    sync.Mutex
	asked []string
	clip  SongClip
	err   error
}

func (f *fakeSongSource) Key() string { return f.key }

func (f *fakeSongSource) SongClip(_ context.Context, t media.Track) (SongClip, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, t.ID)
	return f.clip, f.err
}

func (f *fakeSongSource) asks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

// setSaver turns data saver on or off.
func setSaver(t *testing.T, a *App, on bool) {
	t.Helper()
	set := a.settings.Get()
	set.Quality = settings.QualityBest
	if on {
		set.Quality = settings.QualitySaver
	}
	if _, err := (&Preferences{a}).Set(set); err != nil {
		t.Fatal(err)
	}
}

// TestSongClip loops a song's own clip, from the first of the sources of
// songs' clips that has one, before its album's: fetched whole, kept, and
// asked of once, as a song a source has none for is.
func TestSongClip(t *testing.T) {
	albums := &fakeClips{}
	a, srv := clipApp(t, albums)
	albums.rs = []ClipRendition{{URL: srv.URL + "/album.mp4", Codec: "avc1", Width: 720}}
	none := &fakeSongSource{key: "nothing@1.0.0/clips", err: ErrNoClip}
	canvas := &fakeSongSource{key: "canvas@1.0.0/canvas", clip: SongClip{URL: srv.URL + "/song.mp4"}}
	a.SetSongClips(fakeSongClips{none, canvas})
	p := &Player{a}
	if got := p.ClipSources(); got != "nothing@1.0.0/clips\ncanvas@1.0.0/canvas" {
		t.Errorf("the sources are %q", got)
	}
	clip, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600})
	if err != nil {
		t.Fatal(err)
	}
	if !clip.Song || !clip.Loop || clip.MimeType != "video/mp4" || !strings.HasPrefix(clip.Src, schemeURL(streamScheme)+"moving-cover/") {
		t.Errorf("the clip is %+v", clip)
	}
	if file, ok := a.clips.Path(strings.TrimPrefix(clip.Src, schemeURL(streamScheme)+"moving-cover/")); !ok {
		t.Errorf("the store keeps no %s", file)
	}
	for range 2 {
		again, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600})
		if err != nil || again.Src != clip.Src {
			t.Errorf("again: %+v, %v", again, err)
		}
	}
	if none.asks() != 1 || canvas.asks() != 1 || albums.asks() != 0 {
		t.Errorf("asked %d, %d and the albums' %d times", none.asks(), canvas.asks(), albums.asks())
	}
	if canvas.asked[0] != clipTrack().ID {
		t.Errorf("asked for %q", canvas.asked)
	}

	// A song neither has a clip of plays its album's.
	canvas.err = ErrNoClip
	other := clipTrack()
	other.ID = "yt:clip0000002"
	album, err := p.MovingCover(context.Background(), other, CoverClipOptions{Px: 600})
	if err != nil || album.Song || album.Src == clip.Src {
		t.Errorf("a song of no clip: %+v, %v", album, err)
	}

	// Find the moving cover again asks the sources again.
	canvas.err = nil
	p.ForgetMovingCover(clipTrack())
	if _, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600}); err != nil || canvas.asks() != 3 || none.asks() != 3 {
		t.Errorf("found again: %v, asked %d and %d times", err, canvas.asks(), none.asks())
	}

	// An episode has no song's clip.
	episode := clipTrack()
	episode.ID = "yt:episode0001"
	episode.Episode = &media.Episode{Show: media.Ref{Name: "A show"}}
	p.MovingCover(context.Background(), episode, CoverClipOptions{Px: 600})
	if canvas.asks() != 3 {
		t.Errorf("an episode was asked for: %q", canvas.asked)
	}
}

// TestSongClipSettings asks no source of songs' clips while the settings
// don't let songs' clips show, nor once the plugins give none.
func TestSongClipSettings(t *testing.T) {
	a, srv := clipApp(t, nil)
	canvas := &fakeSongSource{key: "canvas@1.0.0/canvas", clip: SongClip{URL: srv.URL + "/song.mp4"}}
	p := &Player{a}
	if p.HasClips() {
		t.Error("clips before the plugins")
	}
	a.SetSongClips(fakeSongClips{canvas})
	if !p.HasClips() {
		t.Error("no clips with a plugin that gives them")
	}
	set := a.settings.Get()
	set.SongClips = false
	if _, err := (&Preferences{a}).Set(set); err != nil {
		t.Fatal(err)
	}
	if p.HasClips() || p.ClipSources() != "" {
		t.Errorf("songs' clips turned off, clips %v of %q", p.HasClips(), p.ClipSources())
	}
	if _, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || canvas.asks() != 0 {
		t.Errorf("songs' clips turned off: %v, %d asks", err, canvas.asks())
	}
	set.SongClips = true
	if _, err := (&Preferences{a}).Set(set); err != nil {
		t.Fatal(err)
	}
	a.SetSongClips(fakeSongClips(nil))
	if p.HasClips() {
		t.Error("clips once no plugin gives them")
	}
}

// TestSongClipFile copies a clip from a file of its source's own into
// the store, as of a plugin's folder.
func TestSongClipFile(t *testing.T) {
	a, _ := clipApp(t, nil)
	opened := 0
	mine := &fakeSongSource{key: "mine@1.0.0/mine", clip: SongClip{File: "clips/kites.webm", Mime: "video/webm",
		Open: func() (io.ReadCloser, error) { opened++; return io.NopCloser(strings.NewReader("webm of kites")), nil }}}
	a.SetSongClips(fakeSongClips{mine})
	p := &Player{a}
	clip, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600})
	if err != nil {
		t.Fatal(err)
	}
	if !clip.Song || clip.MimeType != "video/webm" || !strings.HasSuffix(clip.Src, ".webm") || opened != 1 {
		t.Errorf("the clip is %+v, opened %d times", clip, opened)
	}
	if u := (&System{a}).MovingCoverUsage(); u.Clips != 1 || u.Bytes != int64(len("webm of kites")) {
		t.Errorf("the store holds %+v", u)
	}
}

// TestSongClipFailed drops a kept song's clip that didn't play, and asks
// its source again, once: the same clip again is left out, and the song
// keeps its cover; a source that fails leaves the next to give one.
func TestSongClipFailed(t *testing.T) {
	a, srv := clipApp(t, nil)
	broken := &fakeSongSource{key: "broken@1.0.0/b", err: errors.New("Spotify changed its addresses")}
	canvas := &fakeSongSource{key: "canvas@1.0.0/canvas", clip: SongClip{URL: srv.URL + "/song.mp4"}}
	a.SetSongClips(fakeSongClips{broken, canvas})
	p := &Player{a}
	first, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600})
	if err != nil {
		t.Fatalf("past a source that fails: %v", err)
	}
	// The same clip again is left out: only the source that fails tells.
	if _, err := a.songClip(context.Background(), clipTrack(), CoverClipOptions{Px: 600, Failed: first.Src}); err == nil || !strings.Contains(err.Error(), "Spotify changed") {
		t.Errorf("the same clip again: %v", err)
	}
	if canvas.asks() != 2 || broken.asks() != 2 {
		t.Errorf("asked %d and %d times", canvas.asks(), broken.asks())
	}
	if u := (&System{a}).MovingCoverUsage(); u.Clips != 0 {
		t.Errorf("the clip that failed is kept: %+v", u)
	}
	// Another clip of it plays.
	canvas.clip.URL = srv.URL + "/song-again.mp4"
	again, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600})
	if err != nil || again.Src == first.Src {
		t.Errorf("another clip: %+v, %v", again, err)
	}
	// A host that doesn't give it keeps nothing.
	gone := clipTrack()
	gone.ID = "yt:clip0000003"
	canvas.clip.URL = srv.URL + "/gone.mp4"
	if _, err := a.songClip(context.Background(), gone, CoverClipOptions{Px: 600}); err == nil || errors.Is(err, ErrNoClip) {
		t.Errorf("a clip not found: %v", err)
	}
}

// TestSongClipSaver plays only the songs' clips kept with data saver on,
// and asks the sources of no other.
func TestSongClipSaver(t *testing.T) {
	a, srv := clipApp(t, nil)
	canvas := &fakeSongSource{key: "canvas@1.0.0/canvas", clip: SongClip{URL: srv.URL + "/song.mp4"}}
	a.SetSongClips(fakeSongClips{canvas})
	p := &Player{a}
	if _, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600}); err != nil {
		t.Fatal(err)
	}
	setSaver(t, a, true)
	if _, err := p.MovingCover(context.Background(), clipTrack(), CoverClipOptions{Px: 600}); err != nil {
		t.Errorf("a kept clip with data saver: %v", err)
	}
	other := clipTrack()
	other.ID = "yt:clip0000002"
	if _, err := p.MovingCover(context.Background(), other, CoverClipOptions{Px: 600}); !errors.Is(err, ErrNoClip) || canvas.asks() != 1 {
		t.Errorf("another with data saver: %v, %d asks", err, canvas.asks())
	}
	if _, ok := a.clips.Match(songClipKey(canvas, other)); ok {
		t.Error("data saver kept a miss")
	}
}
