// Package loudness measures how loud audio is, as ITU-R BS.1770-4 and
// EBU R128 measure it (#923): the integrated loudness of a track, in
// LUFS, and its true peak. Each channel goes through the K-weighting
// filter, a high shelf for the head and a high-pass, made for the audio's
// own sample rate; the weighted power of the channels, the surround ones
// counting 1.41 times, is taken over blocks of 400 ms that overlap by 75%;
// and the blocks below -70 LUFS, then those more than 10 LU below the
// loudness of the rest, are left out of the mean. The true peak is the
// highest of the samples and of four times as many between them, as
// BS.1770-4's Annex 2 interpolates them.
//
// A Meter keeps the loudness of each block, so that a track's is exact,
// and a Histogram of them, which a few hundred bytes hold, so that an
// album's loudness can be measured from those of its tracks, as if they
// played one after the other, without reading them again.
package loudness

import (
	"errors"
	"math"
)

const (
	// AbsoluteGate is the loudness, in LUFS, below which a block is
	// silence, which the mean leaves out.
	AbsoluteGate = -70.0
	// relativeGate is how far, in LU, below the loudness of the blocks
	// above AbsoluteGate a block is left out of the mean.
	relativeGate = 10.0
	// steps is the steps of 100 ms a block of 400 ms spans.
	steps = 4
)

// ErrFormat is returned for audio of a sample rate or of channels that
// can't be measured.
var ErrFormat = errors.New("loudness: audio of this format can't be measured")

// Meter measures audio given to it in turn. Its methods are not safe for
// concurrent use.
type Meter struct {
	rate     int
	channels int
	weights  []float64
	filters  []kWeighting
	peaks    []truePeak
	// at counts the frames given; step is the step of 100 ms they reach,
	// which ends at frame stepEnd, sum the weighted power of the frames of
	// that step so far, and recent the sums of the steps before it, of
	// which the last four make a block.
	at, stepEnd int64
	step        int64
	sum         float64
	recent      [steps]float64
	// blocks are the power of each block, weighted, as BS.1770 sums its
	// channels: its loudness is power's.
	blocks []float64
}

// New returns a meter of audio of a sample rate, in Hz, of 8000 or more,
// and of channels interleaved: one, two, or more in the order of WAV's
// and FLAC's masks, so that of six, the fourth is the LFE, which doesn't
// count, and the fifth and sixth the surround pair, as of five the fourth
// and fifth.
func New(rate, channels int) (*Meter, error) {
	if rate < 8000 || rate > 768000 || channels < 1 || channels > 8 {
		return nil, ErrFormat
	}
	m := &Meter{rate: rate, channels: channels, weights: weights(channels),
		filters: make([]kWeighting, channels), peaks: make([]truePeak, channels)}
	for i := range m.filters {
		m.filters[i] = newKWeighting(float64(rate))
	}
	m.stepEnd = m.boundary(1)
	return m, nil
}

// weights are BS.1770's weights of channels: 1 for the front ones, 1.41
// for the surround pair, and 0 for the LFE.
func weights(channels int) []float64 {
	w := make([]float64, channels)
	for i := range w {
		w[i] = 1
	}
	switch channels {
	case 5: // L R C Ls Rs
		w[3], w[4] = 1.41, 1.41
	case 6: // L R C LFE Ls Rs
		w[3], w[4], w[5] = 0, 1.41, 1.41
	}
	return w
}

// boundary is the frame step k of 100 ms starts at: blocks of 400 ms are
// so to the nearest frame at any rate.
func (m *Meter) boundary(k int64) int64 { return (k*int64(m.rate) + 5) / 10 }

// Write measures frames of the meter's channels, interleaved, in [-1, 1]
// at full scale: a frame cut short at its end is passed over.
func (m *Meter) Write(pcm []float32) {
	ch := m.channels
	for i := 0; i+ch <= len(pcm); i += ch {
		var s float64
		for c := range ch {
			x := float64(pcm[i+c])
			m.peaks[c].add(x)
			y := m.filters[c].next(x)
			s += m.weights[c] * y * y
		}
		m.sum += s
		m.at++
		if m.at == m.stepEnd {
			m.endStep()
		}
	}
}

// endStep ends a step of 100 ms: the block of it and of the three before
// it ends with it.
func (m *Meter) endStep() {
	copy(m.recent[:], m.recent[1:])
	m.recent[steps-1] = m.sum
	m.sum = 0
	m.step++
	if m.step >= steps {
		var e float64
		for _, s := range m.recent {
			e += s
		}
		m.blocks = append(m.blocks, e/float64(m.boundary(m.step)-m.boundary(m.step-steps)))
	}
	m.stepEnd = m.boundary(m.step + 1)
	for i := range m.filters {
		m.filters[i].flush()
	}
}

// Integrated returns the integrated loudness of what was measured, in
// LUFS, gated as BS.1770-4 gates it: ok is false for audio shorter than
// a block, or silent.
func (m *Meter) Integrated() (lufs float64, ok bool) { return gated(m.blocks) }

// TruePeak returns the true peak of what was measured, of the channel that
// peaks highest, where 1 is full scale.
func (m *Meter) TruePeak() float64 {
	var p float64
	for i := range m.peaks {
		p = max(p, m.peaks[i].max)
	}
	return p
}

// Blocks returns the histogram of the loudness of the blocks measured,
// for an album's loudness.
func (m *Meter) Blocks() Histogram { return histogramOf(m.blocks) }

// gated returns the gated loudness of blocks of power: the mean power of
// those above the absolute gate, then of those above that mean's
// loudness less 10 LU too.
func gated(blocks []float64) (float64, bool) {
	floor := power(AbsoluteGate)
	var sum float64
	n := 0
	for _, e := range blocks {
		if e > floor {
			sum += e
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	floor = max(floor, power(loudnessOf(sum/float64(n))-relativeGate))
	sum, n = 0, 0
	for _, e := range blocks {
		if e > floor {
			sum += e
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return loudnessOf(sum / float64(n)), true
}

// loudnessOf is the loudness, in LUFS, of a weighted power.
func loudnessOf(power float64) float64 { return -0.691 + 10*math.Log10(power) }

// power is the weighted power of a loudness, in LUFS.
func power(lufs float64) float64 { return math.Pow(10, (lufs+0.691)/10) }
