package audio

import "math"

const (
	// beatBand is the band the beats are heard in, in Hz: what is under it is
	// the kick drum and the bass.
	beatBand = 120
	// beatBlock is how many frames the level of the bass is measured over: 5
	// ms.
	beatBlock = 256
	// beatFalls is how fast the level falls after a hit, in seconds, over the
	// swings of a low note, and beatForgets how long the loudest one of late
	// takes to count for half.
	beatFalls, beatForgets = 0.05, 3
	// beatPatience is how long after the last beat, in seconds, the loudest
	// counts for half in beatGivesUp instead: the sound got much quieter, as
	// where its volume was turned down, and has its beats again soon.
	beatPatience, beatGivesUp = 2, 0.4
	// beatHits is how near the loudest of late a hit is to be a beat, and
	// beatRests how far the level falls before the next: a bass that goes on
	// is one beat. beatRises is how much louder than its lowest in between
	// the level gets with a hit: as a note rings out, the loudest is forgotten
	// down to it, without one.
	beatHits, beatRests, beatRises = 0.82, 0.6, 1.5
	// beatApart is the least time between two, in seconds: never more than
	// three within one, as what flashes with them mustn't (WCAG 2.3.1). Of a
	// faster song, every other beat counts: once one came too soon by less
	// than beatNear, the next has to be beatApartFast away, for a song about
	// as fast as beatApart not to have now each and now every other.
	beatApart, beatNear, beatApartFast = 0.35, 0.02, 0.42
	// beatLeast is how loud the bass is, of all of the sound, to count: less
	// is what a cymbal leaves under beatBand.
	beatLeast = 0.01
)

// Beats finds the strong beats of what plays, for a picture that moves with
// them: where its bass rises to about the loudest of the last seconds. It
// goes by nothing but that, so a song has its beats at any volume, and one
// without a bass has none. The zero Beats has heard nothing yet.
type Beats struct {
	read  int64 // the analyser's samples read so far
	heard [heardFrames]float32

	low       biquad  // what is left of it under beatBand
	bass, all float64 // the sums of the squares of the block so far, n frames
	n         int

	// level is that of the bass, falling after a hit, and peak and loudest
	// the loudest of late of the bass, and of all of the sound.
	level, peak, loudest float64
	// loud is whether the level is still up from the last hit, and floor its
	// lowest since it isn't.
	loud  bool
	floor float64
	// since is how long ago the last beat was, apart how long after it there
	// can be another, and skipped whether one came just before.
	since, apart float64
	skipped      bool
}

// blockTime is the length of a block, in seconds.
const blockTime = float64(beatBlock) / Rate

var (
	levelFalls  = math.Exp(-blockTime / beatFalls)
	peakForgets = math.Exp2(-blockTime / beatForgets)
	peakGivesUp = math.Exp2(-blockTime / beatGivesUp)
)

// hear follows samples, mono at Rate, which it filters in place, and tells
// whether a beat hit in them.
func (b *Beats) hear(samples []float32) (hit bool) {
	if b.low.b0 == 0 {
		b.low.set(lowPass, beatBand, math.Sqrt2/2, 0, Rate)
	}
	for len(samples) > 0 {
		part := samples[:min(beatBlock-b.n, len(samples))]
		samples = samples[len(part):]
		b.all += squares(part)
		b.low.process(part, 1)
		b.bass += squares(part)
		if b.n += len(part); b.n == beatBlock {
			hit = b.block(math.Sqrt(b.bass/beatBlock), math.Sqrt(b.all/beatBlock)) || hit
			b.bass, b.all, b.n = 0, 0, 0
		}
	}
	return hit
}

// squares is the sum of the squares of samples.
func squares(samples []float32) (sum float64) {
	for _, v := range samples {
		sum += float64(v) * float64(v)
	}
	return sum
}

// block follows the sound, and its bass, at their levels over a block, and
// tells whether a beat hits in it.
func (b *Beats) block(bass, all float64) bool {
	b.since += blockTime
	b.level = max(bass, b.level*levelFalls)
	forgets := peakForgets
	if b.since > beatPatience {
		forgets = peakGivesUp
	}
	b.peak = max(b.level, b.peak*forgets)
	b.loudest = max(all, b.loudest*peakForgets)
	if b.loud {
		b.floor = b.level
	}
	b.floor = min(b.floor, b.level)
	switch {
	case b.level < beatRests*b.peak || b.peak <= beatLeast*b.loudest:
		b.loud = false
	case !b.loud && b.level >= beatHits*b.peak && b.level >= beatRises*b.floor:
		b.loud = true
		if b.since < b.apart {
			b.skipped = b.skipped || b.since > beatApart-beatNear
			break
		}
		b.apart = beatApart
		if b.skipped {
			b.apart = beatApartFast
		}
		b.since, b.skipped = 0, false
		return true
	}
	return false
}

// beats has b follow what the analyser heard since b last did, and tells
// whether a beat hit in it: since the last heardFrames, if that is longer.
func (a *analyser) beats(b *Beats) bool {
	a.mu.Lock()
	n := a.written - b.read
	if n < 0 || n > heardFrames {
		n = heardFrames
	}
	b.read = a.written
	at := (a.write - int(n) + heardFrames) % heardFrames
	k := copy(b.heard[:n], a.input[at:])
	copy(b.heard[k:n], a.input[:])
	a.mu.Unlock()
	return b.hear(b.heard[:n])
}

// Beat has b follow what plays, and tells whether a beat hit since b last
// did.
func (e *Engine) Beat(b *Beats) bool { return e.an.beats(b) }

// Beat is Engine.Beat of what the tap heard.
func (t *Tap) Beat(b *Beats) bool { return t.an.beats(b) }
