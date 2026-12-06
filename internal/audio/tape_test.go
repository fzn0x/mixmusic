package audio

import (
	"math"
	"testing"
)

// toneDeck returns a deck of a stereo sine of hz, n frames of it in its
// ring, which ends there when ended, in mood m.
func toneDeck(n int, hz float64, ended bool, m Mood) *deck {
	d := surroundDeck(2, n, func(f, c int) float32 {
		return float32(0.5 * math.Sin(2*math.Pi*hz*float64(f)/Rate))
	}, nil)
	d.ring.Load().done.Store(ended)
	d.take(tune{mood: m, reels: newReels(m.Shift)})
	return d
}

// readDeck reads up to n frames of d, a quantum at a time, as the engine
// does, and returns them.
func readDeck(d *deck, n int) []float32 {
	r := d.ring.Load()
	ch := r.channels
	out := make([]float32, 0, ch*n)
	buf := make([]float32, ch*quantum)
	for len(out) < ch*n {
		k := d.read(r, buf[:ch*min(quantum, n-len(out)/ch)])
		out = append(out, buf[:ch*k]...)
		if k == 0 {
			break
		}
	}
	return out
}

// pitch returns the frequency of the tone on the left of buf, stereo, from
// its rising zero crossings.
func pitch(buf []float32) float64 {
	first, last, rises := -1, -1, 0
	for f := 1; f < len(buf)/2; f++ {
		if buf[2*f-2] < 0 && buf[2*f] >= 0 {
			if first < 0 {
				first = f
			} else {
				rises++
			}
			last = f
		}
	}
	return float64(rises) * Rate / float64(last-first)
}

// TestTapeShiftsPitch plays a tone of 1 kHz in Slowed and in Nightcore:
// 0.85 and 1.25 of it, as long as the stretch's frames take at those
// rates, every frame of them.
func TestTapeShiftsPitch(t *testing.T) {
	const n = Rate / 2
	for _, c := range []struct {
		name string
		m    Mood
		hz   float64
	}{{"slowed", Slowed, 850}, {"nightcore", Nightcore, 1250}} {
		d := toneDeck(n, 1000, true, c.m)
		got := readDeck(d, 2*n)
		if hz := pitch(got[2*Rate/50 : len(got)-2*Rate/50]); math.Abs(hz-c.hz) > 1 {
			t.Errorf("%s: a tone of 1 kHz plays at %.1f Hz, want %v", c.name, hz, c.hz)
		}
		if want := int(math.Ceil(n / c.m.Shift)); len(got)/2 != want {
			t.Errorf("%s: %d frames of the track play as %d, want %d", c.name, n, len(got)/2, want)
		}
		r := d.ring.Load()
		if d.pending(r) || !d.played(r) {
			t.Errorf("%s: the tape still has frames to play after its end", c.name)
		}
	}
}

// TestTapeHeard tells where the track is as heard: where the stretch is,
// less what the tape holds back, a frame of the track for each shift of a
// frame heard.
func TestTapeHeard(t *testing.T) {
	for _, m := range []Mood{Slowed, Nightcore} {
		d := toneDeck(Rate, 440, false, m)
		readDeck(d, 20000)
		if got, want := d.heard(), int64(math.Round(20000*m.Shift)); got < want-2 || got > want+2 {
			t.Errorf("at %v, 20000 frames heard are frame %d of the track, want %d", m.Shift, got, want)
		}
		if got := d.rate(); got != m.Shift {
			t.Errorf("at %v, the deck's rate is %v", m.Shift, got)
		}
	}
}

// TestTapeOff plays a track with no mood sample for sample as the ring
// has it, and so again once a mood went.
func TestTapeOff(t *testing.T) {
	const n = Rate / 2
	d := toneDeck(n, 440, false, Mood{})
	want := make([]float32, 2*n)
	d.ring.Load().readTo(want)
	d = toneDeck(n, 440, false, Mood{})
	if got := readDeck(d, 4*quantum); !equalFloats(got, want[:len(got)]) {
		t.Fatal("no mood changed the samples")
	}
	d.take(tune{mood: Slowed, reels: newReels(Slowed.Shift)})
	readDeck(d, 20*quantum)
	d.take(tune{})
	readDeck(d, 10*quantum) // the fades, of 5 ms each
	r := d.ring.Load()
	if !d.tape.idle(d.reels) {
		t.Fatal("the tape still plays with no mood")
	}
	at := r.read.Load()
	got := readDeck(d, 4*quantum)
	if !equalFloats(got, want[2*at:2*at+int64(len(got))]) {
		t.Error("with the mood gone, the deck doesn't play the ring as it is")
	}
}

func equalFloats(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTapeFades fades the tape out and in as a mood comes and goes while
// the track plays, rather than jump: a tone of 100 Hz moves by no more
// than it does, and a fade, between two samples.
func TestTapeFades(t *testing.T) {
	d := toneDeck(Rate, 100, false, Mood{})
	var got []float32
	got = append(got, readDeck(d, 10*quantum)...)
	d.take(tune{mood: Slowed, reels: newReels(Slowed.Shift)})
	got = append(got, readDeck(d, 20*quantum)...)
	d.take(tune{mood: Nightcore, reels: newReels(Nightcore.Shift)})
	got = append(got, readDeck(d, 20*quantum)...)
	d.take(tune{})
	got = append(got, readDeck(d, 20*quantum)...)
	// The tone's steepest step, at 1.25×, and a fade's.
	most := 0.5*2*math.Pi*125/Rate + 0.5/tapeFade
	for f := 1; f < len(got)/2; f++ {
		if step := math.Abs(float64(got[2*f] - got[2*f-2])); step > most*1.1 {
			t.Fatalf("frame %d steps by %.4f, more than %.4f", f, step, most)
		}
	}
}

// TestTapeKeepsItsReels plays on the reels it has as the same shift is
// asked again, without fading.
func TestTapeKeepsItsReels(t *testing.T) {
	d := toneDeck(Rate, 440, false, Slowed)
	readDeck(d, 4*quantum)
	reels := d.reels
	d.take(tune{mood: Slowed, reels: newReels(Slowed.Shift)})
	if d.reels != reels {
		t.Error("the same shift took new reels")
	}
	readDeck(d, quantum)
	if d.tape.fadeOut != 0 || d.tape.fadeIn != 0 {
		t.Error("the same shift faded")
	}
}

// TestTapeSpeed slows the stretch under a shift so that the two play no
// faster than MaxSpeed: 3× in Nightcore plays at 2.4× on the tape.
func TestTapeSpeed(t *testing.T) {
	d := toneDeck(Rate, 440, false, Nightcore)
	d.speed = MaxSpeed
	if d.tempo() != 2.4 || math.Abs(d.rate()-MaxSpeed) > 1e-12 {
		t.Errorf("3× in Nightcore plays at %v on the tape, heard at %v", d.tempo(), d.rate())
	}
	d = toneDeck(Rate, 440, false, Slowed)
	d.speed = 0.5
	if d.tempo() != 0.5 || d.rate() != 0.5*Slowed.Shift {
		t.Errorf("0.5× slowed plays at %v, heard at %v", d.tempo(), d.rate())
	}
}

// TestTapeLive plays a live stream as it is, whatever its mood: it comes
// only as fast as it is broadcast.
func TestTapeLive(t *testing.T) {
	const n = 4 * quantum
	d := toneDeck(n, 440, false, Nightcore)
	want := make([]float32, 2*n)
	d.ring.Load().readTo(want)
	d = toneDeck(n, 440, false, Nightcore)
	d.live.Store(true)
	if got := readDeck(d, n); !equalFloats(got, want) {
		t.Error("a live stream plays on the tape")
	}
	if d.rate() != 1 {
		t.Errorf("a live stream plays at %v", d.rate())
	}
}

// TestNewReels makes no reels for no shift, and refuses shifts out of the
// speeds there are.
func TestNewReels(t *testing.T) {
	for _, shift := range []float64{0, 1, math.NaN(), 0.1, 4, 1.00001} {
		if r := newReels(shift); r != nil {
			t.Errorf("reels at %v", shift)
		}
	}
	if r := newReels(Slowed.Shift); r == nil || r.shift != 0.85 {
		t.Errorf("Slowed's reels are %+v", r)
	}
}

// TestTapeAllocatesNothing reads a deck in Slowed without allocating.
func TestTapeAllocatesNothing(t *testing.T) {
	d := toneDeck(ringFrames, 440, false, Slowed)
	r := d.ring.Load()
	buf := make([]float32, 2*quantum)
	d.read(r, buf)
	if n := testing.AllocsPerRun(100, func() { d.read(r, buf) }); n != 0 {
		t.Errorf("a read allocates %v times", n)
	}
}

// BenchmarkTape reads a quantum of a stereo deck in Slowed and in
// Nightcore.
func BenchmarkTape(b *testing.B) {
	for _, m := range []Mood{Slowed, Nightcore} {
		b.Run(map[float64]string{0.85: "slowed", 1.25: "nightcore"}[m.Shift], func(b *testing.B) {
			d := toneDeck(ringFrames, 440, false, m)
			r := d.ring.Load()
			buf := make([]float32, 2*quantum)
			for b.Loop() {
				if d.read(r, buf) < quantum {
					r.read.Store(0) // around again
					d.tape.src = nil
				}
			}
		})
	}
}
