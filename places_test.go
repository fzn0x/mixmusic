package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPaletteAtTheBarsEnd keeps the palette's button at the end of the top
// bar on a page whose head is in view, as the bar shows none then.
func TestPaletteAtTheBarsEnd(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/stats")
	r, ok := tt.Find(locales.TopbarPalette())
	if !ok || r.X+r.W != 1280-16 {
		t.Errorf("the palette's button is at %+v, shown %v, not at the bar's end", r, ok)
	}
}

// TestDisabledButtonsShowHalf keeps a disabled button at half its opacity,
// as MyGo's other disabled controls, and a round one at less.
func TestDisabledButtonsShowHalf(t *testing.T) {
	s := newTestShell(t)
	tt := newTester(t, s, func() {
		ui.Row().Style(style.Padding(20), style.Gap(20), style.Background(style.RGB(0, 0, 0)), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.button("", "words", false).Disabled(true)
			s.round("", "play", "round", true, true, 48, 22)
		})
	}, 400, 120)
	brightest := func(label string) uint8 {
		r := placeOf(t, tt, label)
		img, most := tt.Image(), uint8(0)
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				most = max(most, img.RGBAAt(x, y).G)
			}
		}
		return most
	}
	if got := brightest("words"); got < 120 || got > 135 {
		t.Errorf("a disabled button's ink is at %d of 255, want half", got)
	}
	if got := brightest("round"); got < 50 || got > 65 {
		t.Errorf("a disabled round button is at %d of 255, want 0.225 of it", got)
	}
}

// TestPhoneHomeTileOfTwoRows keeps Home's tile of two rows as tall as two
// on a phone, where it stands alone in them.
func TestPhoneHomeTileOfTwoRows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	r, ok := tt.Find(locales.HomeSearchMusic())
	if !ok || r.H != 2*150-s.lk.gap/2 {
		t.Errorf("the tile is at %+v, shown %v, not two rows tall", r, ok)
	}
}

// TestUpNextGapsAroundPlaying keeps the entry playing apart from the ones
// played before it and those to come.
func TestUpNextGapsAroundPlaying(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.showPanel("queue")
	tt := testerOf(t, s, 1280, 820)
	y := func(i int) float32 {
		t.Helper()
		r, ok := tt.Find(locales.PanelPlayTrack(testTracks[i].Title))
		if !ok {
			t.Fatalf("no entry of %q: %q", testTracks[i].Title, tt.Texts())
		}
		return r.Y
	}
	if apart := y(2) - y(1); apart != queueRowHeight+12 {
		t.Errorf("the next entry is %v below the one playing, want %v", apart, queueRowHeight+12)
	}
	if apart := y(3) - y(2); apart != queueRowHeight {
		t.Errorf("the entries to come are %v apart, want %v", apart, queueRowHeight)
	}
}
