package output

// The buffers of a stream on an ASIO driver (#928), apart from the
// system's calls: the size a stream asks a driver for, and the ring that
// passes the driver the samples the stream packed.

import (
	"sync/atomic"
	"time"
)

// asioBufferLeast is the least a buffer of an ASIO driver a stream asks
// for lasts, where the driver takes one so long: the driver calls a
// stream's callback, in Go, once a buffer, and a buffer of 10 ms leaves
// room for the scheduler to run it.
const asioBufferLeast = 10 * time.Millisecond

// asioBufferFrames returns the size of buffer, in frames, a stream asks an
// ASIO driver for at rate, from the sizes it takes, from least to most in
// steps of granularity, or doubling for -1, and the one it prefers, which
// its own settings may set: the preferred one where it lasts
// asioBufferLeast or more, else the smallest it takes that does, else its
// largest.
func asioBufferFrames(least, most, preferred, granularity, rate int) int {
	if least <= 0 {
		least = 1
	}
	most = max(most, least)
	preferred = min(max(preferred, least), most)
	want := int(int64(rate) * int64(asioBufferLeast) / int64(time.Second))
	if preferred >= want {
		return preferred
	}
	switch {
	case granularity == -1:
		n := least
		for ; n < want && n*2 <= most; n *= 2 {
		}
		return max(n, preferred)
	case granularity > 0:
		n := least + (max(want-least, 0)+granularity-1)/granularity*granularity
		for n > most {
			n -= granularity
		}
		return max(n, preferred)
	}
	return preferred
}

// asioBlocks returns how many blocks of frames the ring of a stream at
// rate holds: those of bufferDuration, as WASAPI's buffer does, and 2 at
// least.
func asioBlocks(frames, rate int) int {
	want := int64(rate) * int64(bufferDuration) / int64(time.Second)
	return max(2, int((want+int64(frames)-1)/int64(frames)))
}

// blockRing passes the blocks of samples a stream packs, its only writer,
// to the driver's buffer switches, its only reader, without locks: the
// counters say what each may touch.
type blockRing struct {
	blocks      [][]byte
	read, write atomic.Uint64
}

// newBlockRing returns a ring of n blocks of size bytes.
func newBlockRing(n, size int) *blockRing {
	r := &blockRing{blocks: make([][]byte, n)}
	for i := range r.blocks {
		r.blocks[i] = make([]byte, size)
	}
	return r
}

// queued returns how many blocks the ring holds.
func (r *blockRing) queued() int { return int(r.write.Load() - r.read.Load()) }

// next returns the block the writer packs next, nil while the ring is
// full.
func (r *blockRing) next() []byte {
	w := r.write.Load()
	if w-r.read.Load() >= uint64(len(r.blocks)) {
		return nil
	}
	return r.blocks[w%uint64(len(r.blocks))]
}

// push hands the reader the block of next.
func (r *blockRing) push() { r.write.Add(1) }

// front returns the block the reader plays next, nil while the ring is
// empty.
func (r *blockRing) front() []byte {
	n := r.read.Load()
	if n == r.write.Load() {
		return nil
	}
	return r.blocks[n%uint64(len(r.blocks))]
}

// pop gives the writer back the block of front.
func (r *blockRing) pop() { r.read.Add(1) }
