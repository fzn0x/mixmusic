package audio

import (
	"math"
	"testing"
	"time"
)

// dB is a ratio of amplitudes in decibels.
func dB(ratio float64) float64 { return 20 * math.Log10(ratio) }

// TestFadeGainsKeepTheLoudness has two unlike songs keep their loudness
// all through a fade, against the 3 dB a straight line dips, and two alike
// songs rise by 3 dB at most, at the middle (#655, #656).
func TestFadeGainsKeepTheLoudness(t *testing.T) {
	const slack = 0.01 // dB: two alike songs rise 20*log10(sqrt(2)) = 3.01
	var dip, rise, line float64
	for i := 0; i <= 1000; i++ {
		u := float64(i) / 1000
		in, out := fadeGains(u)
		// Unlike songs sum their powers, alike ones their samples.
		unlike := dB(math.Sqrt(in*in + out*out))
		alike := dB(in + out)
		dip, rise = min(dip, unlike), max(rise, alike)
		line = min(line, dB(math.Sqrt(u*u+(1-u)*(1-u))))
		if in < 0 || out < 0 || in > 1 || out > 1 {
			t.Fatalf("gains %v, %v at %v", in, out, u)
		}
	}
	if dip < -slack {
		t.Errorf("unlike songs dip %.3f dB, want none", -dip)
	}
	if rise > 3.01+slack || rise < 3 {
		t.Errorf("alike songs rise %.3f dB, want 3 at most", rise)
	}
	if in, out := fadeGains(0.5); math.Abs(in-math.Sqrt2/2) > 1e-12 || math.Abs(out-math.Sqrt2/2) > 1e-12 {
		t.Errorf("halfway: %v, %v, want each at 0.71", in, out)
	}
	if line > -3+slack {
		t.Errorf("a straight line dips %.3f dB, as the issue has it: 3", -line)
	}
	if in, out := fadeGains(0); in != 0 || out != 1 {
		t.Errorf("the start of the fade: %v, %v", in, out)
	}
	if in, out := fadeGains(1); math.Abs(in-1) > 1e-12 || math.Abs(out) > 1e-12 {
		t.Errorf("the end of the fade: %v, %v", in, out)
	}
	if in, out := fadeGains(2); in != 1 && math.Abs(in-1) > 1e-12 || math.Abs(out) > 1e-12 {
		t.Errorf("past the end of the fade: %v, %v", in, out)
	}
}

// rms is the root mean square of one channel of frames of pcm, interleaved
// stereo, from frame from to frame to.
func rms(pcm []float32, from, to int) float64 {
	var sum float64
	for f := from; f < to; f++ {
		v := float64(pcm[2*f])
		sum += v * v
	}
	return math.Sqrt(sum / float64(to-from))
}

// TestEngineFadeKeepsTheLoudness crossfades two songs through the engine,
// over 2.5, 12 and 30 seconds, and measures the output's loudness through
// the fade, a quarter of a second at a time, against that of one song
// alone: two unlike songs, of two tones, keep their loudness, and two
// alike ones, of one tone, rise 3 dB at most, the limiter on. The decks'
// buffers and the fade cover 30 seconds: the track fading in plays through
// them with no gap.
func TestEngineFadeKeepsTheLoudness(t *testing.T) {
	const slack = 0.1 // dB, for the windows' cross terms
	for _, c := range []struct {
		name       string
		out, in    float64 // the tones' frequencies, Hz
		low, high  float64 // the loudness through the fade, dB: its bounds
		wantAround float64 // the dB at the middle
	}{
		{"unlike", 375, 500, -slack, slack, 0},
		// 375 Hz has a period of 128 frames, a whole quantum: the songs'
		// phases meet at the fade's start, as the engine starts it.
		{"alike", 375, 375, -slack, 3.01 + slack, 3.01},
	} {
		for _, fade := range []time.Duration{2500 * time.Millisecond, 12 * time.Second, 30 * time.Second} {
			t.Run(c.name+" over "+fade.String(), func(t *testing.T) {
				const at = 188 * quantum // a whole number of quanta, as the fade starts with the next
				n := int(frames(fade))
				dir := t.TempDir()
				first, next := dir+"/out.wav", dir+"/in.wav"
				floatWAV(t, first, sine(c.out, float64(at+n+Rate)/Rate))
				floatWAV(t, next, sine(c.in, float64(n+Rate)/Rate))
				e, dev, _ := newTestEngine(t)
				// With the limiter, which songs at 0.5 never reach.
				e.mu.Lock()
				e.limit.off = false
				e.mu.Unlock()
				if err := e.Load(first, Cue{}); err != nil {
					t.Fatal(err)
				}
				buffered(t, e, 0, ringFrames/2)
				e.Play()
				dev.play(t, at)
				e.Preload(next, Cue{})
				buffered(t, e, 1, ringFrames/2)
				if err := e.Crossfade(next, fade, Cue{}); err != nil {
					t.Fatal(err)
				}
				got := dev.play(t, n+Rate/2)
				// One song alone: a sine of 0.5.
				alone := 0.5 / math.Sqrt2
				var worst, best, middle float64
				worst, best = math.Inf(1), math.Inf(-1)
				const win = Rate / 4
				for from := 0; from+win <= n; from += win {
					level := dB(rms(got, from, from+win) / alone)
					worst, best = min(worst, level), max(best, level)
					if mid := n / 2; from <= mid && mid < from+win {
						middle = level
					}
				}
				if worst < c.low || best > c.high {
					t.Errorf("the fade runs from %.2f to %.2f dB of one song, want within %.2f to %.2f", worst, best, c.low, c.high)
				}
				if math.Abs(middle-c.wantAround) > slack {
					t.Errorf("the middle of the fade is %.2f dB of one song, want %.2f", middle, c.wantAround)
				}
				// The fade ends on the track fading in alone, at its level.
				if end := dB(rms(got, n+Rate/10, n+Rate/2) / alone); math.Abs(end) > 0.1 {
					t.Errorf("after the fade: %.2f dB of one song", end)
				}
			})
		}
	}
}

// fadeSteps are the gains a test expects of a crossfade, frame by frame:
// next returns those of the track fading out and of the one fading in.
type fadeSteps interface{ next() (out, in float64) }

// evenFade replays the gains of an even fade over total frames, as the
// engine plays them: a quantum at a time, each gliding to where fadeGains
// has them at its end.
type evenFade struct {
	out, in  ramp
	f, total int64
}

func newEvenFade(total int64) *evenFade {
	return &evenFade{out: ramp{value: 1, target: 1}, total: total}
}

func (e *evenFade) next() (float64, float64) {
	if e.f%quantum == 0 {
		in, out := fadeGains(float64(min(e.f+quantum, e.total)) / float64(e.total))
		e.out.over(out, quantum)
		e.in.over(in, quantum)
	}
	e.f++
	return e.out.next(), e.in.next()
}

// lineFade is the gains of two plain ramps, as a fade that is cut short
// has them.
type lineFade struct{ out, in ramp }

func (l *lineFade) next() (float64, float64) { return l.out.next(), l.in.next() }
