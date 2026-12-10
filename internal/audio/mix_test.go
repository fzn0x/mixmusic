package audio

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

// mixRecorder is a recorder that hears of crossfades that start at their
// frame.
type mixRecorder struct{ *recorder }

func (r mixRecorder) Mixed(url string) { r.add("mixed " + url) }

// newMixEngine is newTestEngine, whose events hear of Mixed.
func newMixEngine(t *testing.T) (*Engine, *fakeDevice, *recorder) {
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(fileOpener, dev.start, mixRecorder{rec})
	dev.e = e
	e.master = newSmoother(1, glide, Rate)
	unlimited(e)
	t.Cleanup(e.Close)
	return e, dev, rec
}

// level writes a track of d of v on both channels at path.
func level(t *testing.T, path string, d time.Duration, v float32) {
	t.Helper()
	pcm := make([]float32, 2*frames(d))
	for i := range pcm {
		pcm[i] = v
	}
	floatWAV(t, path, pcm)
}

// counting writes a track of d at path whose frame i is (i+1)/1e6, on
// both channels: which frame plays tells where it plays from.
func counting(t *testing.T, path string, d time.Duration) {
	t.Helper()
	pcm := make([]float32, 2*frames(d))
	for i := range pcm {
		pcm[i] = float32(i/2+1) / 1e6
	}
	floatWAV(t, path, pcm)
}

// mixing loads a, preloads b, and has the engine play a: both decks
// buffered.
func mixing(t *testing.T, e *Engine, a, b string) {
	t.Helper()
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	e.Preload(b, Cue{})
	buffered(t, e, 1, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
}

func TestEngineCrossfadeStartsAtItsFrame(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0.25)
	level(t, b, 3*time.Second, 0.5)
	e, dev, rec := newMixEngine(t)
	mixing(t, e, a, b)
	dev.play(t, 4800)
	const at = time.Second
	if err := e.Crossfade(b, 500*time.Millisecond, Cue{At: at}); err != nil {
		t.Fatal(err)
	}
	if e.Fading() {
		t.Error("the crossfade started before its frame")
	}
	got := dev.play(t, int(frames(at))+9600)
	first := -1
	for f := range len(got) / 2 {
		if got[2*f] > 0.25+1e-6 {
			first = 4800 + f
			break
		}
	}
	if want := int(frames(at)); first < want-quantum/2 || first > want+quantum/2+1 {
		t.Errorf("the fade starts at frame %d, want %d within half a quantum", first, want)
	}
	e.report()
	rec.waitFor(t, "mixed "+b)
	if !e.Fading() {
		t.Error("no crossfade after its frame")
	}
	if rec.has("ended") {
		t.Errorf("the mix told an end: %q", rec.events)
	}
}

func TestEngineCrossfadeStartsFromItsStart(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0)
	counting(t, b, 3*time.Second)
	e, dev, _ := newTestEngine(t)
	mixing(t, e, a, b)
	dev.play(t, 38*quantum) // whole quanta: the fade starts with the next
	start := 500 * time.Millisecond
	if err := e.Crossfade(b, 100*time.Millisecond, Cue{Start: start}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, e.active, ringFrames/2)
	got := dev.play(t, 9600)
	// Past the fade, the track plays at full level from start.
	f := 9000
	if want := float32(frames(start)+int64(f)+1) / 1e6; math.Abs(float64(got[2*f]-want)) > 1e-6 {
		t.Errorf("frame %d plays %v, want %v", f, got[2*f], want)
	}
}

func TestEngineCrossfadeWithoutMixEventsStartsAtOnce(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0.25)
	level(t, b, 3*time.Second, 0.5)
	e, _, _ := newTestEngine(t)
	mixing(t, e, a, b)
	if err := e.Crossfade(b, 500*time.Millisecond, Cue{At: 2 * time.Second}); err != nil {
		t.Fatal(err)
	}
	if !e.Fading() {
		t.Error("the crossfade waits for a frame no one hears of")
	}
}

func TestEngineMixStartsAsTheTrackEnds(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, time.Second, 0.25)
	level(t, b, 3*time.Second, 0.5)
	e, dev, rec := newMixEngine(t)
	mixing(t, e, a, b)
	waitDone(t, e, 0)
	// Past the end of the track that plays: it starts as that ends.
	if err := e.Crossfade(b, 500*time.Millisecond, Cue{At: 5 * time.Second}); err != nil {
		t.Fatal(err)
	}
	got := dev.play(t, Rate+Rate/2)
	e.report()
	rec.waitFor(t, "mixed "+b)
	if f := Rate + Rate/4; got[2*f] != 0.5 {
		t.Errorf("past the end, %v plays, want the next track's 0.5", got[2*f])
	}
	if rec.has("ended") {
		t.Errorf("the track that ended told it: %q", rec.events)
	}
}

func TestEngineSeekEndsTheCrossfade(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0.25)
	level(t, b, 3*time.Second, 0.5)
	e, dev, _ := newTestEngine(t)
	mixing(t, e, a, b)
	if err := e.Crossfade(b, 2*time.Second, Cue{Blend: &Blend{Speed: 1.1, Glide: time.Second}}); err != nil {
		t.Fatal(err)
	}
	dev.play(t, 9600)
	e.Seek(time.Second)
	if e.Fading() {
		t.Error("the crossfade goes on past a seek")
	}
	e.mu.Lock()
	gone, d := e.decks[1-e.active] == nil, e.decks[e.active]
	speed := d.speed
	e.mu.Unlock()
	if !gone || speed != 1 {
		t.Errorf("past the seek, the track fading out is gone: %v, the speed %v", gone, speed)
	}
	buffered(t, e, e.active, ringFrames/2)
	if got := dev.play(t, 4800); got[2*4000] != 0.5 {
		t.Errorf("past the seek, %v plays, want 0.5", got[2*4000])
	}
}

func TestEngineSeekCallsOffTheMix(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0.25)
	level(t, b, 3*time.Second, 0.5)
	e, dev, rec := newMixEngine(t)
	mixing(t, e, a, b)
	if err := e.Crossfade(b, 500*time.Millisecond, Cue{At: time.Second}); err != nil {
		t.Fatal(err)
	}
	e.Seek(0)
	buffered(t, e, e.active, ringFrames/2)
	got := dev.play(t, int(frames(1500*time.Millisecond)))
	for f := fadeFrames; f < len(got)/2; f++ {
		if got[2*f] != 0.25 {
			t.Fatalf("frame %d plays %v, the mix called off", f, got[2*f])
		}
	}
	e.report()
	if rec.has("mixed") || e.Fading() {
		t.Error("the mix started")
	}
}

func TestEngineBlendsAtASpeed(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0.25)
	level(t, b, 5*time.Second, 0.5)
	e, dev, _ := newTestEngine(t)
	mixing(t, e, a, b)
	blend := &Blend{Speed: 1.1, Glide: 200 * time.Millisecond, Swap: 200 * time.Millisecond, SwapFor: 50 * time.Millisecond}
	if err := e.Crossfade(b, 400*time.Millisecond, Cue{Speed: 1, Blend: blend}); err != nil {
		t.Fatal(err)
	}
	state := func() (speed float64, narrow int64, in, out deckFilter) {
		e.mu.Lock()
		defer e.mu.Unlock()
		d := e.decks[e.active]
		speed, narrow, in = d.speed, d.stretch.narrow, d.fx
		if o := e.decks[1-e.active]; o != nil {
			out = o.fx
		}
		return
	}
	dev.play(t, int(frames(100*time.Millisecond)))
	if speed, narrow, in, out := state(); speed != 1.1 || narrow != tightSearch || in.highHz != bassCut || out.highHz != 0 {
		t.Errorf("before the swap: at %v, a search of %d, high-passes at %v and %v", speed, narrow, in.highHz, out.highHz)
	}
	dev.play(t, int(frames(200*time.Millisecond)))
	if _, _, in, out := state(); in.highHz != 0 || out.highHz != bassCut {
		t.Errorf("past the swap: high-passes at %v and %v", in.highHz, out.highHz)
	}
	// Past the blend, the track glides back to its own speed.
	dev.play(t, int(frames(200*time.Millisecond)))
	e.report()
	if e.Fading() {
		t.Error("the blend didn't end")
	}
	speed, _, _, _ := state()
	if speed >= 1.1 || speed <= 1 {
		t.Errorf("gliding back, at %v", speed)
	}
	dev.play(t, int(frames(300*time.Millisecond)))
	if speed, narrow, in, _ := state(); speed != 1 || narrow != 0 || in.highHz != 0 {
		t.Errorf("past the glide, at %v, a search of %d, a high-pass at %v", speed, narrow, in.highHz)
	}
	if got := dev.play(t, 960); got[2*900] != 0.5 {
		t.Errorf("past the blend, %v plays, want 0.5", got[2*900])
	}
}

func TestEngineBlendSweeps(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	level(t, a, 3*time.Second, 0.25)
	level(t, b, 3*time.Second, 0.5)
	e, dev, _ := newTestEngine(t)
	mixing(t, e, a, b)
	if err := e.Crossfade(b, time.Second, Cue{Blend: &Blend{Sweep: true}}); err != nil {
		t.Fatal(err)
	}
	cutoffs := func() (low, high float64) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if o := e.decks[1-e.active]; o != nil {
			low = o.fx.lowHz
		}
		return low, e.decks[e.active].fx.highHz
	}
	dev.play(t, int(frames(250*time.Millisecond)))
	low1, high1 := cutoffs()
	dev.play(t, int(frames(500*time.Millisecond)))
	low2, high2 := cutoffs()
	if !(low1 < sweepTop && low2 < low1 && low2 > sweepBottom) || !(high1 < sweepBottom && high2 < high1 && high2 > openCut) {
		t.Errorf("the low-pass at %v then %v, the high-pass at %v then %v", low1, low2, high1, high2)
	}
}
