package player

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/volume"
)

// fakeHearing is the services' reading of other apps' sound: the test tells
// the player what it hears, as the app's reading would.
type fakeHearing struct {
	*fakeServices
	mu      sync.Mutex
	fn      func(Heard)
	starts  int
	stops   int
	notHere bool
	err     error
	first   *Heard
}

func (f *fakeHearing) WatchOtherSound(fn func(Heard)) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	f.fn = fn
	f.starts++
	if f.first != nil {
		go fn(*f.first)
	}
	return func() {
		f.mu.Lock()
		f.stops++
		f.fn = nil
		f.mu.Unlock()
	}, nil
}

func (f *fakeHearing) PlaysHere(State) bool { return !f.notHere }

// hear tells the player what other apps play.
func (f *fakeHearing) hear(h Heard) {
	f.mu.Lock()
	fn := f.fn
	f.mu.Unlock()
	if fn != nil {
		fn(h)
	}
}

func (f *fakeHearing) watching() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fn != nil
}

// quickOther shortens the times of giving way: a second of sound is 40 ms,
// and 3 seconds of quiet 120 ms.
func quickOther(t *testing.T) {
	t.Helper()
	l, q, f, s, d := otherLoudFor, otherQuietFor, otherFade, otherStep, otherDeviceStep
	otherLoudFor, otherQuietFor, otherFade, otherStep, otherDeviceStep = 40*time.Millisecond, 120*time.Millisecond, 40*time.Millisecond, 5*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { otherLoudFor, otherQuietFor, otherFade, otherStep, otherDeviceStep = l, q, f, s, d })
}

// otherHarness plays a, b and c with the settings as set, and a reading.
func otherHarness(t *testing.T, set func(*settings.OtherApps), setup ...func(*fakeHearing)) (*harness, *fakeHearing) {
	t.Helper()
	quickOther(t)
	var fh *fakeHearing
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		fh = &fakeHearing{fakeServices: f}
		for _, fn := range setup {
			fn(fh)
		}
		return fh
	}, func(f *fakeServices) {
		f.settings.OtherApps = settings.OtherApps{Pause: true, Action: settings.OtherAppsPause}
		if set != nil {
			set(&f.settings.OtherApps)
		}
	})
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	eventually(t, "the reading", fh.watching)
	if fh.first == nil {
		// The first reading, as the app's tells it, of silence.
		fh.hear(Heard{})
	}
	return h, fh
}

func (h *harness) paused() bool {
	var ok bool
	h.on(func(p *Player) { ok = !p.s.Playing })
	return ok
}

// TestOtherPausesAfterASecond pauses after the sound lasted, not for a
// ding, tells why, and plays again after the quiet with the switch on.
func TestOtherPausesAfterASecond(t *testing.T) {
	h, f := otherHarness(t, func(o *settings.OtherApps) { o.Resume = true })
	// A ding: gone before the wait ends, in one turn of the player's, as on a
	// busy computer a pause of the test between the two outlasts the wait.
	h.on(func(p *Player) {
		p.otherHeard(p.other.run, Heard{Sound: true})
		if p.other.armed != otherLoud {
			t.Error("the ding starts no wait")
		}
		p.otherHeard(p.other.run, Heard{})
	})
	time.Sleep(80 * time.Millisecond)
	if h.paused() {
		t.Fatal("a ding paused the music")
	}
	f.hear(Heard{Sound: true})
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	if !h.told("Paused: another app plays sound") {
		t.Errorf("notices %+v", h.notices())
	}
	// A call holds the quiet off.
	f.hear(Heard{Call: true})
	time.Sleep(200 * time.Millisecond)
	if h.paused() != true {
		t.Fatal("the music came back during a call")
	}
	f.hear(Heard{})
	h.wait("played again", playing("a"))
	if h.stream.count("load") != 1 {
		t.Errorf("the track loaded again: %q", h.stream.copy())
	}
}

// TestOtherNoResume leaves the music paused with the second switch off.
func TestOtherNoResume(t *testing.T) {
	h, f := otherHarness(t, nil)
	f.hear(Heard{Sound: true})
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	f.hear(Heard{})
	time.Sleep(250 * time.Millisecond)
	if !h.paused() {
		t.Error("the music played again with the switch off")
	}
}

// TestOtherListenerWins keeps a pause or a skip of the listener, and a
// play they press while the other app sounds, until it has been quiet.
func TestOtherListenerWins(t *testing.T) {
	h, f := otherHarness(t, func(o *settings.OtherApps) { o.Resume = true })
	f.hear(Heard{Sound: true})
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	h.p.Pause()
	f.hear(Heard{})
	time.Sleep(250 * time.Millisecond)
	if !h.paused() {
		t.Fatal("music the listener paused played again")
	}
	// They play while the other app sounds again: it plays on.
	f.hear(Heard{Sound: true})
	time.Sleep(10 * time.Millisecond)
	h.p.Play()
	h.wait("a playing", playing("a"))
	time.Sleep(150 * time.Millisecond)
	if h.paused() {
		t.Fatal("music the listener played was paused over the sound")
	}
	// The sound stops and starts anew: the music gives way again.
	f.hear(Heard{})
	time.Sleep(250 * time.Millisecond)
	f.hear(Heard{Sound: true})
	h.wait("paused again", func(p *Player) bool { return !p.s.Playing })
	// A seek cancels the wait to play again.
	h.p.Seek(2 * time.Second)
	f.hear(Heard{})
	time.Sleep(250 * time.Millisecond)
	h.on(func(p *Player) {
		if p.s.Playing {
			t.Error("a seek didn't cancel playing again")
		}
	})
}

// TestOtherStartsOverSound plays on when the music starts while the other
// app sounds.
func TestOtherStartsOverSound(t *testing.T) {
	quickOther(t)
	first := Heard{Sound: true}
	h, _ := otherHarness(t, nil, func(f *fakeHearing) { f.first = &first })
	time.Sleep(150 * time.Millisecond)
	if h.paused() {
		t.Error("music that began over a sound was paused")
	}
}

// TestOtherLowers fades the music to 20% of its gain, apart from the
// volume, and back up, and a volume set meanwhile is where it comes back
// to.
func TestOtherLowers(t *testing.T) {
	h, f := otherHarness(t, func(o *settings.OtherApps) { o.Resume = true; o.Action = settings.OtherAppsLower })
	last := func() float64 {
		calls := h.stream.with("volume ")
		if len(calls) == 0 {
			return -1
		}
		var got float64
		_, _ = fmt.Sscanf(calls[len(calls)-1], "volume %g", &got)
		return got
	}
	h.p.SetVolume(0.8)
	h.wait("set", func(p *Player) bool { return p.s.Volume == 0.8 })
	f.hear(Heard{Sound: true})
	want := volume.Natural.Position(0.2 * volume.Natural.Gain(0.8))
	eventually(t, "lowered", func() bool { return abs(last()-want) < 1e-6 })
	if h.paused() {
		t.Error("lowering paused the music")
	}
	h.p.SetVolume(0.6)
	want = volume.Natural.Position(0.2 * volume.Natural.Gain(0.6))
	eventually(t, "the new volume lowered", func() bool { return abs(last()-want) < 1e-6 })
	f.hear(Heard{})
	eventually(t, "back up", func() bool { return abs(last()-0.6) < 1e-9 })
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// TestOtherNotHere leaves music that plays elsewhere alone, and stops
// reading when the music pauses.
func TestOtherNotHere(t *testing.T) {
	h, f := otherHarness(t, nil)
	h.p.Pause()
	eventually(t, "the reading stopped", func() bool { return !f.watching() })
	f.mu.Lock()
	f.notHere = true
	f.mu.Unlock()
	h.p.Play()
	h.wait("a playing", playing("a"))
	time.Sleep(50 * time.Millisecond)
	if f.watching() {
		t.Error("read for music that plays elsewhere")
	}
}

// TestOtherUnsupported reads nothing when the system can't, and tries once.
func TestOtherUnsupported(t *testing.T) {
	quickOther(t)
	var fh *fakeHearing
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		fh = &fakeHearing{fakeServices: f, err: errors.New("no reading")}
		return fh
	}, func(f *fakeServices) { f.settings.OtherApps = settings.OtherApps{Pause: true} })
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.Seek(time.Second)
	time.Sleep(30 * time.Millisecond)
	if fh.starts != 0 || slices.Contains(h.stream.copy(), "pause") {
		t.Errorf("starts %d, stream %q", fh.starts, h.stream.copy())
	}
}
