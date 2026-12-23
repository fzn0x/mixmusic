package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// frameClock keeps the time of the frames of a picture that moves: the
// GIF of a cover (movingcover.go) and the GIF behind the window
// (ownground.go) paint their frames in a Draw closure, each frame as it
// comes due by the painter's time, which asks with After for the frame that
// shows the next. A window that is hidden or minimized, or a page that
// doesn't show the picture, paints nothing, so its clock stops with it.
type frameClock struct {
	// pos is how long the frame shown has shown, of end, how long it
	// shows; drawn is when it last painted while it played.
	pos, end time.Duration
	drawn    time.Time
}

const (
	// gifSlack is how early a frame may show: the display's frames come
	// at times of their own.
	gifSlack = time.Millisecond
	// gifLate is how late a frame may be painted and still keep the GIF's
	// time, rather than go on from where it was.
	gifLate = 250 * time.Millisecond
	// gifCatchUp bounds the frames a paint draws to keep the GIF's time,
	// each over the one before.
	gifCatchUp = 4
)

// run moves the clock to the painter's time while playing, and asks for
// the frame that shows the next. Frames keep to the GIF's time, those that
// came due meanwhile passed over, up to gifCatchUp of them; one painted
// long after it was due, as once the window shows again, shows the next
// frame from its start. next shows the next frame, and says how long it
// shows: false leaves the one shown, still. run says whether it plays on.
func (f *frameClock) run(p *ui.Painter, playing bool, next func() (time.Duration, bool)) bool {
	if !playing {
		f.drawn = time.Time{}
		return true
	}
	now := p.Now()
	if !f.drawn.IsZero() && now.After(f.drawn) {
		if since := now.Sub(f.drawn); since-(f.end-f.pos) > gifLate {
			f.pos = f.end
		} else {
			f.pos += since
		}
	}
	f.drawn = now
	for n := 0; f.pos+gifSlack >= f.end; n++ {
		if n == gifCatchUp {
			f.pos = 0
			break
		}
		f.pos -= f.end
		end, ok := next()
		if !ok {
			return false
		}
		f.end = end
	}
	p.RepaintAfter(max(f.end-f.pos, 0))
	return true
}
