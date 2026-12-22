package usbaudio

import "math"

// Nominal returns rate, in Hz, as frames a (micro)frame at speed, in
// 16.16 fixed point, rounded: what an asynchronous DAC's feedback tells
// at that rate, as Feedback reads it: 0 for no rate, or one of 2^31 Hz
// or more, and at most what 32 bits hold.
func Nominal(rate int, speed Speed) uint32 {
	if rate <= 0 || int64(rate) > math.MaxInt32 {
		return 0
	}
	per := uint64(speed.frames())
	return uint32(min((uint64(rate)<<16+per/2)/per, math.MaxUint32))
}

// Packets paces the frames of the packets of an isochronous OUT
// endpoint. At first each packet carries the frames of its period at the
// stream's rate, and the fraction of a frame left over is carried to the
// next, exactly: at 44.1 kHz at full speed, nine packets of 44 frames,
// then one of 45. Once Follow gives it the rate an asynchronous DAC's
// feedback asks for, it carries that rate's, in 16.16 fixed point.
type Packets struct {
	// rate is the stream's, in Hz; per the (micro)frames of a second,
	// period those between packets, and most the frames a packet holds.
	rate, per, period, most int
	// left is the fraction of a frame carried at the nominal rate, in
	// 1/per of a frame.
	left int64
	// feedback is the rate Follow gave, in 16.16 frames a (micro)frame,
	// 0 before; phase is the fraction carried at it, in 1/65536 of a
	// frame.
	feedback uint32
	phase    uint64
}

// NewPackets returns the pacing of a stream at rate, in Hz, played on
// the alt setting a at speed.
func NewPackets(rate int, a Alt, speed Speed) *Packets {
	return &Packets{rate: max(rate, 0), per: speed.frames(), period: a.Endpoint.Period(), most: a.Frames(speed)}
}

// Next returns the frames of the next packet, never more than a packet
// holds: a DAC that asks for more gets as many as it holds.
func (p *Packets) Next() int {
	var n int
	if p.feedback == 0 {
		p.left += int64(p.rate) * int64(p.period)
		n = int(p.left / int64(p.per))
		p.left -= int64(n) * int64(p.per)
	} else {
		p.phase += uint64(p.feedback) * uint64(p.period)
		n = int(p.phase >> 16)
		p.phase &= 0xffff
	}
	return min(n, p.most)
}

// Follow makes the packets after it carry rate, which an asynchronous
// DAC's feedback asks for, in 16.16 frames a (micro)frame, as Feedback's
// Read returns it. The fraction carried so far is kept. A rate of 0 is
// none, and changes nothing.
func (p *Packets) Follow(rate uint32) {
	if rate == 0 {
		return
	}
	if p.feedback == 0 {
		p.phase = uint64(p.left<<16) / uint64(p.per)
	}
	p.feedback = rate
}
