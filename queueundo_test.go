package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queueTitlesOf are the titles of the queue, in its order.
func queueTitlesOf(s *shell) []string {
	var out []string
	for _, it := range s.p.State().Queue {
		out = append(out, it.Track.Title)
	}
	return out
}

// TestRemoveFromQueueUndo takes an entry out of Up next, which a toast
// says with undo, and undo puts it back after the one it followed.
func TestRemoveFromQueueUndo(t *testing.T) {
	s, tt := savingShell(t)
	before := queueTitlesOf(s)
	gone := testTracks[4]
	s.takeFromQueueAt(slices.Index(before, gone.Title))
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1 })
	until(t, s, tt, "the toast", func() bool { return tt.HasText(locales.PanelRemovedFromQueue(gone.Title)) })
	click(t, s, tt, locales.PlayerUndo())
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks) })
	if got := queueTitlesOf(s); !slices.Equal(got, before) {
		t.Errorf("after undo the queue is %q, was %q", got, before)
	}
}

// TestRemoveFromQueueUndoMoved says the queue changed, and moves nothing,
// once the entry the removed one followed left.
func TestRemoveFromQueueUndoMoved(t *testing.T) {
	s, tt := savingShell(t)
	gone, prev := testTracks[4], testTracks[3]
	q := queueTitlesOf(s)
	s.takeFromQueueAt(slices.Index(q, gone.Title))
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1 })
	until(t, s, tt, "the toast", func() bool { return tt.HasText(locales.PanelRemovedFromQueue(gone.Title)) })
	// The entry it followed leaves.
	entries := s.p.State().Queue
	s.p.RemoveEntry(entries[slices.IndexFunc(entries, func(it player.Item) bool { return it.Track.ID == prev.ID })].UID)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-2 })
	click(t, s, tt, locales.PlayerUndo())
	until(t, s, tt, "the notice", func() bool { return tt.HasText(locales.PanelQueueChanged(gone.Title)) })
	if slices.Contains(queueTitlesOf(s), gone.Title) {
		t.Error("undo moved an entry whose predecessor left")
	}
}
