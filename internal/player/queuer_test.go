package player

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// queuingStream is a fake cast device that queues the next entries: it
// keeps what it was told of them.
type queuingStream struct {
	*castStream
	qmu  sync.Mutex
	told []string
}

func newQueuingStream(h *harness) *queuingStream { return &queuingStream{castStream: newCastStream(h)} }

func (s *queuingStream) Queue(current string, ahead []Ahead) {
	ids := make([]string, len(ahead))
	for i, a := range ahead {
		ids[i] = strings.TrimPrefix(a.Track.ID, "yt:")
	}
	s.qmu.Lock()
	s.told = append(s.told, current+"|"+strings.Join(ids, ","))
	s.qmu.Unlock()
}

// last returns the tracks of the entries after the current one it was
// last told of.
func (s *queuingStream) last() string {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	if len(s.told) == 0 {
		return ""
	}
	_, ahead, _ := strings.Cut(s.told[len(s.told)-1], "|")
	return ahead
}

func (s *queuingStream) times() int {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	return len(s.told)
}

func (h *harness) waitQueued(s *queuingStream, want string) {
	h.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); s.last() != want; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			h.t.Fatalf("queued %q, want %q", s.last(), want)
		}
	}
}

// TestQueuerTold tells a stream that queues the entries the queue moves on
// to after the current one, as they change: past those it passes over,
// round it on repeat all, the current one on repeat one, and shuffled.
func TestQueuerTold(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.settings.SkipDisliked = true
		f.disliked = map[string]bool{"yt:d": true}
	})
	h.p.PlayTracks(tracks("a", "b", "c", "d", "e"), 0)
	h.wait("a playing", playing("a"))
	s := newQueuingStream(h)
	s.silence("a")
	h.p.SetOutput(Output{Stream: s})
	h.waitQueued(s, "b,c,e")
	told := s.times()

	// What changes nothing that comes next tells nothing.
	h.p.Seek(time.Minute)
	h.p.SetVolume(0.4)
	h.on(func(*Player) {})
	if s.times() != told {
		t.Errorf("told again of the same: %q", s.told)
	}

	h.p.RemoveAt(2)
	h.waitQueued(s, "b,e")
	h.p.SetRepeat(RepeatAll)
	h.waitQueued(s, "b,e,a")
	h.p.SetRepeat(RepeatOne)
	h.waitQueued(s, "a,a,a")
	h.p.SetRepeat(RepeatOff)
	h.p.SetShuffle(true)
	h.wait("shuffled", func(p *Player) bool { return p.s.Shuffle })
	var want []string
	h.on(func(p *Player) {
		for _, it := range p.s.Queue[p.s.Index+1:] {
			if it.Skip == "" {
				want = append(want, strings.TrimPrefix(it.Track.ID, "yt:"))
			}
		}
	})
	h.waitQueued(s, strings.Join(want, ","))
}

// TestQueuerFollows hears a device that went on by itself: the player
// moves on to the next entry, as at the end of a track, and tells what
// comes after it.
func TestQueuerFollows(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	s := newQueuingStream(h)
	h.p.SetOutput(Output{Stream: s})
	h.wait("a on the device", playing("a"))
	h.waitQueued(s, "b,c")
	h.p.Ended()
	h.wait("b on the device", playing("b"))
	h.waitQueued(s, "c")
	if got := s.cued(); !slices.Equal(got, []string{"yt:a", "yt:b"}) {
		t.Errorf("cued %q", got)
	}
	// At the end of the queue, the stream hears the player stayed.
	told := s.times()
	h.p.Ended()
	h.p.Ended()
	h.wait("the queue's end", func(p *Player) bool { return !p.s.Playing && p.atEnd })
	if s.times() < told+2 {
		t.Errorf("not told again as the queue ended: %q", s.told)
	}
}

// TestQueuerStops stops the entries after the current one before one a
// Spotify device plays, and where the sleep timer stops the music.
func TestQueuerStops(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.SpotifyPlayback = settings.SpotifyPlaybackConnect })
	h.p.PlayTracks(append(tracks("a", "b", "c", "d"), spotifyTrack("s"), track("e")), 0)
	h.wait("a playing", playing("a"))
	s := newQueuingStream(h)
	h.p.SetOutput(Output{Stream: s})
	h.waitQueued(s, "b,c,d")
	h.p.StartSleep(SleepTimer{Mode: SleepTracks, N: 2})
	h.waitQueued(s, "b")
	h.p.StartSleep(SleepTimer{Mode: SleepTracks, N: 1})
	h.waitQueued(s, "")
}

// TestQueuerStopsAtLive stops the entries after the current one before one
// prepared as a live stream.
func TestQueuerStopsAtLive(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.prepare = func(t media.Track) (Source, error) {
			src := streamOf(t)
			src.Live = t.ID == "yt:c"
			return src, nil
		}
	})
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 1)
	h.wait("b playing", playing("b"))
	s := newQueuingStream(h)
	h.p.SetOutput(Output{Stream: s})
	h.wait("b on the device", playing("b"))
	h.waitQueued(s, "c,d")
	h.p.Time(2*time.Second, 200*time.Second)
	h.waitQueued(s, "")
}

// TestQueuerEpisodes hands an episode on from where the user left it, at
// the speed of podcasts.
func TestQueuerEpisodes(t *testing.T) {
	h := newResumeHarness(t, map[string]time.Duration{"yt:ep": 90 * time.Second},
		func(f *fakeServices) { f.settings.PodcastSpeed = 1.5 })
	h.p.PlayTracks([]media.Track{track("a"), episodeTrack("ep")}, 0)
	h.wait("a playing", playing("a"))
	got := make(chan []Ahead, 10)
	h.p.SetOutput(Output{Stream: aheadRecorder{newCastStream(h), got}})
	for deadline := time.After(5 * time.Second); ; {
		select {
		case ahead := <-got:
			if len(ahead) == 1 && ahead[0].Start == 90*time.Second && ahead[0].Speed == 1.5 {
				return
			}
		case <-deadline:
			t.Fatal("the episode wasn't handed on from where it was left")
		}
	}
}

// aheadRecorder is a stream that queues, which sends what it's told.
type aheadRecorder struct {
	*castStream
	got chan []Ahead
}

func (r aheadRecorder) Queue(_ string, ahead []Ahead) { r.got <- ahead }
