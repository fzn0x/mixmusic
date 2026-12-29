package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// rowSays joins what a row says, the parts that are there, for a screen
// reader, which reads the row as one (#1602).
func rowSays(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ", ")
}

// nameRow names row, of a list of songs or episodes, by all it shows, so
// that a screen reader reads it once: its words, what only a colour or a
// mark tells of t, the rest, and t's service. What the row shows of it is
// hidden from screen readers, but for its buttons and links. current reports
// whether the row is the one that plays, or is paused.
func (s *shell) nameRow(row ui.Element, t media.Track, current func() bool, words func() string, rest string) {
	source := sourceName(t.Source)
	row.Label(func() string { return rowSays(words(), s.rowState(t, current()), rest, source) })
}

// rowState tells what a row shows of t in colours and marks alone: that it
// plays or is paused, as the current one, that the user likes or dislikes
// it, and where its offline copy is.
func (s *shell) rowState(t media.Track, current bool) string {
	var rated string
	switch {
	case s.likedNow(t.ID):
		rated = locales.TracksLiked()
	case s.dislikedNow(t.ID):
		rated = locales.TracksDisliked()
	}
	return rowSays(s.rowPlays(current), rated, s.offlineSays(t, current))
}

// rowPlays tells that a row, the current one, plays or is paused: "" for the
// others.
func (s *shell) rowPlays(current bool) string {
	switch {
	case !current:
		return ""
	case s.playing.Get():
		return locales.NotchPanelPlaying()
	}
	return locales.NotchPanelPaused()
}

// rowNote is why the row of t, in a list of tracks, is dimmed, but for a song
// the user dislikes: its file is gone, or the settings hide it. It is "" for
// the others.
func (s *shell) rowNote(t media.Track) string {
	switch {
	case s.missingFile(t):
		return locales.TracksFileNotFound()
	case ui.Untrack(func() bool { return s.hides(t) }):
		return s.hiddenNote(t)
	}
	return ""
}

// rowLength is the length of t as its row shows it, "" when none is known.
func rowLength(t media.Track) string {
	if t.DurationMs <= 0 {
		return ""
	}
	return clockLength(ms(t.DurationMs))
}

// nameTrackRow is nameRow of the row of t in a list with the options o.
func (s *shell) nameTrackRow(row ui.Element, t media.Track, o trackListOptions) {
	var explicit, plays, where string
	if t.Explicit {
		explicit = locales.ExplicitTagLabel()
	}
	line := names(t.Artists)
	if s.missingFile(t) {
		line = "" // the row shows the note in their place
	}
	if o.plays {
		plays = playsLabel(t)
	}
	if o.where != nil {
		where = o.where(t)
	}
	s.nameRow(row, t, func() bool { return s.playsNow(t.ID) }, is(rowSays(t.Title, explicit, line, s.rowNote(t), rowLength(t))), rowSays(plays, where))
}

// songSays names the button of t's row in a list (rowButton): by its title and
// its artists alone.
func songSays(t media.Track) string { return rowSays(t.Title, names(t.Artists)) }

// rowButton gives line, a computer's row of a list of songs or episodes, the
// button that a screen reader meets as the keyboard comes to the row (#1821):
// named name, which stays as it is while the song plays, then told of by about.
// play is what Enter on the row does. It returns it, for its place in the list
// (PositionInSet).
//
// MyGo reads a button as one, without what is in it, so a row that is one would
// hide its heart and its menu. The row keeps the focus and the name of all it
// shows (nameRow), and this button in it takes assistive technology's. It lies
// over the row, for a reader that goes by the pointer, and under the others in
// it, and lets the pointer itself through. Phones, tablets and TVs have none:
// their readers tell that a row can be pressed (pressRow).
func (s *shell) rowButton(line ui.Element, name string, about func() string, play func()) ui.Element {
	if onPhone {
		return ui.Element{}
	}
	b := ui.Box().Key("says").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0)).
		PassThrough(true).Role(ui.RoleButton).Label(name).Description(about).OnClick(play)
	line.ActiveDescendant(b)
	return b
}

// rowPlay is the part of a row that a press plays it by, its cover or its
// number: a button on a phone and a TV. On a computer it is the pointer's
// alone, as Enter on the row does the same, which rowButton tells.
func (s *shell) rowPlay(key string) ui.Element {
	if onPhone {
		return s.buttonBase().Key(key)
	}
	return ui.Row().Key(key).Style(style.Align(style.Center), style.Justify(style.Center)).AccessHidden(true)
}

// linksInRows reports whether the artists of a track's row are links for
// the keyboard and for screen readers too. On a phone or a tablet a screen
// reader meets each part of a row after the row itself, so there the row
// tells its artists alone, and its menu goes to them.
func linksInRows() bool { return !onPhone || television() }

// pressRow has a screen reader's double tap on line, a row's line in its
// list, do what a finger's tap on the row does. On a phone or a tablet the
// reader stops at the line, and what a finger finds in it is hidden: with no
// action of its own, MyGo tells an iPhone that the double tap was taken, and
// does nothing. A finger's tap still goes to the row, which is nearer.
func pressRow(line ui.Element, tap func()) {
	if onPhone {
		line.OnClick(tap)
	}
}
