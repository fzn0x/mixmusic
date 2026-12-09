package aac

// What SBR does with a frame, once read: the HF generator of ISO/IEC
// 14496-3, 4.6.18.6, which copies the bands of the core up, whitened by a
// prediction of second order as the inverse filtering modes ask, and the
// HF adjustment of 4.6.18.7, which estimates the envelope of what was
// copied, and gives it the envelopes the stream sent, with their noise
// and sinusoids.

import "math"

// The QMF slots of the buffers of a channel, by the standard's index l of
// X_Low: the 8 of the last frame's end the HF generator reads, then the
// frame's 32. The frame plays those from sbrHFAdj on, 32 of them; the
// envelopes reach into the next frame by up to 6 more.
const sbrBufSlots = sbrHFGen + sbrQMFSlots

const (
	// The limits of the gains of the HF adjustment.
	sbrEps      = 1
	sbrEps0     = 1e-12
	sbrMaxGain  = 1e5
	sbrMaxBoost = 1.584893192
)

// sbrLimGains are the gains of bs_limiter_gains.
var sbrLimGains = [4]float64{0.70795, 1.0, 1.41254, 1e10}

// sbrSmooth is the filter that smooths the gains and the noise floors in
// time, the current slot's coefficient first.
var sbrSmooth = [5]float64{0.33333333333333, 0.30150283239582, 0.21816949906249, 0.11516383427084, 0.03183050093751}

// sbrState is what SBR keeps of a channel from frame to frame, its banks
// among it.
type sbrState struct {
	ana qmfAnalysis
	syn qmfSynthesis
	// xLow are the core's bands, by l.
	xLow [sbrBufSlots][32]complex128
	// y are the bands SBR made, by l. The slots before yEnd the last
	// frame's envelopes made, of its bands from yKx to yKx+yM.
	y       [sbrBufSlots][64]complex128
	yKx, yM int
	yEnd    int
	// The chirp factors and the inverse filtering modes of the last
	// frame, of each noise floor band.
	bwPrev   [sbrMaxQ]float64
	invfPrev [sbrMaxQ]int
	// The gains and noise floors of the slot assembled last and of the 4
	// before it, the newest first, of histM bands.
	gHist, qHist [5][sbrMaxBands]float64
	histM        int
	// The indexes of the noise of sbrNoise and of the phase of the
	// sinusoids the next slot adds.
	indexNoise int
	indexSine  int
	// lAEnd tells that the last frame's transient was at its end, and
	// sine the bands whose sinusoid its last envelope had.
	lAEnd bool
	sine  [sbrMaxBands]bool
}

func (s *sbrState) init() {
	s.yEnd = sbrHFAdj
}

// analyze splits the core's frame of 1024 samples into the bands of
// xLow, after the last frame's last 8 slots.
func (s *sbrState) analyze(core []float32) {
	copy(s.xLow[:sbrHFGen], s.xLow[sbrQMFSlots:])
	for l := range sbrQMFSlots {
		s.ana.slot(core[32*l:32*l+32], 32768, &s.xLow[sbrHFGen+l])
	}
}

// bands assembles the 64 bands of the slot l the frame plays: the
// core's, and above them those SBR made.
func (s *sbrState) bands(l, kx, m int, out *[64]complex128) {
	clear(out[:])
	if l < s.yEnd {
		kx, m = s.yKx, s.yM
	}
	copy(out[:kx], s.xLow[l][:kx])
	copy(out[kx:kx+m], s.y[l][kx:kx+m])
}

// carry keeps the slots the envelopes reached past the frame, for the
// next frame to play, end being the slot they reached.
func (s *sbrState) carry(end, kx, m int) {
	copy(s.y[:sbrHFGen], s.y[sbrQMFSlots:])
	s.yEnd = max(end-sbrQMFSlots, sbrHFAdj)
	s.yKx, s.yM = kx, m
}

// sbrDequant are a channel's envelopes and noise floors, dequantized.
type sbrDequant struct {
	e [sbrMaxEnv][sbrMaxBands]float64
	q [sbrMaxNoise][sbrMaxQ]float64
}

// dequantize works out the energies of the envelopes and the noise
// floors of the channels of s, as 4.6.18.3.5 has them.
func (s *sbr) dequantize(out *[2]sbrDequant) {
	b := &s.bands
	if s.coupling {
		l, r := &s.ch[0], &s.ch[1]
		g := &l.grid
		a := float64(2 - g.ampRes)
		pan := float64([2]int{24, 12}[g.ampRes])
		for e := range g.numEnv {
			for k := range b.n[g.freqRes[e]] {
				lev := 64 * exp2(float64(l.env[e][k])/a+1)
				bal := float64(r.env[e][k])
				out[0].e[e][k] = lev / (1 + exp2((pan-bal)/a))
				out[1].e[e][k] = lev / (1 + exp2((bal-pan)/a))
			}
		}
		for n := range g.numNoise {
			for k := range b.nQ {
				lev := exp2(float64(6-l.noise[n][k]) + 1)
				bal := float64(r.noise[n][k])
				out[0].q[n][k] = lev / (1 + exp2(12-bal))
				out[1].q[n][k] = lev / (1 + exp2(bal-12))
			}
		}
		return
	}
	for c := range 1 + btoi(s.stereo) {
		ch := &s.ch[c]
		g := &ch.grid
		a := float64(2 - g.ampRes)
		for e := range g.numEnv {
			for k := range b.n[g.freqRes[e]] {
				out[c].e[e][k] = 64 * exp2(float64(ch.env[e][k])/a)
			}
		}
		for n := range g.numNoise {
			for k := range b.nQ {
				out[c].q[n][k] = exp2(float64(6 - ch.noise[n][k]))
			}
		}
	}
}

// exp2 is 2^x, of x kept to the range the standard's values span, and
// some: a corrupt stream's differences may add up to any value, whose
// energies would overflow.
func exp2(x float64) float64 { return math.Exp2(min(max(x, -100), 100)) }

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sbrChirp is the chirp factor of an inverse filtering mode, after the
// last frame's mode.
func sbrChirp(mode, prev int) float64 {
	switch mode {
	case 0:
		if prev == 1 {
			return 0.6
		}
		return 0
	case 1:
		if prev == 0 {
			return 0.6
		}
		return 0.75
	case 2:
		return 0.9
	}
	return 0.98
}

// generate makes the bands above kx of the frame of ch, which its
// envelopes span: the HF generator.
func (s *sbr) generate(ch *sbrChannel, xHigh *[sbrBufSlots][64]complex128) {
	b := &s.bands
	st := &ch.state
	g := &ch.grid
	var bw [sbrMaxQ]float64
	for i := range b.nQ {
		nb := sbrChirp(ch.invf[i], st.invfPrev[i])
		if nb < st.bwPrev[i] {
			nb = 0.75*nb + 0.25*st.bwPrev[i]
		} else {
			nb = 0.90625*nb + 0.09375*st.bwPrev[i]
		}
		if nb < 0.015625 {
			nb = 0
		}
		bw[i] = min(nb, 0.99609375)
	}
	st.bwPrev = bw
	st.invfPrev = ch.invf

	from, to := sbrRate*g.tE[0], sbrRate*g.tE[g.numEnv]
	for l := from + sbrHFAdj; l < to+sbrHFAdj; l++ {
		clear(xHigh[l][:])
	}
	k := b.kx
	for p := range b.patches {
		for x := range b.patchBands[p] {
			src := b.patchStarts[p] + x
			a0, a1 := lpc(st, src)
			q := 0
			for b.noise[q+1] <= k && q < b.nQ-1 {
				q++
			}
			c0, c1 := a0*complex(bw[q], 0), a1*complex(bw[q]*bw[q], 0)
			for l := from + sbrHFAdj; l < to+sbrHFAdj; l++ {
				xHigh[l][k] = st.xLow[l][src] + c0*st.xLow[l-1][src] + c1*st.xLow[l-2][src]
			}
			k++
		}
	}
}

// lpc works out the coefficients of the prediction of the band k of the
// core, of second order, by the covariance method.
func lpc(st *sbrState, k int) (a0, a1 complex128) {
	var p01, p02, p12 complex128
	var p11, p22 float64
	x := &st.xLow
	for n := range sbrQMFSlots + 6 {
		x0, x1, x2 := x[n+2][k], x[n+1][k], x[n][k]
		p01 += x0 * cmplxConj(x1)
		p02 += x0 * cmplxConj(x2)
		p12 += x1 * cmplxConj(x2)
		p11 += real(x1)*real(x1) + imag(x1)*imag(x1)
		p22 += real(x2)*real(x2) + imag(x2)*imag(x2)
	}
	d := p22*p11 - (real(p12)*real(p12)+imag(p12)*imag(p12))/(1+1e-6)
	if d != 0 {
		a1 = (p01*p12 - p02*complex(p11, 0)) / complex(d, 0)
	}
	if p11 != 0 {
		a0 = -(p01 + a1*cmplxConj(p12)) / complex(p11, 0)
	}
	if cmplxAbs(a0) >= 4 || cmplxAbs(a1) >= 4 {
		return 0, 0
	}
	return a0, a1
}

func cmplxConj(x complex128) complex128 { return complex(real(x), -imag(x)) }

func cmplxAbs(x complex128) float64 { return math.Hypot(real(x), imag(x)) }

// adjust gives the bands xHigh made the envelopes of ch, into its
// state's y: the HF adjustment.
func (s *sbr) adjust(ch *sbrChannel, dq *sbrDequant, xHigh *[sbrBufSlots][64]complex128) {
	b := &s.bands
	h := &s.hdr
	st := &ch.state
	g := &ch.grid
	kx, m := b.kx, b.m

	lAPrev := -1
	if st.lAEnd {
		lAPrev = 0
	}
	// Of each band of the envelope: whether it holds a sinusoid, and
	// whether its band of the envelope's resolution does; its energy, as
	// sent and as made; its noise floor; and its gain, the level of its
	// noise and of its sinusoid.
	var sine, sMapped [sbrMaxBands]bool
	var eOrig, eCurr, qOrig, gain, qm, sm [sbrMaxBands]float64

	// The gains of each envelope, of the bands, of their noise and of
	// their sinusoids.
	type envGains struct{ g, q, s [sbrMaxBands]float64 }
	var gains [sbrMaxEnv]envGains

	for e := range g.numEnv {
		res := g.freqRes[e]
		f := &b.f[res]
		from, to := sbrRate*g.tE[e]+sbrHFAdj, sbrRate*g.tE[e+1]+sbrHFAdj
		nq := 0
		if g.numNoise == 2 && g.tE[e] >= g.tQ[1] {
			nq = 1
		}
		transient := e == g.lA || e == lAPrev

		// Map the envelope, the noise floor and the sinusoids to the bands.
		i, j := 0, 0
		for mm := range m {
			k := mm + kx
			for f[i+1] <= k {
				i++
			}
			for b.noise[j+1] <= k && j < b.nQ-1 {
				j++
			}
			eOrig[mm] = dq.e[e][i]
			qOrig[mm] = dq.q[nq][j]
		}
		hi := &b.f[1]
		clear(sine[:m])
		for i := range b.n[1] {
			mid := (hi[i+1]+hi[i])>>1 - kx
			if ch.harmonic[i] && (e >= g.lA || st.sine[mid]) {
				sine[mid] = true
			}
		}
		for i := range b.n[res] {
			has := false
			for k := f[i]; k < f[i+1]; k++ {
				has = has || sine[k-kx]
			}
			for k := f[i]; k < f[i+1]; k++ {
				sMapped[k-kx] = has
			}
		}

		// The energy of what the HF generator made.
		n := float64(to - from)
		if h.interpolFreq == 1 {
			for mm := range m {
				var sum float64
				for l := from; l < to; l++ {
					x := xHigh[l][mm+kx]
					sum += real(x)*real(x) + imag(x)*imag(x)
				}
				eCurr[mm] = sum / n
			}
		} else {
			for i := range b.n[res] {
				var sum float64
				for k := f[i]; k < f[i+1]; k++ {
					for l := from; l < to; l++ {
						x := xHigh[l][k]
						sum += real(x)*real(x) + imag(x)*imag(x)
					}
				}
				sum /= n * float64(f[i+1]-f[i])
				for k := f[i]; k < f[i+1]; k++ {
					eCurr[k-kx] = sum
				}
			}
		}

		// The gains, their limits, and the boost that makes up for them.
		delta := 1.0
		if transient {
			delta = 0
		}
		for mm := range m {
			q := qOrig[mm]
			qm[mm] = math.Sqrt(eOrig[mm] * q / (1 + q))
			sm[mm] = 0
			if sine[mm] {
				sm[mm] = math.Sqrt(eOrig[mm] / (1 + q))
			}
			if !sMapped[mm] {
				gain[mm] = math.Sqrt(eOrig[mm] / ((sbrEps + eCurr[mm]) * (1 + delta*q)))
			} else {
				gain[mm] = math.Sqrt(eOrig[mm] / (sbrEps + eCurr[mm]) * q / (1 + q))
			}
		}
		eg := &gains[e]
		for k := range b.nLim {
			lo, hi := b.lim[k]-kx, b.lim[k+1]-kx
			var so, sc float64
			for mm := lo; mm < hi; mm++ {
				so += eOrig[mm]
				sc += eCurr[mm]
			}
			gMax := math.Min(math.Sqrt((sbrEps0+so)/(sbrEps0+sc))*sbrLimGains[h.limiterGains], sbrMaxGain)
			var sb float64
			for mm := lo; mm < hi; mm++ {
				qLim := qm[mm]
				if gain[mm] > 0 {
					qLim = math.Min(qm[mm], qm[mm]*gMax/gain[mm])
				}
				gLim := math.Min(gain[mm], gMax)
				eg.g[mm], eg.q[mm] = gLim, qLim
				sb += eCurr[mm] * gLim * gLim
				if sm[mm] != 0 {
					sb += sm[mm] * sm[mm]
				} else if !transient {
					sb += qLim * qLim
				}
			}
			boost := math.Min(math.Sqrt((sbrEps0+so)/(sbrEps0+sb)), sbrMaxBoost)
			for mm := lo; mm < hi; mm++ {
				eg.g[mm] *= boost
				eg.q[mm] *= boost
				eg.s[mm] = sm[mm] * boost
			}
		}
		if e == g.numEnv-1 {
			copy(st.sine[:m], sine[:m])
		}
	}

	// Assemble the bands: each slot's gain, smoothed in time but in the
	// envelopes of a transient, its noise and its sinusoids.
	if s.reset || st.histM != m {
		for i := range st.gHist {
			st.gHist[i] = gains[0].g
			st.qHist[i] = gains[0].q
		}
		st.histM = m
	}
	smooth := h.smoothing == 0
	for e := range g.numEnv {
		eg := &gains[e]
		transient := e == g.lA || e == lAPrev
		for l := sbrRate*g.tE[e] + sbrHFAdj; l < sbrRate*g.tE[e+1]+sbrHFAdj; l++ {
			copy(st.gHist[1:], st.gHist[:4])
			copy(st.qHist[1:], st.qHist[:4])
			st.gHist[0], st.qHist[0] = eg.g, eg.q
			y := &st.y[l]
			for mm := range m {
				gf, qf := eg.g[mm], eg.q[mm]
				if smooth && !transient {
					gf, qf = 0, 0
					for j, c := range sbrSmooth {
						gf += c * st.gHist[j][mm]
						qf += c * st.qHist[j][mm]
					}
				}
				k := mm + kx
				v := xHigh[l][k] * complex(gf, 0)
				switch {
				case eg.s[mm] != 0:
					sv := eg.s[mm]
					switch st.indexSine {
					case 0:
						v += complex(sv, 0)
					case 1:
						v += complex(0, sv*sign(k))
					case 2:
						v -= complex(sv, 0)
					case 3:
						v -= complex(0, sv*sign(k))
					}
				case !transient:
					v += complex(qf, 0) * sbrNoise[(st.indexNoise+mm+1)&511]
				}
				y[k] = v
			}
			st.indexNoise = (st.indexNoise + m) & 511
			st.indexSine = (st.indexSine + 1) & 3
		}
	}
	st.lAEnd = g.lA == g.numEnv
}

// sign is (-1)^k.
func sign(k int) float64 {
	if k&1 != 0 {
		return -1
	}
	return 1
}
