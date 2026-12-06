package player

import (
	"slices"
	"testing"
)

// TestRemoveEntries takes several entries out of the queue at once, by
// their UIDs, of a track queued twice the one named alone, but the
// current entry, which plays on at its new place.
func TestRemoveEntries(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c", "b", "d"), 2)
	h.wait("c playing", playing("c"))
	s := h.p.State()
	uids := []string{s.Queue[0].UID, s.Queue[2].UID, s.Queue[3].UID, "gone"}

	h.p.RemoveEntries(uids)
	h.on(func(*Player) {})
	s = h.p.State()
	if got := queueIDs(s); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Fatalf("queue %v", got)
	}
	if current(s) != "c" || s.Index != 1 {
		t.Errorf("the current track is %s at %d", current(s), s.Index)
	}

	// Under shuffle, turned off, the queue's own order lost them too.
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	q := h.p.State().Queue
	h.p.RemoveEntries([]string{q[slices.IndexFunc(q, func(it Item) bool { return it.Track.ID == "yt:d" })].UID})
	h.p.SetShuffle(false)
	h.on(func(*Player) {})
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("unshuffled, the queue is %v", got)
	}
}
