package coverwash

import (
	"image"
	"image/color"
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
	if math.Abs(at[0]-at[1]) > 0.05*speed {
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

// TestClockBeats has a beat quicken and swell the ground, a little over a
// tenth of a second, and go back, as far at any frame rate.
func TestClockBeats(t *testing.T) {
	start := time.Unix(1000, 0)
	for _, fps := range []int{15, 20, 40, 60} {
		var c, even Clock
		now := run(&c, start, 4*time.Second, fps, true)
		run(&even, start, 4*time.Second, fps, true)
		if c.Zoom() != 0 || c.Rising() {
			t.Errorf("at %d fps, a ground without a beat is %v larger, rising: %v", fps, c.Zoom(), c.Rising())
		}
		c.Beat()
		if !c.Rising() || c.Zoom() != 0 {
			t.Errorf("at %d fps, a beat starts %v larger, rising: %v", fps, c.Zoom(), c.Rising())
		}
		var zoom, fastest float64
		for range fps * 3 {
			now = now.Add(time.Second / time.Duration(fps))
			c.Step(now, true)
			even.Step(now, true)
			zoom, fastest = max(zoom, c.Zoom()), max(fastest, c.speed)
		}
		// 65% of the way, less what a frame longer than the rise loses.
		if zoom < 0.55*swells || zoom > 0.66*swells {
			t.Errorf("at %d fps, a beat swells the cover by %.3f", fps, zoom)
		}
		if fastest < 1.15*speed || fastest > 2*speed {
			t.Errorf("at %d fps, a beat has the ground run at %.3f, of %.3f", fps, fastest, speed)
		}
		if c.Zoom() != 0 || c.Rising() || c.Time() <= even.Time() {
			t.Errorf("at %d fps, 3 s after a beat the cover is %v larger, at %v s of %v", fps, c.Zoom(), c.Time(), even.Time())
		}
	}
}

// TestClockBeatEnds has a beat go on back as the music stops, and none left
// once the clock is held, as for less motion.
func TestClockBeatEnds(t *testing.T) {
	var c Clock
	beat := func() time.Time {
		now := run(&c, time.Unix(1000, 0), 2*time.Second, 20, true)
		c.Beat()
		return run(&c, now, 100*time.Millisecond, 20, true)
	}
	now := beat()
	if c.Zoom() == 0 {
		t.Fatal("no beat to end")
	}
	c.Hold(now)
	if c.Zoom() != 0 || c.Rising() || c.Moving() {
		t.Errorf("held, the ground is %v larger, rising: %v, moving: %v", c.Zoom(), c.Rising(), c.Moving())
	}
	c = Clock{}
	now = beat()
	at := c.Time()
	run(&c, now, 5*time.Second, 20, false)
	if c.Zoom() != 0 || c.Moving() || c.Time() <= at {
		t.Errorf("paused, the ground is %v larger, moving: %v, at %v s of %v", c.Zoom(), c.Moving(), c.Time(), at)
	}
}

// TestGroundFlows has the ground flow fast enough to see, and smoothly: under
// strong colours, a pixel changes a lot in a second and little in a frame.
func TestGroundFlows(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for i := range src.Pix {
		x, y := i/4%128, i/4/128
		on := (x/32+y/32)%2 == 0
		src.Pix[i] = [2][4]uint8{{240, 30, 60, 255}, {20, 220, 240, 255}}[map[bool]int{true: 1}[on]][i%4]
	}
	cover := Bake(src)
	at := func(sec float64) *image.RGBA {
		dst := image.NewRGBA(image.Rect(0, 0, 80, 45))
		View{From: cover, To: cover, Mix: 1, Time: stillAt + sec*speed, Look: Look{Edge: color.NRGBA{A: 255}}}.Frame(dst)
		return dst
	}
	changes := func(a, b *image.RGBA) (mean, most float64) {
		for i := range a.Pix {
			d := math.Abs(float64(a.Pix[i]) - float64(b.Pix[i]))
			mean, most = mean+d/float64(len(a.Pix)), max(most, d)
		}
		return mean, most
	}
	var second, frame, jump float64
	for i := range 30 {
		from := 0.77 * float64(i)
		s, _ := changes(at(from), at(from+1))
		f, m := changes(at(from), at(from+1.0/20)) // the slowest the windows draw it
		second, frame, jump = second+s/30, frame+f/30, max(jump, m)
	}
	t.Logf("a pixel changes by %.1f levels a second, by %.2f a frame, and by %.0f at most", second, frame, jump)
	if second < 12 {
		t.Errorf("a pixel changes by %.1f levels in a second: the ground looks still", second)
	}
	if frame > 2.5 || jump > 45 {
		t.Errorf("a pixel changes by %.2f levels from frame to frame, and by %.0f at most: the ground jumps", frame, jump)
	}
}

// TestClockPace has a ground at half its speed move half as far (#1632).
func TestClockPace(t *testing.T) {
	start := time.Unix(1000, 0)
	var moved [2]float64
	for i, pace := range []float64{0, 0.5} {
		var c Clock
		c.SetPace(pace)
		c.Step(start, true)
		run(&c, start, 10*time.Second, 60, true)
		moved[i] = c.Time() - stillAt
	}
	if r := moved[1] / moved[0]; math.Abs(r-0.5) > 0.05 {
		t.Errorf("at half its speed, the ground moves %.2f as far", r)
	}
}
