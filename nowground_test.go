package main

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestGroundReadable keeps the text and the muted text of every built-in
// theme readable at 4.5:1 on a ground of every cover's colour (#602), as
// readable as on the theme's own ground where that reads at less, and on
// every pixel of a blurred cover moved toward it.
func TestGroundReadable(t *testing.T) {
	s := newTestShell(t)
	cover := image.NewRGBA(image.Rect(0, 0, 6, 1))
	for i, c := range []color.RGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {255, 0, 0, 255}, {128, 128, 128, 255}, {0, 200, 255, 255}, {30, 20, 10, 255}} {
		cover.SetRGBA(i, 0, c)
	}
	for _, th := range s.inv.Themes {
		if !th.Builtin {
			continue
		}
		k := contrastLook(s, th.ID, settings.LayoutBlend, "")
		inks := inksOf(&k)
		least := func(ink color.NRGBA) float64 { return min(groundRatio, contrast(over(ink, inks.bg), inks.bg)) - 0.01 }
		check := func(what string, g color.NRGBA) {
			t.Helper()
			for _, ink := range []color.NRGBA{inks.text, inks.muted} {
				if r := contrast(over(ink, g), g); r < least(ink) {
					t.Errorf("%s, %s: %v reads at %.2f on %v", th.ID, what, ink, r, g)
				}
			}
		}
		tone := groundTone(k.dark)
		for _, art := range contrastArtworks[1:] {
			c, _ := parseColor(art)
			check("the colour of "+art, groundReadable(toned(c, tone.lo, tone.hi, tone.sat), inks))
			check("the light of "+art, groundReadable(c, inks))
		}
		blurred := readableGround(cover, inks)
		for x := range 6 {
			check("a blurred cover's pixel", color.NRGBAModel.Convert(blurred.At(x, 0)).(color.NRGBA))
		}
	}
}

// groundShell is a test shell playing a song whose cover's colour is
// art, on the now playing ground, as the settings set it.
func groundShell(t *testing.T, ground settings.Ground, underBar bool) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.NowPlayingGround, set.GroundUnderBar = ground, underBar
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel.Set("")
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	s.artURL, s.artColor = "kept", "#d8572a"
	s.restyle()
	tt := testerOf(t, s, 1200, 800)
	return s, tt
}

// pixel is the colour of the last frame of tt at x, y.
func pixel(tt *ui.Tester, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(tt.Image().At(x, y)).(color.NRGBA)
}

// TestNowPlayingGround lays the now playing page on the cover's colour,
// readable, and leaves the other pages on the theme's ground; under the
// player bar too, on every page, while the settings ask.
func TestNowPlayingGround(t *testing.T) {
	s, tt := groundShell(t, settings.GroundColor, false)
	k := &s.lk
	w, h := 1200, 800
	edge, bar := image.Pt(w-3, h/2), image.Pt(3, h-int(k.player)/2)
	show(s, tt, "/")
	home, homeBar := pixel(tt, edge.X, edge.Y), pixel(tt, bar.X, bar.Y)
	if home != nrgba(k.bg) {
		t.Errorf("another page's ground is %v, not the theme's %v", home, nrgba(k.bg))
	}
	show(s, tt, "/now-playing")
	g := pixel(tt, edge.X, edge.Y)
	if g == home {
		t.Error("the now playing page is on the theme's ground")
	}
	for _, ink := range []style.Color{k.text, k.muted} {
		if r := contrast(nrgba(ink), g); r < groundRatio-0.05 {
			t.Errorf("%v reads at %.2f on the ground %v", ink, r, g)
		}
	}
	if got := pixel(tt, bar.X, bar.Y); got != homeBar {
		t.Errorf("the player bar takes the ground: %v, not %v", got, homeBar)
	}

	s, tt = groundShell(t, settings.GroundColor, true)
	show(s, tt, "/")
	if got := pixel(tt, bar.X, bar.Y); got == homeBar {
		t.Error("the player bar isn't on the ground of the cover")
	}
	if got := pixel(tt, edge.X, edge.Y); got != home {
		t.Errorf("another page's ground is %v under the bar's", got)
	}
}

// TestGlassGroundStaysInGlass starts the Glass layout, which lays the now
// playing page on the moving cover, and chooses another ground there and that
// one again: every other layout keeps to the theme's ground, and the Glass
// layout doesn't take what is chosen in them either.
func TestGlassGroundStaysInGlass(t *testing.T) {
	s, tt := groundShell(t, settings.GroundTheme, false)
	wears := func(l settings.Layout) {
		t.Helper()
		set := s.svc.Preferences.Get()
		set.Layout = l
		if _, err := s.svc.Preferences.Set(set); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		drain(s)
		tt.Frame()
	}
	choose := func(ground string) {
		t.Helper()
		show(s, tt, "/settings/appearance")
		clickRole(t, s, tt, ui.RolePopUpButton, locales.AppearanceGround())
		click(t, s, tt, ground)
	}
	chosen := func() string {
		show(s, tt, "/settings/appearance")
		sel, _ := tt.AccessByRole(ui.RolePopUpButton, locales.AppearanceGround())
		return sel.Value
	}
	covered := func() bool {
		show(s, tt, "/now-playing")
		return pixel(tt, 1197, 400) != nrgba(s.lk.bg)
	}
	underBar := func() bool {
		show(s, tt, "/settings/appearance")
		_, ok := tt.AccessByRole(ui.RoleSwitch, locales.AppearanceGroundUnderBar())
		return ok
	}
	wears(settings.LayoutGlass)
	if underBar() {
		t.Error("the moving cover behind the whole window has a switch for the player bar")
	}
	if !covered() || chosen() != locales.AppearanceGroundMoving() {
		t.Errorf("the Glass layout starts on %q", chosen())
	}
	choose(locales.AppearanceGroundTheme())
	if covered() {
		t.Error("the theme's ground chosen in the Glass layout doesn't show there")
	}
	choose(locales.AppearanceGroundMoving())
	if !covered() {
		t.Error("the moving cover chosen in the Glass layout doesn't show there")
	}
	for _, l := range settings.Layouts {
		if wears(l); covered() != (l == settings.LayoutGlass) {
			t.Errorf("%s: the now playing page is on the cover: %v", l, covered())
		}
	}
	wears(settings.LayoutBlend)
	if got := chosen(); got != locales.AppearanceGroundTheme() {
		t.Errorf("the settings of the Blend layout show %q", got)
	}
	choose(locales.AppearanceGroundColor())
	if !covered() {
		t.Error("the colour chosen in the Blend layout doesn't show there")
	}
	if !underBar() {
		t.Error("the colour chosen in the Blend layout has no switch for the player bar")
	}
	if set := s.svc.Preferences.Get(); set.NowPlayingGround != settings.GroundColor || set.GlassGround != settings.GroundMoving {
		t.Errorf("kept %q, and %q for the Glass layout", set.NowPlayingGround, set.GlassGround)
	}
	wears(settings.LayoutGlass)
	if got := chosen(); got != locales.AppearanceGroundMoving() {
		t.Errorf("the settings of the Glass layout show %q", got)
	}
}

// TestNowPlayingGroundEveryChoice lays each ground of the cover on the
// now playing page, in a theme of effects and one of none; the drifting
// lights hold still while the computer asks for less motion, and drift
// otherwise.
func TestNowPlayingGroundEveryChoice(t *testing.T) {
	for _, ground := range settings.Grounds[1:] {
		s, tt := groundShell(t, ground, true)
		show(s, tt, "/now-playing")
		if got := pixel(tt, 1197, 400); got == nrgba(s.lk.bg) && ground != settings.GroundGradient {
			t.Errorf("%s: the page is on the theme's ground", ground)
		}
	}
	s, tt := groundShell(t, settings.GroundDrifting, false)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	show(s, tt, "/now-playing")
	// The page's edge, down its height.
	edge := func() (out []color.NRGBA) {
		for y := 100; y < 700; y += 50 {
			out = append(out, pixel(tt, 1197, y))
		}
		return out
	}
	still := edge()
	tt.Advance(15 * time.Second)
	tt.Frame()
	if got := edge(); !slices.Equal(got, still) {
		t.Errorf("under less motion, the lights drift: %v, then %v", still, got)
	}
	tt.SetPreferences(ui.Preferences{})
	// The lights drift across and back, so the 15 s below must not span
	// a turn, where they would end as far across as they started: they
	// start a quarter of the way across, not wherever the clock put them.
	start := auroraStart
	auroraStart = s.ctx.Now().Add(-auroraPeriod / 4)
	t.Cleanup(func() { auroraStart = start })
	s.refresh()
	tt.Frame()
	before := edge()
	tt.Advance(15 * time.Second)
	tt.Frame()
	if got := edge(); slices.Equal(got, before) {
		t.Error("the lights don't drift")
	}
}
