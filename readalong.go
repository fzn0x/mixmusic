package main

// A phone's screen reader (#1665). TalkBack goes from one element to the next
// as the user swipes, and takes those that show alone: MyGo gives it no
// container that scrolls, so past the last row in view it went on to the
// player bar. So the window goes along with it: whatever TalkBack goes to
// comes clear of the edges of what scrolls it, for the next one that way to
// show in time: the page, a list, a dialog, a sheet, a select's options, or a
// shelf sideways. The gestures that scroll by a screen, and Switch Access and Voice
// Access, scroll the same.

import (
	"cmp"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/phoneaccess"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// readEdge is how much of what scrolls is kept past what the reader is at:
	// the next ones show in it, for a swipe that comes before it scrolled.
	readEdge = 0.3
	// readRest is how much of it is, on the other side, once it scrolled. The
	// rest of a row reaches a little past the part of it that scrolled: with no
	// more than readEdge, that would scroll it back.
	readRest = 0.4
	// landIn is how far into what comes into view the reader lands, in DIPs:
	// past the room between two rows.
	landIn = 20
)

// readGlide is how it scrolls there: as MyGo does for a wheel.
var readGlide = ui.Animation{Duration: 150 * time.Millisecond}

// newReader makes the phone's reader, of the module. Tests set it.
var newReader = phoneaccess.NewReader

// readState is how the window goes along with the phone's screen reader.
type readState struct {
	started bool
	// land has the reader go to what is at at once what scrolls is there, nil
	// where no reader is followed.
	land func(at ui.Point)
	// rooms are the scrollers made, which readsIn and readsAcross told of.
	rooms []readRoom
	// at is what the reader went to last, in the window, and landing is set from
	// land until it went to lands, or to something else in what scrolled.
	at      ui.Rect
	lands   ui.Point
	landing bool
}

// readRoom is a scroller, on the page on, nil for one over the pages.
type readRoom struct {
	box ui.Element
	on  *pageHere
	// across is set for one that scrolls sideways: rtl, from its right.
	across, rtl bool
	// inner is set for one inside of another (readsInner), over for one over all
	// the rest (readsOver), options for one over those too (readsOptions), and
	// aside for one beside the pages, which the now playing sheet covers as it
	// does them.
	inner, over, options, aside bool
	// went runs as the reader goes to something in it, or nil.
	went func()
	// scroll is where it scrolled, and window how large its window is.
	scroll *ui.ScrollState
	window ui.Reader[ui.Size]
}

// followReader has the window go along with the phone's screen reader, from
// the first time it is made. A TV's remote moves the focus itself, and MyGo
// scrolls to it.
func (s *shell) followReader() {
	if s.read.started || !onPhone || television() {
		return
	}
	s.read.started = true
	win, made := s.win, newReader
	go func() {
		r, err := made()
		if err == nil {
			err = r.Follow(win, func(at phoneaccess.Stop) { s.update(func() { s.readerWent(at) }) },
				func(back bool) { s.update(func() { s.readerTurns(back) }) })
		}
		if err != nil {
			// An iPhone has none yet.
			if !errors.Is(err, errors.ErrUnsupported) {
				log.Printf("mixmusic: the phone's screen reader: %v", err)
			}
			return
		}
		s.update(func() {
			s.read.land = func(at ui.Point) {
				go func() {
					if err := r.Land(win, float64(at.X), float64(at.Y)); err != nil {
						log.Printf("mixmusic: the phone's screen reader: %v", err)
					}
				}()
			}
		})
	}()
}

// readsIn tells that box scrolls up and down, in the page being built or over
// the pages, for what the reader goes to in it to come clear of its edges.
func (s *shell) readsIn(box ui.Element) { s.readRoom(readRoom{box: box}) }

// readsInner is readsIn of box, which scrolls by itself inside of what scrolls
// around it: that scrolls once box is at its end.
func (s *shell) readsInner(box ui.Element) { s.readRoom(readRoom{box: box, inner: true}) }

// readsOver is readsIn of box, of a dialog, say: while it is made, nothing under
// it scrolls. readsOptions is it for a select's options, which lie over a dialog
// too.
func (s *shell) readsOver(box ui.Element) { s.readRoom(readRoom{box: box, over: true}) }
func (s *shell) readsOptions(box ui.Element) {
	s.readRoom(readRoom{box: box, over: true, options: true})
}

// readsAcross is readsIn of box, which scrolls sideways, as a shelf.
func (s *shell) readsAcross(box ui.Element) {
	s.readRoom(readRoom{box: box, across: true, rtl: lineWay() == ui.RightToLeft})
}

func (s *shell) readRoom(r readRoom) {
	if !onPhone {
		return
	}
	if s.cur != nil {
		r.on = s.cur.here
	}
	r.scroll, r.window = ui.NewScrollState(), ui.Current().Size()
	r.box.TrackScroll(r.scroll)
	rd := &s.read
	rd.rooms = append(rd.rooms, r)
	ui.OnCleanup(func() {
		rd.rooms = slices.DeleteFunc(rd.rooms, func(was readRoom) bool { return was.scroll == r.scroll })
	})
}

// page reports whether r is the scroller of a page.
func (r readRoom) page() bool { return r.on != nil && r.box == r.on.scrolls }

// turn scrolls r by by, down, or to the right across, and returns how far that
// goes: 0 for one at its end.
func (r readRoom) turn(by float32) float32 {
	x, y := ui.Untrack(r.scroll.X), ui.Untrack(r.scroll.Y)
	at, most := &y, ui.Untrack(r.scroll.MaxY)
	if r.across {
		at, most = &x, ui.Untrack(r.scroll.MaxX)
	}
	way := float32(1)
	if r.across && r.rtl {
		way = -1
	}
	to := max(min(*at+way*by, most), 0)
	if by = way * (to - *at); by != 0 {
		*at = to
		r.scroll.ScrollTo(x, y, readGlide)
	}
	return by
}

// pinnedOver reports whether what ends at foot, down from the top of what shows
// of pg, is in a row pinned there, which no scrolling moves.
func pinnedOver(pg *pageHere, foot float32) bool {
	for _, p := range pg.pins {
		if p.pinned.Peek() && foot <= p.h {
			return true
		}
	}
	return false
}

// readable are the scrollers up and down that the reader gets to, or those
// across, the smallest first: what lies under a dialog, a menu, the now playing
// sheet or the full-screen lyrics stays, as do the sheet's pages beside the one
// that shows. A phone's menu is MyGo's, which keeps its box to itself.
func (s *shell) readable(across bool) []readRoom {
	if s.phoneMenu().dims.Peek() {
		return nil
	}
	shown, sheet, stage := s.hereNow(), s.phone.sheetSig().Peek(), s.stageOpen().Peek()
	rooms := slices.DeleteFunc(slices.Clone(s.read.rooms), func(r readRoom) bool {
		size := r.window.Peek()
		if part := partIn(r.box.Bounds(), ui.Rect{W: size.Width, H: size.Height}); part.W == 0 || part.H == 0 {
			return true
		}
		return r.on != nil && r.on != shown || !r.over && (stage || sheet && (r.on != nil || r.aside))
	})
	over := slices.ContainsFunc(rooms, func(r readRoom) bool { return r.over })
	options := slices.ContainsFunc(rooms, func(r readRoom) bool { return r.options })
	rooms = slices.DeleteFunc(rooms, func(r readRoom) bool { return r.across != across || over && !r.over || options && !r.options })
	slices.SortStableFunc(rooms, func(a, b readRoom) int {
		one, other := a.box.Bounds(), b.box.Bounds()
		return cmp.Compare(one.W*one.H, other.W*other.H)
	})
	return rooms
}

// roomsOf are the scrollers that scroll what is at at: the smallest it shows
// in, and what is around that where it lies inside of it (readsInner).
func (s *shell) roomsOf(at ui.Rect, across bool) []readRoom {
	in := slices.DeleteFunc(s.readable(across), func(r readRoom) bool {
		part := partIn(at, r.box.Bounds())
		return part.W == 0 || part.H == 0
	})
	if last := slices.IndexFunc(in, func(r readRoom) bool { return !r.inner }); last >= 0 {
		in = in[:last+1]
	}
	return in
}

// clearBox is the box of r between the bars that lie over a page.
func (s *shell) clearBox(r readRoom) ui.Rect {
	box := r.box.Bounds()
	if r.page() {
		bars := ui.Untrack(s.pageInsets)
		box.Y, box.H = box.Y+bars.Top, box.H-bars.Top-bars.Bottom
	}
	return box
}

// partIn is the part of a that lies in b, of no size where none does.
func partIn(a, b ui.Rect) ui.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(min(a.X+a.W, b.X+b.W)-x, 0), H: max(min(a.Y+a.H, b.Y+b.H)-y, 0)}
}

// readerWent scrolls what the reader went to clear of the edges it shows in.
func (s *shell) readerWent(to phoneaccess.Stop) {
	at := ui.Rect{X: float32(to.X), Y: float32(to.Y), W: float32(to.W), H: float32(to.H)}
	s.read.at = at
	rooms := s.roomsOf(at, false)
	if to.Holds && len(rooms) > 0 && at.Y <= s.clearBox(rooms[0]).Y {
		// The page itself, or a list scrolled through: the services come to it
		// after they scrolled, which would go back.
		return
	}
	for _, r := range rooms {
		if r.went != nil {
			r.went()
		}
	}
	if rd := &s.read; rd.landing && len(rooms) > 0 {
		rd.landing = false
		// It has just scrolled there. A pixel of the screen may be less than one.
		if p := rd.lands; p.X >= at.X-1 && p.X <= at.X+at.W+1 && p.Y >= at.Y-1 && p.Y <= at.Y+at.H+1 {
			return
		}
	}
	if !to.Holds {
		// What holds a shelf is as wide as the page: its tiles alone tell where
		// along it the reader is.
		for _, r := range s.roomsOf(at, true) {
			box := s.clearBox(r)
			if r.turn(clearOf(at.X, at.X+at.W, box.X, box.X+box.W)) != 0 {
				break
			}
		}
	}
	// amid is set where it is in the middle of a list inside of the next room,
	// which has what comes before it and after it.
	amid := false
	for _, r := range rooms {
		box, end := s.clearBox(r), at.Y+at.H
		if to.Holds {
			if at.Y <= box.Y {
				return
			}
			// What it holds starts at its top.
			end = at.Y
		}
		if r.page() && pinnedOver(r.on, at.Y+at.H-box.Y) {
			return
		}
		if amid && at.Y-landIn >= box.Y && end+landIn <= box.Y+box.H {
			// The page around that list would go back as the list scrolls on.
			continue
		}
		// A list at its end leaves the rest to the page around it.
		by := clearOf(at.Y, end, box.Y, box.Y+box.H)
		if r.turn(by) != 0 {
			return
		}
		amid = by == 0
	}
}

// clearOf is how far what shows from from to to scrolls as the reader goes to
// start to end: not at all in its middle, and else as far as the other side of
// it, for the next ones to need no scrolling. What is longer than the middle
// comes to its end, or to its start from below.
func clearOf(start, end, from, to float32) float32 {
	edge, rest := (to-from)*readEdge, (to-from)*readRest
	switch above, below := start-(from+edge), end-(to-edge); {
	case below > 0:
		return max(below, start-(from+rest))
	case above < 0:
		return min(above, end-(to-rest))
	}
	return 0
}

// readerTurns scrolls what the reader is at on by a screen, or back: the page,
// or the sheet over it, where nothing around it scrolls. The reader goes to the
// first of what comes into view, or the last. It would go to the first or the last of the
// whole window itself, whose tabs come last, as what it was at is out of view.
func (s *shell) readerTurns(back bool) {
	at := s.read.at
	rooms := s.roomsOf(at, false)
	if len(rooms) == 0 {
		// It is at a bar, or nowhere yet: the largest.
		rooms = s.readable(false)
		rooms = rooms[max(len(rooms)-1, 0):]
	}
	for _, r := range rooms {
		box := s.clearBox(r)
		by := box.H * (1 - readEdge)
		if back {
			by = -by
		}
		if by = r.turn(by); by == 0 {
			continue
		}
		if r.went != nil {
			r.went()
		}
		// Near its end, less than landIn may have come into view.
		in := min(landIn, max(by, -by)/2)
		to := ui.Point{X: box.X + box.W/2, Y: box.Y + box.H - by + in}
		if back {
			to.Y = box.Y - by - in
		}
		if rd := &s.read; rd.land != nil {
			rd.landing, rd.lands = true, to
			rd.land(to)
		}
		return
	}
}

// placeRow has a phone's screen reader tell the place of row in its list, at of
// of, from 1, 0 for none: MyGo gives it to the computers' alone (PositionInSet).
func placeRow(row ui.Element, place func() (at, of int)) {
	if !onPhone {
		return
	}
	row.Value(func() string {
		at, of := place()
		if at < 1 {
			return ""
		}
		return locales.TracksPlace(at, of)
	})
}
