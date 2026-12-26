package audio

// The A-B loop (#921): the engine plays a part of the track that plays,
// from A to B, over and over until it is cleared. SetLoop seeks the deck
// to A and gives it the loop of loop.go, which its decoder plays: it
// keeps the part's frames, and the seamFrames past them, as it decodes
// them, and writes each pass after the first into the ring with a short
// crossfade at its start, so that the jump from B to A lands on A's
// sample, on the audio thread, with no gap and no click, whatever the
// player's progress says. A part longer than MaxLoop, which would keep
// too much of the track, and one the decoder can't loop, as a track that
// ends within the seam after B, are played as parts are passed over
// (skip.go) instead: the deck holds still as it reaches B, and the
// engine's loop seeks it to A, which costs a gap each pass. A seek into
// the part, or a track loaded inside it (Cue.LoopFrom), has the next jump
// from B do so, and the passes after it go on as above.

import (
	"sync/atomic"
	"time"
)

const (
	// MinLoop is the shortest part SetLoop repeats: the loop's seam
	// crossfade, twice, so a part shorter than a quantum still plays.
	MinLoop = 2 * seamFrames * time.Second / Rate
	// MaxLoop is the longest part the decoder loops itself, which it keeps
	// whole in memory, about 70 MB of a stereo track's: a longer one is
	// repeated by seeking.
	MaxLoop = 3 * time.Minute
)

// maxLoop is MaxLoop, which tests shorten.
var maxLoop = MaxLoop

// abSpan is the part a deck repeats, from time from to time to: whole
// durations, as the deck's frames change with its rate.
type abSpan struct{ from, to time.Duration }

// abLoop returns the loop of the deck's decoder that plays span, or nil
// when it is too long to keep (MaxLoop). Its caller holds mu, or the deck
// isn't played yet.
func (d *deck) abLoop(span *abSpan) *deckLoop {
	if span.to-span.from > maxLoop {
		return nil
	}
	rate := int64(d.hz)
	return newDeckLoop(framesAt(span.from, rate), framesAt(span.to-span.from, rate), 0)
}

// reachedLoopEnd reports whether the deck, which repeats a part by seeking
// rather than by its decoder's loop, played up to the part's end. On the
// audio thread.
func (d *deck) reachedLoopEnd() bool {
	span := d.ab.Load()
	if span == nil || d.heardLoop() != nil {
		return false
	}
	r := d.ring.Load()
	return d.heard() >= r.span(span.to)
}

// loopBack seeks the deck to the start of the part it repeats, from its
// end, as its decoder couldn't loop it, or it was sought into it: the new
// seek tries the decoder's loop again. On the engine's loop.
func (d *deck) loopBack() {
	span := d.ab.Load()
	if span == nil {
		d.back.Store(false)
		return
	}
	d.mu.Lock()
	loop := d.abLoop(span)
	d.mu.Unlock()
	d.seekWith(span.from, loop)
}

// endsInLoop reports whether the deck's track ended while it repeats a
// part: the part reaches its end, which it plays again from the start.
func (d *deck) endsInLoop() bool {
	if d.ab.Load() == nil || d.live.Load() || d.failure() != nil {
		return false
	}
	r := d.ring.Load()
	return r.done.Load() && r.readable() == 0 && !d.pending(r)
}

// SetLoop has the active deck play the part of its track from from to to
// over and over, from from: a part shorter than MinLoop, or of a live
// stream, which can't seek, isn't played, and SetLoop reports so. It ends
// a crossfade under way, the track fading out gone, and calls off one
// that waits for its frame, as Seek does. Another seek into the part
// plays on from there; one out of it, or Unload, Load or Crossfade, leaves
// the part unless the player calls ClearLoop first.
func (e *Engine) SetLoop(from, to time.Duration) bool {
	from = max(from, 0)
	if to-from < MinLoop {
		return false
	}
	e.mu.Lock()
	d := e.decks[e.active]
	if d == nil || d.live.Load() {
		e.mu.Unlock()
		return false
	}
	// A track's end the part reaches is the part's: it is cut there.
	if total, ready := d.info(); ready && total > 0 {
		to = min(to, total)
		if to-from < MinLoop {
			e.mu.Unlock()
			return false
		}
	}
	stale := e.beforeSeek()
	span := &abSpan{from: from, to: to}
	d.ab.Store(span)
	d.mu.Lock()
	loop := d.abLoop(span)
	d.mu.Unlock()
	e.mu.Unlock()
	closeDecks([]*deck{stale})
	d.seekWith(from, loop)
	e.lastTime.Store(int64(from))
	e.wake()
	return true
}

// ClearLoop has the active deck play its track on from where it is, past
// the part's end: the passes it had ahead are dropped, which costs a short
// gap, as a seek does. It does nothing for a deck that repeats no part.
func (e *Engine) ClearLoop() {
	e.mu.Lock()
	d := e.decks[e.active]
	if d == nil || d.ab.Swap(nil) == nil {
		e.mu.Unlock()
		return
	}
	// What is heard now, as the position tells it.
	at := d.ring.Load().time(d.heard())
	looped := d.loop.Load() != nil
	e.mu.Unlock()
	d.back.Store(false)
	if l := d.loop.Load(); l != nil {
		l.free.Store(true)
	}
	if looped {
		d.seek(at)
	}
	e.wake()
}

// Looping returns the part the active deck repeats, and whether it does.
func (e *Engine) Looping() (from, to time.Duration, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if d := e.decks[e.active]; d != nil {
		if span := d.ab.Load(); span != nil {
			return span.from, span.to, true
		}
	}
	return 0, 0, false
}

// abState is what a deck keeps of the part it repeats.
type abState struct {
	// ab is the part, or nil for none. back is set once the audio thread
	// found the deck at the part's end, which it repeats by seeking, until
	// the engine's loop moved it to the part's start.
	ab   atomic.Pointer[abSpan]
	back atomic.Bool
}
