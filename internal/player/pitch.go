package player

// Pitch (#652): the settings' pitch plays the songs MixMusic's own engine
// plays, here, at any speed, live streams too, on the tape a sound mood
// plays on, at their tempo: one pitch for every song, whose place a sound
// mood takes while one plays. Podcasts' episodes keep their own, as do the
// tracks Spotify's players and cast devices play, which take only a rate.
// With Keep the pitch off, a song's speed moves its pitch too, as a
// record's does: the engine plays the speed on the tape, the pitch on it,
// and its stretch none of it.

import (
	"math"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// pitched is how the engine plays t, the current track or the next, with
// no sound mood: a song at the pitch of the settings s, on its speed too
// while Keep the pitch is off, a live stream's own; an episode, or a track
// that plays elsewhere, as it is.
func (p *Player) pitched(s settings.Settings, t media.Track, live bool) audio.Mood {
	if t.IsEpisode() || p.s.Remote || p.onDevice() {
		return audio.Mood{}
	}
	key := semitoneRatio(settings.CleanPitch(s.Pitch))
	if !s.KeepPitch {
		key *= speedOf(s, t, live)
	}
	if key == 1 {
		return audio.Mood{}
	}
	return audio.Mood{Pitch: key}
}

// semitoneRatio is the ratio of a pitch n semitones up.
func semitoneRatio(n float64) float64 {
	if n == 0 {
		return 1
	}
	return math.Pow(2, n/12)
}

// pitchSet is the pitch set that a track played as the engine plays m
// plays at, in semitones, and whether its speed moves its pitch too, as
// State tells them: none under a sound mood, nor for what plays as it is,
// and a live stream's speed, held at 1, moves nothing.
func pitchSet(s settings.Settings, m audio.Mood, live bool) (float64, bool) {
	if m.Pitch == 0 || m.Shift != 0 || m.Reverb.On || m.Orbit.On {
		return 0, false
	}
	return settings.CleanPitch(s.Pitch), !s.KeepPitch && !live
}

// PitchHeard returns how many semitones the current track plays above its
// own pitch, as heard, below 0 under it: the pitch set, on what a speed
// that moves it adds, or the shift of the tape of its sound mood. Plugins
// read it (#652).
func (s State) PitchHeard() float64 {
	heard := s.Pitch
	if s.Shift > 0 && s.Shift != 1 {
		heard += 12 * math.Log2(s.Shift)
	}
	if s.PitchFollows && s.Speed > 0 {
		heard += 12 * math.Log2(s.Speed)
	}
	return math.Round(heard*100) / 100
}
