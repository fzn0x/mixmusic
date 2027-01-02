package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// A shelf under a finger, or on its way from a click of its arrow, scrolls on
// as an answer comes in (#1935). MyGo drops the swipe and the glide of what is
// made again, so the islands of the shelf's page, once made, stay as they are
// until the shelf rests, and are made again then (waitsForShelf); so do the
// downloads (heldForShelf). What the user does meanwhile waits for nothing: a
// click, a tap or a key lets them go on, once what it is for heard it
// (shelfHears). A page whose colours changed is made again at once, for its
// words to read on the new ground.

const (
	// shelfLook is how often a shelf that scrolls is looked at. Where it was at
	// the look before, twice, it rests: a window busy for a moment shows no
	// frame between two looks.
	shelfLook = 100 * time.Millisecond
	// shelfHoldMost is the longest an island waits for a shelf: a finger may
	// stay on it, and its lift may never be told.
	shelfHoldMost = 4 * time.Second
	// shelfNear is how near the end of its glide a shelf counts as there: the
	// glide's last point takes as long as the rest of it.
	shelfNear = 0.5
	// shelfTap is how far a finger may move in a tap: one that moved further
	// scrolled.
	shelfTap = 10
)

// shelfHold is the shelf that scrolls, and what waits for it.
type shelfHold struct {
	// page is the title of the shelf's page, which its parts share (partOf),
	// and st where the shelf is scrolled: nil while none scrolls.
	page *ui.Signal[string]
	st   *ui.ScrollState
	// fingers are on it. x is where it was at the last look, and still how many
	// looks in a row found it there.
	fingers int
	x       float32
	still   int
	// since is when an island first waited, zero while none does.
	since time.Time
	// next cancels the next look.
	next func()
	// holds counts the shelves held. pressed is the count as a key or the
	// pointer was last pressed, and at where the pointer was then.
	holds, pressed int
	at             ui.Point
	// freed has the islands that wait run again.
	freed *ui.Signal[int]
}

// waitsForShelf is what an island of pg runs before it makes its part: once it
// was made, it goes no further while a shelf of pg scrolls. A Dynamic that
// reads an Async that isn't ready keeps what it shows, and here runs again as
// the shelf rests.
func (s *shell) waitsForShelf(pg *pageCtx) func() {
	never, _ := ui.NewAsyncSource[struct{}]()
	made := false
	return func() {
		if made && s.heldForShelf(pg) {
			never.Get()
		}
		made = true
	}
}

// heldForShelf reports whether a shelf of pg scrolls. What is about to make a
// part of pg again leaves it then, and runs again as the shelf rests.
func (s *shell) heldForShelf(pg *pageCtx) bool {
	h := &s.shelfHold
	if h.st == nil || h.page != pg.title {
		return false
	}
	if h.since.IsZero() {
		h.since = s.ctx.Now()
	}
	h.freed.Get()
	return true
}

// holdsWhileScrolled has the islands of pg wait while a finger scrolls shelf,
// a shelf of pg that st tracks, and until it rests.
func (s *shell) holdsWhileScrolled(shelf ui.Element, pg *pageCtx, st *ui.ScrollState) {
	h := &s.shelfHold
	shelf.OnTouch(func(t ui.Touch) {
		switch t.Phase {
		case ui.TouchBegan:
			s.holdForShelf(pg, st)
			if h.st == st {
				h.fingers++
			}
		case ui.TouchEnded, ui.TouchCanceled:
			if h.st == st {
				h.fingers = max(h.fingers-1, 0)
			}
		}
	})
	// One that goes while it scrolls, as its page does, rests.
	ui.OnCleanup(func() {
		s.update(func() {
			if h.st == st {
				s.freeShelf()
			}
		})
	})
}

// holdForShelf has the islands of pg wait until the shelf st tracks, which is
// about to scroll, rests.
func (s *shell) holdForShelf(pg *pageCtx, st *ui.ScrollState) {
	if pg == nil || s.ctx == nil {
		return
	}
	h := &s.shelfHold
	if h.st != st {
		h.fingers = 0
	}
	h.page, h.st = pg.title, st
	h.holds++
	h.x, h.still = ui.Untrack(st.X), 0
	s.lookAtShelf()
}

// lookAtShelf looks at the shelf that scrolls until it rests, or until an
// island waited long enough.
func (s *shell) lookAtShelf() {
	h := &s.shelfHold
	h.stop()
	h.next = s.ctx.After(shelfLook, func() {
		h.next = nil
		x := ui.Untrack(h.st.X)
		if to, _, glides := h.st.Target(); glides && h.fingers == 0 && math.Abs(float64(to-x)) < shelfNear {
			h.st.ScrollTo(to, 0)
			s.freeShelf()
			return
		}
		if h.fingers > 0 || x != h.x || ui.Untrack(h.st.Scrolling) {
			h.still = 0
		} else {
			h.still++
		}
		h.x = x
		if h.still >= 2 || !h.since.IsZero() && s.ctx.Now().Sub(h.since) >= shelfHoldMost {
			s.freeShelf()
			return
		}
		s.lookAtShelf()
	})
}

// shelfHears has what waits for a shelf made again after what the user did, as
// it may have changed what the page shows: once a click, a tap or a key ran what
// it is for, which needs what it pressed to be there still. A finger that
// scrolled did nothing, nor does a click of an arrow end the wait it starts.
func (s *shell) shelfHears(ev ui.InputEvent) {
	h := &s.shelfHold
	switch ev.Kind {
	case ui.InputKeyDown:
		h.pressed = h.holds
	case ui.InputPointerDown:
		h.pressed, h.at = h.holds, ui.Point{X: ev.X, Y: ev.Y}
		return
	case ui.InputKeyUp:
	case ui.InputPointerUp:
		if ev.Canceled || ev.Pointer == ui.PointerTouch && math.Hypot(float64(ev.X-h.at.X), float64(ev.Y-h.at.Y)) > shelfTap {
			return
		}
	default:
		return
	}
	if h.st == nil {
		return
	}
	s.update(func() {
		if h.holds == h.pressed {
			s.freeShelf()
		}
	})
}

// freeShelf has what waited for the shelf made again.
func (s *shell) freeShelf() {
	h := &s.shelfHold
	h.stop()
	waited := !h.since.IsZero()
	h.page, h.st, h.fingers, h.since = nil, nil, 0, time.Time{}
	if waited {
		h.freed.Set(h.freed.Peek() + 1)
	}
}

// stop cancels what was to come next.
func (h *shelfHold) stop() {
	if h.next != nil {
		h.next()
		h.next = nil
	}
}
