package audio

// Loop mixes (#653): a crossfade whose Blend has Loops bridges two tracks
// far apart in tempo. The track fading out loops whole bars of its own
// from its Cue's At, and the one fading in a loop of its own from its
// Cue's Start, each deck's decoder writing its loop's passes (loop.go).
// Both play at one tempo, the blend's, on the one sample clock: a quantum
// at a time, the audio thread counts the blend's beats from the track
// fading out's loop, as it plays them, and sets each deck's speed for its
// beats to go at the tempo, which glides by the beat from the one track's
// to the other's. The track fading in enters on a bar line of the other's
// loop, at the frame of the quantum that reaches it, once its audio is
// there: until then the track fading out loops on, for loopWait at most,
// and falls back to a plain fade after. Once it plays, the track fading
// in is held to the other's beats, within the stretches' narrowed search:
// how far its beats are off the other's, as heard, it makes up for over
// lockTime, playing up to lockMost faster or slower. It enters over
// Enter bars, its bass cut by 18 dB; the tempo glides over Glide; the
// track fading out leaves over Leave, draining through a high-pass that
// rises from 20 Hz to 1.5 kHz, as the cut lifts; and the track fading in
// plays its loop's last passes alone at its own speed, and on from there.
// A pause holds it all, and a seek, another track or Next ends it.

import (
	"math"
	"time"
)

// Loops is how a loop mix bridges two tracks: their loops, and the bars
// of the track fading out's beats the blend spends on each part.
type Loops struct {
	// Out and In are the loops of the track fading out, from its Cue's
	// At, and of the one fading in, from its Cue's Start.
	Out, In Loop
	// Enter is the bars the track fading in enters over, Glide those the
	// tempo glides over from the one track's to the other's, Leave those
	// the track fading out leaves over, and Settle those the one fading in
	// plays on its loop alone, before it plays on from the loop's end.
	Enter, Glide, Leave, Settle int
}

// Loop is a loop of whole bars of a track.
type Loop struct {
	// Bars is the loop's bars, of four beats Beat apart in its track's
	// time.
	Bars int
	Beat time.Duration
	// Per is how many beats of the blend each of the track's counts as: 1,
	// or 0.5 or 2 for a track fading in whose tempo is taken as double or
	// half its own. 0 is 1.
	Per float64
}

const (
	// loopBassCut is how far a loop mix cuts the bass of the track fading
	// in, in dB, until the track fading out leaves.
	loopBassCut = -18.0
	// drainFrom and drainTo are the cutoffs of the high-pass the track
	// fading out drains through as it leaves.
	drainFrom = 20.0
	drainTo   = 1500.0
	// loopSearch is how far the stretch of each track of a loop mix looks
	// for each window, 3 ms either way, so that their beats keep within
	// 10 ms of each other's.
	loopSearch = 144
	// loopReady is the audio the track fading in has ready before it
	// enters.
	loopReady = 500 * time.Millisecond
	// lateBeats is how far past a bar line, in beats of the blend, the
	// track fading in still enters on it, its loop's frames before the
	// beat it enters on passed over: the beat measured of a stretched
	// track wavers by its stretch's search, and its audio may come a
	// moment after the line.
	lateBeats = 0.25
	// loopWait is how long the track fading out loops at most, heard, for
	// the audio of the one fading in, before a plain fade takes over.
	loopWait = 30 * time.Second
	// lockTime is how long, heard, the track fading in takes to make up
	// for how far its beats are off the other's, and lockMost how much
	// faster or slower than the tempo it plays for that at most.
	lockTime = 500 * time.Millisecond
	lockMost = 0.02
)

// loopMix is the loop mix under way: the audio thread's.
type loopMix struct {
	on bool
	// outStart and inStart are where the loops start, in their decks'
	// frames, and outBeat and inBeat the frames of each track a beat of
	// the blend takes.
	outStart, inStart float64
	outBeat, inBeat   float64
	// entered is set once the track fading in entered, on the blend's beat
	// entry, from the start of the loop of the one fading out; enter is
	// the frame of the quantum it enters at, -1 for none, skip the frames
	// of its loop it passes over to enter on the beat, and waited the
	// frames heard it waited.
	entered bool
	entry   float64
	enter   int
	skip    int64
	waited  int64
	// beat is the blend's beat as the quantum starts, and tempo its
	// tempo, in beats a minute heard.
	beat, tempo float64
}

// perOf returns a Loop's Per: 1 for 0.
func perOf(per float64) float64 {
	if per <= 0 || math.IsNaN(per) || math.IsInf(per, 0) {
		return 1
	}
	return per
}

// beatFrames returns the frames of a track at rate a beat of the blend
// takes, of beats beat apart in its time, each per beats of the blend.
func beatFrames(beat time.Duration, per float64, rate int) float64 {
	return float64(beat) * float64(rate) / float64(time.Second) / perOf(per)
}

// loopsOf returns the blend of cue, and the loop of the track it fades
// in: a loop mix that can't start at a frame, which its loops need, is a
// plain crossfade. Its caller holds mu.
func (e *Engine) loopsOf(cue Cue, at bool) (*Blend, *deckLoop) {
	b := cue.Blend
	if b == nil || b.Loops == nil {
		return b, nil
	}
	if !at || b.Loops.In.Bars <= 0 || b.Loops.Out.Bars <= 0 {
		c := *b
		c.Loops = nil
		return &c, nil
	}
	lp, in := b.Loops, b.Loops.In
	// The track fading in loops through the whole blend, in passes of its
	// loop, which the blend's bars hold whole.
	blend := float64(4 * (lp.Enter + lp.Glide + lp.Leave + lp.Settle))
	passes := max(1, int(math.Round(blend/(float64(4*in.Bars)*perOf(in.Per)))))
	rate := int64(e.rate)
	return b, newDeckLoop(framesAt(cue.Start, rate), framesAt(time.Duration(4*in.Bars)*in.Beat, rate), passes)
}

// loopOut has the active deck loop, from at on, as blend's Loops ask, if
// it has some: until the blend lets it go. Its stretch looks for its
// windows within loopSearch from now on, so that the beat the blend
// counts from it at its start wavers no more than through it. Its caller
// holds mu.
func (e *Engine) loopOut(blend *Blend, at time.Duration) {
	d := e.decks[e.active]
	if blend == nil || blend.Loops == nil || d == nil {
		return
	}
	o, r := blend.Loops.Out, d.ring.Load()
	d.loopAt(newDeckLoop(r.span(at), r.span(time.Duration(4*o.Bars)*o.Beat), 0))
	d.stretch.narrow = loopSearch
}

// letLoopsGo has the decks' loops go: each plays on past the pass under
// way, and the deck that looped until let go searches its stretch's
// windows as wide as ever, unless a glide narrows it still. Its caller
// holds mu.
func (e *Engine) letLoopsGo() {
	for _, d := range e.decks {
		if d == nil {
			continue
		}
		if l := d.loop.Load(); l != nil {
			l.free.Store(true)
			if l.passes == 0 && d.glide.left == 0 {
				d.stretch.narrow = 0
			}
		}
	}
}

// callOffMix calls off the crossfade that waits for its frame, and the
// blend under way, the decks' loops going. Its caller holds mu.
func (e *Engine) callOffMix() {
	if e.mix != nil || e.blend.loops.on {
		e.letLoopsGo()
	}
	e.mix, e.blend = nil, blendState{}
}

// looping reports whether a loop mix is under way.
func (e *Engine) looping() bool { return e.fading && e.blend.on && e.blend.loops.on }

// startLoops starts the loop mix of the blend into in, the active deck,
// from out, as the track out plays reaches the start of its loop: a plain
// fade when out doesn't loop. Its caller holds mu.
func (e *Engine) startLoops(in, out *deck) {
	lp := e.blend.b.Loops
	var ol *deckLoop
	if out != nil {
		ol = out.heardLoop()
	}
	if ol == nil {
		e.loopsFallBack()
		return
	}
	e.blend.loops = loopMix{
		on: true, enter: -1,
		outStart: float64(ol.start), outBeat: beatFrames(lp.Out.Beat, lp.Out.Per, out.ring.Load().rate),
		inStart: float64(in.ring.Load().start), inBeat: beatFrames(lp.In.Beat, lp.In.Per, in.ring.Load().rate),
	}
	e.fadeHeld = false
	in.fx.off()
	in.base, in.glide = in.speed, speedGlide{}
	out.fx.off()
	out.glide = speedGlide{}
}

// loopsFallBack has a loop mix that can't go on fall back to a plain
// fade, the decks' loops going: the track fading out at full level until
// the audio of the one fading in comes, as Crossfade holds it. Its caller
// holds mu.
func (e *Engine) loopsFallBack() {
	e.letLoopsGo()
	e.blend = blendState{}
	e.fadeHeld = true
	in, out := e.decks[e.active], e.decks[1-e.active]
	if out != nil {
		out.speed, out.glide, out.stretch.narrow = out.base, speedGlide{}, 0
		out.fx.off()
		out.gain = ramp{value: out.gain.value, target: out.gain.value}
	}
	if in != nil {
		in.speed, in.glide, in.stretch.narrow = in.base, speedGlide{}, 0
		in.fx.off()
		in.gain = ramp{}
	}
}

// tempoOf returns the tempo of the deck d's track, heard at speed, in
// beats a minute of the blend, of beat frames of its track a beat.
func tempoOf(d *deck, speed, beat float64) float64 {
	return min(speed*d.moodShift(), MaxSpeed) * 60 * float64(d.ring.Load().rate) / beat
}

// speedFor returns the speed the deck d plays at for its beats, of beat
// frames of its track each, to go at tempo, in beats a minute heard.
func speedFor(d *deck, tempo, beat float64) float64 {
	return tempo * beat / (60 * float64(d.ring.Load().rate) * d.moodShift())
}

// beatOf returns the blend's beat: from the start of the loop of the
// track fading out, as it plays, or once it's gone, as the one fading in
// plays.
func (m *loopMix) beatOf(in, out *deck) float64 {
	if out != nil && !out.faded() || !m.entered {
		if out == nil {
			return 0
		}
		return (float64(out.playsAt()) - m.outStart) / m.outBeat
	}
	return m.entry + (float64(in.playsAt())-m.inStart)/m.inBeat
}

// tempoAt returns the blend's tempo at its beat b, as lp has it, gliding
// by the beat from from to to.
func (m *loopMix) tempoAt(b float64, lp *Loops, from, to float64) float64 {
	enter, glide := float64(4*lp.Enter), float64(4*lp.Glide)
	rel := b - m.entry
	switch {
	case !m.entered || rel <= enter:
		return from
	case rel >= enter+glide:
		return to
	}
	return from + (to-from)*(rel-enter)/glide
}

// loopTempo sets the speeds of the decks of the loop mix for the quantum
// to come, as the blend's tempo has them, and finds the frame of it the
// track fading in enters at, if it does: on the audio thread, before the
// decks read.
func (e *Engine) loopTempo() {
	m := &e.blend.loops
	lp := e.blend.b.Loops
	m.enter = -1
	in, out := e.decks[e.active], e.decks[1-e.active]
	if in == nil {
		return
	}
	to := tempoOf(in, in.base, m.inBeat)
	from := to
	if out != nil {
		from = tempoOf(out, out.base, m.outBeat)
	}
	m.beat = m.beatOf(in, out)
	m.tempo = m.tempoAt(m.beat, lp, from, to)
	if out != nil {
		out.speed, out.glide = clampSpeed(speedFor(out, m.tempo, m.outBeat)), speedGlide{}
		out.stretch.narrow = loopSearch
	}
	speed := speedFor(in, m.tempo, m.inBeat)
	switch {
	case !m.entered:
		if in.failure() != nil || out == nil || m.waited >= framesAt(loopWait, int64(e.rate)) {
			e.loopsFallBack()
			return
		}
		m.enterAt(in, e.rate)
	case out != nil && !out.faded():
		// The track fading in makes up for how far its beats are off the
		// other's, as heard.
		off := float64(in.playsAt()) - (m.inStart + (m.beat-m.entry)*m.inBeat)
		most := lockMost * speed
		speed += min(max(-off/float64(framesAt(lockTime, int64(e.rate)))/in.moodShift(), -most), most)
	}
	in.speed = clampSpeed(speed)
	in.stretch.narrow = loopSearch
}

// enterAt finds the frame of the quantum to come the track fading in
// enters at, in, once its audio is there: at the bar line of the blend
// the quantum reaches, or at its first frame on one it passed by
// lateBeats at most, from as far into its loop. Each choice near the
// limits enters on the beat, so that no rounding of the beat decides
// anything. Until then, the quantum counts as waited. On the audio
// thread.
func (m *loopMix) enterAt(in *deck, rate int) {
	r := in.ring.Load()
	if r.done.Load() || r.readable() >= r.span(loopReady) {
		line := 4 * math.Ceil((m.beat-lateBeats)/4)
		// The frames to the line, from the quantum's start, as whole
		// frames: under 0 for a line passed.
		at := math.Floor((line - m.beat) * 60 * float64(rate) / m.tempo)
		switch {
		case line < 0 || at >= quantum:
		case at >= 0:
			m.enter, m.skip, m.entry = int(at), 0, line
			return
		default:
			skip := int64(math.Round((m.beat - line) * m.inBeat))
			if r.done.Load() || r.readable() >= skip+int64(gridOf(r.rate).held) {
				m.enter, m.skip, m.entry = 0, skip, line
				return
			}
		}
	}
	m.waited += quantum
}

// enterLoops has in, the active deck, enter at the frame of the quantum
// the loop mix found, past the frames of its loop it found to pass over,
// reading its frames from there into read. On the audio thread.
func (e *Engine) enterLoops(in *deck, read *deckRead) {
	m := &e.blend.loops
	at := m.enter
	r := in.ring.Load()
	r.skip(m.skip)
	*read = deckRead{r: r, from: at, n: at + in.read(r, e.deckBuf[e.active][r.channels*at:r.channels*quantum])}
	m.entered, m.waited = true, 0
	e.blend.started = true
}

// stepLoops shapes the quantum of the loop mix the decks read: their
// gains glide over it to where the blend has them at its end, and their
// filters move. On the audio thread.
func (e *Engine) stepLoops(in, out *deck) {
	m := &e.blend.loops
	lp := e.blend.b.Loops
	if !m.entered {
		return
	}
	enter, glide, leave := float64(4*lp.Enter), float64(4*lp.Glide), float64(4*lp.Leave)
	rel := m.beat + m.tempo*quantum/(60*float64(e.rate)) - m.entry
	gin, gout, cut, drain := 1.0, 1.0, loopBassCut, 0.0
	switch {
	case rel < enter:
		gin = math.Sin(math.Pi / 2 * clamp01(rel/enter))
	case rel < enter+glide:
	case rel < enter+glide+leave:
		u := clamp01((rel - enter - glide) / leave)
		gout = math.Cos(math.Pi / 2 * u)
		cut = loopBassCut * (1 - u)
		drain = drainFrom * math.Pow(drainTo/drainFrom, u)
	default:
		gout, cut, drain = 0, 0, drainTo
	}
	in.gain.over(gin, quantum)
	in.fx.lowHz, in.fx.highHz, in.fx.shelfDB = 0, 0, cut
	if out != nil {
		out.gain.over(gout, quantum)
		out.fx.lowHz, out.fx.highHz, out.fx.shelfDB = 0, drain, 0
	}
}
