package alac

import (
	"fmt"
	"math/bits"
)

// The residuals of a channel are coded with an adaptive Golomb code: each
// value's parameter follows a running mean of the values before it, and a
// run of zeros, as of silence, is coded as its length once the mean falls
// low. These are the constants of Apple's reference coder.
const (
	// qbShift is the fixed point of the mean, and qb its one.
	qbShift = 9
	qb      = 1 << qbShift
	// The mean falls low enough for a run of zeros below qb >> mmulShift.
	mmulShift = 2
	mdenShift = qbShift - mmulShift - 1
	moff      = 1 << (mdenShift - 2)
	bitOff    = 24
	// maxPrefix is the unary prefix of a value coded as it is, in the
	// bits of a sample, and of a run, in 16 bits.
	maxPrefix = 9
	runBits   = 16
	// meanClamp bounds the mean after a large value.
	meanClamp = 0xFFFF
)

// residuals reads n residuals of samples of size bits into out: the
// signed values, the least significant bit of each code its sign. pb is
// the stream's history multiplier, scaled by the channel's factor.
func (d *Decoder) residuals(out []int32, n, size int, pb uint32) error {
	r := &d.r
	mb := uint32(d.cfg.initialHistory)
	kb := uint32(d.cfg.riceLimit)
	wb := uint32(1)<<kb - 1
	zmode := uint32(0)
	for c := 0; c < n; {
		if r.pos >= 8*len(r.data) {
			return fmt.Errorf("%w: residuals past the packet", ErrFormat)
		}
		k := min(uint32(31-bits.LeadingZeros32((mb>>qbShift)+3)), kb)
		v := d.code(uint32(1)<<k-1, k, size)
		// The least significant bit is the sign.
		nd := v + zmode
		del := int32((nd + 1) >> 1)
		if nd&1 != 0 {
			del = -del
		}
		out[c] = del
		c++
		mb = pb*(v+zmode) + mb - (pb*mb)>>qbShift
		if v > meanClamp {
			mb = meanClamp
		}
		zmode = 0
		if mb<<mmulShift < qb && c < n {
			// A run of zeros, and the value after it is coded less one.
			zmode = 1
			k := uint32(bits.LeadingZeros32(mb)) - bitOff + (mb+moff)>>mdenShift
			run := int(d.run((uint32(1)<<k-1)&wb, k))
			if run > n-c {
				return fmt.Errorf("%w: a run of %d zeros past the frame", ErrFormat, run)
			}
			clear(out[c : c+run])
			c += run
			if run >= 65535 {
				zmode = 0
			}
			mb = 0
		}
	}
	if r.over() {
		return fmt.Errorf("%w: residuals past the packet", ErrFormat)
	}
	return nil
}

// code reads a value of the Golomb code of parameter k, whose divisor is
// m, 2^k - 1: a unary prefix, the quotient, then the remainder in k bits,
// one less for a remainder of 0. A prefix of maxPrefix ones escapes a
// value of size bits, as it is.
func (d *Decoder) code(m, k uint32, size int) uint32 {
	r := &d.r
	pre := uint32(bits.LeadingZeros32(^r.peek()))
	if pre >= maxPrefix {
		r.skip(maxPrefix)
		return r.read(size)
	}
	r.skip(int(pre) + 1)
	if k == 1 {
		return pre
	}
	v := r.peek() >> (32 - k)
	if v < 2 {
		r.skip(int(k) - 1)
		return pre * m
	}
	r.skip(int(k))
	return pre*m + v - 1
}

// run reads the length of a run of zeros, coded as code codes a value,
// but escaped to runBits bits.
func (d *Decoder) run(m, k uint32) uint32 {
	r := &d.r
	pre := uint32(bits.LeadingZeros32(^r.peek()))
	if pre >= maxPrefix {
		r.skip(maxPrefix)
		return r.read(runBits)
	}
	r.skip(int(pre) + 1)
	v := r.peek() >> (32 - k)
	if v < 2 {
		r.skip(int(k) - 1)
		return pre * m
	}
	r.skip(int(k))
	return pre*m + v - 1
}
