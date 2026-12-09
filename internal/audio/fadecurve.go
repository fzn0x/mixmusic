package audio

import "math"

// fadeGains returns the gains of the track fading in and of the one fading
// out, u of the way through a crossfade, from 0 to 1 (#655).
//
// The track fading out follows a cosine of the fade's progress and the
// track fading in a sine, so that the power of two unlike songs sums to
// the same all through the fade, where a straight line sags 3 dB at the
// middle. Two alike songs add their samples rather than their powers,
// and their two gains sum to more than 1 between the ends, up to the
// square root of 2: both gains are then scaled by one over the square
// root of that sum, so that they overload the output by no more than
// 1.5 dB, and unlike songs dip by no more than 1.5 dB at the middle, as
// of the power 1/sum they sum to. The scaling goes once a limiter holds
// the output back (#656).
func fadeGains(u float64) (in, out float64) {
	u = clamp01(u)
	in, out = math.Sin(math.Pi/2*u), math.Cos(math.Pi/2*u)
	if sum := in + out; sum > 1 {
		scale := 1 / math.Sqrt(sum)
		in, out = in*scale, out*scale
	}
	return in, out
}
