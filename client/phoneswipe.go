package main

// Swiping a song's row aside on a phone (#912): the row follows the finger
// sideways and rests over the buttons it uncovers, or back in its place. It
// is MyGo's mobile.SwipeRow (MIT License, Copyright (c) 2026 MyGo
// contributors) but for where it rests (#1782). SwipeRow takes the finger's
// speed from when it hears its touches, which a phone hands over several at
// once: a slow finger seemed a fast one, or one that turned as it lifted,
// and the row went back, or across to the buttons of its other side.
// pageDrag, which the now playing sheet and its pages follow, knows better,
// and here a swipe opens the side it lifts on alone, and closes an open row.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// asideButton is how wide a button behind a row is, in DIPs.
	asideButton = 80
	// asideThrow is for how long, in seconds, a row goes on at the speed the
	// finger let it go with, as far as a scrolled list goes.
	asideThrow = 0.15
	// asideTap is how far a finger moves, in DIPs, and still taps.
	asideTap = 8
)

// asideAct is a button behind a row: its label, and what it runs.
type asideAct struct {
	label string
	run   func()
}

// asideActs are the buttons behind a row: lead shows as it goes toward its
// line's end, trail as it goes toward its start.
type asideActs struct{ lead, trail []asideAct }

// rowAside is how a row rests, and the finger that moves it from there.
type rowAside struct {
	// rest is how far toward its line's end it rests, in DIPs: over the
	// buttons of lead above 0, over those of trail below.
	rest *ui.Signal[float32]
	// lead and trail are how far it opens either way.
	lead, trail float32
	// side is 1 where its line goes left to right, -1 where right to left.
	side float32
	drag *pageDrag
	// moved tells that the last press moved past a tap.
	moved bool
}

// newRowAside is a row in its place, in the view being made.
func newRowAside(acts asideActs) *rowAside {
	r := &rowAside{
		rest: ui.NewSignal[float32](0),
		lead: float32(len(acts.lead)) * asideButton, trail: float32(len(acts.trail)) * asideButton,
		side: 1,
		drag: &pageDrag{c: ui.Current(), at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)},
	}
	if lineWay() == ui.RightToLeft {
		r.side = -1
	}
	// From where it rests: an open row goes back to its place at most, and
	// past that a third as far.
	r.drag.bounds = func() (float32, float32) {
		rest := r.rest.Peek()
		lo, hi := -r.trail-rest, r.lead-rest
		switch {
		case rest > 0:
			lo = -rest
		case rest < 0:
			hi = -rest
		}
		if r.side < 0 {
			return -hi, -lo
		}
		return lo, hi
	}
	r.drag.release = func(pos, velocity float32) {
		r.rest.Set(r.settles(r.side*pos, r.side*velocity))
	}
	return r
}

func (r *rowAside) close()     { r.rest.Set(0) }
func (r *rowAside) open() bool { return r.rest.Get() != 0 }

// settles is where the row rests that the finger let go of pos from where it
// rested, at velocity, both toward its line's end: over the buttons it shows
// then, where it is on its way to more than half of them, or in its place.
func (r *rowAside) settles(pos, velocity float32) float32 {
	rest := r.rest.Peek()
	at := rest + pos
	to := at + velocity*asideThrow
	switch {
	case rest >= 0 && at > 0 && to > r.lead/2:
		return r.lead
	case rest <= 0 && at < 0 && to < -r.trail/2:
		return -r.trail
	}
	return 0
}

func (r *rowAside) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		r.moved = false
	case ui.PointerMove:
		r.moved = r.moved || !fingerAway(ev) && abs32(ev.Window.X-r.drag.from) > asideTap
	}
	r.drag.pointer(ev)
}

var (
	// asideSettles is how a row settles where it rests, and asideCovers how
	// its buttons leave as it closes over them: clipped from its side.
	asideSettles = &ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}
	asideCovers  = &ui.Transition{Animation: ui.Snappy, ClipInset: true}
)

// phoneRow shows content as a row that a finger swipes aside to the buttons
// of acts; a finger going down the list scrolls that instead. content may
// close the row, or ask whether it is open.
func phoneRow(acts asideActs, content func(r *rowAside)) ui.Element {
	r := newRowAside(acts)
	box := ui.Box().BaseStyle(style.Width(style.Fill), style.Overflow(style.Clip))
	r.drag.landsOn(box)
	// The buttons are there only while the row is off its place: behind one
	// at rest, a line of their color shows at its edges as Android stretches
	// a list.
	off := ui.NewMemo(func() bool { return r.drag.dragging.Get() || r.open() })
	box.Children(func() {
		ui.Show(off, func() {
			r.buttons(acts.lead, false)
			r.buttons(acts.trail, true)
		})
		ui.Box().Style(style.Dynamic(func() style.Attr {
			moves := asideSettles
			if r.drag.dragging.Get() {
				moves = nil
			}
			return style.Of(style.Width(style.Fill), style.Background(style.Palette.Background),
				style.X(r.side*r.rest.Get()+r.drag.at.Get()), style.Scale(1), ui.Animate(moves))
		})).DragAxis(style.Horizontal).OnPointer(r.pointer).OnClick(func() {
			// A tap on an open row closes it.
			if !r.moved && r.rest.Peek() != 0 {
				r.close()
			}
		}).Children(func() { content(r) })
	})
	return box
}

// buttons shows list behind the row, at the end of its line or the start.
func (r *rowAside) buttons(list []asideAct, end bool) {
	if len(list) == 0 {
		return
	}
	at, leaves := style.InsetStart(0), style.Inset{Right: 100, Percent: true}
	if end {
		at = style.InsetEnd(0)
	}
	if end == (r.side > 0) { // at the right
		leaves = style.Inset{Left: 100, Percent: true}
	}
	ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), at, style.Align(style.Stretch),
		style.Exit(style.ClipInset(leaves)), ui.Animate(asideCovers)).Children(func() {
		for _, a := range list {
			ui.Row().Style(style.Width(asideButton), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.Accent)).
				Role(ui.RoleButton).Label(a.label).OnClick(func() {
				r.close()
				a.run()
			}).Children(func() {
				ui.Text(a.label).Style(style.TextColor(style.RGB(255, 255, 255)), style.FontSize(14), style.TextAlign(style.Center))
			})
		}
	})
}
