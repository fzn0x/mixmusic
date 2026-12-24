package player

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// zeroHarness plays a, b and c with Pause at volume 0 on.
func zeroHarness(t *testing.T, setup ...func(*fakeHearing)) *harness {
	t.Helper()
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		fh := &fakeHearing{fakeServices: f}
		for _, fn := range setup {
			fn(fh)
		}
		return fh
	}, func(f *fakeServices) { f.settings.PauseAtZero = true })
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	return h
}

func stopped(p *Player) bool { return !p.s.Playing && !p.s.Loading }

// TestPauseAtZero pauses as the volume comes to 0, once, and plays the
// same track on as it is turned up, without loading it again.
func TestPauseAtZero(t *testing.T) {
	h := zeroHarness(t)
	h.p.SetVolume(0.2)
	h.on(func(p *Player) {
		if !p.s.Playing {
			t.Error("a low volume paused the music")
		}
	})
	h.p.SetVolume(0)
	h.p.SetVolume(0)
	h.wait("paused", stopped)
	h.p.SetVolume(0.1)
	h.wait("played on", playing("a"))
	h.p.SetVolume(0.2)
	if got := h.stream.count("load"); got != 1 {
		t.Errorf("the track loaded %d times: %q", got, h.stream.copy())
	}
}

// TestPauseAtZeroAtOnce turns the volume to 0 and up again before the
// engine tells the pause: the music plays.
func TestPauseAtZeroAtOnce(t *testing.T) {
	h := zeroHarness(t)
	h.on(func(p *Player) {
		p.setVolume(0)
		p.setVolume(0.5)
	})
	time.Sleep(50 * time.Millisecond)
	h.wait("playing", func(p *Player) bool { return playing("a")(p) && !p.paused })
}

// TestPauseAtZeroLeaves leaves the music as it is where it isn't to pause:
// with the switch off, muted, or while it plays elsewhere.
func TestPauseAtZeroLeaves(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(h *harness)
	}{
		{"off", func(h *harness) {
			h.on(func(p *Player) { p.zeroSettings(settings.Settings{}) })
			h.p.SetVolume(0)
		}},
		{"muted", func(h *harness) { h.p.ToggleMute() }},
		{"muted by another computer", func(h *harness) { h.p.SetMuted(true) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := zeroHarness(t)
			c.do(h)
			time.Sleep(30 * time.Millisecond)
			if h.paused() {
				t.Error("the music paused")
			}
		})
	}
	t.Run("elsewhere", func(t *testing.T) {
		h := zeroHarness(t, func(f *fakeHearing) { f.notHere = true })
		h.p.SetVolume(0)
		time.Sleep(30 * time.Millisecond)
		if h.paused() {
			t.Error("the music paused")
		}
	})
}

// TestPauseAtZeroIsTheListeners plays nothing again that the listener
// paused, played at volume 0, or left for another track.
func TestPauseAtZeroIsTheListeners(t *testing.T) {
	t.Run("paused before", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.Pause()
		h.wait("paused", stopped)
		h.p.SetVolume(0)
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("paused at 0", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.Pause()
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("played at 0", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.Play()
		h.wait("playing at 0", playing("a"))
		h.p.Pause()
		h.wait("paused again", stopped)
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("another track", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.Next()
		h.wait("b playing at 0", playing("b"))
		h.on(func(p *Player) {
			if p.zero.uid != "" {
				t.Errorf("%q still waits for the volume", p.zero.uid)
			}
		})
	})
	t.Run("switched off at 0", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.on(func(p *Player) { p.zeroSettings(settings.Settings{}) })
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("switched off, the volume plays")
		}
	})
}

// TestPauseAtZeroSeek plays on from where the listener moved the track
// while it was paused at volume 0.
func TestPauseAtZeroSeek(t *testing.T) {
	h := zeroHarness(t)
	h.p.SetVolume(0)
	h.wait("paused", stopped)
	h.p.Seek(30 * time.Second)
	h.p.SetVolume(0.5)
	h.wait("played on", func(p *Player) bool { return playing("a")(p) && p.s.Position >= 30*time.Second })
}
