package audio

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/volume"
)

// fakeDevice starts outputs that the test renders, frame for frame.
type fakeDevice struct {
	e      *Engine
	mu     sync.Mutex
	render func([]float32, int)
	failed func(error)
	// surround is whether the device has six channels, which an output
	// plays when the engine asks for them; asked is what it asked for
	// last, and channels what the output that plays plays.
	surround        bool
	asked, channels int
	starts          int
	stopped         bool
	fail            error // what starting returns, if set
}

func (f *fakeDevice) start(channels int, render func([]float32, int), failed func(error)) (Output, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	f.render, f.failed = render, failed
	f.asked, f.channels = channels, 2
	if channels == 6 && f.surround {
		f.channels = 6
	}
	f.starts++
	f.stopped = false
	return f, nil
}

func (f *fakeDevice) Stop() {
	f.mu.Lock()
	f.stopped = true
	f.render = nil
	f.mu.Unlock()
}

func (f *fakeDevice) Delay() time.Duration { return 0 }

// play renders n frames, as the device would ask for them, 480 at a time.
// The test renders much faster than the device would: before each, it
// waits for the decks that play to have the frames, as they would by then.
func (f *fakeDevice) play(t *testing.T, n int) []float32 {
	t.Helper()
	f.mu.Lock()
	render, ch := f.render, f.channels
	f.mu.Unlock()
	if render == nil {
		t.Fatal("no output plays")
	}
	out := make([]float32, ch*n)
	for at := 0; at < n; at += 480 {
		f.waitDecks(t, 480+quantum)
		render(out[ch*at:ch*min(at+480, n)], ch)
	}
	return out
}

// waitDecks waits for the decks that play to hold n frames of what they
// play, or their whole track: at a speed, the frames those take, and the
// stretch's windows and search beyond them. A deck held at the end of the
// part it repeats by seeking waits for the engine's loop to seek it back,
// as it would have by the device's next buffer.
func (f *fakeDevice) waitDecks(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ready := true
		f.e.mu.Lock()
		for i, d := range f.e.decks {
			l := f.e.levels[i]
			if d == nil || l.value == 0 && l.target == 0 {
				continue
			}
			need := int64(n)
			if d.speed != 1 {
				need = int64(math.Ceil(float64(n)*d.speed)) + stretchWindow + 2*stretchSearch
			}
			r := d.ring.Load()
			ready = ready && (r.readable() >= need || r.done.Load()) && !d.back.Load()
		}
		f.e.mu.Unlock()
		if ready {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the decks didn't fill")
		}
		time.Sleep(100 * time.Microsecond)
	}
}

func (f *fakeDevice) isStopped() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}

// recorder records an engine's events.
type recorder struct {
	mu     sync.Mutex
	events []string
	times  []time.Duration
	// length is the length told last.
	length time.Duration
	wake   chan struct{}
}

func newRecorder() *recorder { return &recorder{wake: make(chan struct{}, 1)} }

func (r *recorder) add(e string) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *recorder) Time(position, duration time.Duration) {
	r.mu.Lock()
	r.times, r.length = append(r.times, position), duration
	r.mu.Unlock()
}
func (r *recorder) Ended()                   { r.add("ended") }
func (r *recorder) Error(err error)          { r.add("error: " + err.Error()) }
func (r *recorder) Playing(playing bool)     { r.add(fmt.Sprint("playing ", playing)) }
func (r *recorder) Buffering(buffering bool) { r.add(fmt.Sprint("buffering ", buffering)) }
func (r *recorder) Interrupted()             { r.add("interrupted") }

func (r *recorder) has(e string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Contains(r.events, e)
}

// waitFor waits for an event that starts with prefix.
func (r *recorder) waitFor(t *testing.T, prefix string) string {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		r.mu.Lock()
		for _, e := range r.events {
			if strings.HasPrefix(e, prefix) {
				r.mu.Unlock()
				return e
			}
		}
		r.mu.Unlock()
		select {
		case <-r.wake:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatalf("no %q among %q", prefix, r.events)
		}
	}
}

// newTestEngine returns an engine at full volume, from the first sample,
// without its limiter (unlimited).
func newTestEngine(t *testing.T) (*Engine, *fakeDevice, *recorder) {
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(fileOpener, dev.start, rec)
	dev.e = e
	e.master = newSmoother(1, glide, Rate)
	unlimited(e)
	t.Cleanup(e.Close)
	return e, dev, rec
}

// unlimited has e play without its limiter, for the tests of what plays
// before it, which compare what plays with the tracks' own samples: the
// test tracks pass its ceiling, stereo-cues-front up to 1.06 of full
// scale. limiter_test.go tests the limiter, in the engine too.
func unlimited(e *Engine) {
	e.mu.Lock()
	e.limit.off = true
	e.mu.Unlock()
}

// buffered waits until the active deck holds n frames, or its whole track.
func buffered(t *testing.T, e *Engine, i, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.mu.Lock()
		d := e.decks[i]
		e.mu.Unlock()
		if d != nil {
			r := d.ring.Load()
			if r.readable() >= int64(n) || r.done.Load() {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the deck didn't fill")
		}
		time.Sleep(time.Millisecond)
	}
}

// fadeFrames is how many frames playing fades in over.
var fadeFrames = int(frames(pauseFade))

func TestEnginePlaysTrack(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev, rec := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	got := dev.play(t, len(want)/2+4800)
	// After the fade in, the track itself, then silence.
	for i := 2 * fadeFrames; i < len(want); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v", i/2, got[i], want[i])
		}
	}
	for i := len(want); i < len(got); i++ {
		if got[i] != 0 {
			t.Fatalf("frame %d after the end: %v", i/2, got[i])
		}
	}
	rec.waitFor(t, "ended")
	if !rec.has("playing true") || !rec.has("playing false") {
		t.Errorf("events %q", rec.events)
	}
	if p := e.Position(); p < duration(int64(len(want)/2))-time.Millisecond {
		t.Errorf("position %v at the end", p)
	}
}

// TestEngineEndsAStreamCutInItsLastMoment tells a track whose stream broke
// off in its last moment ended, not failed, and plays it again from its
// start.
func TestEngineEndsAStreamCutInItsLastMoment(t *testing.T) {
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(cutOpener(t, cuesFront, 1000, errors.New("the network failed while loading the audio")), dev.start, rec)
	dev.e = e
	t.Cleanup(e.Close)
	if err := e.Load("x", Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	dev.play(t, 4*Rate)
	rec.waitFor(t, "ended")
	rec.mu.Lock()
	for _, ev := range rec.events {
		if strings.HasPrefix(ev, "error: ") {
			t.Errorf("events %q", rec.events)
			break
		}
	}
	rec.mu.Unlock()
	e.Seek(0)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	if out := dev.play(t, Rate); !slices.ContainsFunc(out, func(s float32) bool { return s != 0 }) {
		t.Error("nothing sounds from the start again")
	}
}

// TestEngineTellsWhenReady tells the player once of a track that loaded
// paused, as it is ready: where it waits, and how long it is.
func TestEngineTellsWhenReady(t *testing.T) {
	e, _, rec := newTestEngine(t)
	e.Load(cuesFront, Cue{Start: 500 * time.Millisecond})
	told := func() (n int, last time.Duration) {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		if n = len(rec.times); n > 0 {
			last = rec.times[n-1]
		}
		return n, last
	}
	length := func() time.Duration {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		return rec.length
	}
	for deadline := time.Now().Add(5 * time.Second); length() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the player wasn't told how long the track is")
		}
	}
	n, at := told()
	if at.Round(10*time.Millisecond) != 500*time.Millisecond {
		t.Errorf("told it waits at %v", at)
	}
	// Nothing more comes as the engine looks again, at each tick.
	time.Sleep(tick + tick/2)
	if again, _ := told(); again != n {
		t.Errorf("told %d times more while it waits paused", again-n)
	}
}

func TestEnginePauseHolds(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev, rec := newTestEngine(t)
	e.Load(cuesFront, Cue{})
	buffered(t, e, 0, ringFrames/2)
	e.Play()
	dev.play(t, 9600)
	e.Pause()
	rec.waitFor(t, "playing false")
	tail := dev.play(t, 4800)
	// It fades out, then holds silent.
	for i := 2 * fadeFrames; i < len(tail); i++ {
		if tail[i] != 0 {
			t.Fatalf("frame %d after the pause: %v", i/2, tail[i])
		}
	}
	held := e.Position()
	dev.play(t, 4800)
	if p := e.Position(); p != held {
		t.Errorf("position %v while paused, was %v", p, held)
	}
	at := int(frames(held))
	e.Play()
	got := dev.play(t, 4800)
	// From where it held, after the fade in.
	for i := 2 * fadeFrames; i < len(got); i++ {
		if got[i] != want[2*at+i] {
			t.Fatalf("frame %d after playing again: %v, want %v", i/2, got[i], want[2*at+i])
		}
	}
}

func TestEngineCrossfade(t *testing.T) {
	a, b := reference(t, cuesFront), reference(t, speech)
	e, dev, rec := newTestEngine(t)
	e.Load(cuesFront, Cue{})
	buffered(t, e, 0, ringFrames/2)
	e.Play()
	// A whole number of quanta: the fade starts with the next one.
	at := 188 * quantum
	dev.play(t, at)
	e.Preload(speech, Cue{})
	buffered(t, e, 1, ringFrames/2)
	const fade = 300 * time.Millisecond
	if err := e.Crossfade(speech, fade, Cue{}); err != nil {
		t.Fatal(err)
	}
	n := int(frames(fade)) + 4800
	got := dev.play(t, n)
	// The same gains, from the same frames.
	gains := newEvenFade(frames(fade))
	for f := range n {
		ga, gb := gains.next()
		wa, wb := float32(ga), float32(gb)
		for c := range 2 {
			want := float32(0) + a[2*(at+f)+c]*wa
			want += b[2*f+c] * wb
			if got[2*f+c] != want {
				t.Fatalf("frame %d of the fade: %v, want %v", f, got[2*f+c], want)
			}
		}
	}
	time.Sleep(fade)
	e.report()
	if rec.has("ended") {
		t.Error("the track that faded out ended the playback")
	}
	if e.Position() != duration(int64(n)) {
		t.Errorf("position %v, want %v", e.Position(), duration(int64(n)))
	}
}

func TestEngineLoadTakesThePreload(t *testing.T) {
	want := reference(t, speech)
	e, dev, _ := newTestEngine(t)
	e.Load(cuesFront, Cue{})
	e.Preload(speech, Cue{})
	buffered(t, e, 1, ringFrames/2)
	if err := e.Load(speech, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	// No waiting: the preload is there.
	got := dev.play(t, 4800)
	for i := 2 * fadeFrames; i < len(got); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v", i/2, got[i], want[i])
		}
	}
}

func TestEngineUnload(t *testing.T) {
	want := reference(t, speech)
	e, dev, rec := newTestEngine(t)
	e.Load(cuesFront, Cue{Autoplay: true})
	buffered(t, e, 0, ringFrames/2)
	e.Preload(speech, Cue{})
	buffered(t, e, 1, ringFrames/2)
	e.mu.Lock()
	preloaded := e.decks[1]
	e.mu.Unlock()
	// A whole number of quanta: nothing rendered waits to play.
	dev.play(t, 188*quantum)
	e.Unload()
	for i, s := range dev.play(t, 4800) {
		if s != 0 {
			t.Fatalf("frame %d after Unload: %v", i/2, s)
		}
	}
	if rec.has("playing false") {
		t.Error("Unload told that the engine paused")
	}
	if p := e.Position(); p != 0 {
		t.Errorf("position %v after Unload", p)
	}
	// The preload stays, for the next track.
	if err := e.Load(speech, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	took := e.decks[e.active] == preloaded
	pending := len(e.pending) / 2
	e.mu.Unlock()
	if !took {
		t.Error("Load didn't take the preload")
	}
	got := dev.play(t, 4800)[2*pending:]
	for i := 2 * fadeFrames; i < len(got); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v", i/2, got[i], want[i])
		}
	}
}

func TestEngineSeek(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev, _ := newTestEngine(t)
	e.Load(cuesFront, Cue{Autoplay: true})
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, 4800)
	e.Seek(2 * time.Second)
	if p := e.Position(); p != 2*time.Second {
		t.Errorf("position %v right after the seek", p)
	}
	// What the engine rendered before the seek plays first.
	e.mu.Lock()
	pending := len(e.pending) / 2
	e.mu.Unlock()
	got := dev.play(t, len(want)/2-2*Rate+4800)
	heard := got[2*pending:]
	for len(heard) > 0 && heard[len(heard)-1] == 0 && heard[len(heard)-2] == 0 {
		heard = heard[:len(heard)-2]
	}
	checkFrom(t, heard, want, 2*Rate, "after the seek")
}

func TestEngineOutputFailures(t *testing.T) {
	t.Run("can't start", func(t *testing.T) {
		e, dev, rec := newTestEngine(t)
		dev.fail = errors.New("no audio output device")
		e.Load(cuesFront, Cue{})
		if err := e.Play(); err == nil {
			t.Fatal("Play played without an output")
		}
		rec.waitFor(t, "error: no audio output device")
	})
	t.Run("stops", func(t *testing.T) {
		e, dev, rec := newTestEngine(t)
		e.Load(cuesFront, Cue{Autoplay: true})
		buffered(t, e, 0, 4800)
		dev.play(t, 4800)
		dev.failed(errors.New("the device went away"))
		rec.waitFor(t, "error: "+ErrNoOutput.Error())
		if !dev.isStopped() {
			t.Error("the failed output wasn't stopped")
		}
	})
	// The system took the audio, as for a phone call: the engine pauses,
	// with no error, and plays again on a new output once asked.
	t.Run("interrupted", func(t *testing.T) {
		e, dev, rec := newTestEngine(t)
		e.Load(cuesFront, Cue{Autoplay: true})
		buffered(t, e, 0, 4800)
		dev.play(t, 4800)
		dev.failed(fmt.Errorf("output: the phone's audio output stopped: %w", ErrInterrupted))
		rec.waitFor(t, "interrupted")
		if !rec.has("playing false") {
			t.Error("it doesn't tell that it paused")
		}
		if !dev.isStopped() {
			t.Error("the interrupted output wasn't stopped")
		}
		if rec.has("error: " + ErrNoOutput.Error()) {
			t.Error("an interruption was told as an error")
		}
		if err := e.Play(); err != nil {
			t.Fatal(err)
		}
		if dev.starts != 2 {
			t.Errorf("%d starts, want a new output after the interruption", dev.starts)
		}
	})
}

func TestEngineReleasesIdleOutput(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	e.Load(cuesFront, Cue{Autoplay: true})
	buffered(t, e, 0, 4800)
	dev.play(t, 4800)
	e.Pause()
	dev.play(t, int(frames(idleTime))+4800)
	deadline := time.Now().Add(2 * time.Second)
	for !dev.isStopped() {
		if time.Now().After(deadline) {
			t.Fatal("the output still plays after a second of silence")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Playing again starts it again.
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	if dev.starts != 2 {
		t.Errorf("%d starts", dev.starts)
	}
}

func TestEngineVolume(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev, _ := newTestEngine(t)
	e.SetVolume(0.5)
	e.Load(cuesFront, Cue{Autoplay: true})
	buffered(t, e, 0, ringFrames/2)
	got := dev.play(t, Rate)
	// After the glide, the gain of the middle of the slider, about -30 dB.
	g := volume.Gain(0.5)
	for i := Rate; i < 2*Rate; i++ {
		if d := float64(got[i]) - float64(want[i])*g; d > 1e-6 || d < -1e-6 {
			t.Fatalf("frame %d: %v, want %v", i/2, got[i], float64(want[i])*g)
		}
	}
}

func TestEngineStop(t *testing.T) {
	e, dev, rec := newTestEngine(t)
	e.Load(cuesFront, Cue{Autoplay: true})
	buffered(t, e, 0, 4800)
	dev.play(t, 4800)
	e.Stop()
	if !dev.isStopped() {
		t.Error("the output plays after Stop")
	}
	rec.waitFor(t, "playing false")
	if e.Position() != 0 {
		t.Errorf("position %v after Stop", e.Position())
	}
}
