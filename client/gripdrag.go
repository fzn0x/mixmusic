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

// grips are the rows dragged by their grips: the one dragged now, how far from
// its place it shows, and the rows there are.
type grips struct {
	now   *ui.Signal[gripDrag]
	moved *ui.Signal[float32]
	rows  map[gripKey]ui.Element
	hold  *gripHold
}

// gripKey is a row of a page: the history may keep Home twice, each with rows
// of its own, scrolled to a place of its own.
type gripKey struct {
	page *pageHere
	arrangeDrag
}

// gripHold is a finger on a grip. It outlives the rows, which are made again as
// a shelf loads: MyGo then has the finger press the grip that lies where it went
// down, another row's once the page scrolled, and that one goes on with the row
// the finger took.
type gripHold struct {
	drag arrangeDrag
	// on is the row whose grip hears the finger, and lost is set once that went,
	// until another does.
	on   ui.Element
	lost bool
	// from is where the finger went down, at where it is, and top where the row
	// it took was then, which goes as the page scrolls. going is set once it
	// moved more than a tap wavers.
	from  ui.Point
	at    float32
	top   float32
	going bool
	// stop stops the page scrolling.
	stop func()
}

// gripped is the row dragged by its grip now, the zero value for none.
func (s *shell) gripped() *ui.Signal[gripDrag] {
	g := &s.home.grips
	if g.now == nil {
		g.now, g.moved, g.rows = ui.NewSignal(gripDrag{}), ui.NewSignal[float32](0), map[gripKey]ui.Element{}
	}
	return g.now
}

// gripRow has row, the row of key in a, follow the finger that drags its grip,
// and show line, the accent's, while another is dragged over it. It returns what
// the grip does with the finger.
func (s *shell) gripRow(a arrangement, key string, row ui.Element, line func(d arrangeDrag) orderLine) func(ui.PointerEvent) {
	c, now, me := ui.Current(), s.gripped(), arrangeDrag{a.list, key}
	g := &s.home.grips
	page := s.hereBuilt()
	at := func(d arrangeDrag) gripKey { return gripKey{page, d} }
	g.rows[at(me)] = row
	row.ObserveInput(func(ev ui.InputEvent) {
		// Another finger, and not MyGo's press of the same one.
		if h := g.hold; ev.Kind == ui.InputPointerDown && h != nil && h.lost {
			g.hold = nil
		}
	})
	dragged := func() bool { return now.Get().arrangeDrag == me }
	row.Style(s.lifted(dragged), style.When(dragged, style.ZIndex(1), style.Opacity(0.75)),
		style.Y(func() float32 {
			if !dragged() {
				return 0
			}
			return g.moved.Get()
		}),
		orderLook(s.lk.accent, func() orderLine {
			if d := now.Get(); d.onto == key && d.list == a.list {
				return line(d.arrangeDrag)
			}
			return lineNone
		}))

	follow := func(h *gripHold) {
		took, ok := g.rows[at(h.drag)]
		if !ok || took.LayoutBounds().H == 0 {
			return // gone, or made again and not laid out yet
		}
		g.moved.Set(h.at - h.from.Y - (took.LayoutBounds().Y - h.top))
		d := gripDrag{arrangeDrag: h.drag}
		for i, e := range a.shown {
			if o, ok := g.rows[at(arrangeDrag{a.list, e.Key})]; ok && e.Key != h.drag.key {
				// Past either end of the list it goes first or last.
				b := o.LayoutBounds()
				if (h.at >= b.Y || i == 0) && (h.at < b.Y+b.H || i == len(a.shown)-1) {
					d.onto = e.Key
				}
			}
		}
		now.Set(d)
	}
	var scroll func(h *gripHold)
	scroll = func(h *gripHold) {
		h.stop()
		h.stop = func() {}
		if by := s.gripScroll(h.at); by != 0 {
			sc := s.scrollOf(s.hereNow())
			was := ui.Untrack(sc.Y)
			if to := min(max(was+by, 0), ui.Untrack(sc.MaxY)); to != was {
				sc.ScrollTo(ui.Untrack(sc.X), to)
				// The rows are laid out where they went by the next step.
				h.stop = c.After(gripStep, func() { follow(h); scroll(h) })
			}
		}
	}
	ui.OnCleanup(func() {
		if g.rows[at(me)] == row { // the row made in its place may have come already
			delete(g.rows, at(me))
		}
		if h := g.hold; h != nil && h.on == row {
			h.lost = true
			g.rest(h)
		}
	})
	return func(ev ui.PointerEvent) {
		h := g.hold
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if h != nil && h.lost && ev.Pointer == ui.PointerTouch && ev.Window == h.from {
				// The same finger. Where the row it took is gone, it drags none.
				if h.drag.list == a.list && shelfAt(a.shown, h.drag.key) >= 0 {
					h.on, h.lost = row, false
				}
				return
			}
			g.hold = &gripHold{drag: me, on: row, from: ev.Window, at: ev.Window.Y, top: row.LayoutBounds().Y, stop: func() {}}
		case ui.PointerMove:
			if h == nil || h.on != row || h.lost || fingerAway(ev) {
				return
			}
			h.at = ev.Window.Y
			if !h.going && max(h.at-h.from.Y, h.from.Y-h.at) < 4 {
				return // no more than a tap wavers
			}
			h.going = true
			follow(h)
			scroll(h)
		case ui.PointerRelease, ui.PointerCancel:
			if h == nil || h.on != row || h.lost {
				return
			}
			d := now.Peek()
			g.rest(h)
			g.hold = nil
			if ev.Kind == ui.PointerRelease && d.arrangeDrag == h.drag && d.onto != "" {
				s.arrangeMoved(a, h.drag.key, d.onto)
			}
		}
	}
}

// rest puts the row that h drags back in its place, and stops the page.
func (g *grips) rest(h *gripHold) {
	h.stop()
	h.stop = func() {}
	g.moved.Set(0)
	g.now.Set(gripDrag{})
}

// gripLeft ends the drag of a grip as its page is left, by a key or a link: the
// finger still down drags nothing any more, back on that page either.
func (s *shell) gripLeft() {
	g := &s.home.grips
	if h := g.hold; h != nil {
		g.hold = nil
		g.rest(h)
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
