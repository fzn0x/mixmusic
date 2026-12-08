package automix

import (
	"math"
	"time"
)

// Kind is how a song blends into the next.
type Kind int8

const (
	// Fade fades the two evenly, as Crossfade does: past the silence at
	// either end, once it's measured.
	Fade Kind = iota
	// OnBeat starts the blend on a beat of each song, which plays at its
	// own speed, the song ending riding a low-pass down as the next one's
	// high-pass opens.
	OnBeat
	// Matched plays the next song at the tempo of the one ending, at its
	// own pitch, its beats on the other's, the bass handing over from one
	// to the other on a beat.
	Matched
	// Loops bridges two songs too far apart in tempo to match (#653): the
	// song ending loops bars of its own without singing, the next comes in
	// on a loop of its own, and both play at one tempo, which glides from
	// the one's to the other's (loops.go).
	Loops
)

// Why is why a plan is no more than it is.
type Why int8

const (
	// Planned is a plan nothing held back.
	Planned Why = iota
	// AutomixOff is a fade as Crossfade's, Automix being off.
	AutomixOff
	// Unmeasured is a fade while a song isn't measured: its audio wasn't
	// there to read yet, or couldn't be read.
	Unmeasured
	// Short is a fade as a song is under MinLength.
	Short
	// NoBeats is a fade as neither song's beats are clear.
	NoBeats
	// UnclearBeats is a blend on the beat as a song's beats aren't clear
	// enough to match the other's.
	UnclearBeats
	// TempoApart is a blend on the beat as the tempos are too far apart
	// for the next song to reach the other's.
	TempoApart
	// NoRoom is a blend short of what it would be as the songs measured
	// leave no room for it.
	NoRoom
)

const (
	// MinLength is the shortest song that blends on the beat.
	MinLength = 45 * time.Second
	// MatchConfidence is the confidence of both songs' beats from which
	// the next song is matched to the tempo of the one ending, and
	// BeatConfidence that of either song's from which the blend is on the
	// beat.
	MatchConfidence = 0.55
	BeatConfidence  = 0.2
	// Slowest and Fastest are how much slower and faster than its own
	// speed the next song plays at most, to reach the tempo of the one
	// ending.
	Slowest = 0.9
	Fastest = 1.25
	// minBlend is the shortest blend, heard: 4 beats at least, too.
	minBlend = 4 * time.Second
	// clashBeats is the longest blend of songs whose keys clash.
	clashBeats = 8
	// swapAt is near where the bass hands over, of the blend, swapLatest
	// as late as it does, and swapBy how far into the blend, heard, at
	// the latest.
	swapAt     = 0.7
	swapLatest = 0.85
	swapBy     = 6 * time.Second
	// sungTogether is the share of a blend both songs may sing through,
	// past which other exits are tried, otherExits of them.
	sungTogether = 0.3
	otherExits   = 3
	// The speeds a song plays at, as the engine's.
	minSpeed = 0.5
	maxSpeed = 3
)

// Song is one of two songs that blend: the one ending or the next.
type Song struct {
	// Length is its length.
	Length time.Duration
	// Speed is the speed it plays at, 1 its own, as the settings set it.
	Speed float64
	// Edge is what is measured of its end, for the song ending, or of its
	// start, for the next: nil while it isn't.
	Edge *Edge
	// Vocals are when it sings, as its synced lyrics tell: none when they
	// aren't known.
	Vocals []Span
	// VocalsKnown is set when its lyrics tell when it sings: synced, as
	// Vocals has it, or marked instrumental, which sings nowhere. Only
	// such songs loop (loops.go).
	VocalsKnown bool
}

// Vocals are when a song sings, as its lyrics tell.
type Vocals struct {
	// Spans are the stretches it sings through.
	Spans []Span
	// Known is set when the lyrics tell: they're synced, or mark the song
	// as instrumental, which has no Spans.
	Known bool
}

// Span is a stretch of a song.
type Span struct{ From, To time.Duration }

// Options are how the songs blend, as the settings ask.
type Options struct {
	// Automix blends them on the beat, where it can; else they fade.
	Automix bool
	// Bars is the longest blend, in bars of the song ending.
	Bars int
	// Fade is how long a fade lasts, heard.
	Fade time.Duration
	// Loops lets a loop mix bridge songs too far apart in tempo to match
	// (loops.go): the engine must start the blend at a time of the song
	// ending, as its loop starts there.
	Loops bool
	// MatchKeys has the song ending's pitch move by a semitone or two
	// toward the next one's key through a blend on the beat, when their
	// keys clash, rather than shorten the blend.
	MatchKeys bool
}

// Plan is how a song blends into the next.
type Plan struct {
	Kind Kind
	// Why is why the plan is no more than it is.
	Why Why
	// Out is where the blend starts in the song ending, and End where it
	// ends, the song gone: past End, at most MaxCut of its music is passed
	// over.
	Out, End time.Duration
	// In is where the next song starts from: past its silence, on a
	// downbeat when the blend is on the beat, a quarter of the song in at
	// most.
	In time.Duration
	// Fade is how long the blend lasts, heard.
	Fade time.Duration
	// Speed is the speed the next song plays at through a Matched blend,
	// 1 its own, before it glides back to its own Speed: 0 for no other.
	Speed float64
	// Beats is the blend's length in beats of the song ending, and Beat
	// the time between two of them, in its time: 0 when it isn't on the
	// beat of the song ending.
	Beats int
	Beat  time.Duration
	// Swap is how far into a Matched blend, heard, the bass hands over,
	// over SwapFor, half a beat.
	Swap, SwapFor time.Duration
	// Tempo and NextTempo are the tempos measured, in beats a minute: 0
	// when they aren't clear.
	Tempo, NextTempo float64
	// Clash is set when the songs' keys clash, which shortens the blend,
	// unless Shift moves the song ending's pitch.
	Clash bool
	// Shift is how many semitones the song ending's pitch moves by through
	// a blend on the beat, at its tempo, toward the next one's key, as
	// Options.MatchKeys asks: up when above 0, and 0 for none.
	Shift int
	// Loop is a loop mix's loops and glide: its zero value for another
	// blend.
	Loop Loop
}

// Bars returns the plan's blend in bars, of four beats: 0 when it isn't on
// the beat of the song ending.
func (p Plan) Bars() int { return p.Beats / 4 }

// Make plans how out, the song ending, blends into next, as o asks.
func Make(out, next Song, o Options) Plan {
	sa, sb := speedOf(out.Speed), speedOf(next.Speed)
	fade := Plan{Kind: Fade, End: out.Length}
	if out.Edge != nil && out.Edge.Sound > 0 && (out.Length <= 0 || out.Edge.Sound <= out.Length) {
		fade.End = out.Edge.Sound
	}
	if next.Edge != nil {
		fade.In = next.Edge.Sound
		if next.Length > 0 {
			fade.In = min(fade.In, next.Length/4)
		}
	}
	fade.Out = max(0, fade.End-time.Duration(float64(o.Fade)*sa))
	fade.Fade = time.Duration(float64(fade.End-fade.Out) / sa)
	switch {
	case !o.Automix:
		fade.Why = AutomixOff
		return fade
	case out.Edge == nil || next.Edge == nil:
		fade.Why = Unmeasured
		return fade
	case out.Length < MinLength || next.Length < MinLength:
		fade.Why = Short
		return fade
	}
	ga, gb := out.Edge.Grid, next.Edge.Grid
	ca, cb := confidenceOf(ga), confidenceOf(gb)
	fade.Tempo, fade.NextTempo = tempoOf(ga, ca), tempoOf(gb, cb)
	fade.Clash = out.Edge.KeyConfidence >= MinKeyConfidence && next.Edge.KeyConfidence >= MinKeyConfidence &&
		out.Edge.Key.Clashes(next.Edge.Key)
	if ca < BeatConfidence && cb < BeatConfidence {
		fade.Why = NoBeats
		return fade
	}
	b := blender{out: out, next: next, o: o, sa: sa, sb: sb, base: fade}
	if fade.Clash && o.MatchKeys {
		b.shift = keyShift(out.Edge.Key, next.Edge.Key)
	}
	why := UnclearBeats
	if ca >= MatchConfidence && cb >= MatchConfidence {
		why = TempoApart
		if speed, period, ok := b.match(); ok {
			if p, ok := b.matched(speed, period); ok {
				return b.keyed(b.lessSung(p))
			}
			why = NoRoom
		} else if p, ok := b.loops(); ok {
			return b.keyed(p)
		}
	}
	if p, ok := b.onBeat(ca >= BeatConfidence, cb >= BeatConfidence); ok {
		p.Why = why
		return b.keyed(b.lessSung(p))
	}
	fade.Why = NoRoom
	return fade
}

// blender plans the blends of two songs on the beat.
type blender struct {
	out, next Song
	o         Options
	sa, sb    float64
	// base is the plain fade, which the blends start from.
	base Plan
	// shift is the semitones the song ending's pitch moves by, as
	// MatchKeys asks: 0 for none.
	shift int
}

// keyed returns p, a blend on the beat, with the song ending's pitch
// moving by the blender's shift.
func (b *blender) keyed(p Plan) Plan {
	p.Shift = b.shift
	return p
}

// match returns the speed the next song plays at for its beats to fall
// on those of the song ending, as heard, from Slowest to Fastest of its
// own speed, after halving or doubling its tempo, and the time between
// its beats so taken: false when no speed does.
func (b *blender) match() (float64, time.Duration, bool) {
	ta, tb := b.out.Edge.Grid.Tempo(), b.next.Edge.Grid.Tempo()
	best, period, ok := 0.0, time.Duration(0), false
	for _, f := range []float64{1, 0.5, 2} {
		// The next song's tempo, taken as f times its own, reaches the
		// heard tempo of the one ending at speed v.
		v := ta * b.sa / (tb * f)
		r := v / b.sb
		if r < Slowest || r > Fastest || v < minSpeed || v > maxSpeed {
			continue
		}
		if !ok || math.Abs(math.Log(r)) < math.Abs(math.Log(best/b.sb)) {
			best, period, ok = v, time.Duration(float64(b.next.Edge.Grid.Period)/f), true
		}
	}
	return best, period, ok
}

// matched plans a Matched blend, the next song at speed, its beats period
// apart as matched.
func (b *blender) matched(speed float64, period time.Duration) (Plan, bool) {
	ga := b.out.Edge.Grid
	in, ok := b.inPoint()
	if !ok {
		return Plan{}, false
	}
	beat := time.Duration(float64(ga.Period) / b.sa) // heard
	for _, bars := range b.lengths(beat, b.o.Bars) {
		beats := 4 * bars
		heard := time.Duration(beats) * beat
		// The next song's measured start holds the blend.
		if in+time.Duration(float64(heard)*speed) > b.next.Edge.To {
			continue
		}
		exits := b.exits(beats, true)
		if len(exits) == 0 {
			continue
		}
		p := b.base
		p.Kind, p.Why = Matched, Planned
		p.Out, p.End = exits[0], exits[0]+time.Duration(beats)*ga.Period
		p.In = in
		p.Fade = heard
		p.Speed = speed
		p.Beats, p.Beat = beats, ga.Period
		swap := min(int(math.Round(swapAt*float64(beats))), int(swapLatest*float64(beats)), int(swapBy/beat))
		p.Swap, p.SwapFor = time.Duration(max(swap, 1))*beat, beat/2
		return p, true
	}
	return Plan{}, false
}

// onBeat plans an OnBeat blend: from a downbeat of the song ending when
// its beats are clear (onA), into a downbeat of the next when its are
// (onB), of whole bars of the one whose beats are clear, about as long as
// the fade.
func (b *blender) onBeat(onA, onB bool) (Plan, bool) {
	p := b.base
	p.Kind, p.Why = OnBeat, Planned
	if onB {
		in, ok := b.inPoint()
		if !ok {
			if !onA {
				return Plan{}, false
			}
		} else {
			p.In = in
		}
	}
	// The beat the blend counts in, heard.
	var beat time.Duration
	if onA {
		beat = time.Duration(float64(b.out.Edge.Grid.Period) / b.sa)
	} else {
		beat = time.Duration(float64(b.next.Edge.Grid.Period) / b.sb)
	}
	longest := max(1, int(math.Round(float64(b.o.Fade)/float64(4*beat))))
	for _, bars := range b.lengths(beat, min(longest, b.o.Bars)) {
		beats := 4 * bars
		heard := time.Duration(beats) * beat
		if !onA {
			p.Out = max(0, p.End-time.Duration(float64(heard)*b.sa))
			p.Fade = time.Duration(float64(p.End-p.Out) / b.sa)
			return p, true
		}
		exits := b.exits(beats, false)
		if len(exits) == 0 {
			continue
		}
		ga := b.out.Edge.Grid
		p.Out, p.End = exits[0], exits[0]+time.Duration(beats)*ga.Period
		p.Fade = heard
		p.Beats, p.Beat = beats, ga.Period
		return p, true
	}
	return Plan{}, false
}

// lengths returns the lengths of a blend to try, in bars, longest first,
// to longest at most, by halves: 4 beats and minBlend at least, of beats
// beat apart as heard, and clashBeats at most when the keys clash and
// the song ending's pitch doesn't move, or the fewest bars of minBlend.
func (b *blender) lengths(beat time.Duration, longest int) []int {
	var out []int
	shortest := 1
	for time.Duration(4*shortest)*beat < minBlend {
		shortest++
	}
	if b.base.Clash && b.shift == 0 {
		longest = min(longest, max(clashBeats/4, shortest))
	}
	for bars := longest; bars >= shortest; bars /= 2 {
		out = append(out, bars)
		if bars/2 < shortest && bars != shortest {
			out = append(out, shortest)
			break
		}
	}
	if len(out) == 0 && longest >= 1 {
		out = append(out, max(longest, shortest))
	}
	return out
}

// exits returns where in the song ending a blend of beats may start,
// latest first: on its downbeats, ending as its sound does or before,
// past which at most MaxCut is passed over, within its beats measured,
// the eight-bar phrase that ends at its last downbeat first. Matched,
// the blend's beats must all be measured.
func (b *blender) exits(beats int, matched bool) []time.Duration {
	g, e := b.out.Edge.Grid, b.out.Edge
	end := b.base.End
	// The last downbeat by the end of the sound, give or take half a beat.
	last := -1
	for k := g.Beats + 4; k >= 0; k-- {
		if g.IsDownbeat(k) && g.Beat(k) <= end+g.Period/2 {
			last = k
			break
		}
	}
	if last < 0 {
		return nil
	}
	var out []time.Duration
	var phrase []time.Duration
	for k := last - beats; k >= 0; k -= 4 {
		start, stop := g.Beat(k), g.Beat(k+beats)
		if end-stop > MaxCut {
			break
		}
		if start < e.From || start < g.First-g.Period/2 || matched && stop > g.Last()+g.Period {
			continue
		}
		if (last-k-beats)%32 == 0 {
			phrase = append(phrase, start)
		} else {
			out = append(out, start)
		}
	}
	return append(phrase, out...)
}

// inPoint returns where the next song starts on the beat: its first
// downbeat past its silence, a quarter of it in at most, passing over at
// most MaxCut of its music.
func (b *blender) inPoint() (time.Duration, bool) {
	e := b.next.Edge
	g := e.Grid
	limit := min(e.Sound+MaxCut, e.To)
	if b.next.Length > 0 {
		limit = min(limit, b.next.Length/4)
	}
	for k := 0; k < g.Beats; k++ {
		at := g.Beat(k)
		if at < e.Sound-10*time.Millisecond || !g.IsDownbeat(k) {
			continue
		}
		if at > limit {
			break
		}
		return at, true
	}
	return 0, false
}

// lessSung tries other exits of p when both songs sing through more than
// sungTogether of it, as their lyrics tell, and takes the one they sing
// least together through, if that halves it.
func (b *blender) lessSung(p Plan) Plan {
	if len(b.out.Vocals) == 0 || len(b.next.Vocals) == 0 || p.Beats == 0 {
		return p
	}
	sung := b.together(p)
	if sung <= sungTogether {
		return p
	}
	best, bestSung := p, sung
	tried := 0
	for _, out := range b.exits(p.Beats, p.Kind == Matched) {
		if out == p.Out {
			continue
		}
		if tried == otherExits {
			break
		}
		tried++
		q := p
		q.Out, q.End = out, out+(p.End-p.Out)
		if s := b.together(q); s < bestSung {
			best, bestSung = q, s
		}
	}
	if bestSung <= sung/2 {
		return best
	}
	return p
}

// together returns the share of p's blend both songs sing through.
func (b *blender) together(p Plan) float64 {
	const step = 50 * time.Millisecond
	speed := p.Speed
	if speed == 0 {
		speed = b.sb
	}
	var both, all int
	for u := time.Duration(0); u < p.Fade; u += step {
		a := p.Out + time.Duration(float64(u)*b.sa)
		n := p.In + time.Duration(float64(u)*speed)
		if sings(b.out.Vocals, a) && sings(b.next.Vocals, n) {
			both++
		}
		all++
	}
	if all == 0 {
		return 0
	}
	return float64(both) / float64(all)
}

func sings(vocals []Span, t time.Duration) bool {
	for _, v := range vocals {
		if t >= v.From && t < v.To {
			return true
		}
	}
	return false
}

func confidenceOf(g Grid) float64 {
	if !g.Ok() {
		return 0
	}
	return g.Confidence
}

func tempoOf(g Grid, confidence float64) float64 {
	if confidence < BeatConfidence {
		return 0
	}
	return g.Tempo()
}

func speedOf(v float64) float64 {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 1
	}
	return v
}
