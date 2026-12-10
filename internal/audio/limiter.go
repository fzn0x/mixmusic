package audio

// The peak limiter (#656) holds every sample the engine plays at or under
// limitCeiling, after the equalizer, the effects beside it and Volume
// levelling, and before the volume. Even loudness turns quiet tracks up,
// the equalizer boosts, the effects add their tails, and two songs overlap
// in a crossfade: each can pass full scale, which the output would clip.
//
// It reacts to a peak at once, on the frame that would pass the ceiling,
// rather than looking ahead, so it delays nothing: the clock, synced lyrics
// and the picture of music videos keep their time. A cut lets go over
// limitRelease along a smooth step, flat at both ends, so the gain barely
// moves between the peaks of a loud passage, and a track raised keeps its
// punch and doesn't crackle. All the channels share one gain, so that a 5.1
// mix keeps its balance. While it isn't cutting, the samples pass as they
// are, bit for bit: a track that needs nothing sounds as it did before it.

import "math"

const (
	// limitCeiling is the most a sample plays at: 0.985 of full scale,
	// about -0.13 dBFS.
	limitCeiling = float32(0.985)
	// limitRelease is how long the limiter takes to let go of a cut, in
	// seconds.
	limitRelease = 0.08
)

// limiter is the peak limiter's state, on the audio thread. Its zero value
// limits at Rate.
type limiter struct {
	// gain is the gain of the last frame: 1 while the limiter isn't
	// cutting. from is the gain of the last cut, which the release starts
	// from, since frames ago, of release frames: 0 until it is rated.
	gain, from     float64
	since, release int
	// off has every sample pass as it is: tests set it, whose tracks pass
	// the ceiling, for what plays before it.
	off bool
}

// rated has the limiter let go over limitRelease at rate, from no cut.
func (l *limiter) rated(rate int) {
	l.release = max(1, int(math.Round(limitRelease*float64(rate))))
	l.reset()
}

// reset forgets the cut under way: the next frame plays at a gain of 1.
func (l *limiter) reset() {
	l.gain, l.from, l.since = 1, 1, l.release
}

// cutting reports whether the limiter holds the frames down.
func (l *limiter) cutting() bool { return l.since < l.release }

// process limits frames of ch channels interleaved, in place. Each frame
// plays at the gain the release has reached, or, where its loudest channel
// would pass the ceiling at that gain, at the gain that brings it to the
// ceiling, where a new release starts. A frame at a gain of 1 isn't
// touched, nor is a quantum under the ceiling while there is no cut.
func (l *limiter) process(buf []float32, ch int) {
	if l.off {
		return
	}
	if l.release == 0 {
		l.rated(Rate)
	}
	if !l.cutting() && peakOf(buf) <= limitCeiling {
		l.gain = 1
		return
	}
	ceiling := float64(limitCeiling)
	for i := 0; i+ch <= len(buf); i += ch {
		frame := buf[i : i+ch]
		peak := peakOf(frame)
		g := 1.0
		if l.since < l.release {
			// x·x·(3 - 2x) rises from 0 to 1 with no slope at either end.
			x := float64(l.since) / float64(l.release)
			g = l.from + (1-l.from)*x*x*(3-2*x)
			l.since++
		}
		if float64(peak)*g > ceiling {
			g = ceiling / float64(peak)
			l.from, l.since = g, 1
		}
		l.gain = g
		if g == 1 {
			continue
		}
		gain := float32(g)
		for c, v := range frame {
			// The gain's rounding to float32 can leave a sample an ulp
			// over the ceiling.
			frame[c] = min(max(v*gain, -limitCeiling), limitCeiling)
		}
	}
}

// peakOf returns the largest magnitude of the samples of buf, as their bits
// without the sign order them, which needs no branch: a sample that isn't
// a number orders above infinity, and its peak is no number either, which
// no cut follows.
func peakOf(buf []float32) float32 {
	var most uint32
	for _, v := range buf {
		most = max(most, math.Float32bits(v)&0x7fffffff)
	}
	return math.Float32frombits(most)
}
