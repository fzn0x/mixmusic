package app

import (
	"errors"
	"strconv"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/upnp"
	"github.com/fzn0x/mixmusic/locales"
)

// A speed a cast device turns down (#652): Google Cast's
// SET_PLAYBACK_RATE asks only for a rate above 0, and a device may refuse
// one, as one under 0.5× may be, as a DLNA renderer may refuse any. The
// player tells it as the device does, rather than the log alone: the
// device plays on at the speed it had.

// speedRefuser is told of a speed the device turned down.
type speedRefuser interface{ SpeedRefused(speed float64) }

// turnedDown reports whether err is the device turning a speed down,
// rather than the network failing.
func turnedDown(err error) bool {
	var re *cast.RequestError
	return errors.As(err, &re) || errors.Is(err, upnp.ErrNoSpeed)
}

// refused tells the output's events that the device turned speed down.
func (o *castOut) refused(speed float64, err error) {
	if r, ok := o.events.(speedRefuser); ok && turnedDown(err) {
		r.SpeedRefused(speed)
	}
}

// SpeedRefused tells, through the player, that the device the player
// plays on turned speed down.
func (e castEvents) SpeedRefused(speed float64) {
	c := &e.a.cast
	c.mu.Lock()
	var name string
	if cur := c.active; cur != nil && e.out != nil && cur.out == e.out {
		name = cur.device.Name
	}
	c.mu.Unlock()
	if p := e.a.goPlayer.Load(); p != nil && name != "" {
		p.Tell(player.Notice{Message: locales.CastSpeedRefused(name, strconv.FormatFloat(speed, 'f', -1, 64)+"×")})
	}
}
