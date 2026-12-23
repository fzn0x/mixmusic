package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestMarqueeOffsetCycle checks the single-pass schedule of marqueeOffset:
// start pause, eased forward glide, end pause, eased return glide, and rest
// at 0 with no further wait once the pass finishes.
func TestMarqueeOffsetCycle(t *testing.T) {
	const overflow = float32(126) // 3s forward at 42 DIP/s
	if off, moving, wait := marqueeOffset(overflow, 0); off != 0 || moving || wait != marqueeStartPause {
		t.Fatalf("at start: off=%v moving=%v wait=%v", off, moving, wait)
	}
	if off, moving, wait := marqueeOffset(overflow, -10*time.Millisecond); off != 0 || moving || wait != marqueeStartPause {
		t.Fatalf("before start: off=%v moving=%v wait=%v", off, moving, wait)
	}
	if off, moving, wait := marqueeOffset(overflow, 100*time.Millisecond); off != 0 || moving || wait != marqueeStartPause-100*time.Millisecond {
		t.Fatalf("during start pause: off=%v moving=%v wait=%v", off, moving, wait)
	}
	off1, moving1, wait1 := marqueeOffset(overflow, marqueeStartPause+500*time.Millisecond)
	off2, moving2, wait2 := marqueeOffset(overflow, marqueeStartPause+1500*time.Millisecond)
	if !moving1 || !moving2 || wait1 != 0 || wait2 != 0 || off1 <= 0 || off2 <= off1 || off2 >= overflow {
		t.Fatalf("during forward glide: off1=%v(%v,%v) off2=%v(%v,%v)", off1, moving1, wait1, off2, moving2, wait2)
	}
	if off, moving, wait := marqueeOffset(overflow, marqueeStartPause+3100*time.Millisecond); off != overflow || moving || wait <= 0 {
		t.Fatalf("during end pause: off=%v moving=%v wait=%v, want %v false >0", off, moving, wait, overflow)
	}
	retStart := marqueeStartPause + 3*time.Second + marqueeEndPause
	r1, rm1, rw1 := marqueeOffset(overflow, retStart+500*time.Millisecond)
	r2, rm2, rw2 := marqueeOffset(overflow, retStart+1200*time.Millisecond)
	if !rm1 || !rm2 || rw1 != 0 || rw2 != 0 || r1 >= overflow || r2 >= r1 || r2 <= 0 {
		t.Fatalf("during return glide: r1=%v(%v,%v) r2=%v(%v,%v)", r1, rm1, rw1, r2, rm2, rw2)
	}
	for _, after := range []time.Duration{10 * time.Second, time.Minute, time.Hour} {
		if off, moving, wait := marqueeOffset(overflow, after); off != 0 || moving || wait != 0 {
			t.Fatalf("after pass (%v): off=%v moving=%v wait=%v, want 0 false 0", after, off, moving, wait)
		}
	}
	for _, ov := range []float32{0, -10} {
		if off, moving, wait := marqueeOffset(ov, time.Second); off != 0 || moving || wait != 0 {
			t.Fatalf("overflow %v should not move: off=%v moving=%v wait=%v", ov, off, moving, wait)
		}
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

func snapRect(tt *ui.Tester, r ui.Rect) []byte {
	img := tt.Image()
	b := img.Bounds()
	x0, y0 := max(int(r.X), b.Min.X), max(int(r.Y), b.Min.Y)
	x1, y1 := min(int(r.X+r.W), b.Max.X), min(int(r.Y+r.H), b.Max.Y)
	out := make([]byte, 0, max(x1-x0, 0)*max(y1-y0, 0)*4)
	for y := y0; y < y1; y++ {
		out = append(out, img.Pix[img.PixOffset(x0, y):img.PixOffset(x1, y)]...)
	}
	return out
}

func countedTester(t testing.TB, s *shell, w, h int) (*ui.Tester, *int) {
	t.Helper()
	for _, key := range []string{"home:spotify", "home:youtube", "explore", "charts"} {
		s.loads[key] = &loaded[[]media.Shelf]{done: true}
	}
	if _, ok := s.loads["release"]; !ok {
		s.loads["release"] = &loaded[app.Release]{done: true}
	}
	builds := 0
	tt := ui.NewTester(func() { builds++; s.view() }, w, h)
	tt.Frame()
	return tt, &builds
}

// TestQueueHoverScrollsLongTitle verifies tooltip mode (default, using
// Element.Truncated), single-pass Draw-only scrolling with zero view rebuilds
// and zero pending frames after the pass finishes or the pointer leaves,
// re-hover reset, fallback to tooltip under ReduceMotion and battery saving
// (s.still), and off mode.
func TestQueueHoverScrollsLongTitle(t *testing.T) {
	longTitle := "Extremely Long Track Title " + strings.Repeat("That Overflows The Queue Panel ", 2)
	longArtist := "Very Long Artist Name Featuring Someone Else And Another Guest"
	tracks := []media.Track{
		testTrack("yt:mq0", "Short Song", "Artist", "", media.SourceYouTube),
		testTrack("yt:mq1", longTitle, longArtist, "", media.SourceYouTube),
	}
	s, plug := batteryShell(t)
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	// Pause playback so the sidebar's live card does not periodically flip
	// every 6 s (rail.go) and mask FramePending / build-count assertions.
	s.p.Pause()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	s.showPanel(panelQueue)
	tt, builds := countedTester(t, s, 1280, 800)
	show(s, tt, "/")

	if tt.FramePending() {
		t.Fatal("idle window has a frame pending before hover")
	}

	rRest, ok := tt.Find(longTitle)
	if !ok {
		t.Fatalf("long track title not rendered in queue: %q", tt.Texts())
	}
	if rRest.X+rRest.W > 1280 {
		t.Fatalf("long title overflowed window at rest: %v", rRest)
	}
	rShort, ok := tt.Find("Short Song")
	if !ok {
		t.Fatalf("short track title missing")
	}

	// Default mode is tooltip: truncated title and artist show tooltips;
	// short title does not.
	if s.longTitlesMode() != settings.LongTitlesTooltip {
		t.Fatalf("default longTitlesMode = %q, want %q", s.longTitlesMode(), settings.LongTitlesTooltip)
	}
	baseCount := countOccurrences(tt.Texts(), longTitle)
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	tt.Advance(800 * time.Millisecond)
	if got := countOccurrences(tt.Texts(), longTitle); got <= baseCount {
		t.Errorf("expected tooltip for truncated title in default mode (before=%d after=%d)", baseCount, got)
	}
	if tt.FramePending() {
		t.Error("tooltip mode left a frame pending after tooltip appeared")
	}
	if rArtist, ok := tt.Find(longArtist); !ok {
		t.Fatal("long artist line missing")
	} else {
		baseArtist := countOccurrences(tt.Texts(), longArtist)
		tt.Move(rArtist.X+20, rArtist.Y+rArtist.H/2)
		tt.Advance(800 * time.Millisecond)
		if got := countOccurrences(tt.Texts(), longArtist); got <= baseArtist {
			t.Errorf("expected tooltip for truncated artist in default mode (before=%d after=%d)", baseArtist, got)
		}
		if tt.FramePending() {
			t.Error("tooltip mode left a frame pending after artist tooltip appeared")
		}
	}

	baseShort := countOccurrences(tt.Texts(), "Short Song")
	tt.Move(rShort.X+10, rShort.Y+rShort.H/2)
	tt.Advance(800 * time.Millisecond)
	if got := countOccurrences(tt.Texts(), "Short Song"); got > baseShort {
		t.Errorf("unexpected tooltip on non-truncated short track (before=%d after=%d)", baseShort, got)
	}
	if tt.FramePending() {
		t.Error("hovering short title left a frame pending in tooltip mode")
	}

	// Switch to Scroll mode under normal motion (plugged in, ReduceMotion false).
	s.setPref(func(st *settings.Settings) { st.LongTitles = settings.LongTitlesScroll })
	tt.Move(10, 10)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("idle window in scroll mode has a frame pending")
	}

	// Hover the long title: scrolls inside Draw without rebuilding the view.
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	rHover, _ := tt.Find(longTitle)
	pxStart := snapRect(tt, rHover)
	wasBuilds := *builds

	tt.Advance(1500 * time.Millisecond)
	pxMoved := snapRect(tt, rHover)
	if bytes.Equal(pxStart, pxMoved) {
		t.Errorf("expected hovered long title pixels to scroll after 1.5s (slot=%v)", rHover)
	}
	if !tt.FramePending() {
		t.Error("expected a frame pending while scrolling mid-pass")
	}
	if *builds != wasBuilds {
		t.Errorf("marquee rebuilt the view %d times while scrolling; want 0", *builds-wasBuilds)
	}
	if rMoved, _ := tt.Find(longTitle); rMoved.X+rMoved.W > rRest.X+rRest.W+1 {
		t.Errorf("marquee overflowed rest slot: rest=%v moved=%v", rRest, rMoved)
	}

	// Resting for 60 s finishes the single pass and stops asking for frames.
	tt.Advance(time.Minute)
	pending := 0
	for range 100 {
		if tt.FramePending() {
			pending++
		}
		tt.Advance(100 * time.Millisecond)
	}
	if pending != 0 {
		t.Errorf("long title still had a frame pending in %d of 100 samples after resting 60s", pending)
	}
	if *builds != wasBuilds {
		t.Errorf("marquee rebuilt the view %d times while completing its pass and resting; want 0", *builds-wasBuilds)
	}
	if pxDone := snapRect(tt, rHover); !bytes.Equal(pxDone, pxStart) {
		t.Error("expected scrolled title to return to its start position after one pass")
	}

	// Leaving and hovering again starts a fresh pass.
	tt.Move(10, 10)
	if tt.FramePending() {
		t.Error("frame still pending after pointer left finished marquee")
	}
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	pxReenter := snapRect(tt, rHover)
	wasBuilds = *builds
	tt.Advance(1500 * time.Millisecond)
	if bytes.Equal(pxReenter, snapRect(tt, rHover)) {
		t.Error("re-hovering long title did not trigger a fresh scroll pass")
	}
	if *builds != wasBuilds {
		t.Errorf("re-hovered marquee rebuilt the view %d times while scrolling; want 0", *builds-wasBuilds)
	}

	// Leaving mid-scroll stops requesting frames immediately.
	tt.Move(10, 10)
	if tt.FramePending() {
		t.Error("frame still pending after pointer left mid-scroll")
	}
	tt.Advance(2 * time.Second)
	if tt.FramePending() {
		t.Error("frame became pending while idle after leaving mid-scroll")
	}

	// Hovering a short title in scroll mode requests no frames and does not shift.
	tt.Move(rShort.X+10, rShort.Y+rShort.H/2)
	rShortHover, _ := tt.Find("Short Song")
	pxShort := snapRect(tt, rShortHover)
	if tt.FramePending() {
		t.Error("hovering short title requested a frame in scroll mode")
	}
	tt.Advance(2 * time.Second)
	if tt.FramePending() {
		t.Error("hovering short title had a frame pending after 2s")
	}
	if !bytes.Equal(pxShort, snapRect(tt, rShortHover)) {
		t.Error("short title pixels shifted on hover")
	}

	// Under Reduced motion, scroll mode falls back to tooltip and does not scroll.
	// Crop below the top 6 DIP so the tooltip overlay's drop shadow above the
	// anchor does not count as horizontal text movement.
	glyphBand := ui.Rect{X: rHover.X, Y: rHover.Y + 6, W: rHover.W, H: max(rHover.H-6, 4)}
	tt.Move(10, 10)
	tt.Advance(time.Second)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	pxStill := snapRect(tt, glyphBand)
	tt.Advance(1500 * time.Millisecond)
	if !bytes.Equal(pxStill, snapRect(tt, glyphBand)) {
		t.Error("scroll mode moved under ReduceMotion; want tooltip fallback")
	}
	if tt.FramePending() {
		t.Error("scroll mode under ReduceMotion left a frame pending")
	}
	if got := countOccurrences(tt.Texts(), longTitle); got <= baseCount {
		t.Errorf("scroll mode under ReduceMotion did not show tooltip fallback (before=%d after=%d)", baseCount, got)
	}

	// On battery with LighterOnBattery enabled, scroll mode also falls back to tooltip.
	tt.Move(10, 10)
	tt.Advance(time.Second)
	tt.SetPreferences(ui.Preferences{})
	plug(true)
	s.drain()
	tt.Frame()
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	pxBatt := snapRect(tt, glyphBand)
	tt.Advance(1500 * time.Millisecond)
	if !bytes.Equal(pxBatt, snapRect(tt, glyphBand)) {
		t.Error("scroll mode moved while saving battery; want tooltip fallback")
	}
	if tt.FramePending() {
		t.Error("scroll mode while saving battery left a frame pending")
	}
	if got := countOccurrences(tt.Texts(), longTitle); got <= baseCount {
		t.Errorf("scroll mode while saving battery did not show tooltip fallback (before=%d after=%d)", baseCount, got)
	}

	// Off mode suppresses both scroll and tooltip and requests no frames.
	plug(false)
	s.setPref(func(st *settings.Settings) { st.LongTitles = settings.LongTitlesOff })
	s.drain()
	tt.Move(10, 10)
	tt.Frame()
	tt.Move(rRest.X+20, rRest.Y+rRest.H/2)
	pxOff := snapRect(tt, rHover)
	tt.Advance(1500 * time.Millisecond)
	if !bytes.Equal(pxOff, snapRect(tt, rHover)) {
		t.Error("off mode scrolled hovered title")
	}
	if tt.FramePending() {
		t.Error("off mode left a frame pending")
	}
	if got := countOccurrences(tt.Texts(), longTitle); got > baseCount {
		t.Errorf("off mode showed tooltip (before=%d after=%d)", baseCount, got)
	}
}

// TestMarqueeNoIdleClip verifies that idle hoverScrollText matches a plain
// unclipped ui.Text (preserving marks above/below the line box) and that
// active scrolling clips horizontally without spilling past its slot width.
func TestMarqueeNoIdleClip(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.LongTitles = settings.LongTitlesScroll })
	const (
		sample = "Tiếng Việt ก้ำกึ่ง"
		size   = float32(16)
		slotW  = float32(140)
	)
	ink := style.RGB(255, 255, 255)
	bg := style.RGB(0, 0, 0)
	render := func(useMarquee bool) []byte {
		tt := ui.NewTester(func() {
			// TODO(mygo 1.0): .Font(s.lk.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(bg), style.Padding(40), style.Font(s.lk.body)).Children(func() {
				ui.Box().Style(style.Width(260)).Children(func() {
					if useMarquee {
						s.hoverScrollText("clip-test", sample, size, 0, ink, false)
					} else {
						ui.Text(sample).Key("plain-test").Style(style.FontSize(size), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
					}
				})
			})
		}, 340, 120)
		tt.Frame()
		return append([]byte(nil), tt.Image().Pix...)
	}
	if !bytes.Equal(render(false), render(true)) {
		t.Error("idle hoverScrollText pixels differ from plain unclipped ui.Text")
	}

	// While actively scrolling, nothing is painted past the slot's right edge.
	longSample := sample + " " + strings.Repeat("Overflowing Title Text ", 4)
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Font(s.lk.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(bg), style.Padding(40), style.Font(s.lk.body)).Children(func() {
			ui.Row().Style(style.Width(slotW), style.MinWidth(0)).Children(func() {
				s.hoverScrollText("scroll-clip", longSample, size, 0, ink, true)
			})
		})
	}, 340, 120)
	tt.Frame()
	tt.Advance(1200 * time.Millisecond)
	outside := snapRect(tt, ui.Rect{X: 40 + slotW + 2, Y: 20, W: 140, H: 80})
	for i := 0; i+3 < len(outside); i += 4 {
		if outside[i] != 0 || outside[i+1] != 0 || outside[i+2] != 0 {
			t.Fatalf("scrolling marquee painted outside its horizontal slot (pixel rgb=%d,%d,%d)", outside[i], outside[i+1], outside[i+2])
		}
	}
}

// TestLongTitlesSettingsRow verifies defaults, Clean normalization, the
// Appearance › Long titles on hover control persistence on desktop, and that
// the row is hidden on phones.
func TestLongTitlesSettingsRow(t *testing.T) {
	if got := settings.Default().LongTitles; got != settings.LongTitlesTooltip {
		t.Fatalf("Default().LongTitles = %q, want %q", got, settings.LongTitlesTooltip)
	}
	for _, bad := range []string{"", "bounce"} {
		dirty := settings.Default()
		dirty.LongTitles = bad
		if got := dirty.Clean().LongTitles; got != settings.LongTitlesTooltip {
			t.Fatalf("Clean() for %q = %q, want %q", bad, got, settings.LongTitlesTooltip)
		}
	}
	for _, want := range []string{settings.LongTitlesScroll, settings.LongTitlesTooltip, settings.LongTitlesOff} {
		st := settings.Default()
		st.LongTitles = want
		if got := st.Clean().LongTitles; got != want {
			t.Fatalf("Clean() did not preserve %q: got %q", want, got)
		}
	}

	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, settingsPath("", "tooltip"))
	if !tt.HasText(locales.AppearanceLongTitles()) {
		t.Fatalf("searching %q did not find %q in %q", "tooltip", locales.AppearanceLongTitles(), tt.Texts())
	}
	click(t, s, tt, s.lk.sentence(locales.AppearanceLongTitlesScroll()))
	s.drain()
	if got := s.svc.Preferences.Get().LongTitles; got != settings.LongTitlesScroll {
		t.Fatalf("expected longTitles=%q after click, got %q", settings.LongTitlesScroll, got)
	}
	click(t, s, tt, s.lk.sentence(locales.AppearanceLongTitlesOff()))
	s.drain()
	if got := s.svc.Preferences.Get().LongTitles; got != settings.LongTitlesOff {
		t.Fatalf("expected longTitles=%q after click, got %q", settings.LongTitlesOff, got)
	}
	click(t, s, tt, s.lk.sentence(locales.AppearanceLongTitlesTooltip()))
	s.drain()
	if got := s.svc.Preferences.Get().LongTitles; got != settings.LongTitlesTooltip {
		t.Fatalf("expected longTitles=%q after click, got %q", settings.LongTitlesTooltip, got)
	}

	// On phones, the row is omitted from Appearance and from settings search.
	onPhone = true
	ps := newTestShell(t)
	ptt := testerOf(t, ps, 390, 9000)
	show(ps, ptt, settingsPath("appearance", ""))
	if ptt.HasText(locales.AppearanceLongTitles()) {
		t.Errorf("phone Appearance settings still show %q", locales.AppearanceLongTitles())
	}
	if !slices.Contains(paneTexts(t, ps, settingsPath("", "marquee")), locales.SettingsNoMatch("marquee")) {
		t.Error("phone settings search still finds Long titles on hover")
	}
}
