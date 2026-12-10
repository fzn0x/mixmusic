package audio

import "math"

// fadeGains returns the gains of the track fading in and of the one fading
// out, u of the way through a crossfade, from 0 to 1 (#655).
//
// The track fading out follows a cosine of the fade's progress and the
// track fading in a sine, so that the power of two unlike songs sums to
// the same all through the fade, where a straight line sags 3 dB at the
// middle: halfway, each plays at 0.71, and the two keep their full
// loudness. Two alike songs add their samples rather than their powers,
// and rise by up to 3 dB at the middle, where the gains sum to the square
// root of 2. The limiter holds back what two loud songs overlapping pass
// full scale by, so neither is scaled down for it (#656).
func fadeGains(u float64) (in, out float64) {
	u = clamp01(u)
	return math.Sin(math.Pi / 2 * u), math.Cos(math.Pi / 2 * u)
}
