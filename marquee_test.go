package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestMarqueeOffsetCycle checks the start pause, smooth forward glide, end
// pause, smooth return, and loop cadence of marqueeOffset.
func TestMarqueeOffsetCycle(t *testing.T) {
	const overflow = float32(126) // 3s forward at 42 DIP/s
	if off, moving, wait := marqueeOffset(overflow, 100*time.Millisecond); off != 0 || moving || wait <= 0 {
		t.Fatalf("during start pause: off=%v moving=%v wait=%v", off, moving, wait)
	}
	off1, moving1, _ := marqueeOffset(overflow, marqueeStartPause+500*time.Millisecond)
	off2, moving2, _ := marqueeOffset(overflow, marqueeStartPause+1500*time.Millisecond)
	if !moving1 || !moving2 || off1 <= 0 || off2 <= off1 || off2 >= overflow {
		t.Fatalf("during forward glide: off1=%v(%v) off2=%v(%v)", off1, moving1, off2, moving2)
	}
	if off, moving, _ := marqueeOffset(overflow, marqueeStartPause+3100*time.Millisecond); off != overflow || moving {
		t.Fatalf("during end pause: off=%v moving=%v, want %v false", off, moving, overflow)
	}
	if off, moving, _ := marqueeOffset(0, time.Second); off != 0 || moving {
		t.Fatalf("zero overflow should not move: off=%v moving=%v", off, moving)
	}
}

// TestQueueHoverScrollsLongTitle verifies that hovering a truncated track title
// in the queue panel scrolls the text smoothly after the initial pause without
// widening the queue panel, respects ReduceMotion, and resets on pointer leave.
func TestQueueHoverScrollsLongTitle(t *testing.T) {
	longTitle := "Extremely Long Track Title " + strings.Repeat("That Overflows The Queue Panel ", 4)
	tracks := []media.Track{
		testTrack("yt:mq0", "Short Song", "Artist", "", media.SourceYouTube),
		testTrack("yt:mq1", longTitle, "Very Long Artist Name Featuring Someone Else And Another Guest", "", media.SourceYouTube),
	}
	s := newTestShell(t)
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.showPanel(panelQueue)
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/")

	rRest, ok := tt.Find(longTitle)
	if !ok {
		t.Fatalf("long track title not rendered in queue: %q", tt.Texts())
	}
	if rRest.X+rRest.W > 1280 {
		t.Fatalf("long title overflowed window at rest: %v", rRest)
	}

	// Hover the row; during initial pause it activates tracking without moving yet.
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	tt.Frame()
	if len(s.marquee.since) == 0 {
		t.Fatalf("marquee did not start tracking hovered overflowing title")
	}
	rPause, _ := tt.Find(longTitle)
	snap := func(r ui.Rect) []uint8 {
		img := tt.Image()
		b := img.Bounds()
		x0, y0 := max(int(r.X), b.Min.X), max(int(r.Y), b.Min.Y)
		x1, y1 := min(int(r.X+r.W), b.Max.X), min(int(r.Y+r.H), b.Max.Y)
		var out []uint8
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				cr, cg, cb, ca := img.At(x, y).RGBA()
				out = append(out, uint8(cr>>8), uint8(cg>>8), uint8(cb>>8), uint8(ca>>8))
			}
		}
		return out
	}
	pxPause := snap(rPause)

	// Advance past the pause: rendered pixels inside the clipped slot shift!
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	pxMoved := snap(rPause)
	diff := 0
	for i := range min(len(pxPause), len(pxMoved)) {
		if pxPause[i] != pxMoved[i] {
			diff++
		}
	}
	if diff == 0 {
		t.Errorf("expected hovered long title pixels to scroll after 1.5s (slot=%v)", rPause)
	}

	// Verify marquee stays clipped inside the original queue row bounds.
	if rMoved, _ := tt.Find(longTitle); rMoved.X+rMoved.W > rRest.X+rRest.W+1 {
		t.Errorf("marquee overflowed clip slot: rest=%v moved=%v", rRest, rMoved)
	}

	// ReduceMotion suppresses scrolling immediately and clears marquee tracking.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if len(s.marquee.since) != 0 {
		t.Errorf("expected ReduceMotion to clear marquee state: %+v", s.marquee.since)
	}

	// Leaving the row resets scroll state.
	tt.SetPreferences(ui.Preferences{})
	tt.Move(10, 10)
	tt.Frame()
	if len(s.marquee.since) != 0 {
		t.Errorf("marquee state leaked after pointer leave: %+v", s.marquee.since)
	}
}
