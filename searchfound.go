package main

// Enter in the search box goes on to what the search found while a screen reader
// runs, on a computer (#1823): to the first song, or with none to the first
// album, artist, playlist or podcast, which the reader reads, and from which the
// arrows and Enter go on. Without one the box keeps the focus, to type on
// (#1228).

import (
	"cmp"
	"strings"

	"github.com/egoist/mygo/ui"
)

// searchGoes is how the focus goes on to what a search found: the search it goes
// to, "" for none, and what the search page being made shows.
type searchGoes struct {
	to     string
	making *searchFound
}

// searchFound is what a search page shows of the search q, noted as it is made.
// Its visit keeps it: the router keeps the pages of others too, which may be made
// again meanwhile.
type searchFound struct {
	q string
	// song gives the focus to the first song, and other to the first of
	// anything else: nil for none.
	song, other func()
	// waits is set while something asked hasn't answered yet.
	waits bool
	// none is what the page says where a list has nothing.
	none string
}

// goesOn has the focus go on from the search box to what the search of q finds,
// once it shows (goOnToFound). The user's going to something else meanwhile ends
// it.
func (s *shell) goesOn(q string) {
	if onPhone || !s.screenReader() || s.searchIn == nil || !ui.Untrack(s.searchIn.Focused) {
		return
	}
	s.goes.to = q
	s.searchCombo.Close() // its suggestions, which would be read meanwhile
	// The page may show that search already.
	ui.Current().Post(s.goOnToFound)
}

// notesFound notes what the search page shows of the search q while it is made, until
// done, and has the focus go on to it.
func (s *shell) notesFound(q string) (done func()) {
	f, v := &searchFound{q: q}, s.visitMade()
	s.goes.making = f
	ui.OnCleanup(func() {
		if v != nil && v.found == f {
			v.found = nil
		}
	})
	return func() {
		s.goes.making = nil
		if v != nil {
			v.found = f
			ui.Current().Post(s.goOnToFound)
		}
	}
}

// goOnToFound gives the focus to what the search that goes on found, if the page
// shows it by now. With nothing found it says so, and the box keeps the focus.
func (s *shell) goOnToFound() {
	q, f := s.goes.to, s.here.visits[s.here.at].found
	if q == "" {
		return
	}
	if strings.TrimSpace(s.searchText().Peek()) != q || ui.Untrack(s.searchCombo.Open) {
		s.goes.to = ""
		return
	}
	if f == nil || f.q != q || f.song == nil && f.waits {
		return
	}
	s.goes.to = ""
	switch {
	case f.song != nil:
		f.song()
	case f.other != nil:
		f.other()
	case f.none != "":
		s.say(f.none)
	}
}

// searches tells whether the search page shows the search of q.
func (s *shell) searches(q string) bool {
	return s.router.Path() == "/search" && strings.TrimSpace(s.router.Query("q")) == q
}

// foundSongs notes the list n, of songs, among what a search found.
func (s *shell) foundSongs(n *rowStops) {
	if f := s.goes.making; f != nil && f.song == nil {
		f.song = n.toFirst
	}
}

// foundOthers notes the list n, of something else than songs, among what a
// search found.
func (s *shell) foundOthers(n *rowStops) {
	if f := s.goes.making; f != nil && f.other == nil {
		f.other = n.toFirst
	}
}

// foundTile notes tile, the button of an album or the like, among what a search
// found.
func (s *shell) foundTile(tile ui.Element) {
	f := s.goes.making
	if f == nil || f.other != nil {
		return
	}
	f.other = func() {
		if !tile.Valid() {
			// Scrolled far from it, its shelf let it go (nearBuilds): the page made
			// again has it.
			s.goes.to = f.q
			s.touch()
			return
		}
		tile.Focus(ui.FocusOptions{FocusVisible: true})
		s.clearsFocus(tile)
	}
	// Enter held down in the search box opens nothing.
	tile.OnKey(func(ev ui.KeyEvent) bool { return ev.Key == ui.KeyEnter && ev.Repeat })
}

// foundNone notes text, which says that a list has nothing, among what a search
// found.
func (s *shell) foundNone(text string) {
	if f := s.goes.making; f != nil {
		f.none = cmp.Or(f.none, text)
	}
}

// foundWaits notes that a part of what a search finds is still to come.
func (s *shell) foundWaits() {
	if f := s.goes.making; f != nil {
		f.waits = true
	}
}

// foundNothing tells whether the search being shown found nothing so far.
func (s *shell) foundNothing() bool {
	f := s.goes.making
	return f != nil && f.song == nil && f.other == nil
}

// screenReader is whether a screen reader runs, asked anew: the system tells of
// one, where it can, as readerOn holds for other programs too. For what someone
// who sees would notice. Tests set systemReader.
func (s *shell) screenReader() bool { return s.readerOn().Peek() && systemReader() }

var systemReader = systemReaderRuns
