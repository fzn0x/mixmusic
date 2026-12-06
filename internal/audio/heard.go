package audio

// What the engine played last, for song recognition (#637): a ring of the
// last heardLength of the engine's sound, mixed down to mono, before the
// volume, so that a song muted or played quietly is heard alike. It takes
// 16-bit samples, a little over a megabyte, once something played.

import "time"

// heardLength is how much of what played the ring keeps.
const heardLength = 12 * time.Second

// heardRing is the ring of what the engine played, which the audio thread
// writes, as the engine's mu guards it.
type heardRing struct {
	buf []int16
	// n is the frames written in all.
	n int64
}

// write adds a quantum of the bus, of ch channels interleaved.
func (h *heardRing) write(buf []float32, ch int) {
	if h.buf == nil {
		h.buf = make([]int16, frames(heardLength))
	}
	size := int64(len(h.buf))
	for i := 0; i+ch <= len(buf); i += ch {
		var sum float32
		for _, v := range buf[i : i+ch] {
			sum += v
		}
		v := max(-1, min(1, sum/float32(ch)))
		h.buf[h.n%size] = int16(v * 32767)
		h.n++
	}
}

// since returns the frames written from frame from on, or from the oldest
// the ring keeps, and the frame after the last.
func (h *heardRing) since(from int64) ([]float32, int64) {
	size := int64(len(h.buf))
	from = max(from, h.n-size, 0)
	out := make([]float32, 0, h.n-from)
	for f := from; f < h.n; f++ {
		out = append(out, float32(h.buf[f%size])/32767)
	}
	return out, h.n
}

// Heard returns what the engine played from mark on, mono at Rate, before
// the volume, and the mark to ask from next: from the oldest it keeps, the
// last 12 seconds, for a negative mark.
func (e *Engine) Heard(mark int64) ([]float32, int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mark < 0 {
		mark = 0
	}
	return e.heard.since(mark)
}
