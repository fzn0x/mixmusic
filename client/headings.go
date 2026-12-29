package main

import (
	"cmp"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// The levels of the headings tell what is under what (#1824): the song that
// plays is over all, alone at its level, then come what names a page, a panel
// or a dialog, a section of one, and a part of a section. Now playing is named
// by the song, so its sections come one level up (sectionLevel).
const (
	headSong = 1 + iota
	headTitle
	headSection
	headPart
)

// heading has screen readers read t, a title, as a heading of level, for their
// keys and gestures that go from one heading to the next (#1600), and has the
// app's own keys go to it (toHeading).
func heading(t ui.Element, level int) ui.Element {
	c, h := ui.Current(), &headMade{t, level}
	headsMade[c] = append(headsMade[c], h)
	ui.OnCleanup(func() {
		headsMade[c] = slices.DeleteFunc(headsMade[c], func(x *headMade) bool { return x == h })
		if len(headsMade[c]) == 0 {
			delete(headsMade, c)
		}
	})
	if headsHeld[c] {
		// MyGo gives the focus to what is made in the place of what had it, as
		// the next song's title, where that takes the focus already.
		t.TabStop(false)
	}
	return withRole(t, ui.RoleHeading).Level(level)
}

// headMade is a heading made, of level.
type headMade struct {
	el    ui.Element
	level int
}

// headsMade are the headings made in each window, those of the pages the router
// keeps hidden too.
var headsMade = map[*ui.Context][]*headMade{}

// headsHeld are the windows in which a heading has the focus, or had it as what
// holds it was made again, until a frame laid that out (headsLaidOut).
var headsHeld = map[*ui.Context]bool{}

// headsLaidOut notes, after a frame, whether a heading still has the focus.
func headsLaidOut() {
	if c := ui.Current(); headsHeld[c] && headingFocused() == nil {
		delete(headsHeld, c)
	}
}

// headKeys is what the keys that go from heading to heading go by: the player
// bar, the side panel, the control that had the focus as it took a key
// (notesPlace, pointerKey), what tells that a popover is open (overHeads), and
// the window they last went to one in.
type headKeys struct {
	bar, panel, on ui.Element
	over           []*ui.Signal[bool]
	in             *ui.Context
}

// overHeads has the keys that go from heading to heading leave the focus while
// open, a popover's, is set: in it, or on its button.
func (s *shell) overHeads(open *ui.Signal[bool]) {
	s.heads.over = append(s.heads.over, open)
	ui.OnCleanup(func() {
		s.heads.over = slices.DeleteFunc(s.heads.over, func(o *ui.Signal[bool]) bool { return o == open })
	})
}

// The parts of the window, in the order the keys go through their headings.
const (
	partNone = iota - 1
	partSong
	partPage
	partPanel
)

// headingCommands go from heading to heading, as a screen reader's H and
// Shift+H do on a web page, which NVDA and JAWS keep to web pages and documents
// (#1825).
func (s *shell) headingCommands() []command {
	return []command{
		{"go.nextHeading", locales.CmdGoNextHeading(), "H", locales.CmdGroupGoTo(), func() { s.toHeading(1) }},
		{"go.previousHeading", locales.CmdGoPreviousHeading(), "Shift+H", locales.CmdGroupGoTo(), func() { s.toHeading(-1) }},
	}
}

// toHeading moves the focus to the next heading, or, for a way of -1, to the one
// before: the song that plays, the page's from its top, then the side panel's,
// and round again.
func (s *shell) toHeading(way int) {
	if s.stageOpen().Peek() {
		return // the full-screen lyrics have none, and cover the window's
	}
	if slices.ContainsFunc(s.heads.over, (*ui.Signal[bool]).Peek) {
		return
	}
	c := ui.Current()
	if c.FocusInOverlay() {
		// The command palette's gives the focus back as it closes. Another that
		// stays open keeps it.
		c.Post(func() {
			if !c.FocusInOverlay() {
				s.stepHeading(way)
			}
		})
		return
	}
	s.stepHeading(way)
}

func (s *shell) stepHeading(way int) {
	heads := s.headsInOrder()
	n := len(heads)
	if n == 0 {
		return
	}
	at := slices.IndexFunc(heads, func(h *headMade) bool { return h.el.Focused() })
	switch {
	case at >= 0:
		at += way
	case way > 0:
		at = s.headsBefore(heads)
	default:
		at = s.headsBefore(heads) - 1
	}
	for range n {
		at = (at + n) % n
		// One that takes no focus, as in a page kept hidden, is passed over. Tab
		// doesn't stop at a heading, and goes on from it.
		h := heads[at].el.TabStop(false)
		s.focusOn(h, ui.FocusOptions{FocusVisible: true})
		if h.Focused() {
			s.heads.in = ui.Current()
			headsHeld[s.heads.in] = true
			return
		}
		at += way
	}
}

// headsInOrder are the window's headings, in the order the keys go through them.
func (s *shell) headsInOrder() []*headMade {
	heads := slices.DeleteFunc(slices.Clone(headsMade[ui.Current()]), func(h *headMade) bool {
		b := h.el.LayoutBounds()
		return b.W <= 0 || b.H <= 0
	})
	slices.SortStableFunc(heads, func(a, b *headMade) int {
		x, y := a.el.LayoutBounds(), b.el.LayoutBounds()
		along := cmp.Compare(x.X, y.X)
		if lineWay() == ui.RightToLeft {
			along = -along
		}
		return cmp.Or(cmp.Compare(s.headPart(a), s.headPart(b)), cmp.Compare(x.Y, y.Y), along)
	})
	return heads
}

// headPart is the part of the window h is in.
func (s *shell) headPart(h *headMade) int {
	if h.level == headSong {
		return partSong
	}
	if s.heads.panel.Valid() {
		b, in := h.el.LayoutBounds(), s.heads.panel.LayoutBounds()
		if mid := b.X + b.W/2; mid >= in.X && mid < in.X+in.W {
			return partPanel
		}
	}
	return partPage
}

// headsBefore is how many of heads, in order, come before what has the focus:
// none where that is in no part with headings, as in the sidebar.
func (s *shell) headsBefore(heads []*headMade) int {
	part, within := partNone, func(e ui.Element) bool { return e.Valid() && e.FocusWithin() }
	pg := s.hereOf("")
	switch {
	case within(s.heads.bar):
		part = partSong
	case within(s.heads.panel):
		part = partPanel
	case pg != nil && within(pg.content):
		part = partPage
	}
	var on ui.Rect
	if s.heads.on.Valid() && s.heads.on.FocusWithin() {
		on = s.heads.on.LayoutBounds()
	}
	i := slices.IndexFunc(heads, func(h *headMade) bool {
		if p := s.headPart(h); p != part || p == partSong {
			return p > part
		}
		b := h.el.LayoutBounds()
		if b.Y < on.Y+on.H && on.Y < b.Y+b.H {
			// In one row, as a section's title and its links.
			if lineWay() == ui.RightToLeft {
				return b.X+b.W < on.X+on.W
			}
			return b.X > on.X
		}
		return b.Y >= on.Y
	})
	if i < 0 {
		return len(heads)
	}
	return i
}

// notesPlace has the keys that go from heading to heading go on from e while it,
// or a link in it, has the focus: from the innermost of those that note theirs.
func (s *shell) notesPlace(e ui.Element) {
	e.OnKey(func(ui.KeyEvent) bool {
		if on := s.heads.on; !on.Valid() || !on.FocusWithin() {
			s.heads.on = e
		}
		return false
	})
}

// headingFocused is the heading of the window that has the focus, nil for none.
func headingFocused() *headMade {
	for _, h := range headsMade[ui.Current()] {
		if h.el.Valid() && ui.Untrack(h.el.Focused) {
			return h
		}
	}
	return nil
}

// titleLevel is the level of the title of the page being built.
func (s *shell) titleLevel() int {
	if s.cur != nil && s.cur.path == "/now-playing" {
		if _, ok := s.st.Current(); ok {
			return headSong
		}
	}
	return headTitle
}

// sectionLevel is the level of the sections of the page, panel or dialog being
// built, one under its title's.
func (s *shell) sectionLevel() int { return s.titleLevel() + 1 }

// barHeads tells whether the player bar's title is the heading of the song that
// plays: on Now playing, the page's is. A phone, a tablet and a TV tell no
// levels, and would stop at it and at the button of the same name.
func (s *shell) barHeads() bool { return !onPhone && s.router.Path() != "/now-playing" }

// barHeading reads t, the song that plays, as a heading in the player bar,
// behind the button that shows its title, in the box that holds the two. Around
// the button, it would have screen readers say the title twice as the focus
// comes to it: as they go into the heading, and as the button's name.
func (s *shell) barHeading(t media.Track) {
	ui.Show(s.barHeads, func() {
		heading(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true), headSong).Label(t.Title)
	})
}

// landmark has a computer's screen reader know el, a part of the window, by
// role and by name, where it has one, for its keys that go from one part to
// the next (#1600). A phone's, a tablet's and a TV's have no such keys, and
// would stop at el as at a thing of its own.
func landmark[V ui.StringValue](el ui.Element, role ui.AccessRole, name V) ui.Element {
	if onPhone {
		return el
	}
	return withRole(el, role).Label(name)
}
