package spectrum

import "github.com/fzn0x/mixmusic/internal/fft"

// realFFT transforms frames of real samples under a Hann window, two at a
// time in one complex transform, the first as its real part and the next
// as its imaginary part, which halves the work: the spectrum of each is
// told apart from the sum's by its symmetry. It gives use the power of
// each frame's bins, from 0 Hz to half the rate, in the frames' order.
type realFFT struct {
	tr   *fft.FFT
	use  func(power []float64)
	held bool
	a, b []float64
}

func newRealFFT(n int, use func(power []float64)) *realFFT {
	return &realFFT{tr: fft.New(n), use: use, a: make([]float64, n/2+1), b: make([]float64, n/2+1)}
}

// add takes in the next frame, of the transform's length, which it
// transforms with the next one.
func (r *realFFT) add(frame []float64) {
	w := r.tr.Window
	if !r.held {
		for i, x := range frame {
			r.tr.Re[i] = x * w[i]
		}
		r.held = true
		return
	}
	for i, x := range frame {
		r.tr.Im[i] = x * w[i]
	}
	r.held = false
	r.tr.Transform()
	re, im := r.tr.Re, r.tr.Im
	n := len(re)
	for k := range r.a {
		j := (n - k) % n
		sr, dr := re[k]+re[j], re[k]-re[j]
		si, di := im[k]+im[j], im[k]-im[j]
		r.a[k] = (sr*sr + di*di) / 4
		r.b[k] = (si*si + dr*dr) / 4
	}
	r.use(r.a)
	r.use(r.b)
}

// flush transforms the frame held, alone, when there is one.
func (r *realFFT) flush() {
	if !r.held {
		return
	}
	clear(r.tr.Im)
	r.held = false
	r.tr.Transform()
	for k := range r.a {
		r.a[k] = r.tr.Re[k]*r.tr.Re[k] + r.tr.Im[k]*r.tr.Im[k]
	}
	r.use(r.a)
}
