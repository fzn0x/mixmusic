package audio

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

// waitFor waits until ok, for 5 seconds at most.
func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(100 * time.Microsecond)
	}
}

// countAt is the frame f of a counting track.
func countAt(f int64) float64 { return float64(f+1) / 1e6 }

// TestDeckLoopsItsBars plays 0.5 s of a track from 2 s three times, each
// pass after the first crossfading in from the frames past the loop over
// seamFrames, and the track on from 2.5 s after: each frame where it
// should be, the time heard the loop's, then the track's.
func TestDeckLoopsItsBars(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a.wav")
	counting(t, a, 4*time.Second)
	e, dev, _ := newTestEngine(t)
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	start, length := frames(2*time.Second), frames(500*time.Millisecond)
	e.mu.Lock()
	e.decks[e.active].loopAt(newDeckLoop(start, length, 3))
	e.mu.Unlock()
	buffered(t, e, 0, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	half := int(start + length + length/2)
	got := dev.play(t, half)
	// The engine renders up to a quantum ahead of what the device took.
	if pos, want := e.Position(), duration(start+length/2); (pos - want).Abs() > 3*time.Millisecond {
		t.Errorf("in the second pass, the time heard is %v, want %v", pos, want)
	}
	got = append(got, dev.play(t, int(frames(4*time.Second)+2*length)-half-4800)...)
	if pos, want := e.Position(), duration(int64(len(got)/2)-2*length); (pos - want).Abs() > 3*time.Millisecond {
		t.Errorf("past the passes, the time heard is %v, want %v", pos, want)
	}
	for f := int64(fadeFrames); f < int64(len(got)/2); f++ {
		var want float64
		switch {
		case f < start+length:
			want = countAt(f)
		case f < start+3*length:
			i := (f - start) % length
			want = countAt(start + i)
			if i < seamFrames {
				g := 0.5 - 0.5*math.Cos(math.Pi*(float64(i)+0.5)/seamFrames)
				want = (1-g)*countAt(start+length+i) + g*want
			}
		default:
			want = countAt(f - 2*length)
		}
		if v := float64(got[2*f]); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d plays %v, want %v", f, v, want)
		}
	}
}

// TestDeckLoopFailsPastItsStart plays the track as it is when the loop
// comes after the decoder passed its start.
func TestDeckLoopFailsPastItsStart(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a.wav")
	counting(t, a, 2*time.Second)
	e, dev, _ := newTestEngine(t)
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	l := newDeckLoop(frames(200*time.Millisecond), frames(100*time.Millisecond), 0)
	e.mu.Lock()
	e.decks[e.active].loopAt(l)
	e.mu.Unlock()
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	got := dev.play(t, int(frames(time.Second)))
	if !l.failed.Load() {
		t.Error("the loop didn't fail")
	}
	for f := int64(fadeFrames); f < int64(len(got)/2); f++ {
		if v, want := float64(got[2*f]), countAt(f); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d plays %v, want %v", f, v, want)
		}
	}
}

// TestDeckLoopLetGo plays on past the pass under way once its loop is let
// go.
func TestDeckLoopLetGo(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a.wav")
	counting(t, a, 12*time.Second)
	e, dev, _ := newTestEngine(t)
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	// Passes of 3 s, longer than the ring the decoder fills ahead.
	start, length := frames(time.Second), frames(3*time.Second)
	l := newDeckLoop(start, length, 0)
	e.mu.Lock()
	e.decks[e.active].loopAt(l)
	e.mu.Unlock()
	buffered(t, e, 0, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	// Half a second into the second pass, let go: the third doesn't come.
	dev.play(t, int(start+length+Rate/2))
	e.mu.Lock()
	e.letLoopsGo()
	e.mu.Unlock()
	got := dev.play(t, 3*Rate)
	if end := l.end.Load(); end != start+2*length {
		t.Errorf("the passes end at %d, want %d", end, start+2*length)
	}
	last := int64(len(got)/2) - 1
	if v, want := float64(got[2*last]), countAt(start+3*Rate+Rate/2-1); math.Abs(v-want) > 2e-6 {
		t.Errorf("past the loop let go, %v plays, want %v", v, want)
	}
}
