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
	// ended is set once the pointer let go: the press stays a moment, for the
	// click that follows to tell it was a swipe (swiped).
	ended bool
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

	// keyN, byN, liveN and armedN follow key, by, live and armed, which the
	// rows and their strips show (sync).
	keyN          *ui.Signal[string]
	byN           *ui.Signal[float32]
	liveN, armedN *ui.Signal[bool]
}

// sigs makes the signals of the swipe, as the first row asks for them.
func (w *rowSwipe) sigs() *rowSwipe {
	if w.keyN == nil {
		w.keyN, w.byN = ui.NewSignal(w.key), ui.NewSignal(w.by)
		w.liveN, w.armedN = ui.NewSignal(w.live), ui.NewSignal(w.armed)
	}
	return w
}

// sync tells the rows of the swipe as it is now: from a handler.
func (w *rowSwipe) sync() {
	if w.keyN == nil {
		return
	}
	w.keyN.Set(w.key)
	w.byN.Set(w.by)
	w.liveN.Set(w.live)
	w.armedN.Set(w.armed)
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
	w.press.ended = true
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
func (w *rowSwipe) scroll(key string, ev ui.ScrollEvent, now time.Time, acts swipeActs, inside bool) (taken bool) {
	if ev.DX == 0 && ev.DY == 0 {
		// The fingers left the touchpad.
		if w.padding && w.key == key {
			w.finish(true)
			w.held = true
			return true
		}
		return false
	}
	if now.Sub(w.last) >= swipeRest || w.momentum && !ev.Momentum {
		// A gesture starts, as the fingers come back on macOS. One that
		// went on unseen, as its row left, is let go without its action.
		if w.padding {
			w.finish(false)
		}
		w.held, w.dx, w.dy = false, 0, 0
	}
	w.last, w.momentum = now, ev.Momentum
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
func (w *rowSwipe) fingersLeft(ev ui.ScrollEvent) bool {
	if ev.DX == 0 && ev.DY == 0 && w.padding {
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

// swipeTrack is swipeRow of the row key of the track t in a list.
func (s *shell) swipeTrack(row ui.Element, key string, t media.Track) func() float32 {
	return s.swipeRow(row, key, s.trackSwipeActs(t))
}

// swipeEntry is swipeRow of the row key of the entry it of Up next.
func (s *shell) swipeEntry(row ui.Element, key string, it player.Item, current bool) func() float32 {
	return s.swipeRow(row, key, s.queueSwipeActs(it, current))
}

// dragsRow reports whether the row may be dragged to reorder: not once
// Shift is held, which swipes it. A row decides as it is made; a drag that
// began with Shift held slides the row (swipeRow) and drops nothing.
func dragsRow(row ui.Element) bool { return true }

// swipeLook is what a row follows of the swipe: whether it is the row slid,
// by how far, and whether a pointer or fingers hold it.
type swipeLook struct {
	mine bool
	by   float32
	live bool
}

// swipeRow makes row, of the key key, slide as the user swipes it, and
// returns how far it is slid now, as a function a binding follows, for
// swipeStrip to uncover. It does nothing for a row without actions, nor on
// a phone, whose rows swipe no further than MyGo's own.
func (s *shell) swipeRow(row ui.Element, key string, acts swipeActs) func() float32 {
	none := func() float32 { return 0 }
	if onPhone || !acts.any() {
		return none
	}
	c := ui.Current()
	w := s.swipe.sigs()
	// A touchpad's gesture ends once no scrolling came for swipeRest.
	var cancel func()
	var wait func(d time.Duration)
	wait = func(d time.Duration) {
		if cancel != nil {
			cancel()
		}
		cancel = c.After(d, func() {
			cancel = nil
			if left := w.rest(key, c.Now()); left > 0 {
				wait(left)
			}
			w.sync()
		})
	}
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	row.OnScroll(func(ev ui.ScrollEvent) bool {
		taken := w.scroll(key, ev, c.Now(), acts, false)
		if w.padding && w.key == key {
			wait(swipeRest)
		}
		w.sync()
		return taken
	})
	var lx, ly float32
	row.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			// Shift held as the press began, not later, makes it a swipe.
			w.press = swipePress{key: key, shift: ev.Mods&ui.Shift != 0}
			lx, ly = ev.Window.X, ev.Window.Y
		case ui.PointerMove:
			if ev.Button != 0 || w.press.key != key || !w.press.shift || w.press.ended {
				return
			}
			dx, dy := ev.Window.X-lx, ev.Window.Y-ly
			lx, ly = ev.Window.X, ev.Window.Y
			w.drag(key, acts, dx, dy)
			w.sync()
		case ui.PointerRelease, ui.PointerCancel:
			if w.press.key != key || w.press.ended {
				return
			}
			w.released(key, ev.Kind == ui.PointerCancel)
			w.sync()
			// The click that follows the release still tells it was a swipe.
			c.Post(func() {
				if w.press.key == key && w.press.ended {
					w.press = swipePress{}
				}
			})
		}
	})
	x := ui.NewAnimated(0, s.lk.spring(true))
	mine := func() bool { return w.keyN.Get() == key }
	ui.Watch(func() swipeLook {
		if !mine() {
			return swipeLook{}
		}
		return swipeLook{true, w.byN.Get(), w.liveN.Get()}
	}, func(v, _ swipeLook) {
		switch {
		case !v.mine:
			x.Jump(0)
		case v.live:
			x.Jump(v.by)
		default:
			x.Animate(0, s.lk.spring(true))
		}
	})
	// Home again, the row lets the swipe go.
	ui.Watch(func() bool { return mine() && !w.liveN.Get() && x.Get() == 0 }, func(home, _ bool) {
		if home && w.key == key {
			w.key = ""
			w.sync()
		}
	})
	return x.Get
}

// swipeStrip is what a row slid by slid() uncovers, in the row: a strip, as
// wide as it slid, with the icon and the label of the action of that side,
// which its colour deepens for as the action arms. The caller builds it
// while the row isn't home.
func (s *shell) swipeStrip(key string, slid func() float32, acts swipeActs) {
	k := &s.lk
	w := s.swipe.sigs()
	act := func() swipeAct { return acts.of(slid()) }
	armed := func() bool { return w.armedN.Get() && w.liveN.Get() }
	ink := func() style.Color {
		switch a := act(); {
		case a.danger && armed():
			return style.RGB(255, 255, 255)
		case a.danger:
			return k.text
		case armed():
			return k.accentText
		}
		return k.text
	}
	fill := func() style.Color {
		switch a := act(); {
		case a.danger && armed():
			return k.danger
		case a.danger:
			return k.danger.Alpha(0.28)
		case armed():
			return k.accent
		}
		return k.accent.Alpha(0.28)
	}
	strip := ui.Row().Key("swipe-strip").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Overflow(style.Clip), style.Radius(k.radiusSm), style.Align(style.Center), style.Padding(0, 16), style.Gap(8),
		style.Width(func() float32 { return abs32(slid()) }), style.Background(fill),
		style.Dynamic(func() style.Attr {
			if x := slid(); x > 0 {
				// Slid to the right: the strip is on the left, against the row.
				return style.Of(style.Left(-x), style.Justify(style.End))
			} else {
				return style.Of(style.Right(x), style.Justify(style.Start))
			}
		}))
	strip.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(act().icon) }).Style(style.FontSize(18), style.TextColor(ink), style.NoShrink(true))
		ui.Text(func() string { return k.words(act().label) }).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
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
