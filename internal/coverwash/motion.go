package coverwash

import (
	"math"
	"time"
)

const (
	// stillAt is the time of a ground that hasn't moved, which Kawarp's own
	// still frame shows: the cover is already warped there.
	stillAt = 12
	// speed is how fast the ground's time runs while it moves. At Lyric
	// Glow's 0.42, it looked still behind the lyrics (#1717).
	speed = 2.0
	// easing is how fast the speed nears the one it's going to, as a rate
	// each second: Kawarp's 5% of the way each frame, at 60 frames a second.
	easing = 3.08
	// quickens is how much faster the ground's time runs at the height of a
	// beat, and swells how much larger the cover is: twice as fast, and a
	// quarter, as Lyric Glow has them.
	quickens = 1
	swells   = 0.25
	// swelling is how long a beat swells the ground for, in seconds, and
	// rises and sinks how fast it does and goes back, as easing's rates.
	swelling = 0.15
	rises    = 7
	sinks    = 3
	// calm is the least of a beat that shows: under it, it is over.
	calm = 0.004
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
	// pace is how fast it moves, a share of speed, 0 for 1 (SetPace).
	pace float64
	// swell is how much of a beat shows, from 0 to 1, and beat how long the
	// last one goes on swelling the ground for, in seconds.
	swell, beat float64
	last        time.Time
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
	c.swelled(dt)
	target := 0.0
	if run {
		target = speed * c.share() * (1 + quickens*c.swell)
	}
	c.speed += (target - c.speed) * (1 - math.Exp(-easing*dt))
	if !run && c.speed < stopped {
		c.speed = 0
	}
	c.moved += c.speed * dt
	c.rests = !run && !c.Moving()
}

// swelled brings what shows of a beat dt seconds on: to its height, and back.
func (c *Clock) swelled(dt float64) {
	up := min(dt, c.beat)
	c.beat -= up
	c.swell += (1 - c.swell) * (1 - math.Exp(-rises*up))
	if c.swell *= math.Exp(-sinks * (dt - up)); c.swell < calm {
		c.swell = 0
	}
}

// Beat has a beat of the music show from the last Step on: the ground
// quickens and swells a little, and goes back.
func (c *Clock) Beat() { c.beat = swelling }

// Rising tells whether a beat still swells the ground, which its frames then
// show in larger steps than they do otherwise.
func (c *Clock) Rising() bool { return c.beat > 0 }

// Hold stops the clock at once, where it is, without a beat.
func (c *Clock) Hold(now time.Time) {
	c.speed, c.swell, c.beat, c.last, c.rests = 0, 0, 0, now, true
}

// Moving tells whether the ground still moves, if only to a stop.
func (c *Clock) Moving() bool { return c.speed > 0 || c.swell > 0 }

// Time is the time of the frame to show, in seconds.
func (c *Clock) Time() float64 { return stillAt + c.moved }

// Zoom is how much larger than its own size a beat has the cover, in shares
// of it: 0 between beats.
func (c *Clock) Zoom() float64 { return swells * c.swell }

// Mix is how much of a new cover shows, from 0 to 1, since it came.
func Mix(since time.Duration) float32 {
	t := min(max(since.Seconds()/FadeTime.Seconds(), 0), 1)
	return float32(0.5 - 0.5*math.Cos(math.Pi*t))
}

// SetPace has the ground move at a share of its speed, as a theme's look of
// the lyrics may have it (#1632): 0 is its own.
func (c *Clock) SetPace(share float64) { c.pace = share }

// share is the share of its speed the ground moves at.
func (c *Clock) share() float64 {
	if c.pace <= 0 {
		return 1
	}
	return c.pace
}
