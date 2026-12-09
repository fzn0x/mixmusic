package audio

import (
	"sync/atomic"
	"time"
)

// ringFrames is the capacity of a ring at Rate, a power of two: 1.37 s,
// which a deck at MaxSpeed plays in 0.46 s. A ring at a higher rate holds
// as long, up to four times the frames, at 192 kHz (ringSize).
const ringFrames = 1 << 16

// ringSize is the capacity of a ring of frames at rate: ringFrames, times
// the power of two at or above rate over Rate, at most 4.
func ringSize(rate int) int64 {
	n := int64(ringFrames)
	for k := Rate; k < rate && n < 4*ringFrames; k *= 2 {
		n *= 2
	}
	return n
}

// ring passes decoded frames from a deck's decoder, its only writer, to the
// audio thread, its only reader, without locks: the counters say what each
// may touch. A deck makes a new ring when it seeks, so that the reader
// drops what the old one held.
type ring struct {
	// channels is the channels of its frames, interleaved: 2, or 6 for
	// 5.1 surround.
	channels int
	// rate is the rate of its frames, which the audio thread plays only
	// while the engine plays at it, and size how many it holds, a power
	// of two.
	rate  int
	size  int64
	buf   []float32    // size frames
	read  atomic.Int64 // the frames read
	write atomic.Int64 // the frames written
	// start is the frame of the track the ring starts at.
	start int64
	// drops are where the writer dropped the frames of silences from the
	// ring (silence.go), in order, and crossing is set while it drops
	// them, as the reader runs dry.
	drops    atomic.Pointer[[]ringDrop]
	crossing atomic.Bool
	// done is set after the last frame: the track's end, or an error.
	done atomic.Bool
	// space wakes the writer when the reader frees some.
	space chan struct{}
}

// newRing returns a ring of frames of channels at Rate, of the track from
// frame start.
func newRing(start int64, channels int) *ring { return newRingAt(start, channels, Rate) }

// newRingAt returns a ring of frames of channels at rate, of the track from
// frame start.
func newRingAt(start int64, channels, rate int) *ring {
	size := ringSize(rate)
	return &ring{channels: channels, rate: rate, size: size, buf: make([]float32, int64(channels)*size), start: start,
		space: make(chan struct{}, 1)}
}

// readable returns the frames the reader may read.
func (r *ring) readable() int64 { return r.write.Load() - r.read.Load() }

// readTo moves up to len(out)/channels frames into out, and returns how
// many.
func (r *ring) readTo(out []float32) int {
	ch := r.channels
	n := int(min(int64(len(out)/ch), r.readable()))
	at := int(r.read.Load() % r.size)
	first := min(n, int(r.size)-at)
	copy(out[:ch*first], r.buf[ch*at:])
	copy(out[ch*first:ch*n], r.buf)
	r.read.Add(int64(n))
	select {
	case r.space <- struct{}{}:
	default:
	}
	return n
}

// skip passes over up to n frames of the ring, as the reader would read
// them, and returns how many: a loop mix's track that enters past its
// loop's start (loopmix.go).
func (r *ring) skip(n int64) int64 {
	n = min(max(n, 0), r.readable())
	if n == 0 {
		return 0
	}
	r.read.Add(n)
	select {
	case r.space <- struct{}{}:
	default:
	}
	return n
}

// writeFrom moves the frames of in into the ring, waiting for space as
// long as wait allows: it returns the frames written, all of them unless
// wait returned false.
func (r *ring) writeFrom(in []float32, wait func(<-chan struct{}) bool) int {
	ch := r.channels
	written := 0
	for written < len(in)/ch {
		free := int(r.size - r.readable())
		if free == 0 {
			if !wait(r.space) {
				return written
			}
			continue
		}
		n := min(free, len(in)/ch-written)
		at := int(r.write.Load() % r.size)
		first := min(n, int(r.size)-at)
		copy(r.buf[ch*at:], in[ch*written:ch*(written+first)])
		copy(r.buf, in[ch*(written+first):ch*(written+n)])
		r.write.Add(int64(n))
		written += n
	}
	return written
}

// position returns the frame of the track the reader is at.
func (r *ring) position() int64 { return r.start + r.read.Load() }

// frames converts a duration to frames at Rate, rounded.
func frames(d time.Duration) int64 { return framesAt(d, Rate) }

// duration converts frames at Rate to a duration.
func duration(n int64) time.Duration { return durationAt(n, Rate) }

// framesAt converts a duration to frames at rate, rounded.
func framesAt(d time.Duration, rate int64) int64 {
	s, ns := int64(d/time.Second), int64(d%time.Second)
	return s*rate + (ns*rate+int64(time.Second)/2)/int64(time.Second)
}

// durationAt converts frames at rate to a duration.
func durationAt(n, rate int64) time.Duration {
	s, f := n/rate, n%rate
	return time.Duration(s)*time.Second + time.Duration(f*int64(time.Second)/rate)
}

// span converts a duration to frames at the ring's rate.
func (r *ring) span(d time.Duration) int64 { return framesAt(d, int64(r.rate)) }

// time converts frames at the ring's rate to a duration.
func (r *ring) time(n int64) time.Duration { return durationAt(n, int64(r.rate)) }
