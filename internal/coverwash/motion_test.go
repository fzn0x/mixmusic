package coverwash

import (
	"math"
	"testing"
	"time"
)

// run steps c to d on from now, fps frames a second, and returns the time.
func run(c *Clock, now time.Time, d time.Duration, fps int, playing bool) time.Time {
	for range int(d.Seconds() * float64(fps)) {
		now = now.Add(time.Second / time.Duration(fps))
		c.Step(now, playing)
	}
	return now
}

// TestClock eases into its speed and to a stop, as fast at any frame rate,
// and goes on from where it was.
func TestClock(t *testing.T) {
	start := time.Unix(1000, 0)
	var at [2]float64
	for i, fps := range []int{15, 120} {
		var c Clock
		c.Step(start, true)
		if c.Time() != stillAt || c.Moving() {
			t.Errorf("a clock starts at %v, moving %v, want %v, still", c.Time(), c.Moving(), stillAt)
		}
		now := run(&c, start, 10*time.Second, fps, true)
		if math.Abs(c.speed-speed) > 0.001 {
			t.Errorf("at %d frames a second, the clock runs at %v after 10 s, want %v", fps, c.speed, speed)
		}
		at[i] = c.Time()
		was := c.Time()
		now = run(&c, now, 3*time.Second, fps, false)
		if c.Moving() || c.Time() <= was {
			t.Errorf("paused, the clock went from %v to %v and moves: %v", was, c.Time(), c.Moving())
		}
		was = c.Time()
		if run(&c, now, time.Second, fps, false); c.Time() != was {
			t.Error("stopped, the clock goes on")
		}
	}
	if math.Abs(at[0]-at[1]) > 0.05 {
		t.Errorf("10 s move the ground by %.3f s at 15 frames a second and %.3f at 120", at[0]-stillAt, at[1]-stillAt)
	}
}

// TestClockGaps moves no farther after a hidden window than in one slow
// frame, twice in one frame not at all, and never back.
func TestClockGaps(t *testing.T) {
	var c Clock
	now := run(&c, time.Unix(1000, 0), 10*time.Second, 30, true)
	was := c.Time()
	now = now.Add(time.Hour)
	c.Step(now, true)
	if moved := c.Time() - was; moved <= 0 || moved > longest.Seconds()*speed+1e-9 {
		t.Errorf("after an hour hidden, the ground jumps by %v s", moved)
	}
	was = c.Time()
	c.Step(now, true)
	c.Step(now.Add(-time.Minute), true)
	if c.Time() != was {
		t.Errorf("with no time gone by, the clock went from %v to %v", was, c.Time())
	}
	c.Hold(now)
	if c.Moving() || c.Time() != was {
		t.Error("held, the clock moves")
	}
}

// TestMix eases a new cover in, from none of it to all.
func TestMix(t *testing.T) {
	if Mix(-time.Second) != 0 || Mix(0) != 0 || Mix(FadeTime) != 1 || Mix(time.Hour) != 1 {
		t.Error("a fade doesn't start at 0 and end at 1")
	}
	if m := Mix(FadeTime / 2); math.Abs(float64(m)-0.5) > 1e-6 {
		t.Errorf("halfway, a fade shows %v", m)
	}
	if m := Mix(FadeTime / 10); m > 0.03 {
		t.Errorf("a fade starts with a jump to %v", m)
	}
}

// TestClockResumes eases into its speed after a rest of any length, as it
// did at first, stopped by a pause or held.
func TestClockResumes(t *testing.T) {
	const frame = time.Second / 30
	for name, stop := range map[string]func(*Clock, time.Time) time.Time{
		"paused": func(c *Clock, now time.Time) time.Time {
			for c.Step(now, false); c.Moving(); c.Step(now, false) {
				now = now.Add(frame)
			}
			return now
		},
		"held": func(c *Clock, now time.Time) time.Time { c.Hold(now); return now },
	} {
		var fresh, c Clock
		now := time.Unix(1000, 0)
		for range 90 {
			c.Step(now, true)
			now = now.Add(frame)
		}
		now = stop(&c, now)
		rested := c.Time()
		later := now.Add(time.Minute)
		for i := range 30 {
			at := time.Duration(i) * frame
			fresh.Step(now.Add(at), true)
			c.Step(later.Add(at), true)
			if a, b := c.Time()-rested, fresh.Time()-stillAt; math.Abs(a-b) > 1e-9 {
				t.Fatalf("%s: %v after it goes on, the ground moved %v, and at first %v", name, at, a, b)
			}
		}
	}
}
