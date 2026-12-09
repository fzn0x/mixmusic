package audio

import (
	"math"
	"slices"
	"testing"
	"time"
)

// orbitAt is an orbit turned on and faded in, its sound at turn.
func orbitAt(turn float64, period time.Duration) *orbit {
	o := &orbit{rested: true}
	o.setTo(Orbit{On: true, Period: period})
	o.mix = ramp{value: 1, target: 1}
	o.turn = turn
	return o
}

// runOrbit passes buf through o a quantum at a time, as the engine does.
func runOrbit(o *orbit, buf []float32, ch int, moving bool) []float32 {
	out := slices.Clone(buf)
	for i := 0; i < len(out); i += ch * quantum {
		o.process(out[i:min(i+ch*quantum, len(out))], ch, moving)
	}
	return out
}

// TestOrbitOffIsSkipped leaves every sample as it was while the orbit is
// off, at first and once it faded out, on two channels and on six.
func TestOrbitOffIsSkipped(t *testing.T) {
	for _, ch := range []int{2, 6} {
		in := soundNoise(20*quantum, ch, 1)
		o := &orbit{}
		if got := runOrbit(o, in, ch, true); !slices.Equal(got, in) {
			t.Errorf("%d channels: an orbit never on changed the samples", ch)
		}
		o.setTo(Orbit{On: true})
		runOrbit(o, soundNoise(Rate/4, ch, 2), ch, true)
		o.setTo(Orbit{})
		runOrbit(o, soundNoise(int(frames(orbitFade)), ch, 3), ch, true)
		if got := runOrbit(o, in, ch, true); !slices.Equal(got, in) {
			t.Errorf("%d channels: off again, the orbit still changes the samples", ch)
		}
	}
}

// TestOrbitEars plays a click with the sound beside the right ear: the
// right hears it as it is, louder by the gain that keeps the level, and
// the left 0.66 ms later, Woodworth's 31.5 frames, through the head's
// shadow.
func TestOrbitEars(t *testing.T) {
	o := orbitAt(0.25, 8*time.Second)
	in := make([]float32, 2*4*quantum)
	in[2*100], in[2*100+1] = 1, 1
	got := runOrbit(o, in, 2, false)
	g := earsAt(0.25, Rate).gain
	if g <= 1 || g > 1.2 {
		t.Errorf("the gain beside the head is %v", g)
	}
	for f := range len(got) / 2 {
		want := float32(0)
		if f == 100 {
			want = g
		}
		if got[2*f+1] != want {
			t.Fatalf("frame %d on the right: %v, want %v", f, got[2*f+1], want)
		}
	}
	first := -1
	for f := range len(got) / 2 {
		if math.Abs(float64(got[2*f])) > 0.05 {
			first = f - 100
			break
		}
	}
	if first < 30 || first > 32 {
		t.Errorf("the left hears the click %d frames late, want 31.5", first)
	}
	if d := earsAt(0.25, Rate).side[0].delay; math.Abs(float64(d)-31.48) > 0.01 {
		t.Errorf("the left is %v frames late", d)
	}
	if e := earsAt(0.75, Rate); e.side[1].delay != earsAt(0.25, Rate).side[0].delay || e.side[0] != shelf(1, 0, Rate) {
		t.Error("with the sound on the left, the right isn't the ear turned from it")
	}
	if e := earsAt(0, Rate); e.side != [2]ear{shelf(1, 0, Rate), shelf(1, 0, Rate)} || e.gain != 1 {
		t.Error("in front, the ears hear the sound as it is")
	}
}

// toneLevel is the power of a stereo sine of hz through the orbit with the
// sound at turn, on the left and on the right, against the sine's own.
func toneLevel(turn, hz float64) (left, right float64) {
	n := 8 * Rate / 10
	in := soundTone(n, 2, hz, [maxChannels]float64{1, 1}, 0)
	got := runOrbit(orbitAt(turn, 8*time.Second), in, 2, false)
	from := Rate / 10
	return power(got, 2, 0, from) / power(in, 2, 0, from), power(got, 2, 1, from) / power(in, 2, 1, from)
}

// TestOrbitShadow takes some of the highs from the ear turned from the
// sound, and none of the lows: as Brown and Duda's head does, the most at
// 150° from the ear, 60° to the side, and a little less beside the head.
func TestOrbitShadow(t *testing.T) {
	low, _ := toneLevel(0.25, 60)
	high, near := toneLevel(0.25, 12000)
	g := float64(earsAt(0.25, Rate).gain)
	if db := 10 * math.Log10(low/(g*g)); math.Abs(db) > 0.1 {
		t.Errorf("60 Hz in the left is %.2f dB, beside the head", db)
	}
	// The shelf's own at 12 kHz; the delay's interpolation takes up to a
	// dB and a half more.
	alpha := shadow(math.Pi) / shadow(math.Pi/2)
	w := 2 * math.Pi * 12000 / shadowCorner
	want := 10 * math.Log10((alpha*alpha*w*w+1)/(w*w+1))
	if db := 10 * math.Log10(high/(g*g)); db > want+0.1 || db < want-1.5 {
		t.Errorf("12 kHz in the left is %.2f dB, want %.2f", db, want)
	}
	if db := 10 * math.Log10(near/(g*g)); math.Abs(db) > 0.01 {
		t.Errorf("12 kHz in the right is %.2f dB", db)
	}
	little, _ := toneLevel(1.0/24, 12000)
	most, _ := toneLevel(1.0/6, 12000)
	if !(little > high && high > most) {
		t.Errorf("12 kHz in the left is %.3f at 15°, %.3f at 90°, %.3f at 60°", little, high, most)
	}
}

// TestOrbitLevel keeps the level of music within 1 dB around the circle:
// a tone in each octave, as music's power spreads, measured each 32nd of
// a turn.
func TestOrbitLevel(t *testing.T) {
	const period = 4 * time.Second
	n := int(period.Seconds() * Rate)
	in := make([]float32, 2*n)
	for k := range 10 {
		hz := 31.25 * math.Exp2(float64(k))
		for f := range n {
			v := float32(0.05 * math.Sin(2*math.Pi*hz*float64(f)/Rate+float64(k)))
			w := float32(0.05 * math.Sin(2*math.Pi*hz*float64(f)/Rate+2*float64(k)))
			in[2*f] += v
			in[2*f+1] += w
		}
	}
	got := runOrbit(orbitAt(0, period), in, 2, true)
	// 3072 frames hold whole periods of every tone.
	const window = 3072
	ref := (power(in[:2*window], 2, 0, 0) + power(in[:2*window], 2, 1, 0))
	lo, hi := math.Inf(1), math.Inf(-1)
	for at := 0; at+window <= n; at += window {
		p := power(got[2*at:2*(at+window)], 2, 0, 0) + power(got[2*at:2*(at+window)], 2, 1, 0)
		db := 10 * math.Log10(p/ref)
		lo, hi = min(lo, db), max(hi, db)
	}
	if hi-lo > 1 || hi > 0.5 || lo < -0.5 {
		t.Errorf("around the circle, the level goes from %.2f to %.2f dB", lo, hi)
	}
}

// TestOrbitTurns moves the sound a turn in the orbit's period, clockwise,
// or the other way when reversed; while it doesn't move, as while the
// engine is paused, it stands still.
func TestOrbitTurns(t *testing.T) {
	o := orbitAt(0, 2*time.Second)
	buf := make([]float32, 2*quantum)
	for range Rate / 2 / quantum {
		o.process(buf, 2, true)
	}
	if want := 0.25 * float64(Rate/2/quantum*quantum) / (Rate / 2); math.Abs(o.turn-want) > 1e-9 {
		t.Errorf("half a second into a turn of 2, the orbit is at %v, want %v", o.turn, want)
	}
	at := o.turn
	for range 100 {
		o.process(buf, 2, false)
	}
	if o.turn != at {
		t.Error("the orbit moved while still")
	}
	o.setTo(Orbit{On: true, Period: 2 * time.Second, Reverse: true})
	for range Rate / quantum {
		o.process(buf, 2, true)
	}
	if want := at - 0.5*float64(Rate/quantum*quantum)/Rate + 1; math.Abs(o.turn-want) > 1e-9 {
		t.Errorf("reversed, the orbit is at %v, want %v", o.turn, want)
	}
}

// TestOrbitFades fades in over 50 ms as it turns on, and out as it turns
// off.
func TestOrbitFades(t *testing.T) {
	o := &orbit{}
	o.setTo(Orbit{On: true})
	buf := make([]float32, 2*quantum)
	for range int(frames(orbitFade)) / quantum {
		o.process(buf, 2, true)
	}
	if o.mix.value >= 1 {
		t.Errorf("the orbit faded in before 50 ms")
	}
	o.process(buf, 2, true)
	if o.mix.value != 1 {
		t.Errorf("the orbit is at %v after 50 ms", o.mix.value)
	}
	if o.period != 8*time.Second {
		t.Errorf("an orbit of no period turns in %v", o.period)
	}
	o.setTo(Orbit{})
	for range int(frames(orbitFade))/quantum + 1 {
		o.process(buf, 2, true)
	}
	if o.mix.value != 0 {
		t.Errorf("the orbit is at %v 50 ms after it turned off", o.mix.value)
	}
}

// TestOrbitFiveOne turns the sound around the five speakers of 5.1: in
// front, a stereo track plays on the fronts as it is; each of its sides
// keeps its power wherever it is; the bass channel stays.
func TestOrbitFiveOne(t *testing.T) {
	in := soundNoise(4*quantum, 6, 4)
	for f := range 4 * quantum {
		in[6*f+2], in[6*f+4], in[6*f+5] = 0, 0, 0
	}
	if got := runOrbit(orbitAt(0, 8*time.Second), in, 6, false); !slices.Equal(got, in) {
		t.Error("in front, the orbit changes a stereo track's samples")
	}
	for turn := 0.0; turn < 1; turn += 1.0 / 72 {
		var sum float32
		for _, g := range pan(turn) {
			sum += g * g
		}
		if math.Abs(float64(sum)-1) > 1e-6 {
			t.Errorf("a sound at %v turns plays at a power of %v", turn, sum)
		}
	}
	// Half a turn on, the left plays behind on the right, mostly on the
	// right surround.
	left := make([]float32, 6*quantum)
	for f := range quantum {
		left[6*f] = 1
		left[6*f+3] = 0.5
	}
	got := runOrbit(orbitAt(0.5, 8*time.Second), left, 6, false)
	if got[5] < 0.9 || got[4] <= 0 || got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != 0.5 {
		t.Errorf("the left half a turn on plays as %v", got[:6])
	}
}

// TestOrbitAllocatesNothing runs the orbit on two channels and on six
// without allocating.
func TestOrbitAllocatesNothing(t *testing.T) {
	o := orbitAt(0.1, 3*time.Second)
	two, six := soundNoise(quantum, 2, 5), soundNoise(quantum, 6, 6)
	if n := testing.AllocsPerRun(100, func() {
		o.process(two, 2, true)
		o.process(six, 6, true)
	}); n != 0 {
		t.Errorf("the orbit allocates %v times a quantum", n)
	}
}

// BenchmarkOrbit runs a quantum of stereo through the orbit.
func BenchmarkOrbit(b *testing.B) {
	o := orbitAt(0.1, 8*time.Second)
	buf := soundNoise(quantum, 2, 7)
	for b.Loop() {
		o.process(buf, 2, true)
	}
}
