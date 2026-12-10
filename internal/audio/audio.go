// Package audio is MixMusic's own audio engine: it plays the audio YouTube
// serves, Opus in WebM files and AAC-LC in MP4 ones, and the AAC-LC of the
// HLS packed audio of its live streams, on two decks, so that one track
// can fade into the next, each brought to an even loudness and each at
// its speed, at its own pitch, through the preamp, equalizer, levelling
// and analyser of the web player MixMusic had, whose Web Audio nodes it
// reproduces, and a limiter of its own that holds the peaks back.
package audio

import (
	_ "embed"
	"math"
)

// License is the license of the code of Blink this package ports, whose
// binary copies must reproduce it.
//
//go:embed LICENSE.blink
var License string

const (
	// Rate is the sample rate the engine plays at, in Hz, but while its
	// output has its device to itself: Opus decodes to it, the other
	// codecs are converted to it, and the device plays it. An output that
	// has its device to itself plays each track at its own rate where the
	// device takes it (#657), which the engine then plays at: Engine.rate.
	Rate = 48000
	// quantum is the frames the engine processes at a time, as Web Audio
	// does: its parameters move from one to the next.
	quantum = 128
)

// smoother moves a value toward a target as AudioParam.setTargetAtTime
// does: v(t) = target + (v0 - target)·e^(-t/τ).
type smoother struct {
	value, target float64
	// k is the share of the distance covered by a sample, at the rate of
	// the samples, and tau the time constant, in seconds.
	k, tau float64
}

// newSmoother returns a smoother at v, with time constant tau in seconds,
// of samples at rate.
func newSmoother(v, tau float64, rate int) smoother {
	s := smoother{value: v, target: v, tau: tau}
	s.at(rate)
	return s
}

// at has the smoother move as fast in time for samples at rate.
func (s *smoother) at(rate int) { s.k = 1 - math.Exp(-1/(s.tau*float64(rate))) }

// next returns the value of the next sample.
func (s *smoother) next() float64 {
	s.value += (s.target - s.value) * s.k
	return s.value
}

// settled reports whether the value reached its target, which it then
// takes: an exponential approach never quite does.
func (s *smoother) settled() bool {
	if math.Abs(s.target-s.value) < 1e-6*max(1, math.Abs(s.target)) {
		s.value = s.target
		return true
	}
	return false
}

// advance moves the value by n samples at once.
func (s *smoother) advance(n int) {
	s.value = s.target + (s.value-s.target)*math.Pow(1-s.k, float64(n))
}
