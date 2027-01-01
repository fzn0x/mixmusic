package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

// The keys of a list of tracks (#1603). Its rows are one stop of Tab: the row
// itself takes the focus, which a screen reader reads by its name (nameRow), or
// on a computer by that of the button it gives it to (rowButton). Up and Down go
// to the rows around it, Home and End to the first and the last,
// Page Up and Page Down by what shows. Right goes on to the row's buttons and
// back to the row past the last, Enter plays it, and the menu key opens its
// menu. A click leaves the focus on the row without a ring, and those keys to
// the window, which seeks, turns the volume and scrolls (pointerKeys).
//
// A TV's remote moves the same way, and leaves the list where it ends: Up past
// the first row, Down past the last, and Left from a row.

// rowStops are the rows of a list that are one stop of Tab.
type rowStops struct {
	s *shell
	c *ui.Context
	// name and visit, its page's in the history, tell the list from the others:
	// made again, it takes up where it was.
	name  string
	visit *visit
	// rows are the keys of the list's rows: "" for one that takes no focus, as a
	// heading.
	rows func() []string
	// height is a row's, by which a page of them is measured.
	height float32
	// bare, if set, reports whether the rows hold no buttons for Right to go on
	// to: it leaves the focus where it is.
	bare func() bool
	// own is the list, where it scrolls itself, and reveal scrolls it to the part
	// of the row i from y down, h tall; else the page around it scrolls.
	own    *ui.Element
	reveal func(i int, y, h float32)
	list   ui.Element
	// make has the list make the row i, out of view as it may be.
	make func(i int)
	made []*rowStop
	// at is the row that has the focus, or had it last, among the rows seen then,
	// and want the one to take it once made: -1 for none. look has the page scroll
	// to that one. see is the row to scroll to after the next frame, has the one
	// with the focus, and shown whether that one showed.
	at, want    int
	seen        []string
	look, shown bool
	// ring is set where want shows that it has the focus, as one a key went to does,
	// also after the pointer was the last to give it.
	ring     bool
	see, has *rowStop
	// sees counts the frames left until the scroll to see is done.
	sees int
	// keyed is set while the focus is where a key took it, and not a press on the
	// list: the page goes along with such a row alone, but for a page that loads
	// again, which goes back to the row from its top.
	keyed bool
	// inside is set while the focus is in the list, or was as the list went, and
	// gone once it went with none in its place, as while its page loads again.
	inside, gone bool
}

// trackKeys are the keys of the rows of tracks (rowStops).
func trackKeys(tracks []media.Track) func() []string {
	ids := make([]string, len(tracks))
	for i, t := range tracks {
		ids[i] = t.ID
	}
	return func() []string { return ids }
}

// rowStop is a row that is made: what takes its focus, its key, and where the
// list says it is, which isn't so for one with the focus that moved: MyGo doesn't
// tell it (placeOf).
type rowStop struct {
	line  ui.Element
	key   string
	index func() int
	// held is set while the focus is in it, and as it goes with the focus.
	held bool
}

// rowStops makes the rows of the list name, whose keys are rows, each height
// tall. The rows join it as they are made (row), and the list once it is (hold).
func (s *shell) rowStops(name string, rows func() []string, height float32) *rowStops {
	n := &rowStops{s: s, c: ui.Current(), name: name, rows: rows, height: height, at: -1, want: -1}
	// MyGo gives the focus back to what is in the same place of a page made
	// again, which may be another row, where others are made.
	if s.cur != nil {
		n.visit = s.cur.visit
	}
	if was := s.rowsLast; was != nil && was.name == name && was.visit == n.visit {
		n.at, n.seen, n.shown, n.keyed = was.at, was.seen, was.shown, was.keyed
		to := n.place()
		// The user may have gone on to something else meanwhile, as to a heading
		// of the list, which keeps the focus (headsHeld).
		if was.inside && !headsHeld[n.c] && !(was.gone && s.focusIn != nil && ui.Untrack(s.focusIn)) {
			if to < 0 {
				to = n.near(was.at)
			}
			// The page went to its top with the list gone. Else it goes along
			// with a row that showed, or was about to, and moved.
			n.inside, n.want = to >= 0, to
			n.look = was.gone || was.look || was.see != nil || was.sees > 0 || was.keyed && was.shown && to != was.at
		}
		n.at, n.seen = to, n.keys()
		s.rowsLast = n
	}
	ui.OnCleanup(func() {
		n.c.Post(func() { // once the list that takes its place, if any, is made
			if s.rowsLast != n {
				return
			}
			if n.gone = true; n.visit == nil {
				s.rowsLast = nil // its panel went, for a page may come back
			}
		})
	})
	ui.AfterFrame(n.laidOut)
	ui.Untrack(func() bool { return n.c.KeyDown(ui.KeyTab) }) // told from the first time it's asked
	return n
}

// moved has the row at i, which a track moved to, be the one with the focus: it
// takes it itself, and is scrolled to (movedHere).
func (n *rowStops) moved(i int) {
	n.at, n.seen, n.inside, n.want, n.look = i, n.keys(), true, -1, false
}

// keys are the rows' as they are now.
func (n *rowStops) keys() []string { return ui.Untrack(n.rows) }

// place is where the row at is among the rows as they are now, or -1 once it is
// gone. What the rows seen and those now have the same at the top and at the
// foot stayed: the row is looked for between them, nearest to where it was, as a
// list may have a track twice.
func (n *rowStops) place() int {
	if n.at < 0 || n.at >= len(n.seen) {
		return -1
	}
	now, was := n.keys(), n.seen
	least, head, foot := min(len(now), len(was)), 0, 0
	for head < least && now[head] == was[head] {
		head++
	}
	for foot < least-head && now[len(now)-1-foot] == was[len(was)-1-foot] {
		foot++
	}
	switch {
	case n.at < head:
		return n.at
	case n.at >= len(was)-foot:
		return n.at + len(now) - len(was)
	}
	to := -1
	for i := head; i < len(now)-foot; i++ {
		if now[i] == was[n.at] && (to < 0 || max(i-n.at, n.at-i) < n.at-to) {
			to = i
		}
	}
	return to
}

// near is the row at i, or, where it takes no focus or there is none, the next
// that does, or the last: -1 for none.
func (n *rowStops) near(i int) int {
	keys := n.keys()
	for j := max(i, 0); j < len(keys); j++ {
		if keys[j] != "" {
			return j
		}
	}
	for j := min(i, len(keys)) - 1; j >= 0; j-- {
		if keys[j] != "" {
			return j
		}
	}
	return -1
}

// hold makes list, whose rows are n's, the one stop of Tab. make has it keep the
// row it is given made.
func (n *rowStops) hold(list ui.Element, make func(i int)) {
	n.list, n.make = list, make
	n.s.oneStop(list, ui.Horizontal)
	// MyGo tells of the window that lost the keyboard too, whose focus stays.
	list.OnKey(n.key).OnFocusLeave(func() { n.inside = ui.Untrack(list.FocusWithin) }).OnPressInside(func() { n.keyed = false })
	if n.want >= 0 {
		// The page gets its place back, but not a list that scrolls itself.
		n.look = n.look || n.own != nil && n.keyed && n.shown
		make(n.want)
	}
}

// row has line, the row of key, at index of the list, take the focus.
func (n *rowStops) row(line ui.Element, key string, index func() int) {
	st := &rowStop{line: line, key: key, index: index}
	n.made = append(n.made, st)
	ui.OnCleanup(func() {
		n.made = slices.DeleteFunc(n.made, func(x *rowStop) bool { return x == st })
		// Its buttons go before it, with the focus one of them has.
		if st.held || n.inside && n.at >= 0 && n.at < len(n.seen) && n.seen[n.at] == key {
			n.c.Post(n.regain)
		}
	})
	// The keys of its buttons come by it too, which they took as theirs. It takes
	// no keepsClear: show has it clear of the bars, where it is to be.
	line.Focusable().OnKey(func(ev ui.KeyEvent) bool { return line.Focused() && n.s.pointerKey(line, ev) })
	ui.Effect(func() {
		if st.held = line.FocusWithin(); st.held {
			n.rows() // for when they change, as MyGo doesn't tell it of its index
			ui.Untrack(func() bool { n.reached(st, n.placeOf(st, n.keys())); return true })
		}
	})
}

// placeOf is where st is among the rows, whose keys are keys: -1 once it is gone.
func (n *rowStops) placeOf(st *rowStop, keys []string) int {
	if i := ui.Untrack(st.index); i >= 0 && i < len(keys) && keys[i] == st.key {
		return i
	}
	return slices.Index(keys, st.key)
}

// rowAt is the row at i, nil while it isn't made.
func (n *rowStops) rowAt(i int) *rowStop {
	if i < 0 {
		return nil
	}
	keys := n.keys()
	for _, x := range n.made {
		if n.placeOf(x, keys) == i {
			return x
		}
	}
	return nil
}

// laidOut gives the focus to the row that waits for it, and scrolls to the one
// that has it, after a frame that laid them out: MyGo forgets a scroll asked
// while a row waits for its layout.
func (n *rowStops) laidOut() {
	if n.sees > 0 {
		n.sees--
		n.list.Repaint() // for the next frame, as a window at rest makes none
	}
	// The first frame of a page made again has its rows elsewhere yet.
	if x := n.has; n.inside && n.want < 0 && x != nil {
		b := x.line.LayoutBounds()
		top, h := n.view()
		n.shown = b.H > 0 && b.Y+b.H > top && b.Y < top+h
	}
	switch x := n.see; {
	case x == nil:
	case !x.line.Valid():
		n.see = nil
	case x.line.LayoutBounds().H > 0:
		n.see, n.sees = nil, clearFrames+1
		n.show(n.placeOf(x, n.keys()), x.line)
	}
	if x := n.rowAt(n.want); x != nil && x.line.LayoutBounds().H > 0 {
		look, ring := n.look, n.ring
		n.want, n.look, n.ring = -1, false, false
		if !ui.Untrack(x.line.FocusWithin) { // which MyGo may have given back
			x.line.Focus(ui.FocusOptions{PreventScroll: true, FocusVisible: ring})
		}
		if look {
			n.seeRow(x)
		}
	}
}

// seeRow scrolls to x once a frame laid it out.
func (n *rowStops) seeRow(x *rowStop) {
	n.see = x
	n.list.Repaint() // which makes a frame, also with x out of view
}

// regain gives the focus back as the list, still there, let go of the row that
// had it: to the row it made of the same, as of an entry of the queue that plays
// next, or to the one that came up where that is gone. The list stays where it
// is scrolled.
func (n *rowStops) regain() {
	if !n.list.Valid() || ui.Untrack(n.list.FocusWithin) {
		return
	}
	i := n.place()
	if i < 0 {
		i = n.near(n.at)
	}
	if i < 0 {
		return
	}
	if x := n.rowAt(i); x != nil {
		x.line.Focus(ui.FocusOptions{PreventScroll: true})
		return
	}
	n.inside, n.want, n.look = true, i, false
	n.make(i)
}

// reached notes that the focus is in the row st, at i. Tab comes to the row it
// left, but where the list has let go of it, scrolled away meanwhile, or never
// had one, MyGo gives it another of those made, which may not show: it goes on
// to the row it should be on.
func (n *rowStops) reached(st *rowStop, i int) {
	came := !n.inside && n.c.KeyDown(ui.KeyTab)
	n.inside, n.s.rowsLast = true, n
	if came {
		n.keyed = true
		if to := n.entry(i); to != i {
			// MyGo scrolls the page to the row it came to, after this: it goes
			// back to where it was, for the row to go on to shows there.
			back := func() {}
			if n.own == nil {
				sc := n.s.scrollOf(n.s.hereNow())
				x, y := ui.Untrack(sc.X), ui.Untrack(sc.Y)
				back = func() { sc.ScrollTo(x, y) }
			}
			n.c.Post(func() { back(); n.goTo(to) })
			return
		}
		n.seeRow(st)
	}
	if n.has = st; i >= 0 { // else it goes, and where it was says what comes next
		n.at, n.seen = i, n.keys()
	}
}

// entry is the row that Tab goes to: the one that had the focus last, or the
// first that shows, or i, where MyGo went.
func (n *rowStops) entry(i int) int {
	if to := n.place(); to >= 0 {
		return to
	}
	top, _ := n.view()
	to, keys := -1, n.keys()
	for _, x := range n.made {
		if at := n.placeOf(x, keys); at >= 0 && (to < 0 || at < to) && x.line.LayoutBounds().Y >= top {
			to = at
		}
	}
	if to < 0 {
		return i
	}
	return to
}

// view is the part of the window that shows the list's rows.
func (n *rowStops) view() (top, height float32) {
	if n.own != nil {
		b := n.own.LayoutBounds()
		return b.Y, b.H
	}
	pg := n.s.hereNow()
	pinned := n.s.pinnedFoot(pg, n.inset())
	return pg.content.LayoutBounds().Y + ui.Untrack(n.s.scrollOf(pg).Y) + pinned, pg.view - pinned
}

// goTo gives the focus to the row at i, once it is made.
func (n *rowStops) goTo(i int) {
	n.inside, n.keyed, n.want, n.look = true, true, -1, false
	if x := n.rowAt(i); x != nil {
		x.line.Focus(ui.FocusOptions{PreventScroll: true, FocusVisible: true})
		n.seeRow(x)
		return
	}
	n.want, n.look, n.ring = i, true, true
	n.make(i)
}

// toFirst gives the focus to the first row.
func (n *rowStops) toFirst() { n.goTo(n.next(-1, 1)) }

// show scrolls to line, the row at i, which is laid out, clear of the bar of the
// rows selected.
func (n *rowStops) show(i int, line ui.Element) {
	if n.own != nil {
		n.reveal(i, 0, line.LayoutBounds().H) // clear of the list's own padding
		return
	}
	n.s.pageToRow(line, n.inset())
	pg := n.s.hereNow()
	if _, foot, ok := downPageOf(pg, line); ok && len(n.s.picks.ids) > 0 {
		sc := n.s.scrollOf(pg)
		if y := min(foot+pickBar+2*pickGap-pg.view, sc.MaxY()); y > sc.Y() {
			sc.ScrollTo(0, y)
		}
	}
}

// inset is the window's at its top.
func (n *rowStops) inset() float32 { return n.c.SafeArea().Peek().Top }

// focused is the row the focus is in, nil for none.
func (n *rowStops) focused() *rowStop {
	for _, x := range n.made {
		if ui.Untrack(x.line.FocusWithin) {
			return x
		}
	}
	return nil
}

// next is the row by rows on from i, or the last that way, past those that
// take no focus; i where there is none.
func (n *rowStops) next(i, by int) int {
	keys := n.keys()
	last, to := len(keys)-1, i
	for left := max(by, -by); left > 0; left-- {
		on := to
		for {
			if by > 0 {
				on++
			} else {
				on--
			}
			if on < 0 || on > last {
				return to
			}
			if keys[on] != "" {
				break
			}
		}
		to = on
	}
	return to
}

// fromHeading goes from a heading of the list that has the focus (toHeading) to
// the row under it, by Tab, which would leave the list, or Down, and to the row
// above it by Up. It reports whether it took the key. A click on a heading
// leaves the arrows to the window, as one on a row does.
func (n *rowStops) fromHeading(ev ui.KeyEvent) bool {
	h := headingFocused()
	if h == nil || ev.Mods != 0 || ev.Key != ui.KeyTab && (ev.Key != ui.KeyDown && ev.Key != ui.KeyUp || !ui.Untrack(h.el.FocusVisible)) {
		return false
	}
	y, keys := h.el.LayoutBounds().Y, n.keys()
	above, under := -1, -1
	for _, x := range n.made {
		switch i := n.placeOf(x, keys); {
		case i < 0:
		case x.line.LayoutBounds().Y < y:
			above = max(above, i)
		case under < 0 || i < under:
			under = i
		}
	}
	to := under
	if ev.Key == ui.KeyUp {
		to = above
	}
	if to < 0 {
		return ev.Key != ui.KeyTab // the arrows would set the volume
	}
	n.goTo(to)
	return true
}

// key moves the focus among the rows, and reports whether it took the key.
func (n *rowStops) key(ev ui.KeyEvent) bool {
	st := n.focused()
	if st == nil {
		return n.fromHeading(ev)
	}
	tv := television()
	// A TV's remote points at nothing: a menu that closed gives the focus back
	// without its ring.
	if ev.Mods != 0 || n.s.pointed && !tv {
		return false
	}
	i := n.placeOf(st, n.keys())
	if i < 0 {
		return true // it goes at the next frame, and another takes the focus
	}
	move := func(by int) bool {
		if to := n.next(i, by); to != i || !tv {
			n.goTo(to) // to the row itself, too, from its buttons or out of view
		} else {
			pressTab(by < 0)
		}
		return true
	}
	_, view := n.view()
	page := max(int(view/n.height)-1, 1)
	back := ui.KeyLeft
	if lineWay() == ui.RightToLeft {
		back = ui.KeyRight
	}
	switch ev.Key {
	case ui.KeyUp:
		return move(-1)
	case ui.KeyDown:
		return move(1)
	case ui.KeyHome:
		n.toFirst()
		return true
	case ui.KeyEnd:
		n.goTo(n.next(len(n.keys()), -1))
		return true
	case ui.KeyPageUp, ui.KeyPageDown:
		if ev.Key == ui.KeyPageUp {
			page = -page
		}
		n.goTo(n.next(i, page))
		return true
	case ui.KeyLeft, ui.KeyRight:
		if ui.Untrack(st.line.Focused) {
			if ev.Key == back {
				if tv {
					pressTab(true)
				}
				return true
			}
			if n.bare != nil && n.bare() {
				return true
			}
		}
		// MyGo moves on among what takes the focus, to another row past the
		// last: the row's own buttons are a ring.
		n.c.Post(func() {
			if now := n.focused(); now != nil && now != st {
				st.line.Focus(ui.FocusOptions{PreventScroll: true})
				n.seeRow(st) // from where MyGo scrolled to show the other
			}
		})
	}
	return false
}

// rowRing has row, what shows of line, wear the ring of line's focus: inside its
// edges, as the list cuts what goes past them, and in the ink of the row that
// plays, on whose accent the ring's own colour doesn't show.
func (s *shell) rowRing(line, row ui.Element, current func() bool) {
	k := &s.lk
	line.FocusRing(false)
	row.FocusRingOffset(-max(k.theme.FocusRingWidth, 2)).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if line.FocusVisible() {
			p.FocusRing(r, k.radiusSm)
		}
	})
	ui.Effect(func() {
		var ink style.Color
		if current() {
			ink = k.selectedText
		}
		line.FocusVisible()
		row.FocusRingColor(ink).Repaint()
	})
}

// enterPlays has Enter on line, a row that has the focus itself, run play. On
// a phone and a TV it presses the row (pressRow).
func enterPlays(line ui.Element, play func()) {
	if onPhone {
		return
	}
	line.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeyEnter || ev.Mods != 0 || !line.FocusVisible() {
			return false
		}
		if !ev.Repeat {
			play()
		}
		return true
	})
}

// rowMenuOn gives b, a button of a row, menu, and leaves Up and Down on it to the
// list, which a menu's button opens its menu by.
func (s *shell) rowMenuOn(b ui.Element, menu func(m *ui.Menu)) ui.Element {
	return s.menuOn(b, menu).OnKey(func(ev ui.KeyEvent) bool {
		n := s.rowsLast
		s.pointed = !b.FocusVisible() // which pointerKeys tells after this
		return (ev.Key == ui.KeyUp || ev.Key == ui.KeyDown) && n != nil && n.inside && n.key(ev)
	})
}

// rowMenu gives a row its menu: line, for the menu key and for the pointer
// anywhere on it, and, on a phone, row too, where a finger that rests has an
// entry of the queue dragged as well.
func (s *shell) rowMenu(line, row ui.Element, menu func(m *ui.Menu)) {
	s.contextMenu(line, menu)
	if onPhone {
		s.contextMenu(row, menu)
	}
}
