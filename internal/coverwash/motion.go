package coverwash

import (
	"math"
	"time"
)

const (
	// stillAt is the time of a ground that hasn't moved, which Kawarp's own
	// still frame shows: the cover is already warped there.
	stillAt = 12
	// speed is how fast the ground's time runs while it moves, Lyric
	// Glow's.
	speed = 0.42
	// easing is how fast the speed nears the one it's going to, as a rate
	// each second: Kawarp's 5% of the way each frame, at 60 frames a second.
	easing = 3.08
	// stopped is the speed under which a ground slowing down stands still:
	// it would take seconds to move a pixel.
	stopped = 0.004
	// longest is the longest time a frame moves the ground by, so that it
	// goes on from where it was after a window was hidden.
	longest = 250 * time.Millisecond
	// FadeTime is how long a new cover takes to fade in, Lyric Glow's.
	FadeTime = 1400 * time.Millisecond
)

// Clock is the ground's own time, which runs while music plays, and eases
// into its speed and to a stop. The zero Clock stands still at the frame a
// still ground shows.
type Clock struct {
	moved float64 // seconds of the ground's time gone by
	speed float64
	last  time.Time
	// rests is set while the ground stands still, with no frames to step it:
	// the time since the last one isn't time it moved.
	rests bool
}

// Step brings the clock to now, easing toward its speed while run is set,
// and to a stop while it isn't. Steps at the same now move nothing, so the
// parts of a window that show one ground can each ask for one.
func (c *Clock) Step(now time.Time, run bool) {
	dt := min(max(now.Sub(c.last), 0), longest).Seconds()
	if c.last.IsZero() || c.rests {
		dt = 0
	}
	c.last = now
	target := 0.0
	if run {
		target = speed
	}
	c.speed += (target - c.speed) * (1 - math.Exp(-easing*dt))
	if !run && c.speed < stopped {
		c.speed = 0
	}
	c.moved += c.speed * dt
	c.rests = !run && c.speed == 0
}

// Hold stops the clock at once, where it is.
func (c *Clock) Hold(now time.Time) { c.speed, c.last, c.rests = 0, now, true }

// Moving tells whether the ground still moves, if only to a stop.
func (c *Clock) Moving() bool { return c.speed > 0 }

// Time is the time of the frame to show, in seconds.
func (c *Clock) Time() float64 { return stillAt + c.moved }

// Mix is how much of a new cover shows, from 0 to 1, since it came.
func Mix(since time.Duration) float32 {
	t := min(max(since.Seconds()/FadeTime.Seconds(), 0), 1)
	return float32(0.5 - 0.5*math.Cos(math.Pi*t))
}
