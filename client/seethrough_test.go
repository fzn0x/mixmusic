package main

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestWindowMaterial asks for the system's material behind the window in the
// Glass layout alone, and where the system has one.
func TestWindowMaterial(t *testing.T) {
	for _, c := range []struct {
		goos  string
		glass bool
		want  mygo.Vibrancy
	}{
		{"windows", true, mygo.VibrancyAcrylic},
		{"darwin", true, mygo.VibrancySidebar},
		{"linux", true, mygo.VibrancyNone},
		{"android", true, mygo.VibrancyNone},
		{"windows", false, mygo.VibrancyNone},
		{"darwin", false, mygo.VibrancyNone},
	} {
		if got := windowMaterial(c.goos, c.glass); got != c.want {
			t.Errorf("on %s, with the Glass layout %v, the window asks for %v, not %v", c.goos, c.glass, got, c.want)
		}
	}
}

// showMaterial has the test's windows have a material behind them, or none, as
// the signal tells.
func showMaterial(t *testing.T) *ui.Signal[bool] {
	t.Helper()
	shows := ui.NewSignal(true)
	was := materialShows
	materialShows = func(*ui.Context) bool { return shows.Get() }
	t.Cleanup(func() { materialShows = was })
	return shows
}

// TestGlassSidebarSeesThrough has the rail show what is behind the window, from
// its top to its foot, with the ground and the player bar beside it, on either
// side; and be a pane over the ground where nothing shows there, or where a
// picture of the user's own lies behind the whole window.
func TestGlassSidebarSeesThrough(t *testing.T) {
	shows := showMaterial(t)
	s := glassShell(t, "glass-dark", false)
	s.main = true
	tt := testerOf(t, s, 1280, 820)
	// clear tells how much of the window's own shows at a point, of 255: what
	// isn't painted lets the system's material through.
	clear := func(x, y int) int { return 255 - int(tt.Image().RGBAAt(x, y).A) }
	look := func(what string, rail, beside, bar int, through bool) {
		t.Helper()
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		for _, y := range []int{3, 400, 816} {
			if got := clear(rail, y); (got > 100) != through {
				t.Errorf("%s: at %v of the rail, %d of what is behind the window shows", what, y, got)
			}
			if got := clear(beside, y); got != 0 {
				t.Errorf("%s: at %v beside the rail, %d of what is behind the window shows", what, y, got)
			}
		}
		if r, ok := tt.Find("Volume"); !ok || bar > 0 && r.X+r.W > float32(bar) {
			t.Errorf("%s: the player bar's volume is at %v, %v", what, r, ok)
		}
	}
	rail := int(s.lk.rail)
	look("at the left", 4, rail+4, 0, true)
	s.setPref(func(st *settings.Settings) { st.SwapSides = true })
	look("at the right", 1276, 1276-rail, 1280-rail, true)
	s.setPref(func(st *settings.Settings) { st.SwapSides = false })
	shows.Set(false)
	look("with no material", 2, rail+4, 0, false)
	shows.Set(true)
	look("with the material back", 4, rail+4, 0, true)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	look("with less transparency", 2, rail+4, 0, false)
	tt.SetPreferences(ui.Preferences{})
	look("with transparency back", 4, rail+4, 0, true)
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	look("in another layout", 4, rail+4, 0, false)
}

// TestGlassSidebarFolds unfolds and folds the see-through rail in a narrow
// window, which no setting tells of: the rail takes its new width at once, and
// the ground covers all beside it, or all of the window, as the rail turns to a
// pane where the player bar has too little room beside it.
func TestGlassSidebarFolds(t *testing.T) {
	showMaterial(t)
	s := glassShell(t, "glass-dark", false)
	s.main = true
	tt := testerOf(t, s, 1100, 820)
	check := func(what string, rail int, through bool) {
		t.Helper()
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		img := tt.Image()
		for _, x := range []int{rail + 4, 200, 240, 600} {
			if a := img.RGBAAt(x, 300).A; (x > rail || !through) && a != 255 {
				t.Errorf("%s: %d beside the rail, which is %d wide, shows what is behind the window", what, x, rail)
			}
		}
		if (img.RGBAAt(rail-4, 300).A < 200) != through {
			t.Errorf("%s: the rail, %d wide, isn't see-through %v", what, rail, through)
		}
	}
	unfolded := int(s.lk.rail)
	check("folded", foldedRail, true)
	tt.Click("Expand the sidebar")
	check("unfolded", unfolded, false)
	tt.Click("Collapse the sidebar")
	check("folded again", foldedRail, true)
	tt.Resize(1000, 820)
	check("in a narrower window", foldedRail, false)
	tt.Resize(1280, 820)
	check("in a wide window", unfolded, true)
}

// TestGlassPlayerInset has the cover in the player bar as far from the bar's
// end as from its top and its foot.
func TestGlassPlayerInset(t *testing.T) {
	s := glassShell(t, "mix", false)
	k := &s.lk
	if k.player != glassPlayer {
		t.Fatalf("the player bar is %v high", k.player)
	}
	if above := (k.player - barArt) / 2; above < 16 {
		t.Errorf("the cover has %v above it in the player bar", above)
	}
}

// TestGlassReadsOnAnyCover checks every ink of the Glass layout, in every theme
// and with the accents of many covers, over the worst the cover behind the
// pages gets: at 4.5:1, and the services' marks at 3:1.
func TestGlassReadsOnAnyCover(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		for _, art := range contrastArtworks {
			k := contrastLook(s, th.ID, settings.LayoutGlass, art)
			cover := black
			if k.dark {
				cover = white
			}
			ground := over(alpha(nrgba(k.bg), glassVeil(k.dark)), groundReadable(cover, inksOf(&k)))
			on := func(fill style.Color) style.Color { return col(over(nrgba(fill), ground)) }
			none := on(style.Transparent)
			checkContrast(t, th.ID+", with the cover "+art, []contrastRole{
				{"text on the ground", k.text, none, 4.5},
				{"muted text on the ground", k.muted, none, 4.5},
				{"text on surface", k.text, on(k.surface), 4.5},
				{"muted text on surface", k.muted, on(k.surface), 4.5},
				{"text on surface-2", k.text, on(k.surface2), 4.5},
				{"muted text on surface-2", k.muted, on(k.surface2), 4.5},
				{"ink on what is chosen", k.selectedText, on(k.selected), 4.5},
				{"secondary ink on what is chosen", k.selectedSub, on(k.selected), 4.5},
				{"ink on a tonal button", k.tonalInk, on(k.tonalFill), 4.5},
				{"the accent on the ground", k.accent, none, 4.5},
				{"the accent on surface", k.accent, on(k.surface), 4.5},
				{"errors", k.danger, none, 4.5},
				{"errors on a pane over white", k.danger, col(k.lens.shows([3]float32{1, 1, 1})), 4.5},
				{"errors on a pane over black", k.danger, col(k.lens.shows([3]float32{})), 4.5},
				{"YouTube's mark", k.youtube, none, 3},
				{"Spotify's mark", k.spotify, none, 3},
			})
		}
	}
}

// TestGlassTellsChosen tells what is chosen, in every theme, from what isn't, on
// the theme's own ground, which shows while nothing plays, and on the worst of
// the covers; and the cards, the fields and the edges from the ground.
func TestGlassTellsChosen(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		k := contrastLook(s, th.ID, settings.LayoutGlass, contrastArtworks[0])
		cover := black
		if k.dark {
			cover = white
		}
		worst := over(alpha(nrgba(k.bg), glassVeil(k.dark)), groundReadable(cover, inksOf(&k)))
		for what, ground := range map[string]color.NRGBA{"its own ground": nrgba(k.bg), "the worst of the covers": worst} {
			on := func(fill style.Color) color.NRGBA { return over(nrgba(fill), ground) }
			for other, fill := range map[string]style.Color{"the ground": style.Transparent, "a chip": k.tonalFill} {
				if got := contrast(on(k.selected), on(fill)); got < 1.09 {
					t.Errorf("%s, on %s: what is chosen is %.2f:1 from %s", th.ID, what, got, other)
				}
			}
			if got := contrast(on(k.border), ground); got < 1.15 {
				t.Errorf("%s, on %s: an edge is %.2f:1", th.ID, what, got)
			}
			for sheet, fill := range map[string]style.Color{"a card": k.surface, "a field": k.surface2} {
				if got := contrast(on(fill), ground); got < 1.02 {
					t.Errorf("%s, on %s: %s is %.2f:1", th.ID, what, sheet, got)
				}
			}
		}
	}
}

// TestGlassLensReads checks the text and the muted text at 4.5:1 on the lens
// of the panes, in every theme, over every colour that can pass under it; and
// that the glass still tells light from dark, rather than be a plain grey.
func TestGlassLensReads(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		set := s.set
		set.FollowSystem, set.Theme, set.Layout = false, th.ID, settings.LayoutGlass
		k := newLook(set, s.inv.Themes, true, "", colorfile.Colors{})
		least := 21.0
		const steps = 17
		for i := range steps * steps * steps {
			c := [3]float32{float32(i%steps) / (steps - 1), float32(i/steps%steps) / (steps - 1), float32(i/steps/steps) / (steps - 1)}
			// Without the sheen, as at its foot, and under it, as at its top.
			for _, on := range []color.NRGBA{k.lens.shows(c), over(alpha(white, float64(k.lens.sheen)), k.lens.shows(c))} {
				for _, ink := range []style.Color{k.text, k.muted} {
					least = min(least, contrast(over(nrgba(ink), on), on))
				}
			}
		}
		if least < 4.45 {
			t.Errorf("%s: an ink reads at %.2f:1 on the glass %+v", th.ID, least, k.lens)
		}
		if th.ID == "material" {
			// Its ground follows the cover: its sheets are of one kind on all.
			for _, art := range contrastArtworks {
				if at := contrastLook(s, th.ID, settings.LayoutGlass, art); (at.surface2.R > 128) != (k.surface2.R > 128) {
					t.Errorf("with the cover %s, the sheets are of %v, not as %v", art, at.surface2, k.surface2)
				}
			}
		}
		dark, light := luminance(k.lens.shows([3]float32{})), luminance(k.lens.shows([3]float32{1, 1, 1}))
		if light < dark+0.02 {
			t.Errorf("%s: the glass shows black at %.3f and white at %.3f", th.ID, dark, light)
		}
	}
}

// TestGlassLensPaints paints a pane of the glass over plain colours, by the
// effect itself, and finds what lens.shows and the sheen over it say, which the
// inks are chosen by.
func TestGlassLensPaints(t *testing.T) {
	type look struct {
		theme  string
		layout settings.Layout
	}
	looks := []look{{"daylight", settings.LayoutGlass}}
	for _, layout := range settings.Layouts {
		// Its dialogs are panes in every layout.
		looks = append(looks, look{"glass-dark", layout})
	}
	for _, theme := range looks {
		s := glassShell(t, theme.theme, true)
		s.setPref(func(st *settings.Settings) { st.Layout = theme.layout })
		wear(s, theme.theme, nil)
		if s.lk.glass != (theme.layout == settings.LayoutGlass) {
			t.Fatalf("the shell isn't in the layout %s", theme.layout)
		}
		l := s.lk.lens
		if l.high <= l.low {
			t.Errorf("%v: the glass is %+v, which is none", theme, l)
		}
		for _, c := range []color.NRGBA{black, white, {R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {R: 200, G: 120, B: 40, A: 255}} {
			tt := newTester(t, s, func() {
				ui.Box().Style(style.Width(400), style.Height(400), style.Background(col(c))).Children(func() {
					ui.Box().Style(style.Margin(50), style.Width(300), style.Height(300)).Material(pane{s: s, blur: menuBlur, tint: s.lk.pane})
				})
			}, 400, 400)
			img := tt.Image()
			base := l.shows([3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255})
			for y, sheen := range map[int]float64{200: 0.15 * float64(l.sheen), 340: 0} {
				got, want := img.RGBAAt(200, y), over(alpha(white, sheen), base)
				for _, d := range []int{int(got.R) - int(want.R), int(got.G) - int(want.G), int(got.B) - int(want.B)} {
					if d < -9 || d > 9 {
						t.Errorf("%v: over %v, at %d, the glass paints %v, not %v", theme, c, y, got, want)
						break
					}
				}
			}
		}
	}
}
