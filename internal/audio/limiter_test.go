package audio

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// limiterRates are the rates the engine plays at: Rate, and those an
// output may tell it plays at in its place.
var limiterRates = []int{44100, 48000, 96000}

// loudSignal is a signal whose sample of channel c, at frame f of rate, is
// at(f, c, rate): each channel its own, as a 5.1 mix has.
type loudSignal struct {
	name string
	at   func(f, c, rate int) float64
}

// sineAt is a sine of hz at amp, at frame f of rate, its phase turned by
// the channel c.
func sineAt(hz, amp float64) func(f, c, rate int) float64 {
	return func(f, c, rate int) float64 {
		return amp * math.Sin(2*math.Pi*hz*float64(f)/float64(rate)+float64(c))
	}
}

// loudSignals are signals at full scale and past it, as Even loudness, the
// equalizer and a crossfade make them: sines of the low, middle and high
// notes, square waves, bursts out of silence, and two songs overlapping.
func loudSignals() []loudSignal {
	noise := rand.New(rand.NewPCG(656, 1))
	return []loudSignal{
		{"full-scale sine of 40 Hz", sineAt(40, 1)},
		{"full-scale sine of 1 kHz", sineAt(1000, 1)},
		{"sine of 100 Hz at +6 dB", sineAt(100, 2)},
		{"sine of 12 kHz at +6 dB", sineAt(12000, 2)},
		{"full-scale square of 100 Hz", func(f, c, rate int) float64 {
			if (f*200/rate+c)%2 == 0 {
				return 1
			}
			return -1
		}},
		{"square of 1 kHz at +6 dB", func(f, c, rate int) float64 {
			if (f*2000/rate)%2 == 0 {
				return 2
			}
			return -2
		}},
		{"bursts of noise at +6 dB", func(f, c, rate int) float64 {
			// 10 ms of loud noise every 50 ms, out of a quiet sine.
			if f%(rate/20) < rate/100 {
				return 4*noise.Float64() - 2
			}
			return 0.3 * math.Sin(2*math.Pi*440*float64(f)/float64(rate))
		}},
		{"a crossfade of two loud songs", func(f, c, rate int) float64 {
			// Two songs at full scale fade into each other over a second,
			// as the engine fades them (fadeGains).
			in, out := fadeGains(float64(f%rate) / float64(rate))
			a := math.Sin(2 * math.Pi * 220 * float64(f) / float64(rate))
			b := math.Sin(2*math.Pi*330*float64(f)/float64(rate) + float64(c))
			return in*a + out*b
		}},
		{"two alike songs crossfading", func(f, c, rate int) float64 {
			in, out := fadeGains(float64(f%rate) / float64(rate))
			return (in + out) * 0.98 * math.Sin(2*math.Pi*60*float64(f)/float64(rate))
		}},
	}
}

// render writes secs seconds of s at rate, of ch channels, interleaved.
func (s loudSignal) render(rate, ch int, secs float64) []float32 {
	n := int(secs * float64(rate))
	buf := make([]float32, n*ch)
	for f := range n {
		for c := range ch {
			buf[f*ch+c] = float32(s.at(f, c, rate))
		}
	}
	return buf
}

// limitBlocks runs buf through l a quantum at a time, as the engine does.
func limitBlocks(l *limiter, buf []float32, ch int) {
	for at := 0; at < len(buf); at += ch * quantum {
		l.process(buf[at:min(at+ch*quantum, len(buf))], ch)
	}
}

// TestLimiterHoldsTheCeiling has no sample pass the ceiling of 0.985, of
// signals at and past full scale, at each rate, on two channels and on
// six (#656).
func TestLimiterHoldsTheCeiling(t *testing.T) {
	for _, rate := range limiterRates {
		for _, ch := range []int{2, 6} {
			for _, s := range loudSignals() {
				var l limiter
				l.rated(rate)
				buf := s.render(rate, ch, 2)
				inPeak := peakOf(buf)
				limitBlocks(&l, buf, ch)
				peak := peakOf(buf)
				if peak > limitCeiling {
					t.Errorf("%d Hz, %d channels, %s: a sample at %v, past %v", rate, ch, s.name, peak, limitCeiling)
				}
				if inPeak > limitCeiling && peak < limitCeiling-0.01 {
					t.Errorf("%d Hz, %d channels, %s: peaks at %v, cut too far", rate, ch, s.name, peak)
				}
			}
		}
	}
}

// TestLimiterLeavesQuietSamples passes a signal under the ceiling, and
// at it, bit for bit, at each rate, on two channels and on six.
func TestLimiterLeavesQuietSamples(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 656))
	for _, rate := range limiterRates {
		for _, ch := range []int{2, 6} {
			var l limiter
			l.rated(rate)
			in := make([]float32, ch*rate)
			for i := range in {
				in[i] = float32(r.Float64()*2-1) * limitCeiling
			}
			// The ceiling itself, and the smallest numbers, pass too.
			in[0], in[1], in[ch], in[ch+1] = limitCeiling, -limitCeiling, math.SmallestNonzeroFloat32, -0.0
			buf := slices.Clone(in)
			limitBlocks(&l, buf, ch)
			for i := range buf {
				if math.Float32bits(buf[i]) != math.Float32bits(in[i]) {
					t.Fatalf("%d Hz, %d channels: sample %d is %v, was %v", rate, ch, i, buf[i], in[i])
				}
			}
			if l.cutting() {
				t.Errorf("%d Hz, %d channels: it cuts a signal under the ceiling", rate, ch)
			}
		}
	}
}

// TestLimiterLetsGo cuts a burst past the ceiling, then lets go of it over
// 80 ms: the gain rises all the way, never falls without a peak, and is
// back at 1 within the release time of the last cut, from where what
// follows plays bit for bit (#656).
func TestLimiterLetsGo(t *testing.T) {
	for _, rate := range limiterRates {
		for _, ch := range []int{2, 6} {
			var l limiter
			l.rated(rate)
			if want := int(math.Round(0.08 * float64(rate))); l.release != want {
				t.Fatalf("%d Hz: a release of %d frames, want %d", rate, l.release, want)
			}
			burst := rate / 100 // 10 ms at +6 dB
			n := burst + rate/2
			in := make([]float32, n*ch)
			for f := range n {
				amp := 0.5
				if f < burst {
					amp = 2
				}
				for c := range ch {
					in[f*ch+c] = float32(amp * math.Sin(2*math.Pi*1000*float64(f)/float64(rate)+float64(c)))
				}
			}
			// The last frame of the burst that the limiter cut.
			last, prev := -1, 1.0
			buf := slices.Clone(in)
			for f := range n {
				l.process(buf[f*ch:f*ch+ch], ch)
				if l.since == 1 {
					last = f
				}
				if f > burst && l.gain < prev {
					t.Fatalf("%d Hz, %d channels: the gain falls at frame %d, after the burst", rate, ch, f)
				}
				prev = l.gain
			}
			if last < 0 || last >= burst {
				t.Fatalf("%d Hz, %d channels: the last cut at frame %d, of a burst of %d", rate, ch, last, burst)
			}
			back := -1
			for f := last + 1; f < n; f++ {
				same := true
				for c := range ch {
					same = same && buf[f*ch+c] == in[f*ch+c]
				}
				if !same {
					back = -1
				} else if back < 0 {
					back = f
				}
			}
			if back < 0 || back-last > l.release {
				t.Errorf("%d Hz, %d channels: back to the signal %d frames after the last cut, want %d at most", rate, ch, back-last, l.release)
			}
			// It doesn't let go at once: halfway through the release, the
			// gain is still under 1.
			if back-last < l.release/2 {
				t.Errorf("%d Hz, %d channels: it let go in %d frames, of a release of %d", rate, ch, back-last, l.release)
			}
		}
	}
}

// TestLimiterOneGain plays all the channels of a frame at one gain: a 5.1
// mix whose front left passes the ceiling keeps its balance.
func TestLimiterOneGain(t *testing.T) {
	var l limiter
	ch := 6
	buf := make([]float32, ch*quantum)
	for f := range quantum {
		buf[f*ch] = float32(1.8 * math.Sin(2*math.Pi*float64(f)/64))
		for c := 1; c < ch; c++ {
			buf[f*ch+c] = float32(0.1*float64(c)) * buf[f*ch]
		}
	}
	in := slices.Clone(buf)
	l.process(buf, ch)
	for f := range quantum {
		if in[f*ch] == 0 {
			continue
		}
		g := float64(buf[f*ch]) / float64(in[f*ch])
		for c := 1; c < ch; c++ {
			if in[f*ch+c] == 0 {
				continue
			}
			if got := float64(buf[f*ch+c]) / float64(in[f*ch+c]); math.Abs(got-g) > 1e-6 {
				t.Fatalf("frame %d: channel %d at a gain of %v, the front left at %v", f, c, got, g)
			}
		}
	}
}

// TestLimiterDoesNotAllocate limits quanta, quiet and loud, on two
// channels and on six, without allocating: it runs on the audio thread.
func TestLimiterDoesNotAllocate(t *testing.T) {
	for _, ch := range []int{2, 6} {
		for _, amp := range []float64{0.5, 2} {
			var l limiter
			signal := loudSignal{"", sineAt(100, amp)}.render(Rate, ch, 1)
			buf := make([]float32, ch*quantum)
			at := 0
			if allocs := testing.AllocsPerRun(200, func() {
				copy(buf, signal[at:])
				at = (at + len(buf)) % (len(signal) - len(buf))
				l.process(buf, ch)
			}); allocs != 0 {
				t.Errorf("%d channels at %v: %v allocations a quantum", ch, amp, allocs)
			}
		}
	}
}

// TestEngineRatesTheLimiter has the limiter let go over 80 ms at the rate
// the engine plays at.
func TestEngineRatesTheLimiter(t *testing.T) {
	e, _, _ := newTestEngine(t)
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, rate := range []int{44100, 96000, Rate} {
		e.setRate(rate)
		if want := int(math.Round(0.08 * float64(rate))); e.limit.release != want {
			t.Errorf("at %d Hz, a release of %d frames, want %d", rate, e.limit.release, want)
		}
	}
}

// BenchmarkLimiter limits a quantum, 128 frames, of a quiet signal it
// leaves as it is and of a loud one it cuts throughout: share is the part
// of the quantum's 2.67 ms it takes.
func BenchmarkLimiter(b *testing.B) {
	for _, ch := range []int{2, 6} {
		for _, c := range []struct {
			name string
			amp  float64
		}{{"quiet", 0.5}, {"loud", 2}} {
			b.Run(fmt.Sprintf("%s %d channels", c.name, ch), func(b *testing.B) {
				var l limiter
				signal := loudSignal{"", sineAt(100, c.amp)}.render(Rate, ch, 1)
				buf := make([]float32, ch*quantum)
				at := 0
				b.ReportAllocs()
				for b.Loop() {
					copy(buf, signal[at:])
					at = (at + len(buf)) % (len(signal) - len(buf))
					l.process(buf, ch)
				}
				perQuantum := float64(b.Elapsed().Nanoseconds()) / float64(b.N)
				b.ReportMetric(perQuantum/(quantum*1e9/Rate), "share")
			})
		}
	}
}

// limitedCopy returns pcm, of ch channels, through a limiter of its own
// at Rate, a quantum at a time.
func limitedCopy(pcm []float32, ch int) []float32 {
	var l limiter
	out := slices.Clone(pcm)
	limitBlocks(&l, out, ch)
	return out
}

// renderLimited renders n frames of ch channels of an engine at full
// volume whose decks are those decks makes, at their full level, set up
// by setup, with the limiter or without.
func renderLimited(t *testing.T, ch, n int, limit bool, setup func(e *Engine), decks func() []*deck) []float32 {
	t.Helper()
	e := NewEngine(fileOpener, (&fakeDevice{}).start, newRecorder())
	t.Cleanup(e.Close)
	e.master = newSmoother(1, glide, Rate)
	if setup != nil {
		setup(e)
	}
	e.mu.Lock()
	e.limit.off = !limit
	for i, d := range decks() {
		e.decks[i] = d
		e.levels[i] = ramp{value: 1, target: 1}
	}
	e.mu.Unlock()
	out := make([]float32, ch*n)
	for at := 0; at < n; at += 480 {
		e.render(out[ch*at:ch*min(at+480, n)], ch)
	}
	e.mu.Lock()
	e.decks = [2]*deck{}
	e.mu.Unlock()
	return out
}

// TestEngineLimitsWhatPlays renders loud decks with the limiter and without
// it: with it, nothing passes the ceiling, and what plays is what plays
// without it through a limiter of its own, bit for bit. So the limiter is
// the last stage before the volume, after the equalizer and every effect,
// it delays nothing, and it leaves what it doesn't cut as it is: two loud
// songs halfway through a crossfade, the equalizer boosting a 5.1 track,
// Even loudness turning a quiet track up by 6 dB, and every effect on
// (#656).
func TestEngineLimitsWhatPlays(t *testing.T) {
	const n = Rate / 2
	tone := func(hz, amp float64, ch int) func(f, c int) float32 {
		return func(f, c int) float32 {
			return float32(amp * math.Sin(2*math.Pi*hz*float64(f)/Rate+float64(c)))
		}
	}
	for _, c := range []struct {
		name  string
		ch    int
		setup func(e *Engine)
		decks func() []*deck
	}{
		{"two loud songs halfway through a crossfade", 2, nil, func() []*deck {
			in, out := fadeGains(0.5)
			a, b := surroundDeck(2, n, tone(220, 1, 2), nil), surroundDeck(2, n, tone(330, 1, 2), nil)
			a.gain, b.gain = ramp{value: out, target: out}, ramp{value: in, target: in}
			return []*deck{a, b}
		}},
		{"the equalizer boosting a 5.1 track", 6, func(e *Engine) {
			e.SetEqualizer(true, [len(Bands)]float64{12, 12, 9, 6, 0, 0, 3, 6, 9, 12}, 0)
		}, func() []*deck { return []*deck{surroundDeck(6, n, tone(60, 0.9, 6), nil)} }},
		{"Even loudness turning a quiet track up", 2, func(e *Engine) {
			e.SetLoudness(true)
		}, func() []*deck {
			d := surroundDeck(2, n, tone(100, 0.8, 2), nil)
			d.lkfs.Store(math.Float64bits(-22))
			return []*deck{d}
		}},
		{"the echo and the reverb on a loud 5.1 track", 6, func(e *Engine) {
			e.SetEcho(Echo{On: true, Delay: 100 * time.Millisecond, Feedback: 0.5, Wet: 0.6, Dry: 1})
			e.SetReverb(Reverb{On: true, Room: RoomHall, Wet: 0.5, Dry: 1})
		}, func() []*deck { return []*deck{surroundDeck(6, n, tone(150, 0.9, 6), nil)} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := renderLimited(t, c.ch, n, true, c.setup, c.decks)
			plain := renderLimited(t, c.ch, n, false, c.setup, c.decks)
			if peakOf(plain) <= limitCeiling {
				t.Fatalf("without the limiter, the peak is %v: nothing to limit", peakOf(plain))
			}
			if peak := peakOf(got); peak > limitCeiling {
				t.Errorf("a sample at %v, past the ceiling", peak)
			}
			want := limitedCopy(plain, c.ch)
			for i := range got {
				if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
					t.Fatalf("frame %d, channel %d: %v, want %v, of %v unlimited", i/c.ch, i%c.ch, got[i], want[i], plain[i])
				}
			}
		})
	}
}

// TestEngineLimitsBeforeTheVolume plays loud noise through every effect,
// the equalizer boosting, at the volume's gains of 1 and of 0.5: the
// second is half the first, sample for sample, so the limiter cuts what
// the effects make, whatever the volume, on two channels and on six.
func TestEngineLimitsBeforeTheVolume(t *testing.T) {
	for _, ch := range []int{2, 6} {
		noise := soundNoise(8*quantum, ch, 656)
		for i := range noise {
			noise[i] *= 4
		}
		var out [2][]float32
		for i, gain := range []float64{1, 0.5} {
			e := everyEffect(t)
			e.SetEqualizer(true, [len(Bands)]float64{6, 5, 4, 2, 0, -1, 2, 3, 4, 4}, 0)
			e.mu.Lock()
			e.master = newSmoother(gain, glide, Rate)
			buf := slices.Clone(noise)
			for at := 0; at < len(buf); at += ch * quantum {
				e.shape(buf[at:at+ch*quantum], ch)
			}
			e.mu.Unlock()
			out[i] = buf
		}
		if peak := peakOf(out[0]); peak > limitCeiling || peak < limitCeiling-0.01 {
			t.Errorf("%d channels: the peak at full volume is %v, want the ceiling", ch, peak)
		}
		for i := range out[0] {
			if out[1][i] != out[0][i]/2 {
				t.Fatalf("%d channels: sample %d at half the gain is %v, want %v", ch, i, out[1][i], out[0][i]/2)
			}
		}
	}
}

// TestEngineLimitsALoudCrossfade crossfades two songs at full scale through
// the engine, as the player does: no sample passes the ceiling, and what
// plays is the crossfade without the limiter, through a limiter of its own.
func TestEngineLimitsALoudCrossfade(t *testing.T) {
	const at = 188 * quantum
	fade := time.Second
	n := int(frames(fade))
	dir := t.TempDir()
	first, next := dir+"/out.wav", dir+"/in.wav"
	loud := func(hz float64, secs float64) []float32 {
		pcm := sine(hz, secs)
		for i := range pcm {
			pcm[i] *= 2 // full scale
		}
		return pcm
	}
	floatWAV(t, first, loud(220, float64(at+n+Rate)/Rate))
	floatWAV(t, next, loud(330, float64(n+Rate)/Rate))
	var outs [2][]float32
	for i, limit := range []bool{true, false} {
		e, dev, _ := newTestEngine(t)
		e.mu.Lock()
		e.limit.off = !limit
		e.mu.Unlock()
		if err := e.Load(first, Cue{}); err != nil {
			t.Fatal(err)
		}
		buffered(t, e, 0, ringFrames/2)
		e.Play()
		before := dev.play(t, at)
		e.Preload(next, Cue{})
		buffered(t, e, 1, ringFrames/2)
		if err := e.Crossfade(next, fade, Cue{}); err != nil {
			t.Fatal(err)
		}
		outs[i] = append(before, dev.play(t, n+Rate/2)...)
	}
	got, plain := outs[0], outs[1]
	if peak := peakOf(plain[2*at:]); peak < limitCeiling+0.1 {
		t.Fatalf("the two songs peak at %v through the fade, without the limiter", peak)
	}
	if peak := peakOf(got); peak > limitCeiling {
		t.Errorf("a sample at %v, past the ceiling", peak)
	}
	want := limitedCopy(plain, 2)
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v", i/2-at, got[i], want[i])
		}
	}
}
