package main

import (
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// takeFromQueue takes the entry uid, a song titled title, out of Up next,
// by its UID, as the queue may move on meanwhile, and says so in a toast
// whose undo puts it back: a swipe of its row, its x button and its menu
// all do (#672). The entry that plays stays.
func (s *shell) takeFromQueue(uid, title string) {
	s.p.TakeEntry(uid, func(t player.Taken, ok bool) {
		if !ok {
			return
		}
		s.update(func() {
			s.actionToasts = append(s.actionToasts, actionToast{locales.PanelRemovedFromQueue(title), locales.PlayerUndo(), func() {
				s.putBack(t, title)
			}})
		})
	})
}

// takeFromQueueAt is takeFromQueue of the entry at i of the queue shown.
func (s *shell) takeFromQueueAt(i int) {
	if q := s.st.Queue; i >= 0 && i < len(q) {
		s.takeFromQueue(q[i].UID, q[i].Track.Title)
	}
}

// putBack puts the entry t back in Up next, after the one it followed. If
// the queue moved on, that one left it or played, the toast says so and
// nothing moves.
func (s *shell) putBack(t player.Taken, title string) {
	s.p.PutBack(t, func(ok bool) {
		if ok {
			return
		}
		s.update(func() { s.notes = append(s.notes, notice(locales.PanelQueueChanged(title))) })
	})
}
