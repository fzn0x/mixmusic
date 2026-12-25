package main

import (
	"math"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// Moving a track of the queue, or of a mix, without dragging it (#1599): with
// Alt+Up and Alt+Down while the focus is in its row, and with its menu's Move
// up, Move down and Move to the top.

// queueShift is an entry of the queue that moved, by its UID, and how many
// moved before it: the same one may move again.
type queueShift struct {
	uid string
	n   int
}

// shiftQueued moves the entry uid of the queue, of t, by places later among
// those to come, or earlier where by is negative, and tells screen readers
// where it went. The player counts the places: the queue the window shows is
// behind it while a key held moves the entry on.
func (s *shell) shiftQueued(uid string, t media.Track, by int) {
	c := ui.Current()
	s.p.ShiftEntry(uid, by, func(place, total int) {
		c.Post(func() {
			s.shifted.Set(queueShift{uid, s.shifted.Peek().n + 1})
			c.Announce(locales.ArrangeMoved(t.Title, place, total))
		})
	})
}

// queueMoveKeys has Alt+Up and Alt+Down move the entry uid of the queue, of
// t, while the focus is in row, as they move a mix's track (movable). The list
// scrolls to a row that moved with the focus.
func (s *shell) queueMoveKeys(row ui.Element, uid string, t media.Track) {
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { s.shiftQueued(uid, t, -1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { s.shiftQueued(uid, t, 1) })
	ui.Watch(s.shifted.Get, func(now, _ queueShift) {
		if now.uid == uid && row.FocusWithin() {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// queueMoveItems are the items of the menu of the entry at queued of the
// queue, of t, that move it, if it comes after the one playing: a played
// entry stays, as the queue moved on from it.
func (s *shell) queueMoveItems(m *ui.Menu, t media.Track, queued int) {
	if first := s.st.Index + 1; queued >= first && queued < len(s.st.Queue) {
		uid := s.st.Queue[queued].UID
		moveItems(m, queued-first, len(s.st.Queue)-first, func(by int) { s.shiftQueued(uid, t, by) })
	}
}

// shiftIn moves the track at i of tracks, the list at at (trackListOptions), by
// places later, or earlier where by is negative, with move. Screen readers hear
// where it went, and the focus goes to that part of its row (movedHere).
func (s *shell) shiftIn(at string, i int, tracks []media.Track, by int, focus rowPart, move func(from, to int) bool) {
	to := min(max(i+by, 0), len(tracks)-1)
	if to == i || !move(i, to) {
		return
	}
	s.moves.list, s.moves.index, s.moves.focus = at, to, focus
	ui.Current().Announce(locales.ArrangeMoved(tracks[i].Title, to+1, len(tracks)))
}

// movedHere has row, that of the track at i of the list at at, take the focus
// if the track just moved there: with lead, its play button, whose keys move it
// on, or with more, its menu's, where the menu moved it on a phone or a TV, for
// the next press to open it again. The page scrolls to it. A page may be made
// again before the frame that shows it, so the move is told done only there. The
// list may take no move by then, as one on Spotify while Spotify answers.
func (s *shell) movedHere(row, lead, more ui.Element, at string, i int) {
	here := func() bool { return s.moves.focus != rowNone && s.moves.list == at && s.moves.index == i }
	if !here() {
		return
	}
	to := lead
	if s.moves.focus == rowMenu {
		to = more
	}
	s.focusMoved(to)
	safe := ui.Current().SafeArea()
	ui.AfterFrame(func() {
		if here() && row.LayoutBounds().H > 0 {
			s.moves.focus = rowNone
			s.pageToRow(row, safe.Peek().Top)
		}
	})
}

// toTop moves a track past every other of its list, to the first place.
const toTop = math.MinInt32

// moveItems are the menu items that move the track at i of the n of a list:
// shift moves it by places later, or earlier, or toTop. Those that would
// leave it where it is are greyed out.
func moveItems(m *ui.Menu, i, n int, shift func(by int)) {
	m.Item(locales.PhonePageMoveUp()).Disabled(i == 0).OnClick(func() { shift(-1) })
	m.Item(locales.PhonePageMoveDown()).Disabled(i == n-1).OnClick(func() { shift(1) })
	m.Item(locales.MoveToTop()).Disabled(i == 0).OnClick(func() { shift(toTop) })
}
