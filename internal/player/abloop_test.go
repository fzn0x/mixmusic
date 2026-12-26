package player

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// TestLoopGoesOnAfterAnError has the part repeat on as the track's stream broke
// off and loads again, playing or paused.
func TestLoopGoesOnAfterAnError(t *testing.T) {
	for _, plays := range []bool{true, false} {
		h := looping(t)
		h.p.Time(12*time.Second, 200*time.Second)
		if !plays {
			h.p.Pause()
			h.wait("the pause", func(p *Player) bool { return p.paused })
		}
		h.p.Error(errors.New("the stream broke off"))
		h.wait("a again", func(*Player) bool { return h.stream.count("load") == 2 })
		if last := h.stream.lastLoad(); !strings.HasSuffix(last, fmt.Sprintf(" 12s %v loop 10s 20s", plays)) || !h.p.State().Loop.Active() {
			t.Errorf("the loop is %+v, after %q", h.p.State().Loop, last)
		}
	}
}

// TestLoopEndsOnceOffline clears the marks as the track waits for the network,
// once which is back it loads anew, without the loop.
func TestLoopEndsOnceOffline(t *testing.T) {
	net := newNet(true)
	h := newNetHarness(t, net)
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a sounds", func(p *Player) bool { return playing("a")(p) && p.s.LoopBlock() == LoopAllowed })
	h.p.SetLoop(10*time.Second, 20*time.Second)
	h.wait("the loop", func(p *Player) bool { return p.s.Loop.Active() })
	h.p.Time(12*time.Second, 200*time.Second)
	net.set(false)
	h.p.Error(errors.New("the stream broke off"))
	h.wait("a waiting", waiting("a", true))
	if l := h.p.State().Loop; l != nil {
		t.Errorf("the marks stay as it waits: %+v", l)
	}
	net.set(true)
	h.wait("a again", func(*Player) bool { return h.stream.count("load") == 2 })
	if got := h.stream.lastLoad(); got != "load url:yt:a 12s true" {
		t.Errorf("back, it loaded %q", got)
	}
}

// deviceStream is a stream that repeats no part, as a cast device's.
type deviceStream struct{ Stream }

// TestLoopEndsOnADevice clears the marks as the track goes on where no part of it
// can repeat.
func TestLoopEndsOnADevice(t *testing.T) {
	h := looping(t)
	device := &fakeStream{p: h.p}
	h.p.SetOutput(Output{Stream: deviceStream{device}})
	h.wait("a on the device", func(p *Player) bool { return device.count("load") == 1 && p.s.Loop == nil })
	if last := device.lastLoad(); strings.Contains(last, "loop") {
		t.Errorf("the device loaded %q", last)
	}
}

// TestLoopEndsOnceLive clears the marks as the track, found again after an error,
// is a live stream by then.
func TestLoopEndsOnceLive(t *testing.T) {
	h := looping(t)
	h.svc.mu.Lock()
	h.svc.prepareIn = func(_ context.Context, tr media.Track) (Source, error) {
		return Source{Mode: ModeStream, URL: "url:live", Live: true, Track: tr}, nil
	}
	h.svc.mu.Unlock()
	h.p.Error(errors.New("the stream broke off"))
	h.wait("a live", func(p *Player) bool { return h.stream.count("load") == 2 && p.s.Loop == nil })
	if last := h.stream.lastLoad(); strings.Contains(last, "loop") {
		t.Errorf("the engine loaded %q", last)
	}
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
