package loudness

import (
	"math"
	"testing"
)

// taper fades pcm, of channels, in and out over 10 ms at a rate, as EBU
// Tech 3341 tapers its true-peak signals.
func taper(pcm []float32, channels, rate int) {
	n := len(pcm) / channels
	fade := rate / 100
	for i := range fade {
		g := float32(i) / float32(fade)
		for c := range channels {
			pcm[i*channels+c] *= g
			pcm[(n-1-i)*channels+c] *= g
		}
	}
}

// stereoSine is a stereo sine of a frequency, as a share of the rate, of
// a peak amplitude and a phase, in degrees, for a second at a rate.
func stereoSine(rate int, share, amplitude, phase float64) []float32 {
	pcm := make([]float32, 2*rate)
	for n := range rate {
		v := float32(amplitude * math.Sin(2*math.Pi*share*float64(n)+phase*math.Pi/180))
		pcm[2*n], pcm[2*n+1] = v, v
	}
	taper(pcm, 2, rate)
	return pcm
}

// dbtp is a true peak in dBTP.
func dbtp(peak float64) float64 { return 20 * math.Log10(peak) }

// TestTruePeak3341 measures the true-peak test signals of EBU Tech 3341
// (2023), cases 15 to 23, made as its Table 1 describes them, at 48 kHz
// and 44.1 kHz: each within +0.2/-0.4 dB of its true peak.
func TestTruePeak3341(t *testing.T) {
	for _, rate := range []int{48000, 44100} {
		for _, c := range []struct {
			name                    string
			share, amplitude, phase float64
			want                    float64
		}{
			{"case 15", 1.0 / 4, 0.5, 0, -6.02},
			{"case 16", 1.0 / 4, 0.5, 45, -6.02},
			{"case 17", 1.0 / 6, 0.5, 60, -6.02},
			{"case 18", 1.0 / 8, 0.5, 67.5, -6.02},
			{"case 19", 1.0 / 4, 1.41, 45, 2.98},
		} {
			got := dbtp(measure(t, rate, 2, stereoSine(rate, c.share, c.amplitude, c.phase)).TruePeak())
			if got > c.want+0.2 || got < c.want-0.4 {
				t.Errorf("%s at %d Hz: %.2f dBTP, want %.2f +0.2/-0.4", c.name, rate, got, c.want)
			}
		}
		for offset := range 4 {
			got := dbtp(measure(t, rate, 2, burst(rate, offset)).TruePeak())
			if got > 0.2 || got < -0.4 {
				t.Errorf("case %d at %d Hz: %.2f dBTP, want 0.0 +0.2/-0.4", 20+offset, rate, got)
			}
		}
	}
}

// burst is the signal of Tech 3341's cases 20 to 23: a sine of a sixth of
// the rate at half of full scale, holding one period of a sine of a
// quarter of the rate at full scale, in phase on both sides, made at four
// times the rate, filtered against aliasing and taken down to the rate
// from a sample of offset, from 0 to 3.
func burst(rate, offset int) []float32 {
	const up = 4
	fs := float64(rate * up)
	n := up * rate / 2 // half a second
	// The period of a quarter of the rate starts at a rising zero of the
	// slower sine, and the slower one goes on from its own zero after it.
	slow, fast := float64(rate)/6, float64(rate)/4
	start := int(math.Round(fs / slow * 1500)) // its 1500th period, past the taper
	length := int(math.Round(fs / fast))
	x := make([]float64, n)
	for i := range x {
		switch {
		case i < start:
			x[i] = 0.5 * math.Sin(2*math.Pi*slow*float64(i)/fs)
		case i < start+length:
			x[i] = math.Sin(2 * math.Pi * fast * float64(i-start) / fs)
		default:
			x[i] = 0.5 * math.Sin(2*math.Pi*slow*float64(i-length)/fs)
		}
	}
	// A low-pass of windowed sinc, its cut just below the rate's
	// Nyquist frequency.
	const taps = 255
	cut := 0.5 / up * 0.98
	h := make([]float64, taps)
	var sum float64
	for k := range h {
		m := float64(k - taps/2)
		s := 2 * cut
		if m != 0 {
			s = math.Sin(2*math.Pi*cut*m) / (math.Pi * m)
		}
		// Blackman's window.
		w := 0.42 - 0.5*math.Cos(2*math.Pi*float64(k)/(taps-1)) + 0.08*math.Cos(4*math.Pi*float64(k)/(taps-1))
		h[k] = s * w
		sum += h[k]
	}
	var pcm []float32
	for i := offset; i < n; i += up {
		var y float64
		for k := range h {
			if j := i - k + taps/2; j >= 0 && j < n {
				y += h[k] * x[j]
			}
		}
		v := float32(y / sum)
		pcm = append(pcm, v, v)
	}
	taper(pcm, 2, rate)
	return pcm
}

// TestTruePeakSamples reads a peak no lower than the highest sample's.
func TestTruePeakSamples(t *testing.T) {
	pcm := make([]float32, 2*1000)
	pcm[2*500], pcm[2*500+1] = 0.9, -0.95
	if got := measure(t, 48000, 2, pcm).TruePeak(); got < float64(float32(0.95)) {
		t.Errorf("a click of 0.95: %.3f", got)
	}
}
