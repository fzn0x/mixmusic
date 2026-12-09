package aac

// Parametric stereo, the PS of HE-AAC v2, ISO/IEC 14496-3, section 8.6.4:
// written from the standard. A mono channel comes with, for each of up to
// 34 bands, the level difference of the two channels it was mixed from
// (IID), how alike they were (ICC), and in the extension the phases of
// one to the other (IPD) and to the mix (OPD). The decoder splits the
// lower QMF bands of the mono channel finer with a hybrid filterbank,
// makes a second, decorrelated, signal of it by all-pass filters and
// delays, and mixes the two into left and right by matrices those
// parameters give, interpolated in time from one envelope to the next.
//
// It filters in the 20-band configuration of the hybrid filterbank, as
// the standard's baseline decoder does: the parameters of 34 bands map to
// its 20, and their IPD and OPD are left out. The phases of the 20-band
// configuration's IPD and OPD it applies, of the bands of negative
// frequencies too, which it negates from one envelope to the next, where
// ffmpeg's decoder negates only the phase it starts from.

import (
	"fmt"
	"math"
	"sync"
)

const (
	psMaxEnv   = 5  // envelopes of a frame, with the one appended
	psMaxPar   = 34 // parameter bands
	psMaxIPD   = 17 // IPD and OPD bands
	psBands20  = 71 // the bands of the 20-band configuration: 10 hybrid ones and 61 QMF
	psHybDelay = 6  // the delay of the hybrid filters, in QMF slots
	psMaxDelay = 14 // the longest delay of the decorrelator, in QMF slots
	psAPLinks  = 3  // the all-pass filters of the decorrelator, in series
	psAPLen    = 5  // the longest delay of the all-pass filters
)

// The parameter bands of each iid_mode and icc_mode, and the IPD and OPD
// bands of each iid_mode.
var (
	psNPar = [6]int{10, 20, 34, 10, 20, 34}
	psNIPD = [6]int{5, 11, 17, 5, 11, 17}
)

// ps is the parametric stereo of an SBR element: what its frames send,
// and the state of its filters.
type ps struct {
	// What the last header told: whether one came, the parameters a
	// frame sends, and of how many bands each.
	header               bool
	enableIID, enableICC bool
	enableExt            bool
	nIID, nICC, nIPD     int
	iidFine              bool
	iccMode              int
	// is34 is set for parameters of 34 bands.
	is34 bool

	// The frame's: its envelopes, which end at their borders, in QMF
	// slots, after border[0], -1; and their parameters.
	enableIPD          bool
	frameClass, numEnv int
	border             [psMaxEnv + 1]int
	iid, icc           [psMaxEnv][psMaxPar]int
	ipd, opd           [psMaxEnv][psMaxIPD]int
	// The last envelope's parameters, of the frame before.
	lastIID, lastICC [psMaxPar]int
	lastIPD, lastOPD [psMaxIPD]int

	st psState
}

func newPS() *ps { return &ps{} }

// restart makes PS forget the stream but for its header, as after a
// seek.
func (p *ps) restart() {
	p.st = psState{}
	p.lastIID, p.lastICC = [psMaxPar]int{}, [psMaxPar]int{}
	p.lastIPD, p.lastOPD = [psMaxIPD]int{}, [psMaxIPD]int{}
	p.numEnv = 0
}

// The codebooks of PS.
var (
	psIIDBooks [2][2]sbrBook // by fine, then by dt
	psICCBooks [2]sbrBook    // by dt
	psIPDBooks [2]sbrBook
	psOPDBooks [2]sbrBook
)

func initPSBooks() {
	psIIDBooks = [2][2]sbrBook{
		{newSBRBook(psIIDDF[:]), newSBRBook(psIIDDT[:])},
		{newSBRBook(psIIDFineDF[:]), newSBRBook(psIIDFineDT[:])},
	}
	psICCBooks = [2]sbrBook{newSBRBook(psICCDF[:]), newSBRBook(psICCDT[:])}
	// The codebooks of IPD and OPD code 0 to 7.
	psIPDBooks = [2]sbrBook{newSBRBook(psIPDDF[:]), newSBRBook(psIPDDT[:])}
	psOPDBooks = [2]sbrBook{newSBRBook(psOPDDF[:]), newSBRBook(psOPDDT[:])}
	for i := range 2 {
		psIPDBooks[i].lav, psOPDBooks[i].lav = 0, 0
	}
}

// read reads a ps_data of at most n bits.
func (p *ps) read(r *bitReader, n int) error {
	end := r.pos + n
	if r.flag() { // enable_ps_header
		p.header = true
		if p.enableIID = r.flag(); p.enableIID {
			mode := r.read(3)
			if mode > 5 {
				return fmt.Errorf("%w: iid_mode %d", errSBR, mode)
			}
			p.nIID, p.nIPD, p.iidFine = psNPar[mode], psNIPD[mode], mode > 2
		}
		if p.enableICC = r.flag(); p.enableICC {
			mode := r.read(3)
			if mode > 5 {
				return fmt.Errorf("%w: icc_mode %d", errSBR, mode)
			}
			p.nICC, p.iccMode = psNPar[mode], mode
		}
		p.enableExt = r.flag()
	}
	p.frameClass = r.read(1)
	idx := r.read(2)
	if p.frameClass == 0 {
		p.numEnv = [4]int{0, 1, 2, 4}[idx]
	} else {
		p.numEnv = idx + 1
		for e := range p.numEnv {
			p.border[e+1] = r.read(5)
		}
	}
	if p.enableIID {
		book := &psIIDBooks[btoi(p.iidFine)]
		lim := 7
		if p.iidFine {
			lim = 15
		}
		for e := range p.numEnv {
			if err := psReadPar(r, book, p.iid[e][:p.nIID], p.prevOf(&p.iid, &p.lastIID, e), lim, false); err != nil {
				return err
			}
		}
	}
	if p.enableICC {
		for e := range p.numEnv {
			if err := psReadPar(r, &psICCBooks, p.icc[e][:p.nICC], p.prevOf(&p.icc, &p.lastICC, e), 7, true); err != nil {
				return err
			}
		}
	}
	p.enableIPD = false
	if p.enableExt {
		cnt := r.read(4)
		if cnt == 15 {
			cnt += r.read(8)
		}
		left := 8 * cnt
		stop := r.pos + left
		for left > 7 {
			id := r.read(2)
			left -= 2
			if id != 0 {
				break
			}
			from := r.pos
			if p.enableIPD = r.flag(); p.enableIPD {
				for e := range p.numEnv {
					psReadPhase(r, &psIPDBooks, p.ipd[e][:p.nIPD], p.prevPhase(&p.ipd, &p.lastIPD, e))
					psReadPhase(r, &psOPDBooks, p.opd[e][:p.nIPD], p.prevPhase(&p.opd, &p.lastOPD, e))
				}
			}
			r.skip(1) // reserved_ps
			left -= r.pos - from
		}
		r.pos = stop
	}
	if r.pos > end {
		return fmt.Errorf("%w: parametric stereo past its extension", errSBR)
	}
	p.settle()
	return nil
}

// prevOf is what the envelope e of par codes its time differences from:
// the envelope before, or the last frame's last.
func (p *ps) prevOf(par *[psMaxEnv][psMaxPar]int, last *[psMaxPar]int, e int) []int {
	if e > 0 {
		return par[e-1][:]
	}
	return last[:]
}

func (p *ps) prevPhase(par *[psMaxEnv][psMaxIPD]int, last *[psMaxIPD]int, e int) []int {
	if e > 0 {
		return par[e-1][:]
	}
	return last[:]
}

// psReadPar reads the dt flag and the parameters of an envelope into par,
// which those coded in time differ from prev, checking them against
// -lim to lim, or 0 to lim for ICC.
func psReadPar(r *bitReader, books *[2]sbrBook, par, prev []int, lim int, icc bool) error {
	dt := r.flag()
	lo := -lim
	if icc {
		lo = 0
	}
	v := 0
	for b := range par {
		if dt {
			v = prev[b] + r.decodeSBR(&books[1])
		} else {
			v += r.decodeSBR(&books[0])
		}
		if v < lo || v > lim {
			return fmt.Errorf("%w: parameter %d out of range", errSBR, v)
		}
		par[b] = v
	}
	return nil
}

// psReadPhase reads the dt flag and the IPD or OPD of an envelope.
func psReadPhase(r *bitReader, books *[2]sbrBook, par, prev []int) {
	dt := r.flag()
	v := 0
	for b := range par {
		if dt {
			par[b] = (prev[b] + r.decodeSBR(&books[1])) & 7
		} else {
			v = (v + r.decodeSBR(&books[0])) & 7
			par[b] = v
		}
	}
}

// hold makes a frame without parametric stereo, after frames with it,
// play the last frame's parameters.
func (p *ps) hold() {
	p.numEnv = 0
	p.settle()
}

// settle completes what a frame tells: the parameters of a frame of no
// envelope, those of an envelope appended to reach its end, the borders
// of its envelopes, and the parameters disabled.
func (p *ps) settle() {
	if !p.enableIID {
		for e := range psMaxEnv {
			clear(p.iid[e][:])
		}
	}
	if !p.enableICC {
		for e := range psMaxEnv {
			clear(p.icc[e][:])
		}
	}
	if !p.enableIPD {
		for e := range psMaxEnv {
			clear(p.ipd[e][:])
			clear(p.opd[e][:])
		}
	}
	if p.numEnv == 0 {
		// The last frame's parameters, for the whole frame.
		p.numEnv = 1
		p.iid[0], p.icc[0] = p.lastIID, p.lastICC
		p.ipd[0], p.opd[0] = p.lastIPD, p.lastOPD
		if !p.enableIID {
			clear(p.iid[0][:])
		}
		if !p.enableICC {
			clear(p.icc[0][:])
		}
		p.frameClass = 0
	}
	p.border[0] = -1
	if p.frameClass == 0 {
		for e := 1; e <= p.numEnv; e++ {
			p.border[e] = sbrQMFSlots*e/p.numEnv - 1
		}
	} else {
		for e := 1; e <= p.numEnv; e++ {
			p.border[e] = max(p.border[e], p.border[e-1]+1)
			p.border[e] = min(p.border[e], sbrQMFSlots-1-(p.numEnv-e))
		}
		if p.border[p.numEnv] < sbrQMFSlots-1 {
			e := p.numEnv
			p.iid[e], p.icc[e] = p.iid[e-1], p.icc[e-1]
			p.ipd[e], p.opd[e] = p.ipd[e-1], p.opd[e-1]
			p.numEnv++
			p.border[p.numEnv] = sbrQMFSlots - 1
		}
	}
	last := p.numEnv - 1
	p.lastIID, p.lastICC = p.iid[last], p.icc[last]
	p.lastIPD, p.lastOPD = p.ipd[last], p.opd[last]
	p.is34 = p.enableIID && p.nIID == 34 || p.enableICC && p.nICC == 34
}

// The hybrid filters of the 20-band configuration: the prototype of 13
// taps of the 8 bands QMF band 0 splits into, and of the 2 of QMF bands 1
// and 2.
var (
	psFilter8 = [13]float64{
		0.00746082949812, 0.02270420949825, 0.04546865930473, 0.07266113929591,
		0.09885108575264, 0.11793710567217, 0.125, 0.11793710567217,
		0.09885108575264, 0.07266113929591, 0.04546865930473, 0.02270420949825,
		0.00746082949812,
	}
	psFilter2 = [13]float64{
		0, 0.01899487526049, 0, -0.07293139167538, 0, 0.30596630545168, 0.5,
		0.30596630545168, 0, -0.07293139167538, 0, 0.01899487526049, 0,
	}
)

// psKToI20 maps each band of the 20-band configuration to its parameter
// band.
var psKToI20 = [psBands20]int{
	1, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 14, 15, 15, 15, 16, 16, 16, 16,
	17, 17, 17, 17, 17, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18,
	19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19,
}

// The decorrelator of the 20-band configuration: its bands below
// psAllpass20 go through all-pass filters, those below psShortDelay20 are
// delayed by 14 slots, the others by 1; the all-pass filters decay above
// band psDecayCutoff20.
const (
	psAllpass20     = 30
	psShortDelay20  = 42
	psDecayCutoff20 = 10
)

var (
	psPhiFract20 [psAllpass20]complex128
	psQFract20   [psAllpass20][psAPLinks]complex128
	// psH are the mixing matrices of each IID and ICC, coarse then fine
	// IID, of mixing procedure A then B.
	psH [2][2][31][8][4]float64
	// psHybrid8 is the kernel of the 8-band filter.
	psHybrid8 [8][13]complex128
	// psSmoothPhase is the phase an IPD or OPD smooths to, of the two
	// before it and itself, each of 3 bits: the angle of their unit
	// vectors weighted 1/4, 1/2 and 1.
	psSmoothPhase [512]complex128
)

// The all-pass filters' gains, delays and fractional delays.
var (
	psAPGain  = [psAPLinks]float64{0.65143905753106, 0.56471812200776, 0.48954165955695}
	psAPDelay = [psAPLinks]int{3, 4, 5}
	psAPFract = [psAPLinks]float64{0.43, 0.75, 0.347}
)

const psFractDelay = 0.39

// psIIDSteps are the level differences of IID, in dB: coarse, then fine.
var psIIDSteps = [2][]float64{
	{-25, -18, -14, -10, -7, -4, -2, 0, 2, 4, 7, 10, 14, 18, 25},
	{-50, -45, -40, -35, -30, -25, -22, -19, -16, -13, -10, -8, -6, -4, -2, 0, 2, 4, 6, 8, 10, 13, 16, 19, 22, 25, 30, 35, 40, 45, 50},
}

// psICCSteps are the correlations of ICC.
var psICCSteps = [8]float64{1, 0.937, 0.84118, 0.60092, 0.36764, 0, -0.589, -1}

var initPS = sync.OnceFunc(func() {
	centers := [10]float64{-3, -1, 1, 3, 5, 7, 10, 14, 18, 22}
	for k := range psAllpass20 {
		f := float64(k) - 6.5
		if k < len(centers) {
			f = centers[k] / 8
		}
		psPhiFract20[k] = cmplx(-math.Pi * psFractDelay * f)
		for m := range psAPLinks {
			psQFract20[k][m] = cmplx(-math.Pi * psAPFract[m] * f)
		}
	}
	for q := range 8 {
		for n := range 13 {
			psHybrid8[q][n] = complex(psFilter8[n], 0) * cmplx(2*math.Pi/8*(float64(q)+0.5)*float64(n-6))
		}
	}
	for i := range 512 {
		v := 0.25*cmplx(math.Pi/4*float64(i>>6)) + 0.5*cmplx(math.Pi/4*float64(i>>3&7)) + cmplx(math.Pi/4*float64(i&7))
		psSmoothPhase[i] = v / complex(cmplxAbs(v), 0)
	}
	for fine := range 2 {
		steps := psIIDSteps[fine]
		for i, db := range steps {
			c := math.Pow(10, db/20)
			for j, rho := range psICCSteps {
				// Procedure A.
				c1 := math.Sqrt(2 / (1 + c*c))
				c2 := math.Sqrt(2 * c * c / (1 + c*c))
				alpha := 0.5 * math.Acos(rho)
				beta := alpha * (c1 - c2) / math.Sqrt2
				psH[fine][0][i][j] = [4]float64{
					c2 * math.Cos(beta+alpha), c1 * math.Cos(beta-alpha),
					c2 * math.Sin(beta+alpha), c1 * math.Sin(beta-alpha),
				}
				// Procedure B.
				rb := max(rho, 0.05)
				var a float64
				if db == 0 {
					a = math.Pi / 4
				} else {
					a = 0.5 * math.Atan2(2*c*rb, c*c-1)
					if a < 0 {
						a += math.Pi / 2
					}
				}
				mu := 1 + (4*rb*rb-4)/((c+1/c)*(c+1/c))
				g := math.Atan(math.Sqrt((1 - math.Sqrt(mu)) / (1 + math.Sqrt(mu))))
				psH[fine][1][i][j] = [4]float64{
					math.Sqrt2 * math.Cos(a) * math.Cos(g), math.Sqrt2 * math.Sin(a) * math.Cos(g),
					-math.Sqrt2 * math.Sin(a) * math.Sin(g), math.Sqrt2 * math.Cos(a) * math.Sin(g),
				}
			}
		}
	}
})

// cmplx is exp(i*x).
func cmplx(x float64) complex128 { return complex(math.Cos(x), math.Sin(x)) }

// psState is the state of the filters of parametric stereo.
type psState struct {
	// in are the QMF bands 0 to 2 of the mono channel, of the last 6
	// slots, this frame's 32 and the next 6: what the hybrid filters
	// read.
	in [3][psHybDelay + sbrQMFSlots + psHybDelay]complex128
	// delay are the last slots of each band, which the decorrelator
	// delays; ap the all-pass filters' delay lines.
	delay [psBands20][psMaxDelay + 2]complex128
	ap    [psAllpass20][psAPLinks][psAPLen]complex128
	// The transient detector's, of each parameter band.
	peak, smooth, peakDiff [psMaxPar]float64
	// h and hi are the mixing matrices of the last frame's last
	// envelope, of each parameter band, their real parts and their
	// imaginary ones, which IPD and OPD give them.
	h, hi [psMaxPar][4]float64
	// ipdHist and opdHist are the last two IPDs and OPDs of each band,
	// which smooth the next.
	ipdHist, opdHist [psMaxIPD]int
}

// process makes the left and right bands of the 32 slots of the mono
// channel's bands x, and of the next 6 slots' bands below 3, next.
func (p *ps) process(x *[sbrQMFSlots][64]complex128, next *[psHybDelay][3]complex128, l, r *[sbrQMFSlots][64]complex128) {
	st := &p.st
	// The hybrid filters' input.
	for b := range 3 {
		in := &st.in[b]
		copy(in[:2*psHybDelay], in[sbrQMFSlots:])
		for n := range sbrQMFSlots {
			in[psHybDelay+n] = x[n][b]
		}
		for n := range psHybDelay {
			in[psHybDelay+sbrQMFSlots+n] = next[n][b]
		}
	}
	// s are the bands, hybrid then QMF, of the mono channel, and d the
	// decorrelated ones.
	var s, d [psBands20][sbrQMFSlots]complex128
	for n := range sbrQMFSlots {
		var q [8]complex128
		in := st.in[0][n : n+13]
		for i := range 8 {
			var v complex128
			for t := range 13 {
				v += psHybrid8[i][t] * in[12-t]
			}
			q[i] = v
		}
		s[0][n], s[1][n], s[2][n], s[3][n] = q[6], q[7], q[0], q[1]
		s[4][n], s[5][n] = q[2]+q[5], q[3]+q[4]
		for b := 1; b <= 2; b++ {
			in := st.in[b][n : n+13]
			var lo, hi complex128
			for t := range 13 {
				v := complex(psFilter2[t], 0) * in[12-t]
				lo += v
				if (t-6)&1 != 0 {
					hi -= v
				} else {
					hi += v
				}
			}
			if b == 1 {
				s[6][n], s[7][n] = hi, lo
			} else {
				s[8][n], s[9][n] = lo, hi
			}
		}
		for k := 3; k < 64; k++ {
			s[k+7][n] = x[n][k]
		}
	}

	p.decorrelate(&s, &d)
	p.mix(&s, &d, l, r)
}

// decorrelate makes d of s: the transient detector, then the all-pass
// filters and the delays.
func (p *ps) decorrelate(s, d *[psBands20][sbrQMFSlots]complex128) {
	st := &p.st
	var power [psMaxPar][sbrQMFSlots]float64
	for k := range psBands20 {
		i := psKToI20[k]
		for n := range sbrQMFSlots {
			v := s[k][n]
			power[i][n] += real(v)*real(v) + imag(v)*imag(v)
		}
	}
	const (
		peakDecay = 0.76592833836465
		impact    = 1.5
		aSmooth   = 0.25
	)
	var gain [psMaxPar][sbrQMFSlots]float64
	for i := range 20 {
		for n := range sbrQMFSlots {
			st.peak[i] = math.Max(peakDecay*st.peak[i], power[i][n])
			st.smooth[i] += aSmooth * (power[i][n] - st.smooth[i])
			st.peakDiff[i] += aSmooth * (st.peak[i] - power[i][n] - st.peakDiff[i])
			gain[i][n] = 1
			if den := impact * st.peakDiff[i]; den > st.smooth[i] {
				gain[i][n] = st.smooth[i] / den
			}
		}
	}
	for k := range psBands20 {
		i := psKToI20[k]
		// in holds the band's last 16 slots and this frame's.
		var in [psMaxDelay + 2 + sbrQMFSlots]complex128
		copy(in[:], st.delay[k][:])
		copy(in[psMaxDelay+2:], s[k][:])
		copy(st.delay[k][:], in[sbrQMFSlots:])
		base := psMaxDelay + 2
		switch {
		case k < psAllpass20:
			decay := min(max(1-0.05*float64(k-psDecayCutoff20), 0), 1)
			phi := psPhiFract20[k]
			ap := &st.ap[k]
			for n := range sbrQMFSlots {
				v := in[base+n-2] * phi
				for m := range psAPLinks {
					a := psAPGain[m] * decay
					dl := &ap[m]
					w := psQFract20[k][m]*dl[psAPLen-psAPDelay[m]] - complex(a, 0)*v
					// The link's delay line: its oldest first.
					copy(dl[:], dl[1:])
					dl[psAPLen-1] = v + complex(a, 0)*w
					v = w
				}
				d[k][n] = v * complex(gain[i][n], 0)
			}
		case k < psShortDelay20:
			for n := range sbrQMFSlots {
				d[k][n] = in[base+n-psMaxDelay] * complex(gain[i][n], 0)
			}
		default:
			for n := range sbrQMFSlots {
				d[k][n] = in[base+n-1] * complex(gain[i][n], 0)
			}
		}
	}
}

// mix mixes s and d into the left and right QMF bands, by the matrices of
// each envelope, interpolated from the last.
func (p *ps) mix(s, d *[psBands20][sbrQMFSlots]complex128, l, r *[sbrQMFSlots][64]complex128) {
	st := &p.st
	var hl, hr [psBands20][sbrQMFSlots]complex128
	fine := btoi(p.iidFine)
	proc := 0
	if p.iccMode >= 3 {
		proc = 1
	}
	off := 7
	if p.iidFine {
		off = 15
	}
	for e := range p.numEnv {
		var h, hi [psMaxPar][4]float64
		iid := mapPar20(p.iid[e][:], p.nIID)
		icc := mapPar20(p.icc[e][:], p.nICC)
		for b := range 20 {
			// The parameters of a header that changed their range, as only
			// a corrupt stream's, are kept to the new one's.
			h[b] = psH[fine][proc][min(max(iid[b], -off), off)+off][min(max(icc[b], 0), 7)]
		}
		if p.enableIPD && !p.is34 {
			// The phases rotate the mixing matrices: OPD the left
			// channel's, OPD less IPD the right's, each smoothed with the
			// two before it.
			ipd := mapPhase20(p.ipd[e][:], p.nIPD)
			opd := mapPhase20(p.opd[e][:], p.nIPD)
			for b := range psNIPD[1] {
				oi := st.opdHist[b]<<3 | opd[b]
				ii := st.ipdHist[b]<<3 | ipd[b]
				st.opdHist[b], st.ipdHist[b] = oi&63, ii&63
				o, ip := psSmoothPhase[oi], psSmoothPhase[ii]
				adj := o * cmplxConj(ip)
				for j, ph := range [4]complex128{o, adj, o, adj} {
					hi[b][j] = h[b][j] * imag(ph)
					h[b][j] *= real(ph)
				}
			}
		}
		start, stop := p.border[e], p.border[e+1]
		width := float64(max(stop-start, 1))
		for k := range psBands20 {
			b := psKToI20[k]
			h0, hi0 := st.h[b], st.hi[b]
			hcur, hicur := h[b], hi[b]
			if k <= 1 {
				// The bands of negative frequencies turn the other way.
				for j := range 4 {
					hi0[j], hicur[j] = -hi0[j], -hicur[j]
				}
			}
			var step, istep [4]float64
			for j := range 4 {
				step[j] = (hcur[j] - h0[j]) / width
				istep[j] = (hicur[j] - hi0[j]) / width
			}
			for n := start + 1; n <= stop; n++ {
				for j := range 4 {
					h0[j] += step[j]
					hi0[j] += istep[j]
				}
				sv, dv := s[k][n], d[k][n]
				hl[k][n] = complex(h0[0], hi0[0])*sv + complex(h0[2], hi0[2])*dv
				hr[k][n] = complex(h0[1], hi0[1])*sv + complex(h0[3], hi0[3])*dv
			}
		}
		st.h, st.hi = h, hi
	}
	// The hybrid synthesis: the bands of each QMF band added up.
	for n := range sbrQMFSlots {
		l[n][0] = hl[0][n] + hl[1][n] + hl[2][n] + hl[3][n] + hl[4][n] + hl[5][n]
		r[n][0] = hr[0][n] + hr[1][n] + hr[2][n] + hr[3][n] + hr[4][n] + hr[5][n]
		l[n][1], r[n][1] = hl[6][n]+hl[7][n], hr[6][n]+hr[7][n]
		l[n][2], r[n][2] = hl[8][n]+hl[9][n], hr[8][n]+hr[9][n]
		for k := 3; k < 64; k++ {
			l[n][k], r[n][k] = hl[k+7][n], hr[k+7][n]
		}
	}
}

// mapPhase20 maps the IPDs or OPDs of n bands, 5 or 11, to the 11 of the
// 20-band configuration.
func mapPhase20(par []int, n int) [psMaxIPD]int {
	var out [psMaxIPD]int
	if n == 5 {
		for b := range 5 {
			out[2*b], out[2*b+1] = par[b], par[b]
		}
		return out
	}
	copy(out[:], par[:min(n, psMaxIPD)])
	return out
}

// mapPar20 maps the parameters of n bands to the 20 of the 20-band
// configuration.
func mapPar20(par []int, n int) [20]int {
	var out [20]int
	switch n {
	case 10:
		for b := range 10 {
			out[2*b], out[2*b+1] = par[b], par[b]
		}
	case 34:
		out[0] = (2*par[0] + par[1]) / 3
		out[1] = (par[1] + 2*par[2]) / 3
		out[2] = (2*par[3] + par[4]) / 3
		out[3] = (par[4] + 2*par[5]) / 3
		out[4] = (par[6] + par[7]) / 2
		out[5] = (par[8] + par[9]) / 2
		out[6] = par[10]
		out[7] = par[11]
		out[8] = (par[12] + par[13]) / 2
		out[9] = (par[14] + par[15]) / 2
		out[10] = par[16]
		out[11] = par[17]
		out[12] = par[18]
		out[13] = par[19]
		out[14] = (par[20] + par[21]) / 2
		out[15] = (par[22] + par[23]) / 2
		out[16] = (par[24] + par[25]) / 2
		out[17] = (par[26] + par[27]) / 2
		out[18] = (par[28] + par[29] + par[30] + par[31]) / 4
		out[19] = (par[32] + par[33]) / 2
	default:
		copy(out[:], par[:20])
	}
	return out
}
