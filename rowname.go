package main

import (
	"slices"
	"strings"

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
	var playing, rated string
	switch {
	case current && s.playing.Get():
		playing = locales.NotchPanelPlaying()
	case current:
		playing = locales.NotchPanelPaused()
	}
	switch {
	case s.likedNow(t.ID):
		rated = locales.TracksLiked()
	case s.dislikedNow(t.ID):
		rated = locales.TracksDisliked()
	}
	return rowSays(playing, rated, s.offlineSays(t, current))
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
	var explicit, note, plays, where string
	if t.Explicit {
		explicit = locales.ExplicitTagLabel()
	}
	line := names(t.Artists)
	switch {
	case s.missingFile(t):
		line = locales.TracksFileNotFound()
	case ui.Untrack(func() bool { return s.hides(t) }):
		note = s.hiddenNote(t)
	}
	if o.plays {
		plays = playsLabel(t)
	}
	if o.where != nil {
		where = o.where(t)
	}
	s.nameRow(row, t, func() bool { return s.isCur.Is(t.ID) }, is(rowSays(t.Title, explicit, line, note, rowLength(t))), rowSays(plays, where))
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
