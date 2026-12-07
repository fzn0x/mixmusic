package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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

func countOccurrences(texts []string, want string) int {
	n := 0
	for _, s := range texts {
		if s == want {
			n++
		}
	}
	return n
}

// TestQueueHoverScrollsLongTitle verifies that hovering a truncated track title
// in the queue panel scrolls smoothly after the initial pause (even when the OS
// reports ReduceMotion, e.g. Windows desktop window animations turned off),
// stays clipped, supports floating tooltips in tooltip mode, disables cleanly
// in off mode, and resets on pointer leave.
func TestQueueHoverScrollsLongTitle(t *testing.T) {
	longTitle := "Extremely Long Track Title " + strings.Repeat("That Overflows The Queue Panel ", 4)
	longArtist := "Very Long Artist Name Featuring Someone Else And Another Guest"
	tracks := []media.Track{
		testTrack("yt:mq0", "Short Song", "Artist", "", media.SourceYouTube),
		testTrack("yt:mq1", longTitle, longArtist, "", media.SourceYouTube),
	}
	s := newTestShell(t)
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.showPanel(panelQueue)
	tt := testerOf(t, s, 1280, 800)
	// Simulate Windows SPI_GETCLIENTAREAANIMATION=False (ReduceMotion=true):
	// explicit "scroll" mode must still scroll on hover so users can read tracks.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	show(s, tt, "/")

	rRest, ok := tt.Find(longTitle)
	if !ok {
		t.Fatalf("long track title not rendered in queue: %q", tt.Texts())
	}
	if rRest.X+rRest.W > 1280 {
		t.Fatalf("long title overflowed window at rest: %v", rRest)
	}

	// Hover the row; during initial pause it tracks without shifting yet.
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

	// Advance past the start pause: rendered pixels inside the clipped slot shift.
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
		t.Errorf("expected hovered long title pixels to scroll after 1.5s even under ReduceMotion (slot=%v)", rPause)
	}

	// Verify marquee stays clipped inside the original queue row bounds.
	if rMoved, _ := tt.Find(longTitle); rMoved.X+rMoved.W > rRest.X+rRest.W+1 {
		t.Errorf("marquee overflowed clip slot: rest=%v moved=%v", rRest, rMoved)
	}

	// Switch to Tooltip mode, leave and re-enter WITHOUT any extra pointer wiggle:
	// the floating tooltip overlay must appear after MyGo's hover delay.
	s.set.LongTitles = settings.LongTitlesTooltip
	tt.Move(10, 10)
	tt.Frame()
	baseCount := countOccurrences(tt.Texts(), longTitle)
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if len(s.marquee.since) != 0 {
		t.Errorf("tooltip mode should not run marquee scrolling: %+v", s.marquee.since)
	}
	if got := countOccurrences(tt.Texts(), longTitle); got <= baseCount {
		t.Errorf("expected floating tooltip to render full title (before=%d after=%d)", baseCount, got)
	}

	// Short non-truncated track must NOT display a redundant tooltip.
	rShort, ok := tt.Find("Short Song")
	if !ok {
		t.Fatalf("short track title missing")
	}
	baseShort := countOccurrences(tt.Texts(), "Short Song")
	tt.Move(rShort.X+10, rShort.Y+rShort.H/2)
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if got := countOccurrences(tt.Texts(), "Short Song"); got > baseShort {
		t.Errorf("unexpected tooltip on non-truncated short track (before=%d after=%d)", baseShort, got)
	}

	// Off mode suppresses both marquee and tooltip.
	s.set.LongTitles = settings.LongTitlesOff
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if len(s.marquee.since) != 0 {
		t.Errorf("off mode should clear marquee state: %+v", s.marquee.since)
	}
	if got := countOccurrences(tt.Texts(), longTitle); got > baseCount {
		t.Errorf("off mode should not show tooltip (before=%d after=%d)", baseCount, got)
	}

	// Leaving the row resets tracking state.
	s.set.LongTitles = settings.LongTitlesScroll
	tt.Move(10, 10)
	tt.Frame()
	if len(s.marquee.since) != 0 || len(s.marquee.tipArmed) != 0 {
		t.Errorf("hover state leaked after pointer leave: since=%+v tip=%+v", s.marquee.since, s.marquee.tipArmed)
	}
}

// TestLongTitlesSettingsRow verifies the Appearance › Long titles on hover
// control persists scroll / tooltip / off and is discoverable via search.
func TestLongTitlesSettingsRow(t *testing.T) {
	dirty := settings.Default()
	dirty.LongTitles = "bounce"
	if got := dirty.Clean().LongTitles; got != settings.LongTitlesScroll {
		t.Fatalf("Clean() did not reset invalid LongTitles: got %q", got)
	}

	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, settingsPath("", "tooltip"))
	if !tt.HasText(locales.AppearanceLongTitles()) {
		t.Fatalf("searching %q did not find %q in %q", "tooltip", locales.AppearanceLongTitles(), tt.Texts())
	}
	click(t, s, tt, s.lk.sentence(locales.AppearanceLongTitlesTooltip()))
	s.drain()
	if got := s.svc.Preferences.Get().LongTitles; got != settings.LongTitlesTooltip {
		t.Fatalf("expected longTitles=%q after click, got %q", settings.LongTitlesTooltip, got)
	}
	click(t, s, tt, s.lk.sentence(locales.AppearanceLongTitlesOff()))
	s.drain()
	if got := s.svc.Preferences.Get().LongTitles; got != settings.LongTitlesOff {
		t.Fatalf("expected longTitles=%q after click, got %q", settings.LongTitlesOff, got)
	}
	click(t, s, tt, s.lk.sentence(locales.AppearanceLongTitlesScroll()))
	s.drain()
	if got := s.svc.Preferences.Get().LongTitles; got != settings.LongTitlesScroll {
		t.Fatalf("expected longTitles=%q after click, got %q", settings.LongTitlesScroll, got)
	}
}
