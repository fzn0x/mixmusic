package wordlight

import (
	"math"
	"testing"
	"time"
)

const ms = time.Millisecond

// near tells whether a and b are the same but for rounding.
func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// TestFront sweeps the light in at the word's start and out a tenth of its
// length past its end, as Braccato's swipe does: 1.6 times the word long,
// from a tenth of it before, its stops from -0.2 and -0.1 to 1.4 and 1.5
// widths.
func TestFront(t *testing.T) {
	w := Word{Start: 1000 * ms, End: 1400 * ms, Letters: 4}
	for at := 1000 * ms; at <= w.Lit(); at += 20 * ms {
		swipe := (float64(at-w.Start)/float64(400*ms) + 0.1) / 1.6
		if want := -0.1 + 1.6*swipe; !near(w.Front(at), want) {
			t.Errorf("at %v, the front is at %v, want %v", at, w.Front(at), want)
		}
	}
	if w.Front(0) != 0 || w.Front(999*ms) != 0 || w.Front(w.Lit()) != Done || w.Front(time.Hour) != Done || w.Lit() != 1440*ms {
		t.Errorf("the light goes from %v to %v, lit at %v", w.Front(0), w.Front(time.Hour), w.Lit())
	}
	// A word of no length, and one that ends before it starts, light at once.
	for _, w := range []Word{{Start: ms, End: ms, Letters: 3}, {Start: 5 * ms, End: ms}} {
		if w.Front(w.Start-1) != 0 || w.Front(w.Start) != Done || w.Lit() != w.Start {
			t.Errorf("%+v: the front goes from %v to %v, lit at %v", w, w.Front(w.Start-1), w.Front(w.Start), w.Lit())
		}
	}
}

// even are the letters of a word of n, all as wide.
func even(n int) (out []Letter) {
	for i := range n {
		out = append(out, Letter{float64(i) / float64(n), float64(i+1) / float64(n)})
	}
	return out
}

// TestPose has each letter rise as the light reaches it, highest as it is
// lit, and settle where it stays, without a jump.
func TestPose(t *testing.T) {
	for _, c := range []struct {
		w  Word
		ls []Letter
	}{
		{Word{1000 * ms, 1100 * ms, 3}, even(3)}, // short: the wave starts before the light
		{Word{1000 * ms, 1400 * ms, 1}, even(1)},
		{Word{1000 * ms, 4000 * ms, 4}, even(4)}, // held
		{Word{1000 * ms, 2000 * ms, 3}, []Letter{{0, 0.1}, {0.1, 0.8}, {0.8, 1}}},
		{Word{1000 * ms, 1000 * ms, 1}, even(1)},
	} {
		w := c.w
		last := time.Duration(-1)
		for i, l := range c.ls {
			from, to := w.Moves(l)
			if from > w.at(l.From) || to < w.at(l.To+Feather) {
				t.Errorf("%+v: letter %d moves from %v to %v, not from as the light touches it to when it's lit", w, i, from, to)
			}
			best, high, was := time.Duration(0), 0.0, w.Pose(l, from-ms)
			if was != (Pose{}) {
				t.Errorf("%+v: before its wave, letter %d is %+v", w, i, was)
			}
			for at := from; at <= to; at += ms {
				p := w.Pose(l, at)
				if math.Abs(p.Up-was.Up) > 0.02 || math.Abs(p.Crest-was.Crest) > 0.02 {
					t.Fatalf("%+v: at %v letter %d jumps from %+v to %+v", w, at, i, was, p)
				}
				if p.Crest > high {
					best, high = at, p.Crest
				}
				was = p
			}
			if d := best - w.at(l.To+Feather); d < -ms || d > ms || high < 0.999 || high > 1 {
				t.Errorf("%+v: letter %d is highest, %v, at %v, want as it's lit, %v", w, i, high, best, w.at(l.To+Feather))
			}
			if best <= last && w.End > w.Start {
				t.Errorf("%+v: letter %d rises no later than the one before", w, i)
			}
			last = best
			if p := w.Pose(l, to+ms); p != (Pose{Up: 1}) {
				t.Errorf("%+v: letter %d settles at %+v", w, i, p)
			}
		}
	}
}

// TestHeld holds the words that last long, for how many letters they have,
// which glow, and no others.
func TestHeld(t *testing.T) {
	for _, c := range []struct {
		w    Word
		held bool
	}{
		{Word{0, 1500 * ms, 2}, false},
		{Word{0, 1501 * ms, 2}, true},
		{Word{0, 1900 * ms, 10}, false}, // a long word, not a long note
		{Word{0, 2000 * ms, 10}, true},
		{Word{0, 5000 * ms, 0}, true},
		{Word{5000 * ms, 0, 1}, false},
	} {
		if c.w.Held() != c.held {
			t.Errorf("%+v is held: %v", c.w, c.w.Held())
		}
		glow, was := 0.0, 0.0
		for at := time.Duration(0); at <= 8*time.Second; at += 5 * ms {
			g := c.w.Glow(at)
			if math.Abs(g-was) > 0.05 {
				t.Fatalf("%+v: at %v the glow jumps from %v to %v", c.w, at, was, g)
			}
			was, glow = g, max(glow, g)
		}
		if glows := glow > 0.8; glows != c.held || !c.held && glow != 0 || was != 0 {
			t.Errorf("%+v glows up to %v, and at last %v", c.w, glow, was)
		}
		if _, to := c.w.Moves(Letter{0, 0.01}); c.w.Glow(to) != 0 {
			t.Errorf("%+v glows on after it moves", c.w)
		}
	}
}

// TestAllocates works a word out without memory of its own: it comes for
// every letter, 60 times a second.
func TestAllocates(t *testing.T) {
	w := Word{Start: ms, End: 2000 * ms, Letters: 5}
	var sum float64
	if n := testing.AllocsPerRun(20, func() {
		for i := range 5 {
			l := Letter{float64(i) / 5, float64(i+1) / 5}
			_, to := w.Moves(l)
			sum += w.Pose(l, 700*ms).Up + w.Front(700*ms) + w.Glow(700*ms) + float64(to)
		}
	}); n > 0 {
		t.Errorf("a word makes %v allocations", n)
	}
}
