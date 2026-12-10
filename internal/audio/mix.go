package audio

// Crossfades on the beat (#551). A crossfade whose Cue names a frame, At,
// waits for the track that plays to reach it: the track it fades into
// waits on the idle deck, from its Cue's Start, and the audio thread
// starts the fade with the quantum that reaches the frame, a quantum at
// most off it, rather than as the player asks, which hears of the time
// only every tick. The engine's loop tells Mixed as it did. Until the
// track fading in has its audio there, the one that plays goes on at full
// level, as every crossfade holds (followFade).
//
// A Blend shapes the crossfade, a quantum at a time: the track fading in
// may play at another speed through it, its beats on those of the track
// fading out, and glide back to its own speed after; the bass may hand
// over from one track to the other on a beat, each deck with filters of
// its own; or the track fading out may ride a low-pass down while a
// high-pass on the one fading in opens. A seek, or another track, ends a
// blend at once.

import (
	"math"
	"time"
)

// MixEvents are the Events of an engine that hear of a crossfade that
// started where its Cue's At asked: Mixed tells that the track of url
// plays now, fading in. An engine whose Events don't hear of it starts
// such a crossfade at once, as Crossfade does without At.
type MixEvents interface {
	Mixed(url string)
}

// Blend is how a crossfade blends its two tracks, in place of fading them
// evenly.
type Blend struct {
	// Speed is the speed the track fading in plays at through the blend,
	// from MinSpeed to MaxSpeed, at its own pitch, for its beats to fall on
	// those of the track fading out: it glides back to its Cue's Speed
	// over Glide, heard, once the blend ended. 0 keeps its Cue's Speed.
	Speed float64
	Glide time.Duration
	// Swap is how far into the blend, heard, the bass hands over from the
	// track fading out to the one fading in, over SwapFor: until then the
	// track fading in comes up without its bass, from then the one fading
	// out goes without its own. 0 hands nothing over.
	Swap, SwapFor time.Duration
	// Sweep has the track fading out ride a low-pass from 7 kHz down to
	// 300 Hz through the blend, as a high-pass on the one fading in opens
	// from 300 Hz: for tracks whose beats meet only at the blend's start.
	Sweep bool
	// Loops has the blend bridge two tracks far apart in tempo on loops
	// of their bars, at one tempo (loopmix.go), in place of the above: a
	// crossfade at a frame, its Cue's At the start of the loop of the
	// track fading out, and its Start that of the one fading in.
	Loops *Loops
	// Pitch is the pitch the track fading out plays at through the blend,
	// at its tempo, as a ratio of its own: 2^(1/12) a semitone up. 0 and 1
	// keep its own (pitch.go).
	Pitch float64
}

const (
	// bassCut is where a high-pass takes the bass out of a track, and
	// openCut where it lets all of the music through.
	bassCut = 200.0
	openCut = 20.0
	// sweepTop and sweepBottom are the cutoffs a Sweep's low-pass rides
	// from and to.
	sweepTop    = 7000.0
	sweepBottom = 300.0
	// tightSearch is how far the stretch of a track matched to another's
	// beats looks for each window, 7.5 ms either way, so that its beats
	// keep within 10 ms of the other's (stretcher.narrow).
	tightSearch = 360
)

// mixCue is a crossfade waiting for the track that plays to reach frame
// at: to the track of url, on the idle deck, over fade, as blend asks.
type mixCue struct {
	url   string
	at    int64
	fade  time.Duration
	blend *Blend
	// keyed is the reels the track fading out plays on through the blend,
	// at its Pitch: nil for none.
	keyed *reels
}

// blendState is the blend under way: of b, on while it shapes the
// crossfade, pos frames heard of total once the track fading in had its
// audio, its bass handing over from swap frames in, over swapFor.
type blendState struct {
	b                 Blend
	on                bool
	pos, total        int64
	swap, swapFor     int64
	started, finished bool
	// loops is the loop mix under way, of b's Loops (loopmix.go).
	loops loopMix
}

// deckFilter is a deck's own filters in a blend: a low-pass and a
// high-pass, of up to maxChannels channels, each off at 0 Hz, whose
// cutoffs move a quantum at a time, and a low shelf, off at 0 dB, that
// cuts the bass of a loop mix's track fading in. The audio thread's.
type deckFilter struct {
	lowHz, highHz   float64
	low, high       biquad
	setLow, setHigh float64 // the cutoffs low and high are set to
	shelfDB         float64
	shelf           biquad
	setShelf        float64 // the gain shelf is set to
	rate            int     // the rate they're set for
}

// process filters frames of ch channels interleaved, at rate, in place.
func (f *deckFilter) process(buf []float32, ch, rate int) {
	if f.rate != rate {
		f.rate, f.setLow, f.setHigh, f.setShelf = rate, 0, 0, 0
	}
	if f.lowHz > 0 {
		if f.setLow != f.lowHz {
			f.low.set(lowPass, f.lowHz, math.Sqrt2/2, 0, rate)
			f.setLow = f.lowHz
		}
		f.low.process(buf, ch)
	}
	if f.highHz > 0 {
		if f.setHigh != f.highHz {
			f.high.set(highPass, f.highHz, math.Sqrt2/2, 0, rate)
			f.setHigh = f.highHz
		}
		f.high.process(buf, ch)
	}
	if f.shelfDB != 0 {
		if f.setShelf != f.shelfDB {
			f.shelf.set(lowShelf, bassCut, 0, f.shelfDB, rate)
			f.setShelf = f.shelfDB
		}
		f.shelf.process(buf, ch)
	}
}

// on reports whether any of the filters is on.
func (f *deckFilter) on() bool { return f.lowHz > 0 || f.highHz > 0 || f.shelfDB != 0 }

// off turns the filters off, forgetting what they held.
func (f *deckFilter) off() { *f = deckFilter{} }

// speedGlide moves a deck's speed to to, by step a frame, a quantum at a
// time: the audio thread's.
type speedGlide struct {
	to, step float64
	left     int64
}

// stepGlide moves the deck's speed on by a quantum of its glide, if it
// glides, and lets go of the narrow search of its stretch once it's back
// at its own speed. On the audio thread.
func (d *deck) stepGlide() {
	g := &d.glide
	if g.left <= 0 {
		return
	}
	n := min(g.left, quantum)
	g.left -= n
	d.speed += g.step * float64(n)
	if g.left == 0 {
		d.speed = g.to
		d.stretch.narrow = 0
	}
}

// schedule has the crossfade to the track of url, on the idle deck, start
// as the track that plays reaches at, the track that plays then on keyed,
// if not nil. Its caller holds mu.
func (e *Engine) schedule(url string, at, fade time.Duration, blend *Blend, keyed *reels) {
	at64 := framesAt(at, Rate)
	if d := e.decks[e.active]; d != nil {
		at64 = d.ring.Load().span(at)
	}
	e.mix = &mixCue{url: url, at: at64, fade: fade, blend: blend, keyed: keyed}
}

// checkMix starts the crossfade that waits, with the quantum the track
// that plays reaches its frame in, within half a quantum, or as it ends
// before. On the audio thread.
func (e *Engine) checkMix() {
	d := e.decks[e.active]
	if d == nil {
		e.mix = nil
		return
	}
	r := d.ring.Load()
	if d.heard()+int64(float64(quantum/2)*d.rate()) >= e.mix.at || d.played(r) || d.cut.Load() {
		e.startMix()
	}
}

// startMix starts the crossfade that waited: the idle deck becomes the
// active one, fading in once its audio comes, as Crossfade's does. On the
// audio thread.
func (e *Engine) startMix() {
	m := e.mix
	e.mix = nil
	from, to := e.active, 1-e.active
	in := e.decks[to]
	if in == nil || in.url != m.url {
		e.letLoopsGo()
		return
	}
	if out := e.decks[from]; out != nil {
		out.gain.over(out.gain.value, 0) // until the audio comes
	}
	in.gain = ramp{}
	e.levels[to] = ramp{value: 1, target: 1}
	e.fading = true
	e.fadeFor, e.fadeHeld = m.fade, true
	e.active = to
	e.reported.ended, e.reported.failed = nil, nil
	e.blendWith(m.blend, m.keyed)
	e.mixed = m.url
	e.wake()
}

// blendWith shapes the crossfade that starts, into the active deck, as b
// asks: the track fading in at b's speed, without its bass until the
// swap, or under its sweep's high-pass, the one fading out under its
// low-pass, and on keyed, if not nil, at b's pitch; or on loops. With no
// b, or a b that asks for none of that, the two fade evenly (fadeGains).
// Its caller holds mu.
func (e *Engine) blendWith(b *Blend, keyed *reels) {
	e.blend = blendState{}
	in, out := e.decks[e.active], e.decks[1-e.active]
	if in == nil {
		return
	}
	if b == nil {
		b = &Blend{}
	}
	e.blend = blendState{b: *b, on: true}
	if out != nil && keyed != nil {
		out.pitched = keyed
	}
	if b.Loops != nil {
		e.startLoops(in, out)
		return
	}
	in.fx.off()
	in.base, in.glide = in.speed, speedGlide{}
	if b.Speed > 0 && !in.live.Load() {
		in.speed = clampSpeed(b.Speed)
		in.stretch.narrow = tightSearch
	}
	switch {
	case b.Sweep:
		in.fx.highHz = sweepBottom
		if out != nil {
			out.fx.off()
			out.fx.lowHz = sweepTop
		}
	case b.Swap > 0:
		in.fx.highHz = bassCut
	}
}

// startBlend times the blend from now, as the track fading in has its
// audio, over span frames, the fade's or what is left of the track fading
// out. On the audio thread.
func (e *Engine) startBlend(span int64) {
	bl := &e.blend
	bl.started, bl.pos, bl.total = true, 0, max(span, 1)
	rate := int64(e.rate)
	scale := float64(bl.total) / float64(max(framesAt(e.fadeFor, rate), 1))
	bl.swap = int64(float64(framesAt(bl.b.Swap, rate)) * scale)
	bl.swapFor = max(int64(float64(framesAt(bl.b.SwapFor, rate))*scale), quantum)
}

// stepBlend moves the blend on by the n frames the track fading in read
// of a quantum: both tracks' gains glide over the quantum to where the
// blend has them at its end, and their filters' cutoffs move. On the
// audio thread.
func (e *Engine) stepBlend(in, out *deck, n int) {
	bl := &e.blend
	if out == nil || out.faded() {
		e.endBlend(false)
		return
	}
	pos := min(bl.pos+int64(n), bl.total)
	u := float64(pos) / float64(bl.total)
	var gin, gout float64
	switch {
	case bl.b.Swap > 0:
		s := min(float64(bl.swap)/float64(bl.total), 1)
		gin = math.Sin(math.Pi / 2 * min(u/max(s, 1e-9), 1))
		gout = 1.0
		if u > s {
			gout = math.Cos(math.Pi / 2 * min((u-s)/max(1-s, 1e-9), 1))
		}
		// The bass hands over through the swap, the high-passes gliding
		// between openCut and bassCut as the octaves go.
		w := clamp01(float64(pos-bl.swap) / float64(bl.swapFor))
		switch {
		case pos < bl.swap:
			in.fx.highHz, out.fx.highHz = bassCut, 0
		case w < 1:
			in.fx.highHz = bassCut * math.Pow(openCut/bassCut, w)
			out.fx.highHz = openCut * math.Pow(bassCut/openCut, w)
		default:
			in.fx.highHz, out.fx.highHz = 0, bassCut
		}
	case bl.b.Sweep:
		gin, gout = math.Sin(math.Pi/2*u), math.Cos(math.Pi/2*u)
		out.fx.lowHz = sweepTop * math.Pow(sweepBottom/sweepTop, u)
		in.fx.highHz = sweepBottom * math.Pow(openCut/sweepBottom, u)
	default:
		gin, gout = fadeGains(u)
	}
	in.gain.over(gin, quantum)
	out.gain.over(gout, quantum)
	bl.pos = pos
	if pos >= bl.total {
		out.gain.over(0, quantum)
		e.endBlend(false)
	}
}

// endBlend ends the blend: the track fading in plays at full gain, with
// no filter, and glides back to its own speed, or goes back to it at once.
// Its caller holds mu, or is the audio thread.
func (e *Engine) endBlend(atOnce bool) {
	bl := &e.blend
	if !bl.on {
		return
	}
	if bl.loops.on && atOnce {
		e.letLoopsGo()
	}
	bl.on, bl.finished, bl.loops.on = false, true, false
	in := e.decks[e.active]
	if in == nil {
		return
	}
	if !bl.started || atOnce || in.gain.target != 1 {
		in.gain = ramp{value: in.gain.value, target: in.gain.value}
		in.gain.over(1, quantum)
	}
	in.fx.off()
	if in.speed == in.base {
		in.stretch.narrow = 0
		return
	}
	glide := framesAt(bl.b.Glide, int64(e.rate))
	if atOnce || glide <= 0 {
		in.speed, in.glide = in.base, speedGlide{}
		in.stretch.narrow = 0
		return
	}
	in.glide = speedGlide{to: in.base, step: (in.base - in.speed) / float64(glide), left: glide}
}

// endFade ends the crossfade under way at once, as a seek does: the track
// fading out goes, the one fading in plays on at full level, at its own
// speed. It returns the deck that went, for its caller, which holds mu,
// to close.
func (e *Engine) endFade() *deck {
	if !e.fading {
		return nil
	}
	other := 1 - e.active
	stale := e.decks[other]
	e.decks[other] = nil
	e.levels[other] = ramp{}
	e.fading = false
	e.endHold()
	e.endBlend(true)
	if in := e.decks[e.active]; in != nil {
		in.gain = ramp{value: 1, target: 1}
	}
	return stale
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

// plainly has the deck play at speed, at once, with nothing of a blend
// left: no glide, no filter, the stretch's search whole. Its caller holds
// mu.
func (d *deck) plainly(speed float64) {
	d.speed, d.base, d.glide = speed, speed, speedGlide{}
	d.stretch.narrow = 0
	d.fx.off()
}
