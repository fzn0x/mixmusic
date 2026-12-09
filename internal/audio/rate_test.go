package audio

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// toneAt is secs seconds of a sine of hz in stereo at rate, as 16 bits
// hold it, and the file of 16-bit WAV of it in dir, of the name.
func toneAt(t *testing.T, dir, name string, rate int, hz, secs float64) (string, []float32) {
	t.Helper()
	n := int(secs * float64(rate))
	pcm := make([]float32, 2*n)
	for f := range n {
		v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(f)/float64(rate)))
		pcm[2*f], pcm[2*f+1] = v, v
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, wavOf(rate, 2, pcm), 0o644); err != nil {
		t.Fatal(err)
	}
	want := make([]float32, len(pcm))
	for i, v := range pcm {
		want[i] = float32(int16(max(-1, min(1, v))*32767)) / (1 << 15)
	}
	return path, want
}

// upward counts the times the left channel of frames goes from below 0 to
// 0 or above: a sine's cycles.
func upward(frames []float32) int {
	n := 0
	for i := 2; i < len(frames); i += 2 {
		if frames[i-2] < 0 && frames[i] >= 0 {
			n++
		}
	}
	return n
}

// waitRate waits for the active deck's ring to be of rate, and returns it.
func waitRate(t *testing.T, e *Engine, rate int) *ring {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.mu.Lock()
		var r *ring
		if d := e.decks[e.active]; d != nil {
			r = d.ring.Load()
		}
		e.mu.Unlock()
		if r != nil && r.rate == rate {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("the active deck never decoded at %d Hz", rate)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestExactPlaysAtTheTrackRate plays a track of 44.1 kHz: shared, the
// output is asked for 48 kHz, which the deck converts the track to; exact,
// for 44.1 kHz, which the deck decodes it at, and it reaches the output
// sample for sample, as the file holds it (#657).
func TestExactPlaysAtTheTrackRate(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2})
	path, want := toneAt(t, t.TempDir(), "tone44.wav", 44100, 1000, 0.5)
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitRate(t, e, Rate)
	if o := x.asked(); len(o) != 1 || o[0].Rate != Rate {
		t.Fatalf("shared, the output was asked for %+v", o)
	}
	e.Stop()

	e.SetExact(true)
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitRate(t, e, 44100)
	o := x.asked()
	if last := o[len(o)-1]; last.Rate != 44100 || last.Bits != 16 {
		t.Fatalf("exact, the output was asked for %+v", last)
	}
	got := x.play(t, len(want)/2)
	from := 2 * int(framesAt(pauseFade, 44100))
	for i := from; i < len(want); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v", i/2, got[i], want[i])
		}
	}
	e.mu.Lock()
	rate := e.rate
	e.mu.Unlock()
	if rate != 44100 {
		t.Errorf("the engine plays at %d Hz", rate)
	}
}

// TestExactRateTheDeviceTakes plays a track of 44.1 kHz on an output that
// plays at 88.2 kHz in its place, as a device that doesn't take 44.1 kHz
// does: the engine plays at 88.2 kHz, the deck converting the track to
// it, its tone at its own pitch.
func TestExactRateTheDeviceTakes(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{Exclusive: true, Bits: 24, Channels: 2, Rate: 88200})
	e.SetExact(true)
	path, _ := toneAt(t, t.TempDir(), "tone44.wav", 44100, 1000, 0.5)
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitRate(t, e, 88200)
	if o := x.asked(); len(o) != 1 || o[0].Rate != 44100 {
		t.Fatalf("the outputs were asked for %+v", o)
	}
	got := x.play(t, 88200/4)
	// A quarter of a second of 1 kHz, from where the fade in is over.
	if n := upward(got); n < 248 || n > 251 {
		t.Errorf("%d cycles of the tone in a quarter of a second at 88.2 kHz, want 250", n)
	}
	l, _ := e.Loaded()
	if l.Rate != 88200 || l.Played.Rate != 88200 || l.Format.SampleRate != 44100 {
		t.Errorf("loaded %+v", l)
	}
}

// TestExactOpensForTheRate plays a track of 44.1 kHz and then one of 96
// kHz: the output opens again for the second, which holds silent until it
// does, and then plays sample for sample from its start.
func TestExactOpensForTheRate(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2})
	e.SetExact(true)
	dir := t.TempDir()
	first, _ := toneAt(t, dir, "tone44.wav", 44100, 1000, 0.5)
	second, want := toneAt(t, dir, "tone96.wav", 96000, 500, 0.5)
	if err := e.Load(first, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	x.play(t, 4410)
	if err := e.Load(second, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitRate(t, e, 96000)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if o := x.asked(); o[len(o)-1].Rate == 96000 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no output for 96 kHz: %+v", x.asked())
		}
		time.Sleep(5 * time.Millisecond)
	}
	got := x.play(t, len(want)/2)
	from := 2 * int(framesAt(pauseFade, 96000))
	for i := from; i < len(want); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v: the track from its start, as it is", i/2, got[i], want[i])
		}
	}
}

// TestRateHoldsAMisfit holds a deck whose ring is of another rate than the
// engine plays at: it reads nothing, and isn't late.
func TestRateHoldsAMisfit(t *testing.T) {
	e, x, rec := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2})
	path, _ := toneAt(t, t.TempDir(), "tone44.wav", 44100, 1000, 0.5)
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitRate(t, e, Rate)
	x.play(t, 960)
	e.mu.Lock()
	d := e.decks[e.active]
	// The deck decodes at another rate, as while it waits for an output
	// that plays at it.
	held := newRingAt(0, 2, 44100)
	held.writeFrom(make([]float32, 2*4410), func(<-chan struct{}) bool { return false })
	d.mu.Lock()
	d.hz = 44100
	d.ring.Store(held)
	d.mu.Unlock()
	e.mu.Unlock()
	e.render(make([]float32, 2*960), 2)
	if n := held.read.Load(); n != 0 {
		t.Errorf("the deck played %d frames held", n)
	}
	e.mu.Lock()
	late := e.underrun
	e.mu.Unlock()
	if late || rec.has("buffering true") {
		t.Error("a deck held is late")
	}
}

// TestRatedStages has the stages that follow the decks play at 96 kHz as
// at Rate: the equalizer boosts a band at its frequency, and the analyser
// draws a tone in the bin it does at Rate.
func TestRatedStages(t *testing.T) {
	const hz = 1000
	tone := func(rate, n int) []float32 {
		out := make([]float32, 2*n)
		for f := range n {
			v := float32(0.25 * math.Sin(2*math.Pi*hz*float64(f)/float64(rate)))
			out[2*f], out[2*f+1] = v, v
		}
		return out
	}
	rms := func(b []float32) float64 {
		var s float64
		for _, v := range b {
			s += float64(v) * float64(v)
		}
		return math.Sqrt(s / float64(len(b)))
	}
	boost := func(rate int) float64 {
		eq := newEqualizer()
		eq.rated(rate)
		var gains [len(Bands)]float64
		gains[5] = 6 // 1 kHz
		eq.set(true, gains, 0)
		in := tone(rate, rate/2)
		out := append([]float32(nil), in...)
		for i := 0; i < len(out); i += 2 * quantum {
			eq.process(out[i:min(i+2*quantum, len(out))], 2)
		}
		// The last tenth, where the gain settled.
		k := len(out) / 10
		return 20 * math.Log10(rms(out[len(out)-k:])/rms(in[len(in)-k:]))
	}
	at48, at96 := boost(Rate), boost(96000)
	if math.Abs(at48-at96) > 0.05 || math.Abs(at96-6) > 0.3 {
		t.Errorf("1 kHz boosted %.2f dB at 48 kHz, %.2f dB at 96 kHz", at48, at96)
	}

	peak := func(rate int) int {
		a := newAnalyser()
		a.rated(rate)
		in := tone(rate, rate/10)
		for i := 0; i+2*quantum <= len(in); i += 2 * quantum {
			a.writeInput(in[i:i+2*quantum], 2)
		}
		var out Analysis
		for range 20 {
			a.written++
			a.analyse(&out)
		}
		best := 0
		for k, b := range out.Bytes {
			if b > out.Bytes[best] {
				best = k
			}
		}
		return best
	}
	if p48, p96 := peak(Rate), peak(96000); p48 != p96 {
		t.Errorf("1 kHz peaks in bin %d at 48 kHz, %d at 96 kHz", p48, p96)
	}
}

// TestRatedHeard keeps what played at Rate, whatever the engine plays at.
func TestRatedHeard(t *testing.T) {
	var h heardRing
	h.rated(96000)
	buf := make([]float32, 2*quantum)
	for range 100 {
		h.write(buf, 2)
	}
	// 12,800 frames at 96 kHz are 6,400 at Rate, less what the converter
	// holds back.
	if h.n < 6400-200 || h.n > 6400 {
		t.Errorf("%d frames kept of 12,800 at 96 kHz", h.n)
	}
}

// TestStretchAtRate plays a tone at 1.5× from a ring of 96 kHz: the
// stretch's windows are as long as at Rate, twice the frames, and the
// tone keeps its pitch.
func TestStretchAtRate(t *testing.T) {
	if g := gridOf(96000); g.z != 2 || g.window != 2*stretchWindow {
		t.Fatalf("the grid of 96 kHz: %+v", g)
	}
	if g := gridOf(44100); g.z != 1 {
		t.Fatalf("the grid of 44.1 kHz: z %d", g.z)
	}
	if g := gridOf(768000); g.z != 16 {
		t.Fatalf("the grid of 768 kHz: z %d", g.z)
	}
	const rate, hz = 96000, 1000
	n := rate * 2
	in := make([]float32, 2*n)
	for f := range n {
		v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(f)/rate))
		in[2*f], in[2*f+1] = v, v
	}
	r := newRingAt(0, 2, rate)
	written := 0
	var s stretcher
	var out []float32
	buf := make([]float32, 2*quantum)
	for len(out) < 2*rate/2 {
		if k := min(int(r.size-r.readable()), n-written); k > 0 {
			written += r.writeFrom(in[2*written:2*(written+k)], func(<-chan struct{}) bool { return false })
		}
		if written == n {
			r.done.Store(true)
		}
		k := s.read(r, buf, 1.5)
		if k == 0 {
			break
		}
		out = append(out, buf[:2*k]...)
	}
	// Half a second of it, past the first windows.
	tail := out[len(out)/2:]
	secs := float64(len(tail)/2) / rate
	if c := float64(upward(tail)) / secs; math.Abs(c-hz) > 15 {
		t.Errorf("the tone at 1.5× plays at %.0f Hz, want %d", c, hz)
	}
}

// TestExactFollows has a track that Preload armed follow the one that
// plays while exact: on its next sample, sample for sample, at the same
// rate; at another, which the output would open again for, it follows
// nothing, and the track before ends.
func TestExactFollows(t *testing.T) {
	for _, c := range []struct {
		name    string
		rate    int
		follows bool
	}{{"the same rate", 44100, true}, {"another rate", 96000, false}} {
		t.Run(c.name, func(t *testing.T) {
			e, x, rec := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2})
			e.SetExact(true)
			dir := t.TempDir()
			first, a := toneAt(t, dir, "a.wav", 44100, 1000, 0.25)
			next, b := toneAt(t, dir, "b.wav", c.rate, 500, 0.25)
			if err := e.Load(first, Cue{Autoplay: true}); err != nil {
				t.Fatal(err)
			}
			waitRate(t, e, 44100)
			e.Preload(next, Cue{Follow: true})
			buffered(t, e, 1, len(b)/2)
			join := len(a) / 2
			got := x.play(t, join+4410)
			e.report()
			if !c.follows {
				rec.waitFor(t, "ended")
				if rec.has("followed " + next) {
					t.Error("a track of another rate followed")
				}
				return
			}
			want := append(append([]float32(nil), a...), b[:2*4410]...)
			from := 2 * int(framesAt(pauseFade, 44100))
			for i := from; i < len(got); i++ {
				if got[i] != want[i] {
					t.Fatalf("frame %d, %d from the join: %v, want %v", i/2, i/2-join, got[i], want[i])
				}
			}
			rec.waitFor(t, "followed "+next)
		})
	}
}

// heldOutput is an output that holds delay of what it was given, and
// tells when it stopped.
type heldOutput struct {
	delay   time.Duration
	stopped chan struct{}
}

func (o heldOutput) Stop()                { close(o.stopped) }
func (o heldOutput) Delay() time.Duration { return o.delay }

// TestDrain has an output that stops for another play what it holds
// first, the engine rendering silence meanwhile, rather than cut it.
func TestDrain(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{})
	path, _ := toneAt(t, t.TempDir(), "tone.wav", Rate, 1000, 0.5)
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	x.play(t, 960)
	out := heldOutput{delay: 60 * time.Millisecond, stopped: make(chan struct{})}
	start := time.Now()
	done := make(chan struct{})
	go func() {
		e.drain(out)
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	buf := make([]float32, 2*480)
	e.render(buf, 2)
	for i, v := range buf {
		if v != 0 {
			t.Fatalf("sample %d is %v while the output drains", i, v)
		}
	}
	<-done
	select {
	case <-out.stopped:
	default:
		t.Fatal("the output didn't stop")
	}
	if d := time.Since(start); d < out.delay {
		t.Errorf("stopped after %v, before what it held played", d)
	}
}
