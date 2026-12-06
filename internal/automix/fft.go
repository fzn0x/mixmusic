package automix

import "math"

// fft is a radix-2 transform of a fixed length, a power of two, with its
// tables and a Hann window: re and im hold its input and, once
// transformed, its output.
type fft struct {
	n        int
	re, im   []float64
	window   []float64
	cos, sin []float64
	rev      []int
}

func newFFT(n int) *fft {
	f := &fft{
		n:      n,
		re:     make([]float64, n),
		im:     make([]float64, n),
		window: make([]float64, n),
		cos:    make([]float64, n/2),
		sin:    make([]float64, n/2),
		rev:    make([]int, n),
	}
	for i := range f.window {
		f.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	for i := range f.cos {
		f.cos[i] = math.Cos(2 * math.Pi * float64(i) / float64(n))
		f.sin[i] = -math.Sin(2 * math.Pi * float64(i) / float64(n))
	}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range f.rev {
		r := 0
		for b := range bits {
			if i&(1<<b) != 0 {
				r |= 1 << (bits - 1 - b)
			}
		}
		f.rev[i] = r
	}
	return f
}

// transform transforms re and im in place.
func (f *fft) transform() {
	re, im := f.re, f.im
	for i, j := range f.rev {
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= f.n; size <<= 1 {
		half, step := size/2, f.n/size
		for start := 0; start < f.n; start += size {
			for k := range half {
				c, s := f.cos[k*step], f.sin[k*step]
				a, b := start+k, start+k+half
				tr := re[b]*c - im[b]*s
				ti := re[b]*s + im[b]*c
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
			}
		}
	}
}
