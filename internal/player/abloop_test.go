package player

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// SetLoop and ClearLoop have the fake engine record the part it is told to
// repeat, as the engine repeats it.
func (s *fakeStream) SetLoop(from, to time.Duration) bool {
	s.record("loop %v %v", from, to)
	return true
}

func (s *fakeStream) ClearLoop() { s.record("clear loop") }

// atTime has the current track at position at, as the engine reports it.
func (h *harness) atTime(at time.Duration) {
	h.on(func(p *Player) { p.s.Position = at })
}

// looping starts a queue of two tracks, and marks the part from 10 s to
// 20 s of the first.
func looping(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, Saved{})
	h.p.PlayTracks([]media.Track{track("a", "A"), track("b", "B")}, 0)
	h.wait("a playing", playing("a"))
	h.wait("a sounds", func(p *Player) bool { return p.s.LoopBlock() == LoopAllowed })
	h.atTime(10 * time.Second)
	h.p.SetLoopStart()
	h.atTime(20 * time.Second)
	h.p.SetLoopEnd()
	h.wait("the loop plays", func(*Player) bool { return h.stream.has("loop 10s 20s") })
	return h
}

// TestLoopRepeatsThePartMarked marks A, which repeats nothing, and then B,
// which has the engine repeat the part from A and moves the position
// there.
func TestLoopRepeatsThePartMarked(t *testing.T) {
	h := looping(t)
	s := h.p.State()
	if !s.Loop.Active() || s.Loop.From != 10*time.Second || s.Loop.To != 20*time.Second || s.Position != 10*time.Second {
		t.Errorf("loop %+v at %v", s.Loop, s.Position)
	}
	if h.stream.count("loop ") != 1 {
		t.Errorf("A alone had the engine loop: %q", h.stream.copy())
	}
}

// TestLoopEndBeforeStart refuses a B before A, with a notice, and keeps the
// loop.
func TestLoopEndBeforeStart(t *testing.T) {
	h := looping(t)
	h.atTime(5 * time.Second)
	h.p.SetLoopEnd()
	h.on(func(*Player) {})
	if n := h.notices(); len(n) != 1 {
		t.Errorf("notices %v", n)
	}
	if l := h.p.State().Loop; l == nil || l.To != 20*time.Second {
		t.Errorf("loop %+v", l)
	}
}

// TestLoopSeekInsideAndOutside leaves the loop as a seek stays in its part,
// and clears it, the engine told, as one leaves it.
func TestLoopSeekInsideAndOutside(t *testing.T) {
	h := looping(t)
	h.p.Seek(15 * time.Second)
	h.on(func(*Player) {})
	if !h.p.State().Loop.Active() || h.stream.has("clear loop") {
		t.Fatalf("a seek inside cleared the loop: %q", h.stream.copy())
	}
	h.p.Seek(30 * time.Second)
	h.on(func(*Player) {})
	if h.p.State().Loop != nil || !h.stream.has("clear loop") {
		t.Errorf("a seek outside kept the loop: %q", h.stream.copy())
	}
}

// TestLoopEndsWithTheTrack clears the loop as Next plays another track, and
// as it is cleared by hand.
func TestLoopEndsWithTheTrack(t *testing.T) {
	h := looping(t)
	h.p.Next()
	h.wait("b playing", playing("b"))
	if h.p.State().Loop != nil {
		t.Error("the loop outlived its track")
	}
	h.p.ClearLoop()
	h.on(func(*Player) {})
	if h.stream.count("clear loop") != 1 {
		t.Errorf("cleared again: %q", h.stream.copy())
	}
}

// TestLoopClear has Clear loop clear a loop that plays.
func TestLoopClear(t *testing.T) {
	h := looping(t)
	h.p.ClearLoop()
	h.on(func(*Player) {})
	if h.p.State().Loop != nil || !h.stream.has("clear loop") {
		t.Errorf("loop %+v: %q", h.p.State().Loop, h.stream.copy())
	}
}
