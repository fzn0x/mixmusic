package audio

import "math"

// Measured is a Source that knows how loud its track is: the integrated
// loudness of its audio, in LKFS, as YouTube measured it.
type Measured interface {
	Loudness() (lkfs float64, ok bool)
}

// loudnessTarget is the level, in LKFS, that Even loudness brings tracks
// to at first: the target YouTube sends with each track. The listener
// chooses another (SetLoudnessLevel).
const loudnessTarget = -14.0

// loudnessRaise is the most, in dB, that Even loudness turns a quiet track
// up (#656): a quiet recording often has its loudest moments near full
// scale, which the limiter holds back, and more than 6 dB of them would
// lose their punch.
const loudnessRaise = 6.0

// loudnessTrim returns the gain, in dB, that brings a track of lkfs to
// level, in LKFS: down by the difference for a louder track, and up by it
// for a quieter one, by loudnessRaise at most. YouTube tells no peak
// level: what a track turned up passes the ceiling by, the limiter holds
// back (limiter.go). A measure out of range trims nothing.
func loudnessTrim(lkfs, level float64) float64 {
	if !(lkfs >= -70 && lkfs <= 0) || math.IsNaN(level) {
		return 0
	}
	return min(loudnessRaise, level-lkfs)
}
