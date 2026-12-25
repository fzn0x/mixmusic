package main

import (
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
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	look("in another layout", 4, rail+4, 0, false)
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
				{"YouTube's mark", k.youtube, none, 3},
				{"Spotify's mark", k.spotify, none, 3},
			})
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
			on := k.lens.shows(c)
			for _, ink := range []style.Color{k.text, k.muted} {
				least = min(least, contrast(over(nrgba(ink), on), on))
			}
		}
		if least < 4.45 {
			t.Errorf("%s: an ink reads at %.2f:1 on the glass %+v", th.ID, least, k.lens)
		}
		dark, light := luminance(k.lens.shows([3]float32{})), luminance(k.lens.shows([3]float32{1, 1, 1}))
		if light < dark+0.02 {
			t.Errorf("%s: the glass shows black at %.3f and white at %.3f", th.ID, dark, light)
		}
	}
}
