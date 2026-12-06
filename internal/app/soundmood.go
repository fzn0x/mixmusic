package app

import (
	"sync/atomic"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/player"
)

// The sound moods (#547): the engine plays the mood the player asks of the
// current track; a cast device plays none, and a listening room plays its
// tracks in step, with no tape.

// SetMood plays the track loaded in the sound mood m.
func (s engineStream) SetMood(m audio.Mood) { s.e.SetMood(m) }

// SetMood plays no mood: a cast device plays what MixMusic serves it, and
// takes only a rate, the speed set.
func (o *castOut) SetMood(audio.Mood) {}

// InStep reports whether the player plays in step with others: as the
// host of a listening room, or as a guest who follows one.
func (s playerServices) InStep() bool {
	return s.a.hostedRoom() != nil || s.a.room.following.Load()
}

var _ player.InStep = playerServices{}

// InStep reports whether the player plays in step with others, in a
// listening room: there, a sound mood plays no tape.
func (a *App) InStep() bool { return playerServices{a}.InStep() }

// watchStep has p take its sound mood again as it comes to play in step
// with others, as a room starts, or no longer.
func (a *App) watchStep(p *player.Player) {
	var was atomic.Bool
	a.OnRooms(func(string) {
		if now := (playerServices{a}).InStep(); was.Swap(now) != now {
			p.StepChanged()
		}
	})
}

// moodShift is the speed of the tape of the sound mood the player's
// current track plays in, in the rate it plays at: 1 for none.
func (a *App) moodShift() float64 {
	if p := a.goPlayer.Load(); p != nil {
		if s := p.State().Shift; s > 0 {
			return s
		}
	}
	return 1
}
