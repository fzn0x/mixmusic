package settings

import "math"

// The sound mood of Settings › Playback (#547): how songs sound, slowed
// down and deeper with a reverb, sped up and higher as Nightcore, or
// turning around the head as 8D.

// Mood is a sound mood, by ID.
type Mood string

const (
	MoodOff       Mood = "off"
	MoodSlowed    Mood = "slowed"
	MoodNightcore Mood = "nightcore"
	Mood8D        Mood = "8d"
)

// Moods are the sound moods, in the order the menus list them: Off first.
var Moods = []Mood{MoodOff, MoodSlowed, MoodNightcore, Mood8D}

// On reports whether m is a mood, not Off nor none.
func (m Mood) On() bool { return m != "" && m != MoodOff }

// 8D's directions across the front.
const (
	LeftToRight = "left-to-right"
	RightToLeft = "right-to-left"
)

// The periods of 8D, in seconds: how long its sound takes to turn once
// around the head.
const (
	MinEightDPeriod  = 3
	MaxEightDPeriod  = 30
	EightDPeriodStep = 0.5
)

// SoundMood is the sound mood songs play in, and how 8D turns.
type SoundMood struct {
	// Mood is one of Moods: MoodOff at first. Only what MixMusic's own
	// player plays takes it, and songs alone: podcasts' episodes play as
	// they are, as Spotify's players and cast devices play everything.
	Mood Mood `json:"mood"`
	// Period is how long 8D turns the sound once around the head in, in
	// seconds: from MinEightDPeriod to MaxEightDPeriod by
	// EightDPeriodStep, 8 at first.
	Period float64 `json:"period"`
	// Direction is which way 8D turns the sound across the front:
	// LeftToRight at first, or RightToLeft.
	Direction string `json:"direction"`
}

// defaultSoundMood is the sound mood of a new install: Off, with 8D
// turning from left to right every 8 seconds once it's chosen.
func defaultSoundMood() SoundMood {
	return SoundMood{Mood: MoodOff, Period: 8, Direction: LeftToRight}
}

// clean is m with a mood of Moods, Off for another, its period one of the
// steps, and its direction one of the two.
func (m SoundMood) clean() SoundMood {
	switch m.Mood {
	case MoodSlowed, MoodNightcore, Mood8D:
	default:
		m.Mood = MoodOff
	}
	m.Period = CleanEightDPeriod(m.Period)
	if m.Direction != RightToLeft {
		m.Direction = LeftToRight
	}
	return m
}

// CleanEightDPeriod returns the period of 8D of the steps nearest v, from
// MinEightDPeriod to MaxEightDPeriod: 8 for none, and for one that isn't a
// number.
func CleanEightDPeriod(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 8
	}
	v = min(max(v, MinEightDPeriod), MaxEightDPeriod)
	return math.Round(v/EightDPeriodStep) * EightDPeriodStep
}
