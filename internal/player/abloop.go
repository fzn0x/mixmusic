package player

// The A-B loop (#921): the user marks where a part of the current track
// starts (A) and ends (B), and the engine plays it over and over until it
// is cleared (audio.Engine.SetLoop). The player keeps the marks in
// State.Loop, which the seek bars shade, and clears them as the loop ends:
// a seek out of the part, Next, Previous, or another track, a wait for the
// network, or Clear loop.
// The current track that loads again where it was, in 5.1 or another quality
// or as its stream broke off, repeats the part on (loopOn).
//
// The track never reaches its end while it loops, so what waits for the
// end waits: gapless joins, Crossfade and Automix aren't planned, and the
// sleep timer's last-seconds fade doesn't start. The loop isn't a new
// play: the play counted once the track passed its half counts as before,
// by the track's position, and neither it nor its scrobble is repeated.
// The time the loop sounds adds to the time heard, as any playing does.
// Speed applies inside the part.

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/locales"
)

// Loop is the part of the current track that is marked for a loop: from
// A to B. Until B is marked, To is 0 and nothing repeats.
type Loop struct {
	From, To time.Duration
}

// Active reports whether l repeats a part: B is marked after A.
func (l *Loop) Active() bool { return l != nil && l.To > l.From }

// Looper is a Stream that repeats a part of the track it plays, as the
// engine does (audio.Engine.SetLoop): without, as a cast device, the track
// can't loop. SetLoop plays the part from from, and reports whether it
// can; ClearLoop has the track play on from where it is.
type Looper interface {
	SetLoop(from, to time.Duration) bool
	ClearLoop()
}

// LoopBlock tells why the current track can't loop, or LoopAllowed.
type LoopBlock int

const (
	// LoopAllowed: the track loops.
	LoopAllowed LoopBlock = iota
	// LoopNoTrack: nothing plays yet, or the track still loads.
	LoopNoTrack
	// LoopLive: a live stream has no part to mark.
	LoopLive
	// LoopOnDevice: the track's sound doesn't go through MixMusic's
	// engine: a Spotify device plays it itself, as does a cast device.
	LoopOnDevice
)

// LoopBlock tells whether the current track can loop, and if not, why.
func (s State) LoopBlock() LoopBlock {
	switch {
	case s.Index < 0 || s.Index >= len(s.Queue):
		return LoopNoTrack
	case s.Live:
		return LoopLive
	case s.Remote:
		return LoopOnDevice
	case s.Source == nil || s.Loading:
		return LoopNoTrack
	case s.Source.Mode != ModeStream:
		return LoopOnDevice
	}
	return LoopAllowed
}

// SetLoopStart marks where the part starts (A) at the position, and plays
// the part from there if its end is marked.
func (p *Player) SetLoopStart() { p.do(func() { p.markLoop(true) }) }

// SetLoopEnd marks where the part ends (B) at the position: with no A, it
// starts at the track's start. The part plays from A at once.
func (p *Player) SetLoopEnd() { p.do(func() { p.markLoop(false) }) }

// SetLoop marks the part from from to to, as a handle of a seek bar
// moves it, and plays it from from.
func (p *Player) SetLoop(from, to time.Duration) {
	p.do(func() { p.loopPart(from, to) })
}

// ClearLoop clears the marks, and has the track play on from where it is.
func (p *Player) ClearLoop() { p.do(p.clearLoop) }

// looper returns the stream that loops the current track, if it can.
func (p *Player) looper() (Looper, bool) {
	l, ok := p.stream.(Looper)
	return l, ok && p.s.LoopBlock() == LoopAllowed && !p.connect.active() && !p.s.Waiting
}

// looping reports whether the current track repeats a part.
func (p *Player) looping() bool { return p.s.Loop.Active() }

// markLoop marks A or B at the position.
func (p *Player) markLoop(start bool) {
	if _, ok := p.looper(); !ok {
		return
	}
	at := max(p.s.Position, 0)
	if p.s.Duration > 0 {
		at = min(at, p.s.Duration)
	}
	l := Loop{}
	if p.s.Loop != nil {
		l = *p.s.Loop
	}
	if start {
		l.From = at
		if l.To-l.From < audio.MinLoop {
			// B can't stay before A: it is marked again.
			l.To = 0
		}
	} else {
		l.To = at
		if l.To-l.From < audio.MinLoop {
			p.notify(Notice{Message: locales.LoopTooShort()})
			return
		}
	}
	if !start || l.To > 0 {
		p.loopPart(l.From, l.To)
		return
	}
	// A alone is a mark: nothing repeats yet.
	p.s.Loop = &l
	p.emit(StateChange)
}

// loopPart has the engine play the part from from to to over and over.
func (p *Player) loopPart(from, to time.Duration) {
	lp, ok := p.looper()
	if !ok {
		return
	}
	from = max(from, 0)
	if p.s.Duration > 0 {
		to = min(to, p.s.Duration)
	}
	if to-from < audio.MinLoop {
		p.notify(Notice{Message: locales.LoopTooShort()})
		return
	}
	if !lp.SetLoop(from, to) {
		p.clearLoop()
		return
	}
	p.s.Loop = &Loop{From: from, To: to}
	// The engine moved to A, as a seek does.
	p.endWait()
	p.s.Position = from
	p.atEnd = false
	p.retry.from = from
	p.mixSought()
	p.emit(Progress)
	p.emit(StateChange)
}

// loopOn has cue, which loads audio of the current track where it was, repeat
// the part marked. Where the stream can't, as on a cast device, the marks go.
func (p *Player) loopOn(cue *audio.Cue) {
	if _, ok := p.stream.(Looper); !ok || p.s.Live {
		p.clearLoop()
	} else if l := p.s.Loop; l.Active() {
		cue.LoopFrom, cue.LoopTo = l.From, l.To
	}
}

// clearLoop clears the marks. A track that repeats a part plays on from
// where it is.
func (p *Player) clearLoop() {
	l := p.s.Loop
	if l == nil {
		return
	}
	p.s.Loop = nil
	if l.Active() {
		if lp, ok := p.stream.(Looper); ok {
			lp.ClearLoop()
		}
	}
	p.emit(StateChange)
}

// seekLeavesLoop clears the loop when a seek to t is out of its part.
func (p *Player) seekLeavesLoop(t time.Duration) {
	if l := p.s.Loop; l.Active() && (t < l.From || t >= l.To) {
		p.clearLoop()
	}
}
