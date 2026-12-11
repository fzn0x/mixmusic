package app

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
)

// SetLoop has the engine repeat the part of the track from from to to, as
// player.Looper.
func (s engineStream) SetLoop(from, to time.Duration) bool { return s.e.SetLoop(from, to) }

// ClearLoop has the engine play the track on past the part it repeats.
func (s engineStream) ClearLoop() { s.e.ClearLoop() }

var _ player.Looper = engineStream{}

// SetLoop passes the loop on to the stream roomStream wraps, which embeds
// the player.Stream interface, whose methods hold no SetLoop (see
// SetSkips).
func (s roomStream) SetLoop(from, to time.Duration) bool {
	lp, ok := s.Stream.(player.Looper)
	return ok && lp.SetLoop(from, to)
}

// ClearLoop passes it on too.
func (s roomStream) ClearLoop() {
	if lp, ok := s.Stream.(player.Looper); ok {
		lp.ClearLoop()
	}
}

var _ player.Looper = roomStream{}
