package ape

import (
	"encoding/binary"
	"hash/crc32"
)

// The tests' encoder: the decoder's inverse, which writes files as
// Monkey's Audio lays them out, of either coder, with frames as short as a
// test asks, and of both ways the sums of 24 bits were computed.

// encoding is how encode writes a file.
type encoding struct {
	version, level, rate, bits, perFrame int
	// wide sums in 64 bits, as some versions did.
	wide bool
	// wavHeader and after go before the frames and after them.
	wavHeader, after []byte
}

// encode returns the Monkey's Audio file of the samples of each channel,
// of 1 or 2 channels.
func encode(e encoding, samples [][]int32) []byte {
	n := len(samples[0])
	var data []byte
	var starts []uint32
	ew := newEncoder(e, len(samples))
	for at := 0; at < n; at += e.perFrame {
		part := make([][]int32, len(samples))
		for c := range part {
			part[c] = samples[c][at:min(n, at+e.perFrame)]
		}
		starts = append(starts, uint32(len(data)))
		data = append(data, ew.frame(part)...)
	}
	size := len(data)
	data = append(data, make([]byte, 4-size%4)...) // the last word, and one more where it is whole
	for i := 0; i < len(data); i += 4 {
		binary.BigEndian.PutUint32(data[i:], binary.LittleEndian.Uint32(data[i:]))
	}
	first := uint32(descriptorSize + headerSize + 4*len(starts) + len(e.wavHeader))
	b := []byte("MAC ")
	u16 := func(v int) { b = binary.LittleEndian.AppendUint16(b, uint16(v)) }
	u32 := func(v int) { b = binary.LittleEndian.AppendUint32(b, uint32(v)) }
	u16(e.version)
	u16(0)
	for _, v := range []int{descriptorSize, headerSize, 4 * len(starts), len(e.wavHeader), len(data), 0, len(e.after)} {
		u32(v)
	}
	b = append(b, make([]byte, 16)...) // the MD5, which nothing reads
	u16(e.level)
	u16(0)
	u32(e.perFrame)
	u32(n - (len(starts)-1)*e.perFrame)
	u32(len(starts))
	u16(e.bits)
	u16(len(samples))
	u32(e.rate)
	for _, s := range starts {
		u32(int(first + s))
	}
	b = append(b, e.wavHeader...)
	b = append(b, data...)
	return append(b, e.after...)
}

// encoder codes the frames of a file.
type encoder struct {
	encoding
	pred []*unpredictor
	// The range coder, which holds back a byte, and the FFs after it, until
	// it is known whether they carry.
	out      []byte
	low, rng uint32
	back     byte
	ffs      int
}

func newEncoder(e encoding, channels int) *encoder {
	w := &encoder{encoding: e}
	for range channels {
		w.pred = append(w.pred, newUnpredictor(e.level, e.wide))
	}
	return w
}

func (w *encoder) frame(s [][]int32) []byte {
	w.out = nil
	var raw []byte
	var flags uint32
	silent, same := [2]bool{true, true}, len(s) == 2
	for i := range s[0] {
		for c := range s {
			v := s[c][i]
			raw = append(raw, byte(v), byte(v>>8))
			if w.bits == 24 {
				raw = append(raw, byte(v>>16))
			}
			silent[c] = silent[c] && v == 0
			same = same && v == s[0][i]
		}
	}
	switch {
	case silent[0] && len(s) == 1:
		flags = leftSilent
	case len(s) == 2 && silent[0] && silent[1]:
		flags = leftSilent | rightSilent
	case same:
		flags = pseudoStereo
	case len(s) == 2 && silent[0]:
		flags = leftSilent
	case len(s) == 2 && silent[1]:
		flags = rightSilent
	}
	crc := crc32.ChecksumIEEE(raw) >> 1
	if flags != 0 {
		crc |= 1 << 31
	}
	w.out = binary.BigEndian.AppendUint32(w.out, crc)
	if flags != 0 {
		w.out = binary.BigEndian.AppendUint32(w.out, flags)
	}
	w.low, w.rng, w.back, w.ffs = 0, 1<<31, 0, 0
	state := [2]residuals{newResiduals, newResiduals}
	for _, p := range w.pred {
		p.reset()
	}
	switch {
	case len(s) == 1 && !silent[0], flags == pseudoStereo:
		for _, v := range s[0] {
			w.residual(&state[0], w.pred[0].next(v, 0))
		}
	case len(s) == 2 && flags != leftSilent|rightSilent:
		var lastX int32
		for i := range s[0] {
			y := s[1][i] - s[0][i]
			x := s[0][i] + y/2
			w.residual(&state[1], w.pred[1].next(y, lastX))
			w.residual(&state[0], w.pred[0].next(x, y))
			lastX = x
		}
	}
	w.normalize()
	last := w.low>>23 + 1
	w.carry(last > 0xFF)
	w.out = append(w.out, byte(last), 0, 0, 0)
	return w.out
}

// carry writes the bytes held back, one more where the sum carried.
func (w *encoder) carry(one bool) {
	b := w.back
	ff := byte(0xFF)
	if one {
		b, ff = b+1, 0
	}
	w.out = append(w.out, b)
	for ; w.ffs > 0; w.ffs-- {
		w.out = append(w.out, ff)
	}
}

func (w *encoder) normalize() {
	for w.rng <= bottom {
		switch {
		case w.low < 0xFF<<23:
			w.carry(false)
			w.back = byte(w.low >> 23)
		case w.low&(1<<31) != 0:
			w.carry(true)
			w.back = byte(w.low >> 23)
		default:
			w.ffs++
		}
		w.low = w.low << 8 & (1<<31 - 1)
		w.rng <<= 8
	}
}

// put codes v, whose range is width of what total divides the coder's
// into.
func (w *encoder) put(v, width, total uint32) {
	w.normalize()
	w.rng /= total
	w.low += w.rng * v
	w.rng *= width
}

func (w *encoder) symbol(starts *[symbols + 1]uint32, s uint32) {
	w.put(starts[s], starts[s+1]-starts[s], 1<<16)
}

func (w *encoder) residual(s *residuals, r int64) {
	v := uint64(-2 * r)
	if r > 0 {
		v = uint64(2*r - 1)
	}
	if w.version < newCoder {
		w.byBits(s, v)
	} else {
		w.byPivot(s, v)
	}
	s.sum += uint32((v+1)/2) - (s.sum+16)>>5
	if s.k > 0 && s.sum < 16<<s.k {
		s.k--
	} else if s.k < 27 && s.sum >= 32<<s.k {
		s.k++
	}
}

func (w *encoder) byPivot(s *residuals, v uint64) {
	pivot := uint64(max(s.sum/32, 1))
	times, rest := uint32(v/pivot), uint32(v%pivot)
	if times < symbols-1 {
		w.symbol(&starts399, times)
	} else {
		w.symbol(&starts399, symbols-1)
		w.put(times>>16, 1, 1<<16)
		w.put(times&0xFFFF, 1, 1<<16)
	}
	if pivot < 1<<16 {
		w.put(rest, 1, uint32(pivot))
		return
	}
	part := uint32(1)
	for uint32(pivot)/part >= 1<<16 {
		part <<= 1
	}
	w.put(rest/part, 1, uint32(pivot)/part+1)
	w.put(rest%part, 1, part)
}

func (w *encoder) byBits(s *residuals, v uint64) {
	k := max(s.k, 1) - 1
	if high := v >> k; high < symbols-1 {
		w.symbol(&starts398, uint32(high))
		v -= high << k
	} else {
		w.symbol(&starts398, symbols-1)
		for k = 0; v>>k != 0; k++ {
		}
		w.put(uint32(k), 1, 1<<5)
	}
	if k <= 16 {
		w.put(uint32(v), 1, 1<<k)
		return
	}
	w.put(uint32(v&0xFFFF), 1, 1<<16)
	w.put(uint32(v>>16), 1, 1<<(k-16))
}

// unpredictor is a predictor the other way around: it gives the residual
// of a sample.
type unpredictor struct {
	filters                  []*unfilter
	own, mOwn                [4]int32
	other, mOther            [5]int32
	last, lastOut, lastOther int32
	wide                     bool
}

func newUnpredictor(level int, wide bool) *unpredictor {
	p := &unpredictor{wide: wide}
	for _, f := range filtersOf[level] {
		// The decoder's last filter is the encoder's first.
		p.filters = append([]*unfilter{{shift: f.shift, m: make([]int16, f.taps), wide: wide}}, p.filters...)
	}
	return p
}

func (p *unpredictor) reset() {
	for _, f := range p.filters {
		clear(f.m)
		f.in, f.by, f.mean = make([]int16, len(f.m)), make([]int16, len(f.m)), 0
	}
	*p = unpredictor{filters: p.filters, wide: p.wide, mOwn: [4]int32{360, 317, -109, 98}}
}

func (p *unpredictor) next(v, other int32) int64 {
	a := v - p.lastOut*31>>5
	b := other - p.lastOther*31>>5
	p.lastOut, p.lastOther = v, other
	p.own = [4]int32{p.last, p.last - p.own[0], p.own[1], p.own[2]}
	p.other = [5]int32{b, b - p.other[0], p.other[1], p.other[2], p.other[3]}
	p.last = a
	var own, others int64
	for i, x := range p.own {
		own += int64(x) * int64(p.mOwn[i])
	}
	for i, x := range p.other {
		others += int64(x) * int64(p.mOther[i])
	}
	r := a - (int32(own)+int32(others)>>1)>>10
	if p.wide {
		r = a - int32((own+others>>1)>>10)
	}
	for i, x := range p.own {
		p.mOwn[i] += sign(x) * sign(r)
	}
	for i, x := range p.other {
		p.mOther[i] += sign(x) * sign(r)
	}
	for _, f := range p.filters {
		r = f.next(r)
	}
	return int64(r)
}

type unfilter struct {
	shift uint
	m     []int16
	// in and by end with the last sample's.
	in, by []int16
	mean   int32
	wide   bool
}

func (f *unfilter) next(v int32) int32 {
	n := len(f.m)
	in, by := f.in[len(f.in)-n:], f.by[len(f.by)-n:]
	var sum int32
	for i, m := range f.m {
		sum += int32(m) * int32(in[i])
	}
	r := v - (sum+1<<(f.shift-1))>>f.shift
	if f.wide {
		r = v - int32((int64(sum)+1<<(f.shift-1))>>f.shift)
	}
	for i := range f.m {
		f.m[i] -= int16(sign(r)) * by[i]
	}
	size := max(v, -v)
	d := int16(0)
	switch {
	case size > f.mean*3:
		d = 32
	case size > f.mean*4/3:
		d = 16
	case size > 0:
		d = 8
	}
	f.mean += (size - f.mean) / 16
	f.by = append(f.by, int16(-sign(v))*d)
	for _, k := range []int{2, 3, 9} {
		f.by[len(f.by)-k] >>= 1
	}
	f.in = append(f.in, int16(max(-1<<15, min(v, 1<<15-1))))
	return r
}
