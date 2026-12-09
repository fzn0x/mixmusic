package aac

// The frequency band tables of SBR, ISO/IEC 14496-3, 4.6.18.3.2, and the
// patches of its HF generator, 4.6.18.6.3, as a header's bands derive
// them: in QMF bands, 64 of which span the output's spectrum.

import (
	"fmt"
	"math"
	"slices"
)

// sbrBands are the tables of the bands of an SBR header.
type sbrBands struct {
	k0, k2 int
	// kx is the first band SBR makes, and m how many it makes.
	kx, m int
	// master is the master frequency band table, of nMaster bands.
	master  [sbrMaxBands + 1]int
	nMaster int
	// f holds the tables of the envelopes by resolution, low then high,
	// and n their bands.
	f [2][sbrMaxBands + 1]int
	n [2]int
	// lowToHigh and highToLow map a band of one resolution to the band of
	// the other that holds its start.
	lowToHigh, highToLow [sbrMaxBands]int
	// noise is the noise floor band table, of nQ bands.
	noise [sbrMaxQ + 1]int
	nQ    int
	// lim is the limiter band table, of nLim bands.
	lim  [sbrMaxLimits + 1]int
	nLim int
	// The patches: how many bands each copies, and from where.
	patches     int
	patchBands  [sbrMaxPatch]int
	patchStarts [sbrMaxPatch]int
}

// sbrOffsets are the offsets of bs_start_freq, by the output's sampling
// frequency: 16, 22.05, 24 and 32 kHz, 44.1 to 64 kHz, and above.
var sbrOffsets = [6][16]int{
	{-8, -7, -6, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7},
	{-5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13},
	{-5, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16},
	{-6, -4, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16},
	{-4, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16, 20},
	{-2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16, 20, 24},
}

// nint rounds x to the nearest integer, halves away from zero.
func nint(x float64) int { return int(math.Round(x)) }

// sbrSpread fills d with the widths of n bands from a to b, of
// logarithmic spacing, sorted narrowest first.
func sbrSpread(d []int, a, b, n int) {
	prev := a
	for i := range n {
		next := nint(float64(a) * math.Pow(float64(b)/float64(a), float64(i+1)/float64(n)))
		d[i] = next - prev
		prev = next
	}
	slices.Sort(d[:n])
}

// newSBRBands derives the tables of the header h at the sampling
// frequency fs, checking them against the bounds of the standard.
func newSBRBands(fs int, h *sbrHeader) (sbrBands, error) {
	var b sbrBands
	var row int
	switch {
	case fs < 22050:
		row = 0
	case fs < 24000:
		row = 1
	case fs < 32000:
		row = 2
	case fs < 44100:
		row = 3
	case fs <= 64000:
		row = 4
	default:
		row = 5
	}
	startMin, stopMin := 3000, 6000
	switch {
	case fs >= 64000:
		startMin, stopMin = 5000, 10000
	case fs >= 32000:
		startMin, stopMin = 4000, 8000
	}
	startMin = (startMin*128 + fs/2) / fs
	stopMin = (stopMin*128 + fs/2) / fs
	b.k0 = startMin + sbrOffsets[row][h.startFreq]
	switch {
	case h.stopFreq < 14:
		var d [13]int
		sbrSpread(d[:], stopMin, 64, 13)
		b.k2 = stopMin
		for _, w := range d[:h.stopFreq] {
			b.k2 += w
		}
	case h.stopFreq == 14:
		b.k2 = 2 * b.k0
	default:
		b.k2 = 3 * b.k0
	}
	b.k2 = min(b.k2, 64)
	maxWidth := 32
	switch {
	case fs <= 32000:
		maxWidth = 48
	case fs == 44100:
		maxWidth = 35
	}
	if b.k0 <= 0 || b.k2 <= b.k0 || b.k2-b.k0 > maxWidth {
		return b, fmt.Errorf("%w: bands %d to %d at %d Hz", errSBR, b.k0, b.k2, fs)
	}
	if err := b.makeMaster(h); err != nil {
		return b, err
	}
	if h.xover >= b.nMaster {
		return b, fmt.Errorf("%w: crossover band %d of %d", errSBR, h.xover, b.nMaster)
	}

	// The envelopes' tables, high and low.
	hi, lo := &b.f[1], &b.f[0]
	b.n[1] = b.nMaster - h.xover
	copy(hi[:], b.master[h.xover:b.nMaster+1])
	b.kx = hi[0]
	b.m = hi[b.n[1]] - b.kx
	if b.kx > 32 || b.kx+b.m > 64 || b.m > 48 {
		return b, fmt.Errorf("%w: kx %d and M %d", errSBR, b.kx, b.m)
	}
	b.n[0] = b.n[1]/2 + b.n[1]%2
	lo[0] = hi[0]
	for k := 1; k <= b.n[0]; k++ {
		lo[k] = hi[2*k-b.n[1]%2]
	}
	for k := range b.n[0] {
		for i := range b.n[1] {
			if hi[i] == lo[k] {
				b.lowToHigh[k] = i
			}
		}
	}
	for k := range b.n[1] {
		for i := range b.n[0] {
			if lo[i] <= hi[k] && hi[k] < lo[i+1] {
				b.highToLow[k] = i
			}
		}
	}

	// The noise floors' bands.
	b.nQ = 1
	if h.noiseBands > 0 {
		b.nQ = max(1, nint(float64(h.noiseBands)*math.Log2(float64(b.k2)/float64(b.kx))))
	}
	if b.nQ > sbrMaxQ {
		return b, fmt.Errorf("%w: %d noise floor bands", errSBR, b.nQ)
	}
	i := 0
	b.noise[0] = lo[0]
	for k := 1; k <= b.nQ; k++ {
		i += (b.n[0] - i) / (b.nQ + 1 - k)
		b.noise[k] = lo[i]
	}

	if err := b.makePatches(fs); err != nil {
		return b, err
	}
	b.limiter(h.limiterBands)
	return b, nil
}

// makeMaster derives the master frequency band table from k0 and k2.
func (b *sbrBands) makeMaster(h *sbrHeader) error {
	k0, k2 := b.k0, b.k2
	if h.freqScale == 0 {
		dk, n := 1, (k2-k0)&^1
		if h.alterScale == 1 {
			dk, n = 2, ((k2-k0)/2+1)&^1
		}
		if n <= 0 || n > sbrMaxBands {
			return fmt.Errorf("%w: %d master bands", errSBR, n)
		}
		var d [sbrMaxBands]int
		for k := range n {
			d[k] = dk
		}
		diff := k2 - (k0 + n*dk)
		k, step := n-1, -1
		if diff < 0 {
			k, step = 0, 1
		}
		for diff != 0 {
			d[k] -= step
			k += step
			diff += step
		}
		b.nMaster = n
		b.master[0] = k0
		for k := 1; k <= n; k++ {
			b.master[k] = b.master[k-1] + d[k-1]
		}
		return b.checkMaster()
	}

	bands := [3]int{12, 10, 8}[h.freqScale-1]
	warp := 1.0
	if h.alterScale == 1 {
		warp = 1.3
	}
	twoRegions := float64(k2)/float64(k0) > 2.2449
	k1 := k2
	if twoRegions {
		k1 = 2 * k0
	}
	n0 := 2 * nint(float64(bands)*math.Log2(float64(k1)/float64(k0))/2)
	if n0 <= 0 || n0 > sbrMaxBands {
		return fmt.Errorf("%w: %d master bands", errSBR, n0)
	}
	var d0 [sbrMaxBands]int
	sbrSpread(d0[:], k0, k1, n0)
	b.master[0] = k0
	for k := 1; k <= n0; k++ {
		b.master[k] = b.master[k-1] + d0[k-1]
	}
	b.nMaster = n0
	if twoRegions {
		n1 := 2 * nint(float64(bands)*math.Log2(float64(k2)/float64(k1))/(2*warp))
		if n1 <= 0 || n0+n1 > sbrMaxBands {
			return fmt.Errorf("%w: %d master bands", errSBR, n0+n1)
		}
		var d1 [sbrMaxBands]int
		sbrSpread(d1[:], k1, k2, n1)
		if d1[0] < d0[n0-1] {
			change := min(d0[n0-1]-d1[0], (d1[n1-1]-d1[0])/2)
			d1[0] += change
			d1[n1-1] -= change
			slices.Sort(d1[:n1])
		}
		for k := 1; k <= n1; k++ {
			b.master[n0+k] = b.master[n0+k-1] + d1[k-1]
		}
		b.nMaster = n0 + n1
	}
	return b.checkMaster()
}

// checkMaster checks that the bands of the master table are of a band
// or more each.
func (b *sbrBands) checkMaster() error {
	for k := range b.nMaster {
		if b.master[k+1] <= b.master[k] {
			return fmt.Errorf("%w: empty master band", errSBR)
		}
	}
	return nil
}

// makePatches works out the patches of the HF generator: which bands of
// the core each copies up, and to where.
func (b *sbrBands) makePatches(fs int) error {
	msb, usb := b.k0, b.kx
	goal := (2048000 + fs/2) / fs
	k := b.nMaster
	if goal < b.kx+b.m {
		for i := 0; b.master[i] < goal; i++ {
			k = i + 1
		}
	}
	b.patches = 0
	for {
		j := k + 1
		var sb, odd int
		for {
			j--
			sb = b.master[j]
			odd = (sb - 2 + b.k0) % 2
			if sb <= b.k0-1+msb-odd || j == 0 {
				break
			}
		}
		n := max(sb-usb, 0)
		if n > 0 {
			if b.patches == sbrMaxPatch {
				return fmt.Errorf("%w: too many patches", errSBR)
			}
			b.patchBands[b.patches] = n
			b.patchStarts[b.patches] = b.k0 - odd - n
			usb, msb = sb, sb
			b.patches++
		} else {
			msb = b.kx
		}
		if b.master[k]-sb < 3 {
			k = b.nMaster
		}
		if sb == b.kx+b.m {
			break
		}
	}
	if b.patches > 1 && b.patchBands[b.patches-1] < 3 {
		b.patches--
	}
	for p := range b.patches {
		if b.patchStarts[p] < 0 || b.patchStarts[p]+b.patchBands[p] > 32 {
			return fmt.Errorf("%w: a patch from band %d", errSBR, b.patchStarts[p])
		}
	}
	return nil
}

// limiter derives the limiter band table, of limiterBands bands an
// octave, 0 for one band.
func (b *sbrBands) limiter(limiterBands int) {
	lo := &b.f[0]
	if limiterBands == 0 {
		b.lim[0], b.lim[1] = lo[0], lo[b.n[0]]
		b.nLim = 1
		return
	}
	per := [3]float64{1.2, 2, 3}[limiterBands-1]
	var table [sbrMaxBands + sbrMaxPatch + 1]int
	n := copy(table[:], lo[:b.n[0]+1])
	var borders [sbrMaxPatch + 1]int
	borders[0] = b.kx
	for p := range b.patches {
		borders[p+1] = borders[p] + b.patchBands[p]
	}
	for p := 1; p < b.patches; p++ {
		table[n] = borders[p]
		n++
	}
	slices.Sort(table[:n])
	border := func(v int) bool { return slices.Contains(borders[:b.patches+1], v) }
	last := n - 1
	for k := 1; k <= last; {
		if math.Log2(float64(table[k])/float64(table[k-1]))*per >= 0.49 {
			k++
			continue
		}
		drop := k
		switch {
		case table[k] == table[k-1]:
		case border(table[k]):
			if border(table[k-1]) {
				k++
				continue
			}
			drop = k - 1
		}
		copy(table[drop:], table[drop+1:last+1])
		last--
	}
	b.nLim = min(last, sbrMaxLimits)
	copy(b.lim[:], table[:b.nLim+1])
}
