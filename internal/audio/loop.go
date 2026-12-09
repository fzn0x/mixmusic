package audio

// A deck's loop (#653): a loop mix has a deck play whole bars of its track
// over and over, the track ending's until the mix lets it go, the next
// one's a number of times before it plays on. The deck's decoder plays
// it: as it decodes the loop's frames, it keeps them, and the seamFrames
// after them, and once it has them it writes the loop's passes into the
// ring, one after the other, before the frames past the loop, which it
// held meanwhile. The audio thread plays the passes as it plays any
// frames, through the stretch and the tape, at no cost of its own, and
// the deck's frames past the loop's first pass count its own, not its
// track's, which heard maps back. Each pass after the first starts as the
// frames past the loop's end would go on, crossfading into those of its
// start over seamFrames, so that the seam has no click: its end is the
// track's own, so that the frames past the loop go on from the last pass
// as they would from the first.

import (
	"math"
	"sync/atomic"
)

const (
	// seamFrames is how long each pass of a loop after the first
	// crossfades from the frames past the loop's end into its own, 10 ms.
	seamFrames = Rate / 100
	// putFrames is the most frames the decoder writes before it looks
	// again for a loop asked meanwhile: a decoder holds a packet's frames
	// at most, but a file's may hold many.
	putFrames = 1024
)

// deckLoop is a loop of a deck's track: from frame start, of length
// frames, played passes times in all, the first as the track has it, or
// until let go when passes is 0.
type deckLoop struct {
	start, length, passes int64
	// gen is the seek of the deck the loop is of: a later one lets it go.
	gen int64
	// failed is set once the decoder can't play the loop, as it had
	// decoded past its start when asked, or the track ended in it: the
	// deck plays its track as it is.
	failed atomic.Bool
	// free has the decoder let the loop go: the pass under way is its
	// last.
	free atomic.Bool
	// taken is set once the decoder took the loop, before any frame of it:
	// only then do the deck's frames count as the loop's.
	taken atomic.Bool
	// end is the deck's frame the passes end at, once known, else -1:
	// from there, the frames are of the track past the loop.
	end atomic.Int64
}

// newDeckLoop returns a loop of the track from start, of length, played
// passes times, or until let go when passes is 0.
func newDeckLoop(start, length int64, passes int) *deckLoop {
	l := &deckLoop{start: start, length: max(length, 2*seamFrames), passes: int64(max(passes, 0))}
	l.end.Store(-1)
	if l.passes > 0 {
		l.end.Store(l.start + l.passes*l.length)
	}
	return l
}

// track returns the frame of the track that the deck's frame v plays: v
// itself before the loop's first pass ends, its frame in the loop
// through the passes, and the frame past the loop after them.
func (l *deckLoop) track(v int64) int64 {
	if l == nil || l.failed.Load() || v < l.start+l.length {
		return v
	}
	if end := l.end.Load(); end >= 0 && v >= end {
		return v - (end - l.start - l.length)
	}
	return l.start + (v-l.start)%l.length
}

// deckFrame returns the deck's frame that plays the track's frame t past
// the loop, or t before it: far off while the loop plays until let go.
func (l *deckLoop) deckFrame(t int64) int64 {
	if l == nil || l.failed.Load() || t < l.start+l.length {
		return t
	}
	end := l.end.Load()
	if end < 0 {
		return math.MaxInt64 / 4
	}
	return t + end - l.start - l.length
}

// loopAt has the deck loop l of its track from now on, as the track
// ending of a loop mix does: it fails at once when the ring was given
// frames past its start already, and the decoder fails it when it
// decodes past its start before it takes it. Its caller holds the
// engine's mu.
func (d *deck) loopAt(l *deckLoop) {
	d.mu.Lock()
	l.gen = d.gen
	if r := d.ring.Load(); d.seekTo < 0 && (r.start+r.write.Load() > l.start || r.drops.Load() != nil) {
		l.failed.Store(true)
	}
	d.mu.Unlock()
	d.loop.Store(l)
}

// heardLoop returns the deck's loop, if it plays one: one its decoder
// took, and didn't fail.
func (d *deck) heardLoop() *deckLoop {
	l := d.loop.Load()
	if l == nil || !l.taken.Load() || l.failed.Load() {
		return nil
	}
	return l
}

// loopWriter is what the deck's decoder keeps of the loop it plays: the
// loop's frames and the seamFrames past them, as it decodes them, and the
// frames past those it holds until it wrote the passes. It belongs to the
// decoder's goroutine.
type loopWriter struct {
	l *deckLoop
	// gen is the deck's seek the decoding is of.
	gen int64
	// at is the frame of the track the next frame decoded is of.
	at int64
	// buf holds the loop's frames and the seam's, have of them so far,
	// and head the start of a pass after the first, crossfaded.
	buf, head []float32
	have      int64
	seam      int64
	// after holds the frames decoded past the loop's end.
	after []float32
	done  bool
}

// take has the writer write l, from the frame the ring r is to be given
// next: the loop fails when that is past its start, or when silence was
// passed over before (silence.go), as its frames wouldn't count the track's.
func (w *loopWriter) take(l *deckLoop, r *ring) {
	*w = loopWriter{l: l}
	if l == nil {
		return
	}
	w.at = r.start + r.write.Load()
	if w.at > l.start || r.drops.Load() != nil {
		l.failed.Store(true)
		w.done = true
		return
	}
	w.seam = min(seamFrames, l.length/2)
	w.buf = make([]float32, int64(r.channels)*(l.length+w.seam))
	l.taken.Store(true)
}

// put writes the frames of pcm, decoded at the deck's seek gen, into r, as
// the deck's loop has it: those of the loop's first pass at once, kept,
// and once the loop and its seam are kept, the other passes, then those
// held past it. It writes putFrames at a time, looking for a loop asked
// before each, so that one asked while it waits for room is taken, or
// fails, with the next. wait waits for room in r, as writeFrom's does:
// put stops when it returns false, for a seek or the deck's end, which a
// new ring follows.
func (d *deck) put(w *loopWriter, r *ring, gen int64, pcm []float32, wait func(<-chan struct{}) bool) {
	ch := r.channels
	for len(pcm) > 0 {
		k := ch * min(len(pcm)/ch, putFrames)
		if !d.putSome(w, r, gen, pcm[:k], wait) {
			return
		}
		pcm = pcm[k:]
	}
}

// putSome is put of a few frames, and reports whether it wrote them all.
func (d *deck) putSome(w *loopWriter, r *ring, gen int64, pcm []float32, wait func(<-chan struct{}) bool) bool {
	l := d.loop.Load()
	if l != nil && l.gen != gen {
		l = nil
	}
	if l != w.l {
		// Another loop of the same seek: what the last one held goes on.
		if w.gen == gen && len(w.after) > 0 && !w.done {
			r.writeFrom(w.after, wait)
		}
		w.take(l, r)
		w.gen = gen
	}
	if w.l == nil || w.done {
		return r.writeFrom(pcm, wait) == len(pcm)/r.channels
	}
	ch := int64(r.channels)
	n := int64(len(pcm)) / ch
	loopEnd := w.l.start + w.l.length
	// The loop's frames and the seam's, kept.
	if from, to := max(w.at, w.l.start), min(w.at+n, loopEnd+w.seam); to > from {
		copy(w.buf[ch*(from-w.l.start):], pcm[ch*(from-w.at):ch*(to-w.at)])
		w.have = max(w.have, to-w.l.start)
	}
	k := min(max(loopEnd-w.at, 0), n)
	w.at += n
	if k > 0 && r.writeFrom(pcm[:ch*k], wait) < int(k) {
		return false
	}
	if k < n {
		w.after = append(w.after, pcm[ch*k:]...)
	}
	if w.have == w.l.length+w.seam {
		return w.passes(r, wait)
	}
	return true
}

// passes writes the loop's passes after the first into r, until they're
// all written or the loop is let go, and then the frames held past it,
// and reports whether it wrote them all.
func (w *loopWriter) passes(r *ring, wait func(<-chan struct{}) bool) bool {
	l := w.l
	ch := int64(r.channels)
	w.head = make([]float32, ch*w.seam)
	for i := range w.seam {
		// A raised cosine, from the frames past the loop to its own.
		g := float32(0.5 - 0.5*math.Cos(math.Pi*(float64(i)+0.5)/float64(w.seam)))
		for c := range ch {
			j := ch*i + c
			w.head[j] = (1-g)*w.buf[ch*l.length+j] + g*w.buf[j]
		}
	}
	written := int64(1)
	for l.passes == 0 || written < l.passes {
		if l.free.Load() {
			break
		}
		if r.writeFrom(w.head, wait) < int(w.seam) || r.writeFrom(w.buf[ch*w.seam:ch*l.length], wait) < int(l.length-w.seam) {
			return false
		}
		written++
	}
	// The passes end here: before any frame past them, so that the
	// audio thread maps those to the track's.
	l.end.Store(l.start + written*l.length)
	w.done = true
	w.buf, w.head = nil, nil
	after := w.after
	w.after = nil
	return r.writeFrom(after, wait) == len(after)/int(ch)
}

// loopEnded takes in that the track ended, decoded at the deck's seek
// gen, into r: a loop of that seek the decoder didn't take fails, as does
// one whose seam the track ended before, whose frames held go on, and the
// track plays as it is.
func (d *deck) loopEnded(w *loopWriter, r *ring, gen int64, wait func(<-chan struct{}) bool) {
	if l := d.loop.Load(); l != nil && l.gen == gen && l != w.l {
		l.failed.Store(true)
	}
	w.ended(r, wait)
}

// ended has the writer give r the frames it held, as the track ended
// before the loop's seam: the loop fails, and the track plays as it is.
func (w *loopWriter) ended(r *ring, wait func(<-chan struct{}) bool) {
	if w.l == nil || w.done {
		return
	}
	w.l.failed.Store(true)
	w.done = true
	r.writeFrom(w.after, wait)
	w.after = nil
}
