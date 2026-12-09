package aac

// Spectral band replication, the SBR of HE-AAC, ISO/IEC 14496-3, section
// 4.6.18: written from the standard. The AAC core codes the lower half of
// the spectrum at half the rate the stream plays at; SBR splits the
// core's samples into 32 bands with a bank of complex QMF filters, copies
// the bands of the core up into the empty ones above them, shapes those
// to the envelopes and noise floors the stream sends, adds the noise and
// the sinusoids it asks for, and puts the 64 bands together again at
// twice the rate. This file reads what the stream sends: the fill
// elements' sbr_extension_data.

import (
	"errors"
	"fmt"
)

// The SBR of a frame of 1024 samples: 16 time slots of 2 QMF slots each.
const (
	sbrSlots     = 16 // numTimeSlots
	sbrRate      = 2  // RATE, the QMF slots of a time slot
	sbrQMFSlots  = sbrSlots * sbrRate
	sbrHFGen     = 8 // t_HFGen, the QMF slots of the last frame the HF generator reads
	sbrHFAdj     = 2 // t_HFAdj, how many QMF slots later than the core the envelopes come
	sbrMaxEnv    = 5 // envelopes of a frame
	sbrMaxNoise  = 2 // noise floors of a frame
	sbrMaxQ      = 5 // noise floor bands
	sbrMaxBands  = 64
	sbrMaxPatch  = 6
	sbrMaxLimits = 32
)

// Frame classes of sbr_grid.
const (
	fixFix = iota
	fixVar
	varFix
	varVar
)

// The bs_extension_id of parametric stereo, in an SBR element's extended
// data.
const sbrExtPS = 2

var errSBR = errors.New("aac: invalid SBR data")

// sbrHeader is what an sbr_header tells: the bands SBR codes, and how it
// shapes them.
type sbrHeader struct {
	ampRes                     int
	startFreq, stopFreq, xover int
	freqScale, alterScale      int
	noiseBands                 int
	limiterBands, limiterGains int
	interpolFreq, smoothing    int
}

// sbrGrid is a channel's sbr_grid: the envelopes of a frame and its noise
// floors, in time slots.
type sbrGrid struct {
	class    int
	numEnv   int
	numNoise int
	// tE are the borders of the envelopes, numEnv+1 of them, and tQ those
	// of the noise floors.
	tE [sbrMaxEnv + 1]int
	tQ [sbrMaxNoise + 1]int
	// freqRes is each envelope's frequency resolution: 1 for the high
	// one, of fHigh's bands, 0 for the low one.
	freqRes [sbrMaxEnv]int
	// pointer is bs_pointer, and lA the envelope it names as a
	// transient's, or -1.
	pointer int
	lA      int
	// ampRes is the resolution of the envelopes: 0 for 1.5 dB, 1 for 3.
	ampRes int
}

// sbrChannel is a channel of an SBR element: what its frame sent, and
// what SBR keeps of the last frame.
type sbrChannel struct {
	grid sbrGrid
	// dtEnv and dtNoise tell the envelopes and noise floors coded as
	// differences in time; the others are differences in frequency.
	dtEnv   [sbrMaxEnv]bool
	dtNoise [sbrMaxNoise]bool
	invf    [sbrMaxQ]int
	// env and noise are the envelopes' scalefactors and the noise
	// floors, as the stream codes them.
	env   [sbrMaxEnv][sbrMaxBands]int
	noise [sbrMaxNoise][sbrMaxQ]int
	// harmonic tells the bands of fHigh that hold a sinusoid.
	harmonic [sbrMaxBands]bool

	// The last frame's: its last envelope and noise floor, which those
	// coded in time differ from, and the resolution of the envelope.
	lastEnv   [sbrMaxBands]int
	lastRes   int
	lastNoise [sbrMaxQ]int

	state sbrState
}

// sbr is the SBR of a channel element: one channel, or the two of a pair.
type sbr struct {
	// rate is the sampling frequency SBR outputs, Fs.
	rate int
	// header is set once a header came, which the frames after use.
	header   bool
	hdr      sbrHeader
	bands    sbrBands
	stereo   bool
	coupling bool
	// data is set when the frame held SBR data for the element, which
	// read could read; reset when a header changed the bands, until a
	// frame was made of them.
	data  bool
	reset bool
	ch    [2]sbrChannel
	// ps is the parametric stereo of a single channel, once a frame held
	// some, and psData is set when the frame held some.
	ps     *ps
	psData bool

	// Scratch: the bands the HF generator made, and those each channel
	// plays.
	xHigh [sbrBufSlots][64]complex128
	x     [2][sbrQMFSlots][64]complex128
}

// newSBR returns the SBR of a channel element, of two channels when
// stereo is set, at the sampling frequency rate.
func newSBR(rate int, stereo bool) *sbr {
	s := &sbr{rate: rate, stereo: stereo}
	for c := range s.ch {
		s.ch[c].state.init()
	}
	return s
}

// read reads an sbr_extension_data of n bits from r, after its
// extension_type, crc telling the type with a CRC.
func (s *sbr) read(r *bitReader, n int, crc bool) error {
	end := r.pos + n
	s.data = false
	s.psData = false
	if crc {
		r.skip(10) // bs_sbr_crc_bits
	}
	if r.flag() {
		var h sbrHeader
		h.read(r)
		if !s.header || h.bandsDiffer(&s.hdr) {
			bands, err := newSBRBands(s.rate, &h)
			if err != nil {
				s.header = false
				return err
			}
			s.bands = bands
			s.reset = true
			for c := range s.ch {
				ch := &s.ch[c]
				clear(ch.lastEnv[:])
				clear(ch.lastNoise[:])
			}
		} else if h.limiterBands != s.hdr.limiterBands {
			s.bands.limiter(h.limiterBands)
		}
		s.hdr = h
		s.header = true
	}
	if !s.header {
		// No header yet to read the data by: the frame plays without SBR.
		r.pos = end
		return nil
	}
	var err error
	if s.stereo {
		err = s.readPair(r, end)
	} else {
		err = s.readSingle(r, end)
	}
	if err == nil && r.pos > end {
		err = fmt.Errorf("%w: past its extension payload", errSBR)
	}
	r.pos = end
	if err != nil {
		return err
	}
	s.data = true
	return nil
}

// read reads an sbr_header.
func (h *sbrHeader) read(r *bitReader) {
	h.ampRes = r.read(1)
	h.startFreq = r.read(4)
	h.stopFreq = r.read(4)
	h.xover = r.read(3)
	r.skip(2) // bs_reserved
	extra1, extra2 := r.flag(), r.flag()
	h.freqScale, h.alterScale, h.noiseBands = 2, 1, 2
	if extra1 {
		h.freqScale = r.read(2)
		h.alterScale = r.read(1)
		h.noiseBands = r.read(2)
	}
	h.limiterBands, h.limiterGains, h.interpolFreq, h.smoothing = 2, 2, 1, 1
	if extra2 {
		h.limiterBands = r.read(2)
		h.limiterGains = r.read(2)
		h.interpolFreq = r.read(1)
		h.smoothing = r.read(1)
	}
}

// bandsDiffer reports whether h tells other bands than o, which resets
// SBR.
func (h *sbrHeader) bandsDiffer(o *sbrHeader) bool {
	return h.startFreq != o.startFreq || h.stopFreq != o.stopFreq || h.xover != o.xover ||
		h.freqScale != o.freqScale || h.alterScale != o.alterScale || h.noiseBands != o.noiseBands
}

// readSingle reads an sbr_single_channel_element.
func (s *sbr) readSingle(r *bitReader, end int) error {
	if r.flag() { // bs_data_extra
		r.skip(4)
	}
	c := &s.ch[0]
	if err := c.readGrid(r, s.hdr.ampRes); err != nil {
		return err
	}
	c.readDtDf(r)
	c.readInvf(r, s.bands.nQ)
	if err := c.readEnvelope(r, &s.bands, false); err != nil {
		return err
	}
	if err := c.readNoise(r, &s.bands, false); err != nil {
		return err
	}
	c.readHarmonic(r, &s.bands)
	return s.readExtended(r, end)
}

// readPair reads an sbr_channel_pair_element.
func (s *sbr) readPair(r *bitReader, end int) error {
	if r.flag() { // bs_data_extra
		r.skip(8)
	}
	l, rt := &s.ch[0], &s.ch[1]
	s.coupling = r.flag()
	if s.coupling {
		if err := l.readGrid(r, s.hdr.ampRes); err != nil {
			return err
		}
		rt.grid = l.grid
		l.readDtDf(r)
		rt.readDtDf(r)
		l.readInvf(r, s.bands.nQ)
		rt.invf = l.invf
		if err := l.readEnvelope(r, &s.bands, false); err != nil {
			return err
		}
		if err := l.readNoise(r, &s.bands, false); err != nil {
			return err
		}
		if err := rt.readEnvelope(r, &s.bands, true); err != nil {
			return err
		}
		if err := rt.readNoise(r, &s.bands, true); err != nil {
			return err
		}
	} else {
		if err := l.readGrid(r, s.hdr.ampRes); err != nil {
			return err
		}
		if err := rt.readGrid(r, s.hdr.ampRes); err != nil {
			return err
		}
		l.readDtDf(r)
		rt.readDtDf(r)
		l.readInvf(r, s.bands.nQ)
		rt.readInvf(r, s.bands.nQ)
		if err := l.readEnvelope(r, &s.bands, false); err != nil {
			return err
		}
		if err := rt.readEnvelope(r, &s.bands, false); err != nil {
			return err
		}
		if err := l.readNoise(r, &s.bands, false); err != nil {
			return err
		}
		if err := rt.readNoise(r, &s.bands, false); err != nil {
			return err
		}
	}
	l.readHarmonic(r, &s.bands)
	rt.readHarmonic(r, &s.bands)
	return s.readExtended(r, end)
}

// readExtended reads the extended data of an SBR element: the parametric
// stereo of a single channel's, which it reads, and others it skips.
func (s *sbr) readExtended(r *bitReader, end int) error {
	if !r.flag() { // bs_extended_data
		return nil
	}
	n := r.read(4)
	if n == 15 {
		n += r.read(8)
	}
	left := 8 * n
	stop := r.pos + left
	if stop > end {
		return fmt.Errorf("%w: extended data past its payload", errSBR)
	}
	for left > 7 {
		id := r.read(2)
		left -= 2
		if id == sbrExtPS && !s.stereo && !s.psData {
			if s.ps == nil {
				s.ps = newPS()
			}
			from := r.pos
			if err := s.ps.read(r, left); err != nil {
				return err
			}
			left -= r.pos - from
			s.psData = true
			continue
		}
		// Another extension, or a second parametric stereo, which SBR
		// doesn't take: the rest of the extended data is its.
		break
	}
	r.pos = stop
	return nil
}

// ceilLog2 are the bits of bs_pointer, of each number of envelopes.
var ceilLog2 = [6]int{0, 1, 2, 2, 3, 3}

// readGrid reads an sbr_grid, and works out its borders.
func (c *sbrChannel) readGrid(r *bitReader, ampRes int) error {
	g := &c.grid
	g.class = r.read(2)
	g.ampRes = ampRes
	var bordLead, bordTrail, relLead, relTrail int
	var lead, trail [4]int
	switch g.class {
	case fixFix:
		g.numEnv = 1 << r.read(2)
		if g.numEnv == 1 {
			g.ampRes = 0
		}
		res := r.read(1)
		if g.numEnv > 4 {
			return fmt.Errorf("%w: %d envelopes", errSBR, g.numEnv)
		}
		for e := range g.numEnv {
			g.freqRes[e] = res
		}
		bordTrail = sbrSlots
		relLead = g.numEnv - 1
		for i := range relLead {
			lead[i] = (sbrSlots + g.numEnv/2) / g.numEnv
		}
		g.pointer = 0
	case fixVar:
		bordTrail = r.read(2) + sbrSlots
		relTrail = r.read(2)
		g.numEnv = relTrail + 1
		for i := range relTrail {
			trail[i] = 2*r.read(2) + 2
		}
		g.pointer = r.read(ceilLog2[g.numEnv])
		for e := range g.numEnv {
			g.freqRes[g.numEnv-1-e] = r.read(1)
		}
	case varFix:
		bordLead = r.read(2)
		bordTrail = sbrSlots
		relLead = r.read(2)
		g.numEnv = relLead + 1
		for i := range relLead {
			lead[i] = 2*r.read(2) + 2
		}
		g.pointer = r.read(ceilLog2[g.numEnv])
		for e := range g.numEnv {
			g.freqRes[e] = r.read(1)
		}
	case varVar:
		bordLead = r.read(2)
		bordTrail = r.read(2) + sbrSlots
		relLead = r.read(2)
		relTrail = r.read(2)
		g.numEnv = relLead + relTrail + 1
		if g.numEnv > sbrMaxEnv {
			return fmt.Errorf("%w: %d envelopes", errSBR, g.numEnv)
		}
		for i := range relLead {
			lead[i] = 2*r.read(2) + 2
		}
		for i := range relTrail {
			trail[i] = 2*r.read(2) + 2
		}
		g.pointer = r.read(ceilLog2[g.numEnv])
		for e := range g.numEnv {
			g.freqRes[e] = r.read(1)
		}
	}
	if g.pointer > g.numEnv+1 {
		return fmt.Errorf("%w: bs_pointer %d", errSBR, g.pointer)
	}
	g.tE[0] = bordLead
	g.tE[g.numEnv] = bordTrail
	for l := 1; l <= relLead; l++ {
		g.tE[l] = g.tE[l-1] + lead[l-1]
	}
	for l := relLead + 1; l < g.numEnv; l++ {
		g.tE[l] = bordTrail
		for i := range g.numEnv - l {
			g.tE[l] -= trail[i]
		}
	}
	for l := 1; l <= g.numEnv; l++ {
		if g.tE[l] <= g.tE[l-1] {
			return fmt.Errorf("%w: envelope borders out of order", errSBR)
		}
	}
	g.numNoise = 1
	if g.numEnv > 1 {
		g.numNoise = 2
	}
	g.tQ[0] = g.tE[0]
	g.tQ[g.numNoise] = g.tE[g.numEnv]
	if g.numNoise == 2 {
		var mid int
		switch g.class {
		case fixFix:
			mid = g.numEnv / 2
		case varFix:
			switch g.pointer {
			case 0:
				mid = 1
			case 1:
				mid = g.numEnv - 1
			default:
				mid = g.pointer - 1
			}
		default:
			mid = g.numEnv - max(g.pointer-1, 1)
		}
		g.tQ[1] = g.tE[mid]
	}
	g.lA = -1
	switch {
	case (g.class == fixVar || g.class == varVar) && g.pointer > 0:
		g.lA = g.numEnv + 1 - g.pointer
	case g.class == varFix && g.pointer > 1:
		g.lA = g.pointer - 1
	}
	return nil
}

// readDtDf reads an sbr_dtdf.
func (c *sbrChannel) readDtDf(r *bitReader) {
	for e := range c.grid.numEnv {
		c.dtEnv[e] = r.flag()
	}
	for n := range c.grid.numNoise {
		c.dtNoise[n] = r.flag()
	}
}

// readInvf reads an sbr_invf, of nQ noise floor bands.
func (c *sbrChannel) readInvf(r *bitReader, nQ int) {
	for i := range nQ {
		c.invf[i] = r.read(2)
	}
}

// sbrBook is a Huffman codebook of SBR, of the values -lav to lav.
type sbrBook struct {
	huffman
	lav int
}

func (r *bitReader) decodeSBR(b *sbrBook) int { return r.decode(&b.huffman) - b.lav }

// The codebooks, by amplitude resolution, 1.5 dB then 3, of levels and of
// balances.
var (
	tEnvBooks, fEnvBooks, tBalBooks, fBalBooks [2]sbrBook
	tNoiseBook, tNoiseBalBook                  sbrBook
)

func newSBRBook(table [][2]uint32) sbrBook {
	words := make([]codeword, len(table))
	for i, e := range table {
		words[i] = codeword{int(e[0]), e[1], i}
	}
	return sbrBook{newHuffman(words), len(table) / 2}
}

// initSBRBooks builds the codebooks of SBR.
func initSBRBooks() {
	tEnvBooks = [2]sbrBook{newSBRBook(sbrTEnv15[:]), newSBRBook(sbrTEnv30[:])}
	fEnvBooks = [2]sbrBook{newSBRBook(sbrFEnv15[:]), newSBRBook(sbrFEnv30[:])}
	tBalBooks = [2]sbrBook{newSBRBook(sbrTEnvBal15[:]), newSBRBook(sbrTEnvBal30[:])}
	fBalBooks = [2]sbrBook{newSBRBook(sbrFEnvBal15[:]), newSBRBook(sbrFEnvBal30[:])}
	tNoiseBook = newSBRBook(sbrTNoise30[:])
	tNoiseBalBook = newSBRBook(sbrTNoiseBal30[:])
	initPSBooks()
}

// readEnvelope reads an sbr_envelope and decodes its differences: of the
// levels of a channel, or, balance set, the balances of the second
// channel of a coupled pair, which the stream codes at half their steps.
func (c *sbrChannel) readEnvelope(r *bitReader, b *sbrBands, balance bool) error {
	g := &c.grid
	res := g.ampRes
	tBook, fBook := &tEnvBooks[res], &fEnvBooks[res]
	startBits := 7 - res
	if balance {
		tBook, fBook = &tBalBooks[res], &fBalBooks[res]
		startBits = 6 - res
	}
	shift := 0
	if balance {
		shift = 1
	}
	prev, prevRes := c.lastEnv[:], c.lastRes
	for e := range g.numEnv {
		n := b.n[g.freqRes[e]]
		cur := c.env[e][:n]
		if !c.dtEnv[e] {
			v := r.read(startBits) << shift
			cur[0] = v
			for k := 1; k < n; k++ {
				v += r.decodeSBR(fBook) << shift
				cur[k] = v
			}
		} else {
			res := g.freqRes[e]
			for k := range n {
				// The band of the last envelope this one's differs from:
				// itself at the same resolution, else the band of the
				// other resolution that holds its start.
				i := k
				switch {
				case res == prevRes:
				case res == 0: // low after high
					i = b.lowToHigh[k]
				default: // high after low
					i = b.highToLow[k]
				}
				cur[k] = prev[i] + r.decodeSBR(tBook)<<shift
			}
		}
		if r.over() {
			return fmt.Errorf("%w: envelope past the frame", errSBR)
		}
		prev, prevRes = cur, g.freqRes[e]
	}
	copy(c.lastEnv[:], prev)
	c.lastRes = prevRes
	return nil
}

// readNoise reads an sbr_noise and decodes its differences.
func (c *sbrChannel) readNoise(r *bitReader, b *sbrBands, balance bool) error {
	tBook, fBook := &tNoiseBook, &fEnvBooks[1]
	shift := 0
	if balance {
		tBook, fBook = &tNoiseBalBook, &fBalBooks[1]
		shift = 1
	}
	prev := c.lastNoise[:b.nQ]
	for n := range c.grid.numNoise {
		cur := c.noise[n][:b.nQ]
		if !c.dtNoise[n] {
			v := r.read(5) << shift
			cur[0] = v
			for k := 1; k < b.nQ; k++ {
				v += r.decodeSBR(fBook) << shift
				cur[k] = v
			}
		} else {
			for k := range cur {
				cur[k] = prev[k] + r.decodeSBR(tBook)<<shift
			}
		}
		if r.over() {
			return fmt.Errorf("%w: noise floor past the frame", errSBR)
		}
		prev = cur
	}
	copy(c.lastNoise[:], prev)
	return nil
}

// readHarmonic reads the bs_add_harmonic_flag, and an
// sbr_sinusoidal_coding when it is set.
func (c *sbrChannel) readHarmonic(r *bitReader, b *sbrBands) {
	if !r.flag() {
		clear(c.harmonic[:])
		return
	}
	for i := range b.n[1] {
		c.harmonic[i] = r.flag()
	}
}
