package player

import (
	"testing"
	"time"
)

// TestCrossfadeOfHalfSecondsAndLongFades starts a fade as the track has
// its seconds left, to the half second, up to 30 seconds, as the settings
// offer them (#655): the fade is asked for over those seconds, and only
// for a track longer than three times the fade.
func TestCrossfadeOfHalfSecondsAndLongFades(t *testing.T) {
	for _, c := range []struct {
		secs  float64
		track time.Duration // the length of a, long enough for the fade
		short time.Duration // a length it is too short for
		want  string
	}{
		{2.5, 30 * time.Second, 7500 * time.Millisecond, "crossfade url:yt:b 2.5s"},
		{12, 100 * time.Second, 36 * time.Second, "crossfade url:yt:b 12s"},
		{30, 100 * time.Second, 90 * time.Second, "crossfade url:yt:b 30s"},
	} {
		for _, long := range []bool{true, false} {
			length := c.short
			if long {
				length = c.track
			}
			h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.SetCrossfade(c.secs) })
			h.p.PlayTracks(tracks("a", "b"), 0)
			h.wait("a playing", playing("a"))
			if long {
				// b is found and preloaded as a plays on.
				h.p.Time(11*time.Second, length)
				h.wait("b preloaded", func(*Player) bool { return h.stream.has("preload url:yt:b") })
			}
			// Just before the fade starts, then as it does.
			start := length - time.Duration(c.secs*float64(time.Second))
			h.p.Time(start-100*time.Millisecond, length)
			h.on(func(*Player) {})
			if n := h.stream.count("crossfade"); n != 0 {
				t.Errorf("%vs, a track of %v: crossfaded too early: %q", c.secs, length, h.stream.copy())
			}
			h.p.Time(start, length)
			if !long {
				h.on(func(*Player) {})
				time.Sleep(20 * time.Millisecond)
				h.on(func(*Player) {})
				if n := h.stream.count("crossfade"); n != 0 {
					t.Errorf("%vs, a track of %v, not longer than three fades: crossfaded: %q", c.secs, length, h.stream.copy())
				}
				continue
			}
			h.wait("b crossfading in", playing("b"))
			if got := h.stream.with("crossfade"); len(got) != 1 || got[0] != c.want {
				t.Errorf("%vs: crossfaded %q, want %q", c.secs, got, c.want)
			}
		}
	}
}
