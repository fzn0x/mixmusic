package alac

import "encoding/binary"

// bitReader reads a packet most significant bit first. Reading past the
// end reads zeros and makes over true, which the decoder checks in its
// loops and after what it reads, so that a packet cut short is an error,
// not a panic.
type bitReader struct {
	data []byte
	pos  int // in bits
}

func (r *bitReader) init(data []byte) {
	r.data = data
	r.pos = 0
}

// over reports whether the reader went past the end of its data.
func (r *bitReader) over() bool { return r.pos > 8*len(r.data) }

// peek returns the next 32 bits without reading them, zeros past the end.
func (r *bitReader) peek() uint32 {
	i := r.pos >> 3
	var w uint64
	if i+8 <= len(r.data) {
		w = binary.BigEndian.Uint64(r.data[i:])
	} else {
		for j := i; j < i+8; j++ {
			w <<= 8
			if j >= 0 && j < len(r.data) {
				w |= uint64(r.data[j])
			}
		}
	}
	return uint32(w << (r.pos & 7) >> 32)
}

// read reads n bits, at most 32.
func (r *bitReader) read(n int) uint32 {
	if n == 0 {
		return 0
	}
	v := r.peek() >> (32 - n)
	r.pos += n
	return v
}

// skip skips n bits.
func (r *bitReader) skip(n int) { r.pos += n }

// align skips to the next byte.
func (r *bitReader) align() { r.pos = (r.pos + 7) &^ 7 }
