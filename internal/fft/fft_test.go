package fft

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestTransformIsTheDFT transforms random numbers, as the discrete Fourier
// transform does, by its sums.
func TestTransformIsTheDFT(t *testing.T) {
	const n = 64
	f := New(n)
	rng := rand.New(rand.NewPCG(1, 2))
	re, im := make([]float64, n), make([]float64, n)
	for i := range n {
		re[i], im[i] = rng.Float64()*2-1, rng.Float64()*2-1
	}
	copy(f.Re, re)
	copy(f.Im, im)
	f.Transform()
	for k := range n {
		var wr, wi float64
		for i := range n {
			a := -2 * math.Pi * float64(k*i) / n
			wr += re[i]*math.Cos(a) - im[i]*math.Sin(a)
			wi += re[i]*math.Sin(a) + im[i]*math.Cos(a)
		}
		if math.Abs(f.Re[k]-wr) > 1e-9 || math.Abs(f.Im[k]-wi) > 1e-9 {
			t.Fatalf("bin %d: %v%+vi, want %v%+vi", k, f.Re[k], f.Im[k], wr, wi)
		}
	}
	if f.Len() != n {
		t.Errorf("Len() = %d", f.Len())
	}
}

// TestWindowIsHann has the window rise from 0 to 1 at its middle.
func TestWindowIsHann(t *testing.T) {
	f := New(8)
	want := []float64{0, 0.146, 0.5, 0.854, 1, 0.854, 0.5, 0.146}
	for i, w := range want {
		if math.Abs(f.Window[i]-w) > 1e-3 {
			t.Errorf("Window[%d] = %.3f, want %.3f", i, f.Window[i], w)
		}
	}
}
