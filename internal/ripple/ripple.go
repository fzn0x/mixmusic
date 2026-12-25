// Package ripple tells how the lines of the full-screen lyrics stand around
// the line sung (#1477): how faint and how blurred each is by its distance,
// and how they move as the song goes on to another line, each on a spring, the
// farther ones a little later, so that the change runs through them as a
// ripple. The place of the line sung and the size of the others are
// Braccato's, by Better Lyrics, and the fade, the blur and the spring's
// overshoot those of its theme Sustain, under the MIT license of
// LICENSE.sustain.
//
// It knows no window and no text: a line is its place in the lyrics, and a
// move how far, and when.
package ripple

import (
	_ "embed"
	"math"
	"slices"
	"time"
)

// License is the license of what this package takes from Braccato and
// Sustain, whose copies must reproduce it.
//
//go:embed LICENSE.sustain
var License string

const (
	// Middle is where the middle of the line sung lies in the height of the
	// lyrics: over their middle, so that more of what comes shows.
	Middle = 0.37
	// Waiting is how big the lines are that aren't sung, against the one that
	// is.
	Waiting = 0.95
)

// ahead and behind are how the lines after the one sung look, and those
// before it, from the nearest out: how opaque, and how blurred, both against
// the most their style has. Lines farther away don't show.
var (
	ahead  = [...]depth{{0.88, 0}, {0.72, 0.19}, {0.52, 0.42}, {0.28, 0.69}}
	behind = [...]depth{{0.72, 0.19}, {0.52, 0.42}, {0.28, 0.69}}
)

type depth struct{ opacity, blur float32 }

// Depth is how opaque a line is, and how blurred, from 0 to 1, that lies dist
// lines after the one sung, or before it for a dist below 0. The line sung is
// whole and sharp, and lines too far away don't show.
func Depth(dist int) (opacity, blur float32) {
	at := ahead[:]
	switch {
	case dist == 0:
		return 1, 0
	case dist < 0:
		at, dist = behind[:], -dist
	}
	if dist > len(at) {
		return 0, 1
	}
	return at[dist-1].opacity, at[dist-1].blur
}

// The spring the lines move on: damped so that they go 4% too far before they
// settle, their farthest 0.4 s after they start.
const (
	damping = 0.716
	speed   = 11 // rad/s
	// over is when a line has settled: 0.02% of the way is left, less than a
	// tenth of a pixel of any move.
	over = 1080 * time.Millisecond

	// late is how much later each line trailing the one sung starts than the
	// one before it, for as many as lates.
	late  = 40 * time.Millisecond
	lates = 6
)

// Rest is how much of a move is left for a line to go, at since it started:
// 1 before it does, and 0 once it settled; below 0 where the line is too far.
func Rest(at time.Duration) float64 {
	switch {
	case at <= 0:
		return 1
	case at >= over:
		return 0
	}
	fades := damping * speed
	turns := speed * math.Sqrt(1-damping*damping)
	t := at.Seconds()
	return math.Exp(-fades*t) * (math.Cos(turns*t) + fades/turns*math.Sin(turns*t))
}

// Move is a move of the lyrics by By, down for a By above 0 as the line sung
// was, which they still have to go at Start, for line Line, the one sung now.
// Before a frame starts it, Start is zero.
type Move struct {
	By    float32
	Line  int
	Start time.Time
	// Lines are how far the lines have to go, by their place, where the lines
	// between them and Line changed their heights; By for the others.
	Lines map[int]float32
}

// by is how far line has to go.
func (m Move) by(line int) float32 {
	if by, ok := m.Lines[line]; ok {
		return by
	}
	return m.By
}

// delay is how much later than the line sung line starts to move: those the
// lyrics move away from the edge with trail the one sung, so that no line
// runs into the next.
func (m Move) delay(line int) time.Duration {
	far := line - m.Line
	if m.By < 0 {
		far = -far
	}
	return time.Duration(min(max(far, 0), lates)) * late
}

// Moves are the moves of the lyrics still under way. A line's place is the sum
// of what each has left for it: springs add up, so a line whose move another
// cuts into keeps its speed.
type Moves []Move

// Offset is how far line still is from its place at now.
func (ms Moves) Offset(line int, now time.Time) float32 {
	off := 0.0
	for _, m := range ms {
		left := 1.0
		if !m.Start.IsZero() {
			left = Rest(now.Sub(m.Start) - m.delay(line))
		}
		off += float64(m.by(line)) * left
	}
	return float32(off)
}

// Started are the moves a frame started. The others are of places no frame
// showed, as in a window out of sight, which draws none.
func (ms Moves) Started() Moves {
	return slices.DeleteFunc(ms, func(m Move) bool { return m.Start.IsZero() })
}

// Step starts the moves that haven't started, and takes out those that ended by
// now, in which every line settled.
func (ms Moves) Step(now time.Time) Moves {
	left := ms[:0]
	for _, m := range ms {
		if m.Start.IsZero() {
			m.Start = now
		}
		if now.Sub(m.Start) < over+lates*late {
			left = append(left, m)
		}
	}
	return left
}
