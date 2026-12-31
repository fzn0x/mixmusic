package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Dragging a row of a list the user arranges by its grip, on phones, tablets
// and TVs (#1244). MyGo's own drags wait there for a finger held still, so that
// a swipe from a row scrolls the list. A grip is for nothing but dragging, and
// takes the finger at once: the row follows it, the accent's line shows on the
// row whose place it would take, and near an edge of the page the page scrolls.

// gripDrag is a row dragged by its grip, and the key of the row it is over, ""
// for none.
type gripDrag struct {
	arrangeDrag
	onto string
}

// gripEdge is how near an edge of the page, in DIPs, the finger scrolls it,
// faster nearer, and gripStep how often: as MyGo's own drags do.
const (
	gripEdge = 32
	gripStep = 16 * time.Millisecond
)

// grips are the rows dragged by their grips: the one dragged now, and the rows
// there are.
type grips struct {
	now  *ui.Signal[gripDrag]
	rows map[arrangeDrag]ui.Element
}

// gripped is the row dragged by its grip now, the zero value for none.
func (s *shell) gripped() *ui.Signal[gripDrag] {
	if s.home.grips.now == nil {
		s.home.grips.now = ui.NewSignal(gripDrag{})
		s.home.grips.rows = map[arrangeDrag]ui.Element{}
	}
	return s.home.grips.now
}

// gripRow has row, the row of key in a, follow the finger that drags its grip,
// and show line, the accent's, while another is dragged over it. It returns what
// the grip does with the finger.
func (s *shell) gripRow(a arrangement, key string, row ui.Element, line func(d arrangeDrag) orderLine) func(ui.PointerEvent) {
	c, now, me := ui.Current(), s.gripped(), arrangeDrag{a.list, key}
	rows := s.home.grips.rows
	rows[me] = row
	moved := ui.NewSignal[float32](0)
	dragged := func() bool { return now.Get().arrangeDrag == me }
	row.Style(s.lifted(dragged), style.When(dragged, style.ZIndex(1), style.Opacity(0.75)), style.Y(moved),
		orderLook(s.lk.accent, func() orderLine {
			if d := now.Get(); d.onto == key && d.list == a.list {
				return line(d.arrangeDrag)
			}
			return lineNone
		}))

	// from is where the finger pressed the grip, at where it is, and top where
	// the row was then, which goes as the page scrolls.
	var from, at, top float32
	held, stop := false, func() {}
	follow := func() {
		moved.Set(at - from - (row.LayoutBounds().Y - top))
		d := gripDrag{arrangeDrag: me}
		for i, e := range a.shown {
			if o, ok := rows[arrangeDrag{a.list, e.Key}]; ok && e.Key != key {
				// Past either end of the list it goes first or last.
				b := o.LayoutBounds()
				if (at >= b.Y || i == 0) && (at < b.Y+b.H || i == len(a.shown)-1) {
					d.onto = e.Key
				}
			}
		}
		now.Set(d)
	}
	var scroll func()
	scroll = func() {
		stop = func() {}
		if by := s.gripScroll(at); by != 0 {
			sc := s.scrollOf(s.hereNow())
			was := ui.Untrack(sc.Y)
			if to := min(max(was+by, 0), ui.Untrack(sc.MaxY)); to != was {
				sc.ScrollTo(ui.Untrack(sc.X), to)
				// The rows are laid out where they went by the next step.
				stop = c.After(gripStep, func() { follow(); scroll() })
			}
		}
	}
	end := func() {
		stop()
		stop, held = func() {}, false
		moved.Set(0)
		if now.Peek().arrangeDrag == me {
			now.Set(gripDrag{})
		}
	}
	ui.OnCleanup(func() {
		stop()
		if rows[me] == row { // the row made in its place may have come already
			delete(rows, me)
		}
		if held && now.Peek().arrangeDrag == me {
			now.Set(gripDrag{})
		}
	})
	return func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				from, at, top, held = ev.Window.Y, ev.Window.Y, row.LayoutBounds().Y, true
			}
		case ui.PointerMove:
			if !held {
				return
			}
			at = ev.Window.Y
			if !ui.Untrack(dragged) && max(at-from, from-at) < 4 {
				return // no more than a tap wavers
			}
			follow()
			stop()
			scroll()
		case ui.PointerRelease:
			if !held {
				return
			}
			d := now.Peek()
			end()
			if d.arrangeDrag == me && d.onto != "" {
				s.arrangeMoved(a, key, d.onto)
			}
		case ui.PointerCancel:
			end()
		}
	}
}

// gripScroll is how far a step scrolls the page while the finger that drags a
// grip is at y in the window: back near its top, on near its foot, and not at
// all between.
func (s *shell) gripScroll(y float32) float32 {
	box := s.hereNow().scrolls.LayoutBounds()
	if box.H <= 0 {
		return 0
	}
	top := box.Y + ui.Untrack(s.topRoom) + gripEdge
	foot := box.Y + box.H - ui.Untrack(s.footRoom) - gripEdge
	switch {
	case y < top:
		return -min(top-y, 2*gripEdge) / 2
	case y > foot:
		return min(y-foot, 2*gripEdge) / 2
	}
	return 0
}
