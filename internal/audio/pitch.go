package audio

// Match keys (#653): through a blend, the track fading out may play at
// another pitch, at its tempo, a semitone or two toward the key of the
// one fading in. Its tape plays faster or slower by the pitch, as a
// sound mood's does (tape.go), and its stretch slower or faster by as
// much, so that the track keeps its tempo, and its beats those of the
// other. The tape's rate is rounded to pitchStep Hz, which the resampler
// takes in a ratio of small numbers, and the stretch plays at the rate
// that rounding leaves, so that the tempo doesn't move.

import "math"

// pitchStep is the step of the rate of a tape that moves a pitch, in Hz:
// 3.6 cents at 48 kHz.
const pitchStep = 100

// pitchReels returns the reels of a tape at shift, its rate rounded to
// pitchStep Hz: nil when that rate is Rate, or out of the speeds a deck
// plays at. They're made off the audio thread.
func pitchReels(shift float64) *reels {
	if math.IsNaN(shift) || shift <= 0 {
		return nil
	}
	return newReels(math.Round(Rate*shift/pitchStep) * pitchStep / Rate)
}

// moodShift is the shift of the tape of the deck's mood: 1 for none.
// Engine.mu guards it, as it does speed.
func (d *deck) moodShift() float64 {
	if d.reels != nil {
		return d.reels.shift
	}
	return 1
}

// keyReels returns the reels on which the active deck's track, which a
// blend fades out, plays at pitch, at its tempo, on its mood's tape: nil
// for none, as pitch is 0 or 1. Its caller doesn't hold mu.
func (e *Engine) keyReels(pitch float64) *reels {
	if pitch <= 0 || pitch == 1 || math.IsNaN(pitch) {
		return nil
	}
	e.mu.Lock()
	shift := 1.0
	if d := e.decks[e.active]; d != nil {
		shift = d.moodShift()
	}
	e.mu.Unlock()
	return pitchReels(shift * pitch)
}
