package usbaudio

// Feedback reads what the feedback endpoint of an asynchronous DAC sends:
// how many frames it takes a (micro)frame, as it plays at its own clock,
// which Packets.Follow then sends.
//
// USB 2.0 (5.12.4.2) has the value in 10.14 fixed point in three bytes
// at full speed, frames a frame, and in 16.16 in four at high speed,
// frames a microframe. Devices don't all follow it: some send 10.14 at
// high speed, or count frames a frame there. So Read shifts the first
// value it gets by the bits that bring it near the stream's nominal rate,
// and keeps that shift for the values after it, as hosts have done since
// such devices shipped.
type Feedback struct {
	nominal uint32
	shift   int
	found   bool
}

// NewFeedback returns the reader of the feedback of a stream at rate, in
// Hz, at speed.
func NewFeedback(rate int, speed Speed) *Feedback {
	return &Feedback{nominal: Nominal(rate, speed)}
}

// maxShift is the most bits Read shifts a value by, either way: from
// 10.14 frames a microframe (2) to 16.16 frames a frame at high speed
// (-3), with a bit to spare.
const maxShift = 4

// Read returns the rate the feedback packet b asks for, in 16.16 frames a
// (micro)frame, as Packets.Follow takes it. b's value is its three bytes,
// or the low 28 bits of its four: a 16.16 value needs no more. Shifted, it
// must be within an eighth below the nominal rate and a half above, a
// window that a value shifted by one bit more or less never falls in
// too, so that one shift brings it there at most. The shift of the first
// value found so is kept, and found again after a value it doesn't bring
// there. A packet of fewer than three bytes, a value of 0, and one no
// shift brings there tell nothing: false.
func (f *Feedback) Read(b []byte) (uint32, bool) {
	var v uint64
	switch {
	case len(b) == 3:
		v = uint64(le24(b))
	case len(b) >= 4:
		v = uint64(le32(b) & 0x0fffffff)
	}
	if v == 0 {
		return 0, false
	}
	if f.found {
		if q, ok := f.near(v, f.shift); ok {
			return q, true
		}
		f.found = false
		return 0, false
	}
	for s := -maxShift; s <= maxShift; s++ {
		if q, ok := f.near(v, s); ok {
			f.shift, f.found = s, true
			return q, true
		}
	}
	return 0, false
}

// near returns v shifted left by s bits, right for a negative s, and
// whether that is within the window of the nominal rate.
func (f *Feedback) near(v uint64, s int) (uint32, bool) {
	if s >= 0 {
		v <<= s
	} else {
		v >>= -s
	}
	n := uint64(f.nominal)
	return uint32(v), v >= n-n/8 && v <= n+n/2 && n > 0
}
