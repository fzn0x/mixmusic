package loudness

import "math"

// The K-weighting of BS.1770-4: a high shelf of about +4 dB above 1.5
// kHz, which stands for the head, then a high-pass, the revised
// low-frequency B-weighting (RLB). BS.1770 gives their coefficients at 48
// kHz only; these are the analog filters they come from, as libebur128
// works them out, made for the audio's own rate by the bilinear
// transform, which gives BS.1770's at 48 kHz (TestKWeighting48k), and
// the same response at the others, as BS.1770 asks.
const (
	shelfHz   = 1681.974450955533
	shelfGain = 3.999843853973347 // dB
	shelfQ    = 0.7071752369554196
	// shelfVb sets the shelf's slope: its gain halfway is Vh^shelfVb.
	shelfVb = 0.4996667741545416
	highHz  = 38.13547087602444
	highQ   = 0.5003270373238773
)

// biquad is a filter of second order, in the transposed direct form II.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

func (f *biquad) next(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

// flush lets the filter's state fall to 0 once it's far below anything
// heard, as after silence, so that it never decays into denormal numbers,
// which are slow.
func (f *biquad) flush() {
	if math.Abs(f.z1) < 1e-20 && math.Abs(f.z2) < 1e-20 {
		f.z1, f.z2 = 0, 0
	}
}

// kWeighting is the K-weighting of a channel: the shelf, then the
// high-pass.
type kWeighting struct{ shelf, high biquad }

// newKWeighting returns the K-weighting at a sample rate, in Hz.
func newKWeighting(rate float64) kWeighting {
	k := math.Tan(math.Pi * shelfHz / rate)
	vh := math.Pow(10, shelfGain/20)
	vb := math.Pow(vh, shelfVb)
	a0 := 1 + k/shelfQ + k*k
	shelf := biquad{
		b0: (vh + vb*k/shelfQ + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/shelfQ + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/shelfQ + k*k) / a0,
	}
	// BS.1770's high-pass passes its band at a0 of 48 kHz, 1.005, which
	// its numerator of 1, -2, 1 leaves: at other rates, the numerator is
	// scaled for the band to pass at the same.
	a0 = highA0(rate)
	k = math.Tan(math.Pi * highHz / rate)
	g := highA0(48000) / a0
	high := biquad{
		b0: g, b1: -2 * g, b2: g,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/highQ + k*k) / a0,
	}
	return kWeighting{shelf, high}
}

// highA0 is the a0 of the high-pass's bilinear transform at a rate.
func highA0(rate float64) float64 {
	k := math.Tan(math.Pi * highHz / rate)
	return 1 + k/highQ + k*k
}

func (w *kWeighting) next(x float64) float64 { return w.high.next(w.shelf.next(x)) }

func (w *kWeighting) flush() {
	w.shelf.flush()
	w.high.flush()
}
