package main

import (
	"testing"
	"time"
)

// TestAwayRestWaits: the window rests once it was away for restAfter, and
// not when it showed again in the meantime, nor twice for one wait.
func TestAwayRestWaits(t *testing.T) {
	var waits []func()
	rests := 0
	r := &awayRest{
		after: func(d time.Duration, fn func()) {
			if d != restAfter {
				t.Errorf("waited %v, not %v", d, restAfter)
			}
			waits = append(waits, fn)
		},
		rest: func() { rests++ },
	}

	r.away()
	waits[0]()
	if rests != 1 {
		t.Fatalf("away for restAfter: rested %d times, want 1", rests)
	}

	// Shown again before the wait ended.
	r.away()
	r.shown()
	waits[1]()
	if rests != 1 {
		t.Fatalf("shown again within the wait: rested %d times, want still 1", rests)
	}

	// Away twice, as minimized and hidden both: only the last wait rests.
	r.away()
	r.away()
	waits[2]()
	if rests != 1 {
		t.Fatalf("the first of two waits rested")
	}
	waits[3]()
	if rests != 2 {
		t.Fatalf("the last of two waits: rested %d times, want 2", rests)
	}
}
