package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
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
// keys and gestures that go from one heading to the next (#1600).
func heading(t ui.Element, level int) ui.Element {
	return withRole(t, ui.RoleHeading).Level(level)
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
