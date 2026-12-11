// Package fft is a fast Fourier transform of a fixed length, a power of
// two, with its Hann window: the pitch classes of automix measure with it,
// and the spectrogram of Track info draws with it.
package fft

import "math"

// FFT is a radix-2 transform of a fixed length, with its tables and a
// Hann window: Re and Im hold its input and, once transformed, its
// output. Its methods are not safe for concurrent use.
type FFT struct {
	n      int
	Re, Im []float64
	// Window is the Hann window of its length, which callers multiply
	// their input by.
	Window   []float64
	cos, sin []float64
	rev      []int
}

// New returns the transform of length n, a power of two.
func New(n int) *FFT {
	f := &FFT{
		n:      n,
		Re:     make([]float64, n),
		Im:     make([]float64, n),
		Window: make([]float64, n),
		cos:    make([]float64, n/2),
		sin:    make([]float64, n/2),
		rev:    make([]int, n),
	}
	for i := range f.Window {
		f.Window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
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

// Len returns the transform's length.
func (f *FFT) Len() int { return f.n }

// Transform transforms Re and Im in place.
func (f *FFT) Transform() {
	re, im := f.Re, f.Im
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
