package audio

import "math"

// Measured is a Source that knows how loud its track is: the integrated
// loudness of its audio, in LKFS, as YouTube measured it.
type Measured interface {
	Loudness() (lkfs float64, ok bool)
}

// loudnessTarget is the level, in LKFS, that Even loudness turns loud
// tracks down to at first: the target YouTube sends with each track. The
// listener chooses another (SetLoudnessLevel).
const loudnessTarget = -14.0

// loudnessTrim returns the gain, in dB, that turns a track of lkfs down to
// level, in LKFS. It never turns a track up, whatever the level: YouTube
// tells no peak level, and a quiet recording turned up could pass full
// scale, which nothing after the decks holds back (#656 lifts that). A
// measure out of range trims nothing.
func loudnessTrim(lkfs, level float64) float64 {
	if !(lkfs >= -70 && lkfs <= 0) || math.IsNaN(level) {
		return 0
	}
	return min(0, level-lkfs)
}
