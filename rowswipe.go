package main

// Swiping a song's row (#672): the row slides sideways, under a pointer
// dragging it with Shift held, or two fingers scrolling a touchpad
// sideways over it, and lets go to do what the strip it uncovered says. In
// a list of tracks, to the right it plays the song next and to the left it
// adds it to the queue; in Up next, either way takes it out.
//
// Two gestures that start in a row are told apart from what the row
// already does by their first movement, as pull to refresh is (pullrefresh.go):
// the angle of what moved before the gesture went swipeSlop DIPs decides,
// and one that began mostly up or down stays a scroll, or a drag of the row,
// however far sideways it drifts after. A plain drag, without Shift, is
// still the row's reorder drag (panel.go, mixorder.go), which Shift held at
// the press turns off.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// swipeFar is how far a row slides, in DIPs, either way at most.
	swipeFar = 128
	// swipeArm is how far it slides to arm its action, and swipeDisarm how
	// far it must go back to disarm it: letting go decides.
	swipeArm, swipeDisarm = 80, 64
	// swipeSlop is how far a gesture moves before its angle decides, the
	// distance after which MyGo starts a drag of a row.
	swipeSlop = 4
	// swipeRest is how long scrolling stops for a touchpad's gesture to end.
	swipeRest = pullRest
)

// swipeAct is what a row does once slid to one side: its strip's icon and
// label, whether it takes something away, and what it runs.
type swipeAct struct {
	icon, label string
	danger      bool
	run         func()
}

// swipeActs are the actions of a row, by the side it slides to.
type swipeActs struct{ right, left swipeAct }

func (a swipeActs) any() bool { return a.right.run != nil || a.left.run != nil }

// of is the action of the side x is on.
func (a swipeActs) of(x float32) swipeAct {
	if x > 0 {
		return a.right
	}
	return a.left
}

// swipeMode is how far a gesture is told.
type swipeMode int

const (
	// swipeUndecided is a gesture that moved less than swipeSlop.
	swipeUndecided swipeMode = iota
	// swipeSliding is one that slides a row.
	swipeSliding
	// swipeRefused is one that began mostly up or down, or isn't one that
	// slides a row: it never does.
	swipeRefused
)

// swipePress is a press of a row with the pointer.
type swipePress struct {
	key string
	// shift is whether Shift was held as it began.
	shift  bool
	mode   swipeMode
	dx, dy float32
}

// rowSwipe is the swipe of the row under the pointer or the fingers, and
// the row that springs home after it.
type rowSwipe struct {
	// key is the row slid, which stays until it is home again, and by how
	// far it is slid to the right, negative to the left, while live: held by
	// a pointer or fingers, else it springs home. armed says letting go runs
	// the action of its side.
	key   string
	by    float32
	live  bool
	armed bool
	acts  swipeActs

	press swipePress

	// A touchpad's gesture: when its last scrolling came, and whether it was
	// momentum. held says it slides no row, until it ends. dx and dy are how
	// far it scrolled while its angle was told, and padding whether it slides
	// the row of key.
	last     time.Time
	momentum bool
	held     bool
	padding  bool
	dx, dy   float32
}

// slideTo slides the row to x, within swipeFar and the sides that have an
// action, and arms its action from swipeArm on, as far as swipeDisarm.
func (w *rowSwipe) slideTo(x float32) {
	x = max(-swipeFar, min(swipeFar, x))
	if x > 0 && w.acts.right.run == nil || x < 0 && w.acts.left.run == nil {
		x = 0
	}
	w.by = x
	switch a := abs32(x); {
	case a >= swipeArm:
		w.armed = true
	case a < swipeDisarm:
		w.armed = false
	}
}

// begin has the row key slide, with its actions.
func (w *rowSwipe) begin(key string, acts swipeActs) {
	w.key, w.acts, w.live, w.by, w.armed = key, acts, true, 0, false
}

// finish lets go of the row: it goes home, and does the action of its side
// if letting go decides it, which a gesture that was taken away doesn't.
func (w *rowSwipe) finish(decides bool) {
	if !w.live {
		return
	}
	act := w.acts.of(w.by)
	run := decides && w.armed && act.run != nil
	w.live, w.armed, w.by, w.padding = false, false, 0, false
	if run {
		act.run()
	}
}

// drag takes a move of the pointer pressing the row key, by dx, dy, as the
// frame builds it: the first movement decides whether the press slides the
// row.
func (w *rowSwipe) drag(key string, acts swipeActs, dx, dy float32) {
	p := &w.press
	if p.mode == swipeRefused || !p.shift {
		return
	}
	p.dx += dx
	p.dy += dy
	if p.mode == swipeUndecided {
		if abs32(p.dx)+abs32(p.dy) < swipeSlop {
			return
		}
		if abs32(p.dy) >= abs32(p.dx) {
			p.mode = swipeRefused
			return
		}
		p.mode = swipeSliding
		w.begin(key, acts)
	}
	w.slideTo(p.dx)
}

// swiped reports whether the press of the row key, now or a moment ago,
// moved enough to be a drag, one that Shift held at its press makes a swipe
// of, or leaves to nothing: it is no click, which a press that moves still
// is for MyGo, whose rows select, play and open on clicks.
func (w *rowSwipe) swiped(key string) bool {
	return w.press.key == key && w.press.shift && w.press.mode != swipeUndecided
}

// released tells the swipe that the press of the row key ended: the pointer
// let go, or the system took the press, which does nothing.
func (w *rowSwipe) released(key string, canceled bool) {
	if w.press.key != key {
		return
	}
	if w.press.mode == swipeSliding {
		w.finish(!canceled)
	}
	w.press = swipePress{}
}

// scroll takes the scrolling ev over the row key, as a touchpad does it,
// and reports whether it took it, which the page doesn't scroll by. As for
// pull to refresh, a gesture starts at the first scrolling after a rest
// of swipeRest, and ends once none came for it, or as the fingers leave,
// which macOS and Linux tell with an event that scrolls nothing, and macOS
// with the momentum that starts. What follows is the same gesture, which
// slides no row: Windows and Linux send a fling as plain scrolling.
//
// A gesture slides a row only if it is a touchpad's, with no modifier, not
// momentum, nothing inside the row scrolling sideways (inside), and its
// first movement is mostly sideways.
func (w *rowSwipe) scroll(key string, ev ui.InputEvent, acts swipeActs, inside bool) (taken bool) {
	if ev.DX == 0 && ev.DY == 0 {
		// The fingers left the touchpad.
		if w.padding && w.key == key {
			w.finish(true)
			w.held = true
			return true
		}
		return false
	}
	if ev.Time.Sub(w.last) >= swipeRest || w.momentum && !ev.Momentum {
		// A gesture starts, as the fingers come back on macOS. One that
		// went on unseen, as its row left, is let go without its action.
		if w.padding {
			w.finish(false)
		}
		w.held, w.dx, w.dy = false, 0, 0
	}
	w.last, w.momentum = ev.Time, ev.Momentum
	if w.padding {
		if w.key != key || ev.Momentum || ev.Mods != 0 {
			// The fingers left, with a fling.
			w.finish(w.key == key && ev.Momentum)
			w.held = true
			return w.key == key
		}
		w.slideTo(w.by - ev.DX)
		return true
	}
	if w.held {
		return false
	}
	if !ev.Precise || ev.Momentum || ev.Mods != 0 || inside || !acts.any() {
		w.held = true
		return false
	}
	w.dx += ev.DX
	w.dy += ev.DY
	if abs32(w.dx)+abs32(w.dy) < swipeSlop {
		return false
	}
	if abs32(w.dy) >= abs32(w.dx) {
		// It began mostly up or down: it scrolls, whatever it does after.
		w.held = true
		return false
	}
	w.begin(key, acts)
	w.padding = true
	// The view moves right as the content slides left.
	w.slideTo(-w.dx)
	return true
}

// fingersLeft takes the event that the fingers left the touchpad, as the
// page or the panel around the rows gets it, and ends the gesture of a row:
// it scrolls nothing, so that no row may be the one it comes to. It reports
// false, which leaves the event to the page's pull to refresh.
func (w *rowSwipe) fingersLeft(ev ui.InputEvent) bool {
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if ev.Kind == ui.InputScroll && ev.DX == 0 && ev.DY == 0 && w.padding {
		w.finish(true)
		w.held = true
	}
	return false
}

// rest lets go of a touchpad's gesture of the row key that no scrolling
// came for since swipeRest, by now, and reports how much longer it has to
// wait, or 0 when it isn't one.
func (w *rowSwipe) rest(key string, now time.Time) time.Duration {
	if !w.padding || w.key != key {
		return 0
	}
	if left := swipeRest - now.Sub(w.last); left > 0 {
		return left
	}
	w.finish(true)
	w.held = true
	return 0
}

// swipes reports whether the row key, whose element is row, may be swiped
// in this frame: while the pointer is over it, or it is pressed or slid.
// Only that row is built to swipe, as the others are in the way of nothing.
func (s *shell) swipes(row ui.Element, key string) bool {
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	return !onPhone && (row.Hovered() || s.swipe.key == key || s.swipe.press.key == key)
}

// swipeTrack is swipeRow of the row key of the track t in a list.
func (s *shell) swipeTrack(row ui.Element, key string, t media.Track) float32 {
	if !s.swipes(row, key) {
		return 0
	}
	return s.swipeRow(row, key, s.trackSwipeActs(t))
}

// swipeEntry is swipeRow of the row key of the entry it of Up next.
func (s *shell) swipeEntry(row ui.Element, key string, it player.Item, current bool) float32 {
	if !s.swipes(row, key) {
		return 0
	}
	return s.swipeRow(row, key, s.queueSwipeActs(it, current))
}

// dragsRow reports whether the row may be dragged to reorder: not once
// Shift is held, which swipes it, but a drag that began stays one.
func dragsRow(row ui.Element) bool {
	c := ui.Current()
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	return c.Modifiers()&ui.Shift == 0 || row.Dragging()
}

// swipeRow makes row, of the key key, slide as the user swipes it, and
// returns how far it is slid now, for swipeStrip to uncover. It does
// nothing for a row without actions.
func (s *shell) swipeRow(row ui.Element, key string, acts swipeActs) float32 {
	c := ui.Current()
	if !acts.any() {
		return 0
	}
	w := &s.swipe
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	row.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		return ev.Kind == ui.InputScroll && w.scroll(key, ev, acts, false)
	})
	// TODO(mygo 1.0): PressedButton is gone: read Button of .OnPointer's ui.PointerEvent
	if button, ok := row.PressedButton(); ok && button == 0 {
		// Shift held as the press began, not later, makes it a swipe.
		if w.press.key != key {
			w.press = swipePress{key: key, shift: c.Modifiers()&ui.Shift != 0}
		}
		if w.press.shift {
			// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
			dx, dy, _ := row.Dragged()
			w.drag(key, acts, dx, dy)
		}
	} else if w.press.key == key {
		// TODO(mygo 1.0): PressCanceled is gone: .OnPointer's ui.PointerEvent with Kind ui.PointerCancel
		w.released(key, row.PressCanceled())
	}
	if left := w.rest(key, c.Now()); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
	}
	if w.key != key {
		return 0
	}
	if w.live {
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		return row.Jump("swipe", w.by)
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	x := row.AnimateTo("swipe", 0, s.lk.spring(true))
	if x == 0 {
		w.key = ""
	}
	return x
}

// swipeStrip is what a row slid by x uncovers, in the row: a strip, as wide
// as it slid, with the icon and the label of the action of that side,
// which its colour deepens for as the action arms. It builds nothing while
// the row is home.
func (s *shell) swipeStrip(key string, x float32, acts swipeActs) {
	if x == 0 || s.swipe.key != key {
		return
	}
	k := &s.lk
	act := acts.of(x)
	if act.run == nil {
		return
	}
	armed := s.swipe.armed && s.swipe.live
	ink, fill := k.text, k.accent.Alpha(0.28)
	switch {
	case act.danger && armed:
		ink, fill = style.RGB(255, 255, 255), k.danger
	case act.danger:
		fill = k.danger.Alpha(0.28)
	case armed:
		ink, fill = k.accentText, k.accent
	}
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	strip := ui.Row().Key("swipe-strip").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(abs32(x)), style.Overflow(style.Clip), style.Radius(k.radiusSm), style.Background(fill), style.Align(style.Center), style.Padding(0, 16), style.Gap(8))
	if x > 0 {
		// Slid to the right: the strip is on the left, against the row.
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		strip.Left(-x).Justify(style.End)
	} else {
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		strip.Right(x).Justify(style.Start)
	}
	strip.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(act.icon)).Style(style.FontSize(18), style.TextColor(ink), style.NoShrink(true))
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(act.label)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
	})
}

// trackSwipeActs are the actions of the row of a track in a list: to the
// right it plays the track next, to the left it adds it to the queue.
func (s *shell) trackSwipeActs(t media.Track) swipeActs {
	return swipeActs{
		right: swipeAct{icon: "queueNext", label: locales.PanelPlayNext(), run: func() { s.playNextTrack(t) }},
		left:  swipeAct{icon: "queueAdd", label: locales.PanelAddToQueue(), run: func() { s.queueTrack(t) }},
	}
}

// queueSwipeActs are the actions of the entry it of Up next: either way
// takes it out, but for the entry that plays, which never slides.
func (s *shell) queueSwipeActs(it player.Item, current bool) swipeActs {
	if current {
		return swipeActs{}
	}
	out := swipeAct{icon: "trash", label: locales.SwipeRemove(), danger: true, run: func() { s.takeFromQueue(it.UID, it.Track.Title) }}
	return swipeActs{right: out, left: out}
}
