package audio

// The engine's rate (#657): the engine plays at the rate of its output.
// An output asked for Rate plays it, as every output does while exact
// playback is off. While on, the engine asks its output for the rate of
// the track the active deck plays, which an output that has its device to
// itself plays where the device takes it, else at a rate it tells. Each
// deck decodes its track at the rate its tuning gives it: the engine's,
// or, for a track of another rate while exact, the track's own, held
// silent until the output opens again for it. The stages that follow the
// decks follow the engine's rate: the smoothers, the equalizer and the
// filters, the compressor and the limiter, the echo and the reverb, the
// orbit, the speed's stretch and the tape of a mood; the analyser and the
// ring of what played last take what plays converted to Rate, so that
// their bands and their samples are as ever for those who read them.

import (
	"sync/atomic"
	"time"
)

// tuning is what the decks decode their tracks for: whether the engine
// plays exactly, the rate it asked its output for, 0 while none plays,
// and the rate it plays at.
type tuning struct {
	exact        bool
	asked, plays int
}

// atRate is the tuning of an engine that plays at Rate.
var atRate = tuning{asked: Rate, plays: Rate}

// tuned returns the tuning p holds: atRate for none.
func tuned(p *atomic.Pointer[tuning]) tuning {
	if p == nil {
		return atRate
	}
	if t := p.Load(); t != nil {
		return *t
	}
	return atRate
}

// rateFor is the rate a deck decodes a track of native, its own rate, at:
// the engine's, but, while exact, a track's own rate when the output was
// asked for another, for which the output opens again (refits).
func (t tuning) rateFor(native int) int {
	if !t.exact {
		return Rate
	}
	if native <= 0 || native == t.asked {
		return t.plays
	}
	return native
}

// setRate has the engine play at rate from now on: the stages that follow
// the decks, and the ramps under way, as long in time at it. Its caller
// holds mu, and retunes the decks after.
func (e *Engine) setRate(rate int) {
	if rate <= 0 || rate == e.rate {
		return
	}
	was := e.rate
	e.rate = rate
	e.eq.rated(rate)
	e.echo.rated(rate)
	e.verb.rated(rate)
	e.sound.rated(rate)
	e.corr.rated(rate)
	e.comp.rated(rate)
	e.limit.rated(rate)
	e.master.at(rate)
	e.mood.orbit.rated(was, rate)
	e.away.phase.rated(was, rate)
	for i := range e.levels {
		e.levels[i].rated(was, rate)
	}
	for _, d := range e.decks {
		if d != nil {
			d.rated(was, rate)
		}
	}
	e.an.rated(rate)
	e.heard.rated(rate)
	e.pending = nil
}

// retune tells the decks the engine's tuning, as it starts an output or
// hears what one plays: each that read its headers and decodes its track
// at another rate than the tuning gives it decodes it again at that one,
// from where it plays. Its caller holds mu.
func (e *Engine) retune() {
	t := tuning{exact: e.exact, asked: e.outRate, plays: e.rate}
	e.tune.Store(&t)
	for _, d := range e.decks {
		if d == nil {
			continue
		}
		if f := d.known.Load(); f != nil {
			r := d.ring.Load()
			d.retune(t.rateFor(f.SampleRate), r.time(d.heard()))
		}
	}
}

// rated has the deck play on at the engine's new rate, from was: its trim
// glides as long, and its stretch has room for its windows. Its caller
// holds the engine's mu.
func (d *deck) rated(was, rate int) {
	d.trim.at(rate)
	d.gain.rated(was, rate)
	d.stretch.sized(rate)
}

// retune has the deck decode its track at rate from at on, unless it does
// already: a seek there, whose ring is of rate, which keeps the deck's
// loop and leaves it fresh. A live stream plays on from where it is.
func (d *deck) retune(rate int, at time.Duration) {
	d.mu.Lock()
	if !d.ready || d.hz == rate {
		d.mu.Unlock()
		return
	}
	d.hz = rate
	d.replan()
	d.seekTo = max(0, at)
	d.ring.Store(newRingAt(framesAt(d.seekTo, int64(rate)), d.channels, rate))
	d.gen++
	// The part it repeats is of frames of the new rate.
	if span := d.ab.Load(); span != nil {
		loop := d.abLoop(span)
		if loop != nil {
			loop.gen = d.gen
		}
		d.loop.Store(loop)
	}
	d.mu.Unlock()
	d.wake()
}

// fits reports whether the deck plays as the engine does now: its ring is
// at the engine's rate, and, while exact, its track is of the rate and,
// on a device the output has to itself, the bits the output was asked
// for. One that doesn't is held silent, where it is, until the output
// opens again for it or it decodes at the engine's rate. Its caller holds
// mu.
func (e *Engine) fits(d *deck, r *ring) bool {
	return r.rate == e.rate && !e.misfit(d)
}

// misfit reports whether the track of d wants an output other than the
// one that plays, while exact: one of its rate, as its file tells it, and
// of its bits, on a device the output has to itself. Its caller holds
// mu.
func (e *Engine) misfit(d *deck) bool {
	if !e.exact || e.out == nil || d == nil {
		return false
	}
	f := d.known.Load()
	if f == nil {
		return false
	}
	return f.SampleRate > 0 && f.SampleRate != e.outRate || e.played.Exclusive && bitsOf(*f) != e.outBits
}

// rated has the orbit play at rate, from was: its fade as long, and its
// ears' delays from silence.
func (o *orbit) rated(was, rate int) {
	o.rate = rate
	o.mix.rated(was, rate)
	o.rested = true
}

// drainMost is the longest an output that stops for another plays what it
// holds for.
const drainMost = 500 * time.Millisecond

// drain has the output out play what it holds before it stops, rendering
// silence meanwhile: an output that opens again for another track, or
// another rate, doesn't cut the end of what played. Its caller holds
// outMu.
func (e *Engine) drain(out Output) {
	e.mu.Lock()
	e.draining = true
	e.mu.Unlock()
	if d := min(out.Delay(), drainMost); d > 0 {
		time.Sleep(d)
	}
	out.Stop()
	e.mu.Lock()
	e.draining = false
	e.mu.Unlock()
}
