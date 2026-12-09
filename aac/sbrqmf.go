package aac

// The QMF banks of SBR, ISO/IEC 14496-3, 4.6.18.4: the analysis bank
// splits the core's samples into 32 bands of complex samples, a slot of
// 32 samples at a time; the synthesis bank puts 64 bands together again,
// 64 samples a slot, at twice the rate. Both are made of the prototype
// filter of 640 taps of qmfWindow, the analysis bank of its every other
// tap.

import (
	"math"
	"sync"
)

// qmfWindow is the window of the QMF banks, the coefficients c of the
// standard, made of qmfHalf: symmetric about its tap 320, but for the
// signs of taps 384 and 512.
var qmfWindow [640]float64

// The kernels of the banks: anaCos and anaSin the analysis bank's,
// 2*exp(i*pi*(k+0.5)*(2n-0.5)/64), synCos and synSin the synthesis
// bank's, exp(i*pi*(k+0.5)*(2n-255)/128)/64.
var (
	anaCos, anaSin [32][64]float64
	synCos, synSin [128][64]float64
)

var initQMF = sync.OnceFunc(func() {
	for n := 0; n <= 320; n++ {
		qmfWindow[n] = qmfHalf[n]
	}
	for n := 1; n < 320; n++ {
		qmfWindow[320+n] = qmfHalf[320-n]
	}
	qmfWindow[384] = -qmfWindow[384]
	qmfWindow[512] = -qmfWindow[512]
	for k := range 32 {
		for n := range 64 {
			a := math.Pi * (float64(k) + 0.5) * (2*float64(n) - 0.5) / 64
			anaCos[k][n] = 2 * math.Cos(a)
			anaSin[k][n] = 2 * math.Sin(a)
		}
	}
	for k := range 64 {
		for n := range 128 {
			a := math.Pi * (float64(k) + 0.5) * (2*float64(n) - 255) / 128
			synCos[n][k] = math.Cos(a) / 64
			synSin[n][k] = math.Sin(a) / 64
		}
	}
})

// qmfAnalysis is the state of an analysis bank: the last 320 samples it
// took, the newest first.
type qmfAnalysis struct {
	x [320]float64
}

// slot splits the 32 samples of in into the 32 bands of out.
func (q *qmfAnalysis) slot(in []float32, scale float64, out *[32]complex128) {
	copy(q.x[32:], q.x[:288])
	for j := range 32 {
		q.x[31-j] = float64(in[j]) * scale
	}
	var u [64]float64
	for n := range 64 {
		var s float64
		for j := range 5 {
			s += q.x[n+64*j] * qmfWindow[2*(n+64*j)]
		}
		u[n] = s
	}
	for k := range 32 {
		var re, im float64
		c, s := &anaCos[k], &anaSin[k]
		for n := range 64 {
			re += u[n] * c[n]
			im += u[n] * s[n]
		}
		out[k] = complex(re, im)
	}
}

// qmfSynthesis is the state of a synthesis bank: its 1280 samples of v,
// the newest first.
type qmfSynthesis struct {
	v [1280]float64
}

// slot puts the 64 bands of x together into the 64 samples of out.
func (q *qmfSynthesis) slot(x *[64]complex128, scale float64, out []float32) {
	copy(q.v[128:], q.v[:1152])
	var re, im [64]float64
	for k := range 64 {
		re[k], im[k] = real(x[k]), imag(x[k])
	}
	for n := range 128 {
		var s float64
		c, si := &synCos[n], &synSin[n]
		for k := range 64 {
			s += re[k]*c[k] - im[k]*si[k]
		}
		q.v[n] = s
	}
	for j := range 64 {
		var s float64
		for i := range 5 {
			s += q.v[256*i+j] * qmfWindow[128*i+j]
			s += q.v[256*i+192+j] * qmfWindow[128*i+64+j]
		}
		out[j] = float32(s * scale)
	}
}
