package player

import (
	"slices"
	"testing"
)

// taking runs TakeEntry of the entry at i of the queue shown, and waits.
func taking(h *harness, i int) Taken {
	var got Taken
	var ok bool
	h.p.TakeEntry(h.p.State().Queue[i].UID, func(t Taken, k bool) { got, ok = t, k })
	h.on(func(*Player) {})
	if !ok {
		h.t.Fatalf("the entry at %d wasn't taken", i)
	}
	return got
}

// puttingBack runs PutBack of t, waits, and reports whether it did.
func puttingBack(h *harness, t Taken) bool {
	var ok bool
	h.p.PutBack(t, func(k bool) { ok = k })
	h.on(func(*Player) {})
	return ok
}

// TestPutBack takes an entry out of Up next and puts it back after the one
// it followed, and not the current one, which stays.
func TestPutBack(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	h.wait("a playing", playing("a"))
	taken := taking(h, 2)
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "b", "d"}) {
		t.Fatalf("after taking c, the queue is %v", got)
	}
	if !puttingBack(h, taken) {
		t.Fatal("c wasn't put back")
	}
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("the queue is %v", got)
	}
	if puttingBack(h, taken) {
		t.Error("an entry in the queue was put back again")
	}
	h.p.TakeEntry(h.p.State().Queue[0].UID, func(_ Taken, ok bool) {
		if ok {
			t.Error("the current entry was taken")
		}
	})
	h.on(func(*Player) {})
}

// TestPutBackMoved puts nothing back once the entry it followed left the
// queue or played.
func TestPutBackMoved(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	h.wait("a playing", playing("a"))
	taken := taking(h, 2)
	// b, which c followed, leaves.
	h.p.RemoveEntry(h.p.State().Queue[1].UID)
	h.on(func(*Player) {})
	if puttingBack(h, taken) {
		t.Error("c was put back after b, which left")
	}
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "d"}) {
		t.Errorf("the queue is %v", got)
	}

	// The queue moved on past b: it played.
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	h.wait("a playing again", playing("a"))
	taken = taking(h, 2)
	h.p.PlayAt(2)
	h.wait("d playing", playing("d"))
	if puttingBack(h, taken) {
		t.Error("c was put back after b, which played")
	}
}

// TestPutBackShuffled puts an entry back in the shuffled queue and in its
// own order alike.
func TestPutBackShuffled(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c", "d", "e"), 0)
	h.wait("a playing", playing("a"))
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	before := queueIDs(h.p.State())
	i := slices.Index(before, "c")
	taken := taking(h, i)
	if !puttingBack(h, taken) {
		t.Fatal("c wasn't put back")
	}
	if got := queueIDs(h.p.State()); !slices.Equal(got, before) {
		t.Errorf("shuffled, the queue is %v, was %v", got, before)
	}
	h.p.SetShuffle(false)
	h.on(func(*Player) {})
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "b", "c", "d", "e"}) {
		t.Errorf("unshuffled, the queue is %v", got)
	}
}
