package ripple

import (
	"math"
	"testing"
	"time"
)

// TestRest has a line go to its place on the spring, 4% too far at most, and
// settle there.
func TestRest(t *testing.T) {
	if Rest(-time.Second) != 1 || Rest(0) != 1 || Rest(over) != 0 {
		t.Fatalf("a move starts at %v and ends at %v", Rest(0), Rest(over))
	}
	least, at, was := 1.0, time.Duration(0), 1.0
	for d := time.Millisecond; d <= over; d += time.Millisecond {
		r := Rest(d)
		if step := math.Abs(r - was); step > 0.006 {
			t.Fatalf("at %v a line hops by %.3f of its way", d, step)
		}
		if r < least {
			least, at = r, d
		}
		was = r
	}
	if least > -0.035 || least < -0.045 || at < 380*time.Millisecond || at > 430*time.Millisecond {
		t.Errorf("a line goes %.1f%% too far at %v, want 4%% at 0.4 s", -100*least, at)
	}
	if last := math.Abs(Rest(over - time.Millisecond)); last > 0.0004 {
		t.Errorf("a line hops the last %.4f of its way", last)
	}
}

// TestMoves has the lines the lyrics leave behind them trail, each a little
// after the one before, whichever way they go, and the rest move with the line
// sung.
func TestMoves(t *testing.T) {
	start := time.Unix(100, 0)
	for _, by := range []float32{60, -60} {
		ms := Moves{{By: by, Line: 5, Start: start}}
		way := 1
		if by < 0 {
			way = -1
		}
		at := start.Add(150 * time.Millisecond)
		sung := ms.Offset(5, at) / by
		if before := ms.Offset(5-way, at) / by; before != sung {
			t.Errorf("by %v, the line ahead has %.2f to go, and the one sung %.2f", by, before, sung)
		}
		was := sung
		for far := 1; far <= 4; far++ {
			left := ms.Offset(5+way*far, at) / by
			if left <= was && was < 1 {
				t.Errorf("by %v, line %d away has %.2f to go, after %.2f", by, far, left, was)
			}
			was = left
		}
		if a, b := ms.Offset(5+way*lates, at), ms.Offset(5+way*40, at); a != b {
			t.Errorf("by %v, a line far away is later than one %d away: %v and %v", by, lates, b, a)
		}
	}
}

// TestMovesStart holds the lines where they were until a frame starts a move.
func TestMovesStart(t *testing.T) {
	now := time.Unix(100, 0)
	ms := Moves{{By: 80, Line: 3}}
	if got := ms.Offset(5, now); got != 80 {
		t.Errorf("before it starts, a line is %v from its place, want 80", got)
	}
	if ms = ms.Step(now); ms[0].Start != now || ms.Offset(5, now) != 80 {
		t.Errorf("as it starts, the move is %+v, and a line is %v from its place", ms[0], ms.Offset(5, now))
	}
	if got := ms.Offset(3, now.Add(over/4)); got >= 80 {
		t.Errorf("once it starts, the line sung stays at %v", got)
	}
	ms = append(ms, Move{By: 20, Line: 4})
	if ms = ms.Started(); len(ms) != 1 || ms[0].By != 80 {
		t.Errorf("of a move under way and one no frame started, %+v is left", ms)
	}
}

// TestMovesLines has each line go its own way, where it has one.
func TestMovesLines(t *testing.T) {
	ms := Moves{{By: 80, Line: 3, Lines: map[int]float32{1: 50, 2: 80}}}
	for line, want := range map[int]float32{1: 50, 2: 80, 3: 80, 9: 80} {
		if got := ms.Offset(line, time.Time{}); got != want {
			t.Errorf("line %d is %v from its place, want %v", line, got, want)
		}
	}
}

// TestMovesOverlap goes on to another line while the lyrics still move: no
// line hops or changes its speed at once, and all end in their places.
func TestMovesOverlap(t *testing.T) {
	start := time.Unix(100, 0)
	second := start.Add(130 * time.Millisecond)
	ms := Moves{{By: 60, Line: 5, Start: start}}
	const step = time.Millisecond
	// place is where a line shows, the lyrics scrolled by what they moved.
	place := func(line int, at time.Time) float64 {
		scrolled := 60.0
		if len(ms) > 1 {
			scrolled += 45
		}
		return float64(ms.Offset(line, at)) - scrolled
	}
	for _, line := range []int{4, 5, 6, 8} {
		ms = ms[:1]
		before := place(line, second)
		pace := before - place(line, second.Add(-step))
		ms = append(ms, Move{By: 45, Line: 6, Start: second})
		after := place(line, second)
		if math.Abs(after-before) > 0.001 {
			t.Errorf("line %d hops from %.2f to %.2f", line, before, after)
		}
		if now := place(line, second.Add(step)) - after; math.Abs(now-pace) > 0.05 {
			t.Errorf("line %d goes on at %.3f a millisecond, after %.3f", line, now, pace)
		}
		end := second.Add(over + lates*late)
		if off := ms.Offset(line, end); off != 0 {
			t.Errorf("line %d ends %v off its place", line, off)
		}
	}
	if ms = ms.Step(start.Add(over + lates*late)); len(ms) != 1 || ms[0].Line != 6 {
		t.Errorf("once the first move ended, %v are under way", ms)
	}
	if ms = ms.Step(second.Add(over + lates*late)); len(ms) != 0 {
		t.Errorf("once both moves ended, %v are under way", ms)
	}
}

// TestDepth fades and blurs the lines more the farther they are, and hides
// those past the fourth ahead and the third behind.
func TestDepth(t *testing.T) {
	if o, b := Depth(0); o != 1 || b != 0 {
		t.Errorf("the line sung is %v opaque and %v blurred", o, b)
	}
	for way, shown := range map[int]int{1: 4, -1: 3} {
		was, blurred := float32(1), float32(-1)
		for d := 1; d <= 9; d++ {
			o, b := Depth(way * d)
			if d <= shown && (o >= was || o <= 0 || b <= blurred || b >= 1) {
				t.Errorf("%d lines away a line is %v opaque and %v blurred, after %v and %v", way*d, o, b, was, blurred)
			}
			if d > shown && (o != 0 || b != 1) {
				t.Errorf("%d lines away a line still shows: %v opaque, %v blurred", way*d, o, b)
			}
			was, blurred = o, b
		}
	}
}

// TestAllocates asks for no memory as the lines move, up to 60 times a second.
func TestAllocates(t *testing.T) {
	start := time.Unix(100, 0)
	ms := Moves{{By: 60, Line: 5, Start: start}, {By: 45, Line: 6, Start: start.Add(time.Second)}}
	if n := testing.AllocsPerRun(50, func() {
		now := start.Add(1100 * time.Millisecond)
		ms = ms.Step(now)
		for line := range 12 {
			ms.Offset(line, now)
		}
	}); n > 0 {
		t.Errorf("a frame asks for memory %v times", n)
	}
}
