package spectrum

import (
	"math"
	"slices"
	"time"
)

// Kind is what the averaged spectrum of a file's audio tells.
type Kind int

const (
	// Unsure is of audio too short or too quiet to tell.
	Unsure Kind = iota
	// FullBand is of audio that reaches near half the sample rate, as a
	// lossless recording's does.
	FullBand
	// Lossy is of audio that stops at a sharp edge well below half the
	// sample rate, with near silence above it, as a lossy encoder's
	// low-pass leaves.
	Lossy
	// Upsampled is of a file of 88.2 kHz or more whose audio stops at a
	// sharp edge near 22 or 24 kHz, as a file of 44.1 or 48 kHz made
	// bigger holds.
	Upsampled
	// BandLimited is of audio that rolls off gently, with hiss above, as
	// an old analogue recording's does: not a sign of a lossy source.
	BandLimited
)

// Finding is what the averaged spectrum of a file's audio tells.
type Finding struct {
	Kind Kind
	// Edge is where the audio stops, in Hz: the highest frequency at
	// which it stands out of what's above. Half the sample rate when
	// nothing does, as of noise as loud at every frequency.
	Edge float64
	// Bitrate is, of Lossy audio, the bitrate in kbit/s of the MP3 files
	// whose low-pass is nearest its edge, as an encoder's of a constant
	// bitrate has it: 0 when none is near.
	Bitrate int
}

const (
	// minLoud is the loud audio a finding needs: less is too short or too
	// quiet to tell.
	minLoud = 3 * time.Second
	// cliff is how far, in dB, the level falls within 500 Hz, at least,
	// for the audio to stop at a sharp edge; silence how far below the
	// music what's above the edge is, at least, for it to be near
	// silence.
	cliff, silence = 25, 45
	// reach is how far below the music, in dB, the level near the top
	// is, at most, for audio with no sharp edge to reach half the sample
	// rate; rise how far above that level the audio stands where it
	// stops rolling off; gentleTop how high, as a share of half the
	// sample rate, it stops at least, for it to reach it all the same.
	reach, rise, gentleTop = 40, 10, 0.8
	// nearTop is how near half the sample rate, in Hz, a sharp edge of
	// audio that reaches it is: the anti-aliasing filters of recording,
	// and of converting rates, take the last of it.
	nearTop = 1500
	// lossyTop is the highest edge, in Hz, of a lossy encoder's low-pass:
	// at 320 kbit/s, an MP3 encoder cuts at 20.5 kHz.
	lossyTop = 20700
	// cdTop is the highest edge, in Hz, of a file of 44.1 or 48 kHz made
	// bigger, which its converter cut below 22.05 or 24 kHz; cdLossy the
	// edge below which it was a lossy file before.
	cdTop, cdLossy = 30000, 19500
	// hiResTop is the lowest edge, in Hz, of hi-res audio that rolls off
	// gently: above what a file of 44.1 or 48 kHz holds.
	hiResTop = 26000
)

// mp3Cutoffs are the low-passes, in Hz, of an MP3 encoder at constant
// bitrates, in kbit/s, from 96 to 320.
var mp3Cutoffs = [...]struct {
	kbps int
	hz   float64
}{{96, 15100}, {128, 17000}, {160, 17500}, {192, 18600}, {224, 19400}, {256, 19700}, {320, 20500}}

// find tells what an averaged spectrum tells of audio at rate: levels, in
// dB, of its bins from 0 Hz to half the rate, smoothed over about 200 Hz,
// of loud audio as long as loud.
func find(levels []float64, rate int, loud time.Duration) Finding {
	nyquist := float64(rate) / 2
	if len(levels) < 2 || loud < minLoud {
		return Finding{Kind: Unsure}
	}
	binHz := nyquist / float64(len(levels)-1)
	bin := func(hz float64) int { return min(max(int(hz/binHz+0.5), 0), len(levels)-1) }
	span := func(from, to float64) []float64 { return levels[bin(from):max(bin(to), bin(from)+1)] }
	music := median(span(500, min(5000, nyquist/2)))
	// The sharpest fall, from 250 Hz below to 250 Hz above, from 2 kHz up.
	w := max(bin(250), 1)
	best, at := 0.0, -1
	for k := max(bin(2000), w); k+w < len(levels); k++ {
		if d := levels[k-w] - levels[k+w]; d > best {
			best, at = d, k
		}
	}
	if best >= cliff && music-quantile(levels[at+w:], 0.9) >= silence {
		// The edge is where the level falls through the middle of the
		// fall.
		mid := (levels[at-w] + levels[at+w]) / 2
		edge := at - w
		for edge < at+w && levels[edge] >= mid {
			edge++
		}
		if f, ok := sharpEdge(float64(edge)*binHz, rate); ok {
			return f
		}
	}
	// No sharp edge: the audio reaches near the top, or rolls off well
	// below it, to near silence or the hiss there, where it stands out
	// of it no more.
	top := median(span(0.85*nyquist, 0.95*nyquist))
	edge := len(levels) - 1
	for edge > 0 && levels[edge] < top+rise {
		edge--
	}
	f := Finding{Kind: BandLimited, Edge: float64(edge) * binHz}
	if music-top <= reach || f.Edge >= gentleTop*nyquist || rate > 48000 && f.Edge >= hiResTop {
		return Finding{Kind: FullBand, Edge: nyquist}
	}
	return f
}

// sharpEdge tells what a sharp edge at edge Hz, with near silence above,
// tells of audio at rate, and whether it tells anything: an edge near the
// top, or above what a file of 44.1 or 48 kHz holds in a hi-res file, is
// the recording's own.
func sharpEdge(edge float64, rate int) (Finding, bool) {
	f := Finding{Kind: FullBand, Edge: edge}
	switch {
	case edge >= float64(rate)/2-nearTop:
	case rate > 48000 && edge > cdTop:
	case rate > 48000 && edge >= cdLossy:
		f.Kind = Upsampled
	case edge <= lossyTop:
		f.Kind, f.Bitrate = Lossy, mp3Bitrate(edge)
	default:
		return f, false
	}
	return f, true
}

// mp3Bitrate is the bitrate of the MP3 files whose low-pass is nearest
// edge, in Hz: 0 when none is within 700 Hz.
func mp3Bitrate(edge float64) int {
	best, kbps := 700.0, 0
	for _, c := range mp3Cutoffs {
		if d := math.Abs(edge - c.hz); d <= best {
			best, kbps = d, c.kbps
		}
	}
	return kbps
}

// quantile is the value of v below which a share q of its values are.
func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return math.Inf(-1)
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[min(int(q*float64(len(s))), len(s)-1)]
}

func median(v []float64) float64 { return quantile(v, 0.5) }
