package player

import (
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// hearingServices hear how long each play sounded, as the app does.
type hearingServices struct {
	*fakeServices
	mu    *sync.Mutex
	plays *[]heardCall
}

// heardCall is what the player told: a play counted, or the time of one.
type heardCall struct {
	id      string
	counted bool
	heard   time.Duration
}

func (s hearingServices) RecordPlayHeard(t media.Track, heard time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*s.plays = append(*s.plays, heardCall{t.ID, true, heard})
}

func (s hearingServices) Heard(t media.Track, heard time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*s.plays = append(*s.plays, heardCall{t.ID, false, heard})
}

// heardHarness is a harness whose player hears on a clock the test moves,
// and keeps what it told.
type heardHarness struct {
	*harness
	mu    sync.Mutex
	calls []heardCall
	now   time.Time
}

func newHeardHarness(t *testing.T, setup ...func(*fakeServices)) *heardHarness {
	t.Helper()
	hh := &heardHarness{now: time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)}
	hh.harness = newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		return hearingServices{f, &hh.mu, &hh.calls}
	}, setup...)
	hh.on(func(p *Player) {
		p.clock = func() time.Time {
			hh.mu.Lock()
			defer hh.mu.Unlock()
			return hh.now
		}
	})
	return hh
}

// tick moves the clock on by d, and has the stream tell the position at.
func (hh *heardHarness) tick(d, at time.Duration) {
	hh.mu.Lock()
	hh.now = hh.now.Add(d)
	hh.mu.Unlock()
	hh.p.Time(at, 4*time.Minute)
	hh.on(func(*Player) {})
}

// told returns what the player told, once n things.
func (hh *heardHarness) told(n int) []heardCall {
	hh.t.Helper()
	hh.wait("the app told", func(*Player) bool {
		hh.mu.Lock()
		defer hh.mu.Unlock()
		return len(hh.calls) >= n
	})
	hh.mu.Lock()
	defer hh.mu.Unlock()
	return append([]heardCall(nil), hh.calls...)
}

// TestHeardTime adds up the time a play sounded on the clock, in steps of
// at most 8 seconds, through a stall, a pause and a seek, tells it so far
// as the play counts, and in all as the next track replaces it.
func TestHeardTime(t *testing.T) {
	hh := newHeardHarness(t)
	hh.p.PlayTracks(tracks("a", "b"), 0)
	hh.wait("a playing", playing("a"))
	hh.tick(0, time.Second)
	hh.tick(time.Second, 2*time.Second)    // 1 s
	hh.tick(20*time.Second, 3*time.Second) // a stall the stream didn't tell: 8 s
	hh.p.Pause()
	hh.wait("a paused", func(p *Player) bool { return !p.s.Playing })
	hh.tick(time.Hour, 3*time.Second) // paused: nothing
	hh.p.Play()
	hh.wait("a playing again", playing("a"))
	hh.tick(time.Second, 4*time.Second)           // the first step after the pause: nothing
	hh.tick(time.Second, 5*time.Second)           // 1 s
	hh.tick(500*time.Millisecond, 40*time.Second) // a seek: the half second it took, and the play counts
	got := hh.told(1)
	if want := (heardCall{"yt:a", true, 10500 * time.Millisecond}); got[0] != want {
		t.Fatalf("as it counted, told %+v, want %+v", got[0], want)
	}
	// Twice the speed: the clock's time counts, not the track's.
	hh.tick(2*time.Second, 44*time.Second)
	hh.next()
	got = hh.told(2)
	if want := (heardCall{"yt:a", false, 12500 * time.Millisecond}); got[1] != want {
		t.Errorf("as b replaced it, told %+v, want %+v", got[1], want)
	}
}

// TestHeardTimeOfUncountedPlay tells nothing of a track skipped before it
// counted, and the time of the last track as the queue ends on it.
func TestHeardTimeOfUncountedPlay(t *testing.T) {
	hh := newHeardHarness(t)
	hh.p.PlayTracks(tracks("a", "b"), 0)
	hh.wait("a playing", playing("a"))
	hh.tick(0, time.Second)
	hh.tick(5*time.Second, 6*time.Second)
	hh.next()
	hh.tick(0, 0)
	hh.tick(time.Second, 35*time.Second) // counts at once, as after a seek
	got := hh.told(1)
	if want := (heardCall{"yt:b", true, time.Second}); got[0] != want {
		t.Fatalf("told %+v, want %+v first", got, want)
	}
	hh.tick(3*time.Second, 38*time.Second)
	hh.p.Ended()
	got = hh.told(2)
	if want := (heardCall{"yt:b", false, 4 * time.Second}); len(got) != 2 || got[1] != want {
		t.Errorf("as the queue ended, told %+v, want %+v last", got, want)
	}
}

// TestHeardTimeAtQuit tells the time of the play under way as MixMusic
// quits, without the player's goroutine.
func TestHeardTimeAtQuit(t *testing.T) {
	hh := newHeardHarness(t)
	hh.p.PlayTracks(tracks("a"), 0)
	hh.wait("a playing", playing("a"))
	hh.tick(0, 30*time.Second)
	hh.tick(7*time.Second, 37*time.Second)
	hh.told(1)
	hh.p.Flush()
	got := hh.told(2)
	if want := (heardCall{"yt:a", false, 7 * time.Second}); got[1] != want {
		t.Errorf("at quit, told %+v, want %+v", got[1], want)
	}
}

// TestHeardTimeCrossfade counts a crossfade's overlap once: for the track
// faded into, which is current from the fade's start.
func TestHeardTimeCrossfade(t *testing.T) {
	hh := newHeardHarness(t, func(f *fakeServices) { f.settings.Crossfade = 5 })
	hh.p.PlayTracks(tracks("a", "b"), 0)
	hh.wait("a playing", playing("a"))
	hh.tick(0, 30*time.Second)
	hh.tick(5*time.Second, 35*time.Second)
	hh.tick(time.Second, 236*time.Second) // into the fade's 5 s
	hh.wait("b faded into", func(p *Player) bool { cur, _ := p.s.Current(); return cur.Track.ID == "yt:b" })
	hh.tick(3*time.Second, 3*time.Second)
	hh.tick(time.Second, 4*time.Second)
	got := hh.told(2)
	if want := (heardCall{"yt:a", false, 6 * time.Second}); got[1] != want {
		t.Errorf("as b faded in, told %+v, want %+v", got[1], want)
	}
}
