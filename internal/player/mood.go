package player

// Sound moods (#547): the settings' mood plays the songs MixMusic's own
// engine plays, here, on the computer: Slowed + reverb, Nightcore and 8D.
// Podcasts' episodes play as they are, as Spotify's players and a cast
// device play everything, which takes only a rate, the speed set. A live
// stream, and a listening room, whose tracks play in step with others,
// play no tape: Slowed + reverb plays only its reverb there, and Nightcore
// nothing. The speed set multiplies the mood's shift, and State.Speed is
// the rate heard, which the clock, the lyrics and everything that follows
// the speed follow.

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// InStep is what the player asks of the app of a listening room, when its
// Services have it too: without, it plays in step with no one.
type InStep interface {
	// InStep reports whether the player plays in step with others, as the
	// host of a listening room or a guest who follows one.
	InStep() bool
}

// AudioMood is how the engine plays the sound mood of s: none for Off.
func AudioMood(s settings.SoundMood) audio.Mood {
	switch s.Mood {
	case settings.MoodSlowed:
		return audio.Slowed
	case settings.MoodNightcore:
		return audio.Nightcore
	case settings.Mood8D:
		m := audio.EightD
		m.Orbit.Period = time.Duration(s.Period * float64(time.Second))
		m.Orbit.Reverse = s.Direction == settings.RightToLeft
		return m
	}
	return audio.Mood{}
}

// inStep reports whether the player plays in step with others.
func (p *Player) inStep() bool {
	s, ok := p.svc.(InStep)
	return ok && s.InStep()
}

// moodOf returns the sound mood the settings s play t in, the current
// track, as it plays now, and how the engine plays it: MoodOff for none,
// at the pitch they set then (pitch.go).
func (p *Player) moodOf(s settings.Settings, t media.Track, live bool) (settings.Mood, audio.Mood) {
	id := s.SoundMood.Mood
	if !id.On() || t.IsEpisode() || p.s.Remote || p.onDevice() {
		return settings.MoodOff, p.pitched(s, t, live)
	}
	m := AudioMood(s.SoundMood)
	if live || p.inStep() {
		switch id {
		case settings.MoodNightcore:
			return settings.MoodOff, audio.Mood{}
		case settings.MoodSlowed:
			m.Shift = 0
		}
	}
	return id, m
}

// nextMood is the sound mood the next track, t, plays in, as the engine
// preloads it.
func (p *Player) nextMood(t media.Track) audio.Mood {
	_, m := p.moodOf(p.svc.Settings(), t, false)
	return m
}

// shiftOf is the speed of m's tape: 1 for none.
func shiftOf(m audio.Mood) float64 {
	if m.Shift <= 0 {
		return 1
	}
	return m.Shift
}

// pace has the current track, t, play at the speed of its kind in the
// settings s, in the mood they choose for it, as State tells: Speed is
// the rate heard, the speed on the mood's tape, no faster than the engine
// plays.
func (p *Player) pace(s settings.Settings, t media.Track, live bool) {
	p.s.Mood, p.mood = p.moodOf(s, t, live)
	p.s.Shift = shiftOf(p.mood)
	p.s.Speed = rateOf(speedOf(s, t, live), p.mood)
	p.s.Pitch, p.s.PitchFollows = pitchSet(s, p.mood, live)
}

// rateOf is the rate heard of a track played at speed in the mood m: the
// speed on the mood's tape, no faster than the engine plays.
func rateOf(speed float64, m audio.Mood) float64 {
	if shift := shiftOf(m); shift != 1 {
		return min(speed*shift, audio.MaxSpeed)
	}
	return speed
}

// StepChanged takes in that the player plays in step with others, or no
// longer, as its Services' InStep tells: the current track takes its mood
// again.
func (p *Player) StepChanged() { p.do(func() { p.applySpeed(p.svc.Settings()) }) }

// repace takes the current track's pace again, as where it plays changed:
// the stream that loads it there next plays at it.
func (p *Player) repace() {
	if cur, ok := p.s.Current(); ok && !p.onDevice() {
		p.pace(p.svc.Settings(), cur.Track, p.s.Live)
	}
}

// tempo is the speed the current track plays at, at its own pitch, under
// its mood's tape: what the engine takes as its speed.
func (p *Player) tempo() float64 { return p.s.Tempo() }

// Tempo returns the speed the current track plays at under its mood's
// tape, at its own pitch: Speed over Shift.
func (s State) Tempo() float64 {
	if s.Shift <= 0 || s.Shift == 1 {
		return s.Speed
	}
	return s.Speed / s.Shift
}
