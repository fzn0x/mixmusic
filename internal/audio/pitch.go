package audio

// Match keys (#653): through a blend, the track fading out may play at
// another pitch, at its tempo, a semitone or two toward the key of the
// one fading in. Its tape plays faster or slower by the pitch, as a
// sound mood's does (tape.go), and its stretch slower or faster by as
// much, so that the track keeps its tempo, and its beats those of the
// other. The tape's rate is the ratio of small numbers to Rate nearest
// the pitch (tapeRatio), on the pitch set of the song (#652), and the
// stretch plays at the rate that ratio leaves, so that the tempo doesn't
// move.

import "math"

// pitchReels returns the reels of a tape at shift, as near as a tape
// plays it, within a cent: nil when that is 1, or out of the shifts a
// tape plays at. They're made off the audio thread.
func pitchReels(shift float64) *reels {
	if math.IsNaN(shift) || shift <= 0 {
		return nil
	}
	return newReels(shift)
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
