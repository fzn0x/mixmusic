package player

import (
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
)

// albumStream is the fake stream, which keeps whether each URL it loaded,
// preloaded or crossfaded into was cued to play at its album's loudness,
// as told last.
type albumStream struct {
	*fakeStream
	mu    sync.Mutex
	album map[string]bool
}

func (s *albumStream) keep(url string, cue audio.Cue) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.album[url] = cue.Album
}

func (s *albumStream) Load(url string, cue audio.Cue) error {
	s.keep(url, cue)
	return s.fakeStream.Load(url, cue)
}

func (s *albumStream) Preload(url string, cue audio.Cue) {
	s.keep(url, cue)
	s.fakeStream.Preload(url, cue)
}

func (s *albumStream) Crossfade(url string, d time.Duration, cue audio.Cue) error {
	s.keep(url, cue)
	return s.fakeStream.Crossfade(url, d, cue)
}

// cued returns whether url was cued at its album's loudness, and whether
// it was cued at all.
func (s *albumStream) cued(url string) (album, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	album, ok = s.album[url]
	return album, ok
}

// newAlbumHarness is newHarness of a player whose stream keeps its cues'
// album.
func newAlbumHarness(t *testing.T, setup ...func(*fakeServices)) (*harness, *albumStream) {
	t.Helper()
	h := &harness{t: t, svc: newServices(), stream: &fakeStream{}, device: &fakeDevice{}}
	for _, fn := range setup {
		fn(h.svc)
	}
	s := &albumStream{fakeStream: h.stream, album: map[string]bool{}}
	h.p = New(h.svc, s, h.device, Saved{})
	h.stream.p = h.p
	t.Cleanup(h.p.Close)
	return h, s
}

// TestAlbumLoudness cues the songs of an album played in order at their
// album's loudness, as they load, as they're preloaded to follow, and as
// they're crossfaded into, and not a song played alone, nor any while the
// settings don't keep albums' dynamics.
func TestAlbumLoudness(t *testing.T) {
	queue := []media.Track{
		albumTrack("a1", "yt:MPREb_1", 1, 0), albumTrack("a2", "yt:MPREb_1", 2, 0),
		track("x", "Mira Holt"),
		albumTrack("b5", "yt:MPREb_2", 5, 0), albumTrack("a3", "yt:MPREb_1", 3, 0),
	}
	for _, c := range []struct {
		name      string
		crossfade float64
		keep      bool
	}{
		{"following", 0, true},
		{"crossfading", 5, true},
		{"off", 0, false},
	} {
		h, s := newAlbumHarness(t, func(f *fakeServices) {
			f.settings.Crossfade, f.settings.CrossfadeExact = int(c.crossfade), c.crossfade
			f.settings.LoudnessAlbums = c.keep
			// Kept gapless, the album's songs follow without a crossfade.
			f.settings.GaplessAlbums = c.crossfade == 0
		})
		h.p.PlayTracks(queue, 0)
		h.wait("a1 playing", playing("a1"))
		if album, _ := s.cued("url:yt:a1"); album != c.keep {
			t.Errorf("%s: a1, followed by a2 of its album, at its album's loudness: %v", c.name, album)
		}
		h.p.Time(prefetchAfter+time.Second, 200*time.Second)
		h.wait("a2 preloaded", func(*Player) bool { return h.stream.has("preload url:yt:a2") })
		if album, _ := s.cued("url:yt:a2"); album != c.keep {
			t.Errorf("%s: a2 preloaded at its album's loudness: %v", c.name, album)
		}
		if c.crossfade > 0 {
			h.p.Time(196*time.Second, 200*time.Second)
			h.wait("a2 crossfaded into", func(*Player) bool { return h.stream.has("crossfade url:yt:a2 5s") })
			if album, _ := s.cued("url:yt:a2"); album != c.keep {
				t.Errorf("%s: a2 crossfaded into at its album's loudness: %v", c.name, album)
			}
		}
		// A song alone, and a song of an album between others, take their
		// own.
		for i, id := range []string{"x", "b5", "a3"} {
			h.p.PlayTracks(queue, 2+i)
			h.wait(id+" playing", playing(id))
			if album, ok := s.cued("url:yt:" + id); !ok || album {
				t.Errorf("%s: %s, alone, at its album's loudness: %v, %v", c.name, id, album, ok)
			}
		}
	}
}
