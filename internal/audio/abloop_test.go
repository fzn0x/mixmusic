package audio

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

// loopTrack loads a counting track of length d into a new engine, with its
// part from from to to repeated, and buffered.
func loopTrack(t *testing.T, d, from, to time.Duration) (*Engine, *fakeDevice) {
	t.Helper()
	a := filepath.Join(t.TempDir(), "a.wav")
	counting(t, a, d)
	e, dev, _ := newTestEngine(t)
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/4)
	if !e.SetLoop(from, to) {
		t.Fatal("the part isn't repeated")
	}
	buffered(t, e, 0, ringFrames/2)
	return e, dev
}

// wantLoop checks that got plays the part from start, of length frames,
// over and over: each frame where it should be, the jump from the part's
// end landing on its first sample, crossfaded in from the frames past it
// over seamFrames.
func wantLoop(t *testing.T, got []float32, start, length int64) {
	t.Helper()
	for f := int64(fadeFrames); f < int64(len(got)/2); f++ {
		i := f % length
		want := countAt(start + i)
		if f >= length && i < seamFrames {
			g := 0.5 - 0.5*math.Cos(math.Pi*(float64(i)+0.5)/seamFrames)
			want = (1-g)*countAt(start+length+i) + g*want
		}
		if v := float64(got[2*f]); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d plays %v, want %v (frame %d of the part)", f, v, want, i)
		}
	}
}

// TestEngineLoopsAPart plays the part from 1 s to 1.5 s over and over,
// each pass the part's own frames, with the jump from its end on the
// sample of its start, and the time heard inside it.
func TestEngineLoopsAPart(t *testing.T) {
	from, to := time.Second, 1500*time.Millisecond
	e, dev := loopTrack(t, 4*time.Second, from, to)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	length := frames(to - from)
	got := dev.play(t, int(5*length+length/2))
	wantLoop(t, got, frames(from), length)
	if pos := e.Position(); pos < from-3*time.Millisecond || pos > to+3*time.Millisecond {
		t.Errorf("the time heard is %v, outside the part %v to %v", pos, from, to)
	}
	if f, b, ok := e.Looping(); !ok || f != from || b != to {
		t.Errorf("Looping is %v, %v, %v", f, b, ok)
	}
}

// TestEngineLoopsOnAfterALoad loads the track anew inside the part, as one that
// goes on in other audio of its own does: it plays from there to the part's end,
// and repeats the part, the first time after a seek.
func TestEngineLoopsOnAfterALoad(t *testing.T) {
	from, to, at := time.Second, 1500*time.Millisecond, 1200*time.Millisecond
	e, dev := loopTrack(t, 4*time.Second, from, to)
	again := filepath.Join(t.TempDir(), "again.wav")
	counting(t, again, 4*time.Second)
	if err := e.Load(again, Cue{Start: at, LoopFrom: from, LoopTo: to}); err != nil {
		t.Fatal(err)
	}
	if now := e.Position(); now != at {
		t.Errorf("loaded, it is at %v", now)
	}
	buffered(t, e, 0, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	rest, length := int(frames(to-at)), int(frames(to-from))
	got := dev.play(t, rest+3*length)
	for f := fadeFrames; f < rest; f++ {
		if v, want := float64(got[2*f]), countAt(frames(at)+int64(f)); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d plays %v, want %v", f, v, want)
		}
	}
	// The seek costs the device a few buffers of silence.
	start, latest := rest, rest+Rate/20
	for start < latest && math.Abs(float64(got[2*start])-countAt(frames(from))) > 2e-6 {
		start++
	}
	if start == latest {
		t.Fatal("the part's start doesn't play after its end")
	}
	wantLoop(t, got[2*start:], frames(from), int64(length))
	if f, b, ok := e.Looping(); !ok || f != from || b != to {
		t.Errorf("Looping is %v, %v, %v", f, b, ok)
	}
}

// TestEngineLoopsAPartShorterThanABuffer repeats the shortest part,
// which is less than the ring the decoder fills ahead, and a part shorter
// than that isn't played.
func TestEngineLoopsAPartShorterThanABuffer(t *testing.T) {
	from := 500 * time.Millisecond
	e, dev := loopTrack(t, 2*time.Second, from, from+MinLoop)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	length := frames(MinLoop)
	if length >= ringFrames {
		t.Fatalf("the part's %d frames fill the ring", length)
	}
	wantLoop(t, dev.play(t, int(40*length)), frames(from), length)
	if e.SetLoop(from, from+MinLoop-time.Millisecond) {
		t.Error("a part shorter than MinLoop is repeated")
	}
}

// TestEngineLoopsALongPartBySeeking repeats a part too long to keep as
// the decoder does, by seeking from its end to its start: each pass is
// the part's frames, after a gap.
func TestEngineLoopsALongPartBySeeking(t *testing.T) {
	was := maxLoop
	maxLoop = 100 * time.Millisecond
	defer func() { maxLoop = was }()
	from, to := time.Second, 1500*time.Millisecond
	e, dev := loopTrack(t, 4*time.Second, from, to)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	length := frames(to - from)
	got := dev.play(t, int(length)+quantum)
	// The deck holds still at the part's end until the engine's loop
	// seeks it, then plays the part again.
	if d := e.decks[e.active]; d.loop.Load() != nil {
		t.Fatal("the decoder loops a part too long")
	}
	got = append(got, dev.play(t, int(length)/2+Rate/2)...)
	for f := int64(fadeFrames); f < length; f++ {
		if v, want := float64(got[2*f]), countAt(frames(from)+f); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d plays %v, want %v", f, v, want)
		}
	}
	var again int
	for f := length + quantum; f < int64(len(got)/2); f++ {
		if v := float64(got[2*f]); math.Abs(v-countAt(frames(from))) < 2e-6 {
			again = int(f)
			break
		}
	}
	if again == 0 {
		t.Fatal("the part doesn't play again")
	}
	for f := 0; f < Rate/4 && again+f < len(got)/2; f++ {
		if v, want := float64(got[2*(again+f)]), countAt(frames(from)+int64(f)); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d of the second pass plays %v, want %v", f, v, want)
		}
	}
}

// TestEngineClearLoop plays the track on past the part's end once the loop
// is cleared.
func TestEngineClearLoop(t *testing.T) {
	from, to := time.Second, 1500*time.Millisecond
	e, dev := loopTrack(t, 4*time.Second, from, to)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	length := frames(to - from)
	dev.play(t, int(2*length+length/2))
	e.ClearLoop()
	if _, _, ok := e.Looping(); ok {
		t.Fatal("it loops still")
	}
	got := dev.play(t, 3*Rate/2)
	// Past the gap of the seek, the track runs on, one frame to the next,
	// beyond the part's end.
	var last float64
	for f := len(got)/2 - Rate/2; f < len(got)/2; f++ {
		v := float64(got[2*f])
		if last > 0 && math.Abs(v-last-1e-6) > 2e-6 {
			t.Fatalf("frame %d plays %v after %v: the track doesn't run on", f, v, last)
		}
		last = v
	}
	if last <= countAt(frames(to)) {
		t.Errorf("the track plays %v, not past the part's end", last)
	}
}

// TestEngineLoopsToTheTracksEnd repeats a part that ends where the track
// does, which the decoder can't loop whole as it has no frames past it:
// the track doesn't end, and the part plays again from its start.
func TestEngineLoopsToTheTracksEnd(t *testing.T) {
	from := 1500 * time.Millisecond
	a := filepath.Join(t.TempDir(), "a.wav")
	counting(t, a, 2*time.Second)
	e, dev, rec := newTestEngine(t)
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/4)
	if !e.SetLoop(from, 2*time.Second) {
		t.Fatal("the part isn't repeated")
	}
	buffered(t, e, 0, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	// The part plays to its end, and no further: the engine's loop seeks
	// the deck back as soon as its ring runs dry, by then or a moment
	// later, and a device that asked past the end would have played the
	// first frames of the next pass before the test looks for them.
	dev.play(t, int(frames(500*time.Millisecond)))
	// The engine's loop seeks the deck back to the part's start.
	d := e.decks[e.active]
	waitFor(t, func() bool { return d.ring.Load().readable() > ringFrames/4 && d.ring.Load().start == frames(from) })
	got := dev.play(t, Rate/4)
	// What the device had of the old ring plays first.
	at := 0
	for at < len(got)/2 && math.Abs(float64(got[2*at])-countAt(frames(from))) > 2e-6 {
		at++
	}
	if at > 4*quantum {
		t.Fatalf("the part's first sample plays at frame %d", at)
	}
	for f := 0; f < Rate/8; f++ {
		if v, want := float64(got[2*(at+f)]), countAt(frames(from)+int64(f)); math.Abs(v-want) > 2e-6 {
			t.Fatalf("frame %d of the second pass plays %v, want %v", f, v, want)
		}
	}
	if rec.has("ended") {
		t.Error("the track ended")
	}
}
