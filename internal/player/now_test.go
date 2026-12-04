package player

import (
	"slices"
	"testing"
	"time"
)

// TestPrepareTellsTheTrackThatPlaysNow marks Prepare's context for the
// track the player loads to play, and not for the next one, found ahead
// (#955): only the first may start with the stream found signed out.
func TestPrepareTellsTheTrackThatPlaysNow(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	got := func() (prepared, now []string) {
		h.svc.with(func(f *fakeServices) { prepared, now = slices.Clone(f.prepared), slices.Clone(f.preparedNow) })
		return prepared, now
	}
	h.p.Time(1500*time.Millisecond, 200*time.Second)
	h.wait("b prepared", func(*Player) bool { prepared, _ := got(); return slices.Contains(prepared, "yt:b") })
	if _, now := got(); !slices.Equal(now, []string{"yt:a"}) {
		t.Errorf("prepared to play now: %v", now)
	}
	h.next()
	if _, now := got(); !slices.Equal(now, []string{"yt:a", "yt:b"}) {
		t.Errorf("prepared to play now, after Next: %v", now)
	}
}
