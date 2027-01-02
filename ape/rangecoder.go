package ape

import (
	"encoding/binary"
	"io"
)

const (
	// chunk is the size of the reads of the file, a multiple of 4.
	chunk = 32 << 10
	// slack is how many bytes past a frame's end its range coder may read:
	// it reads ahead of what it decodes.
	slack = 8
)

// source reads the bytes of a file's frames in the order they were coded
// in: the file holds them in words of 32 bits, counted from the first
// frame on, each with its bytes the other way around.
type source struct {
	r io.ReadSeeker
	// base is where the first frame starts in the file, and size the bytes
	// from there to the file's end.
	base, size int64
	// buf holds the bytes from at on, in their order; pos is the next one
	// in it. end is where the frame being read ends.
	buf     []byte
	at, end int64
	pos     int
	// err is the first error of r but the end of the file.
	err error
}

// seekTo goes to byte off, of the frame that ends at end. It reads again
// after an error.
func (s *source) seekTo(off, end int64) {
	s.end, s.err = end, nil
	if word := off &^ 3; word < s.at || off > s.at+int64(len(s.buf)) {
		s.buf, s.at, s.pos = s.buf[:0], word, int(off-word)
		return
	}
	s.pos = int(off - s.at)
}

// offset returns where the next byte is.
func (s *source) offset() int64 { return s.at + int64(s.pos) }

// over reports whether more was read than the frame holds.
func (s *source) over() bool { return s.offset() > s.end+slack }

// cut reports whether more was read than the file holds.
func (s *source) cut() bool { return s.offset() > s.size+slack }

// byte returns the next byte, 0 past the file's end and after an error.
func (s *source) byte() byte {
	if s.pos >= len(s.buf) {
		s.fill()
	}
	if s.pos >= len(s.buf) {
		s.pos++
		return 0
	}
	b := s.buf[s.pos]
	s.pos++
	return b
}

func (s *source) uint32() uint32 {
	return uint32(s.byte())<<24 | uint32(s.byte())<<16 | uint32(s.byte())<<8 | uint32(s.byte())
}

// fill reads the next bytes of the file into the buffer.
func (s *source) fill() {
	next := s.at + int64(len(s.buf))
	if next >= s.size || s.err != nil {
		return
	}
	if cap(s.buf) < chunk {
		s.buf = make([]byte, 0, chunk)
	}
	s.pos -= len(s.buf)
	s.buf, s.at = s.buf[:chunk], next
	n := 0
	if _, s.err = s.r.Seek(s.base+next, io.SeekStart); s.err == nil {
		n, s.err = io.ReadFull(s.r, s.buf)
		if s.err == io.EOF || s.err == io.ErrUnexpectedEOF {
			s.err = nil
			if n == 0 {
				s.size = next // it ends sooner than it told
			}
		}
	}
	if s.err != nil {
		n = 0
	}
	// The last word may be cut: zeros fill it.
	whole := (n + 3) &^ 3
	clear(s.buf[n:whole])
	s.buf = s.buf[:whole]
	for i := 0; i < whole; i += 4 {
		binary.BigEndian.PutUint32(s.buf[i:], binary.LittleEndian.Uint32(s.buf[i:]))
	}
}

// The range coder's first symbol of a residual is one of 64, of widths
// that were fixed for 3.98, and again for 3.99: where each starts in 65536
// is told for those wider than 1, which the rest are.
const symbols = 64

var (
	starts398 = symbolStarts(14824, 28224, 39348, 47855, 53994, 58171, 60926, 62682, 63786, 64463, 64878, 65126, 65276, 65365, 65419, 65450,
		65469, 65480, 65487, 65491, 65493)
	starts399 = symbolStarts(19578, 36160, 48417, 56323, 60899, 63265, 64435, 64971, 65232, 65351, 65416, 65447, 65466, 65476, 65482, 65485,
		65488, 65490)
)

// symbolStarts returns where the 64 symbols start, and 65536 after them:
// the first at 0, the next at starts, and the rest one after another.
func symbolStarts(starts ...uint32) (t [symbols + 1]uint32) {
	n := copy(t[1:], starts) + 1
	for i := n; i < len(t); i++ {
		t[i] = t[i-1] + 1
	}
	return t
}

// bottom is the range below which the coder takes another byte.
const bottom = 1 << 23

// rangeCoder decodes the residuals of a frame, those of its two channels
// by turns.
type rangeCoder struct {
	src             *source
	low, rng, ahead uint32
}

// start reads the coder's first bytes, the first of which tells nothing.
func (c *rangeCoder) start(src *source) {
	src.byte()
	c.src = src
	c.ahead = uint32(src.byte())
	c.low, c.rng = c.ahead>>1, 1<<7
}

// fill takes bytes until the range is over bottom.
func (c *rangeCoder) fill() {
	for c.rng <= bottom {
		c.ahead = c.ahead<<8 | uint32(c.src.byte())
		c.low = c.low<<8 | c.ahead>>1&0xFF
		c.rng <<= 8
	}
}

// of decodes a number below n, from 1 to 1<<17, all of them as likely: a
// corrupt frame may give more.
func (c *rangeCoder) of(n uint32) uint32 {
	c.fill()
	c.rng /= n
	v := c.low / c.rng
	c.low -= v * c.rng
	return v
}

// bits decodes a number of n bits, up to 16.
func (c *rangeCoder) bits(n uint) uint32 {
	c.fill()
	c.rng >>= n
	v := c.low / c.rng
	c.low -= v * c.rng
	return v
}

// symbol decodes one of the 64 symbols that start at starts, and reports
// whether there is one.
func (c *rangeCoder) symbol(starts *[symbols + 1]uint32) (uint32, bool) {
	c.fill()
	c.rng >>= 16
	v := c.low / c.rng
	if v >= 1<<16 {
		return 0, false
	}
	var s uint32
	for v >= starts[s+1] { // the first few are most of them
		s++
	}
	c.low -= c.rng * starts[s]
	c.rng *= starts[s+1] - starts[s]
	return s, true
}

// residuals is what the coder keeps of a channel's residuals: sum is 16
// times their mean, near enough, which the next is coded by, and k the
// bits of it.
type residuals struct {
	k   uint
	sum uint32
}

var newResiduals = residuals{k: 10, sum: 16 << 10}

// residual decodes the next residual of the channel s is of, as 3.98 codes
// them when old is set, else as 3.99 does, and reports whether the frame
// is sound so far.
func (c *rangeCoder) residual(s *residuals, old bool) (int32, bool) {
	var v uint64
	var ok bool
	if old {
		v, ok = c.byBits(s)
	} else {
		v, ok = c.byPivot(s)
	}
	if !ok {
		return 0, false
	}
	s.sum += uint32((v+1)/2) - (s.sum+16)>>5
	if old {
		switch {
		case s.k > 0 && s.sum < 16<<s.k:
			s.k--
		case s.k < 27 && s.sum >= 32<<s.k:
			s.k++
		}
	}
	// Odd numbers are the positive residuals.
	if v&1 != 0 {
		return int32(v>>1) + 1, true
	}
	return -int32(v >> 1), true
}

// byPivot decodes a residual as 3.99 codes it: how many times a pivot,
// their mean, it holds, and what is left.
func (c *rangeCoder) byPivot(s *residuals) (uint64, bool) {
	pivot := max(s.sum/32, 1)
	times, ok := c.symbol(&starts399)
	for ok && times == symbols-1 {
		// More than 62 times: 32 bits tell how many, and 1 that the pivot
		// is another, as 32 bits don't hold it.
		times = c.bits(16)<<16 | c.bits(16)&0xFFFF
		if times != 1 {
			break
		}
		if c.src.over() {
			return 0, false
		}
		pivot = 1 << 15
		times, ok = c.symbol(&starts399)
	}
	if !ok {
		return 0, false
	}
	var rest uint32
	if pivot < 1<<16 {
		rest = c.of(pivot)
	} else {
		// The coder's range holds 16 bits: the rest comes in two parts.
		part := uint32(1)
		for pivot/part >= 1<<16 {
			part <<= 1
		}
		rest = c.of(pivot/part+1) * part
		rest += c.of(part)
	}
	return uint64(times)*uint64(pivot) + uint64(rest), true
}

// byBits decodes a residual as 3.98 codes it: its bits above k-1, and then
// those.
func (c *rangeCoder) byBits(s *residuals) (uint64, bool) {
	high, ok := c.symbol(&starts398)
	if !ok {
		return 0, false
	}
	k := max(s.k, 1) - 1
	if high == symbols-1 {
		// Its bits are told instead.
		high, k = 0, uint(c.bits(5))
		if k > 31 {
			return 0, false
		}
	}
	var v uint64
	if k <= 16 {
		v = uint64(c.bits(k))
	} else {
		v = uint64(c.bits(16))
		v |= uint64(c.bits(k-16)) << 16
	}
	return v + uint64(high)<<k, true
}
