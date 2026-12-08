package app

import (
	"context"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/upnp"
)

// refusingSession is a cast session that turns every speed down, as err.
type refusingSession struct {
	*fakeSession
	err error
}

func (r refusingSession) SetRate(context.Context, float64) error { return r.err }

// refusalEvents are the events of a cast output that hear of the speeds
// the device turned down.
type refusalEvents struct {
	heardEvents
	refused chan float64
}

func (r *refusalEvents) SpeedRefused(speed float64) { r.refused <- speed }

// TestCastSpeedRefused tells of a speed the device turned down, as Google
// Cast's and a DLNA renderer's refusals say, and not of a network that
// failed.
func TestCastSpeedRefused(t *testing.T) {
	for _, c := range []struct {
		err  error
		told bool
	}{{&cast.RequestError{Type: "INVALID_REQUEST"}, true}, {upnp.ErrNoSpeed, true}, {context.DeadlineExceeded, false}} {
		ev := &refusalEvents{refused: make(chan float64, 1)}
		o := newCastOut(ev)
		o.start(refusingSession{&fakeSession{volume: cast.Volume{Level: 0.5}}, c.err})
		o.SetSpeed(0.2)
		select {
		case got := <-ev.refused:
			if !c.told || got != 0.2 {
				t.Errorf("%v: told of %v", c.err, got)
			}
		case <-time.After(200 * time.Millisecond):
			if c.told {
				t.Errorf("%v: not told", c.err)
			}
		}
		o.close()
	}
}
