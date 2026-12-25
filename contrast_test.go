package main

import (
	"fmt"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestDesignLanguagesContrast checks that the Material and Walnut themes
// keep every text role readable, light and dark, in every layout design:
// 4.5:1 for text, 3:1 for the marks of the services and for the accent in
// Tiles, with their own colours and with the accents of many artworks, of
// which the Material themes make all their colours.
func TestDesignLanguagesContrast(t *testing.T) {
	s := newTestShell(t)
	for _, id := range []string{"material", "material-dark", "walnut", "walnut-light"} {
		for _, layout := range settings.Layouts {
			for _, art := range contrastArtworks {
				k := contrastLook(s, id, layout, art)
				ground := func(c style.Color) style.Color { return col(over(nrgba(c), nrgba(k.bg))) }
				// Tiles takes an accent at 3:1 on the ground, as it does
				// in every theme, and sets it large.
				accent := []contrastRole{{"the accent on the ground", k.accent, k.bg, 3}}
				if designOf(layout).tonal {
					accent = []contrastRole{
						{"the accent on the ground", k.accent, k.bg, 4.5},
						{"the accent on surface", k.accent, ground(k.surface), 4.5},
					}
				}
				checkContrast(t, fmt.Sprintf("%s, %s, artwork %q", id, layout, art), append(accent, []contrastRole{
					{"text on the ground", k.text, k.bg, 4.5},
					{"text on surface", k.text, ground(k.surface), 4.5},
					{"text on surface-2", k.text, ground(k.surface2), 4.5},
					{"text on surface-3", k.text, ground(k.surface3), 4.5},
					{"muted text on the ground", k.muted, k.bg, 4.5},
					{"muted text on surface", k.muted, ground(k.surface), 4.5},
					{"muted text on surface-2", k.muted, ground(k.surface2), 4.5},
					{"ink on the accent", k.accentText, k.accent, 4.5},
					{"ink on what is chosen", k.selectedText, onGround(k, k.selected), 4.5},
					{"secondary ink on what is chosen", k.selectedSub, onGround(k, k.selected), 4.5},
					{"ink on a tonal button", k.tonalInk, onGround(k, k.tonalFill), 4.5},
					{"ink on tile 1", k.tileText, k.tile(0), 4.5},
					{"ink on tile 2", k.tileText, k.tile(1), 4.5},
					{"ink on tile 3", k.tileText, k.tile(2), 4.5},
					{"ink on tile 4", k.tileText, k.tile(3), 4.5},
					{"errors", k.danger, k.bg, 4.5},
					{"YouTube's mark", k.youtube, k.bg, 3},
					{"Spotify's mark", k.spotify, k.bg, 3},
				}...))
			}
		}
	}
}

// TestTonalLayoutsContrast checks that every built-in theme reads in the
// layout designs of tonal controls, which set what is chosen and the
// secondary buttons on fills of the theme's surfaces, and the accent as
// small text on them: at 4.5:1.
func TestTonalLayoutsContrast(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		for _, layout := range settings.Layouts {
			if !designOf(layout).tonal {
				continue
			}
			for _, art := range contrastArtworks {
				k := contrastLook(s, th.ID, layout, art)
				checkContrast(t, fmt.Sprintf("%s, %s, artwork %q", th.ID, layout, art), []contrastRole{
					{"ink on what is chosen", k.selectedText, onGround(k, k.selected), 4.5},
					{"secondary ink on what is chosen", k.selectedSub, onGround(k, k.selected), 4.5},
					{"ink on a tonal button", k.tonalInk, onGround(k, k.tonalFill), 4.5},
					{"the accent on surface", k.accent, col(over(nrgba(k.surface), nrgba(k.bg))), 4.5},
				})
			}
		}
	}
}

// TestColorFileTonalContrast checks that a colour file's colours read in
// the layout designs of tonal controls too, in a light, a dark and a glass
// theme, as TestTonalLayoutsContrast checks the themes' own, and that a
// Material theme wears the file's colours, not ones made of a seed.
func TestColorFileTonalContrast(t *testing.T) {
	s := newTestShell(t)
	for _, name := range colorFiles {
		f := testColors(t, name)
		for _, id := range []string{"mix", "daylight", "aurora", "material"} {
			for _, layout := range settings.Layouts {
				if !designOf(layout).tonal {
					continue
				}
				for _, art := range []string{"", "#ffe600", "#0a1a6e"} {
					st := settings.Default()
					st.FollowSystem, st.Theme, st.Layout, st.ColorSource = false, id, layout, settings.ColorsFile
					k := newLook(st, s.inv.Themes, true, art, f)
					checkContrast(t, fmt.Sprintf("%s in %s, %s, artwork %q", id, name, layout, art), []contrastRole{
						{"text on the ground", k.text, k.bg, 4.5},
						{"ink on what is chosen", k.selectedText, onGround(k, k.selected), 4.5},
						{"secondary ink on what is chosen", k.selectedSub, onGround(k, k.selected), 4.5},
						{"ink on a tonal button", k.tonalInk, onGround(k, k.tonalFill), 4.5},
						{"the accent on surface", k.accent, col(over(nrgba(k.surface), nrgba(k.bg))), 4.5},
					})
					if id == "material" && art == "" {
						if own := contrastLook(s, id, layout, ""); k.bg == own.bg {
							t.Errorf("material in %s, %s kept its own ground", name, layout)
						}
					}
				}
			}
		}
	}
}

// contrastArtworks are the colours of artworks the contrast is checked
// with: none, then vivid, dull, dark and light ones.
var contrastArtworks = []string{"", "#ffe600", "#00c8ff", "#808080", "#5a3a1a", "#0a1a6e", "#ff0000", "#00ff66", "#f5f5f5", "#111111"}

// contrastLook is the look of theme id in layout, with the artwork art.
func contrastLook(s *shell, id string, layout settings.Layout, art string) look {
	st := settings.Default()
	st.FollowSystem, st.Theme, st.Layout = false, id, layout
	k := newLook(st, s.inv.Themes, true, art, colorfile.Colors{})
	k.accentRaw = k.accent // as setLook keeps it
	return k
}

// onGround is fill as it shows on k's ground, which a sheet of glass lets
// through.
func onGround(k look, fill style.Color) style.Color {
	return col(over(nrgba(fill), nrgba(k.bg)))
}

// contrastRole is ink on a ground, which must read at minRatio.
type contrastRole struct {
	role     string
	ink, bg  style.Color
	minRatio float64
}

func checkContrast(t *testing.T, what string, roles []contrastRole) {
	t.Helper()
	for _, p := range roles {
		if r := contrast(nrgba(p.ink), nrgba(p.bg)); r < p.minRatio {
			t.Errorf("%s: %s at %.2f:1", what, p.role, r)
		}
	}
}

// TestScrollbarsShow checks that the thumb of a scroll bar shows on the
// theme's own ground and over the lightest and the darkest cover, as Now
// playing and the Glass layout have behind their pages.
func TestScrollbarsShow(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		for _, layout := range []settings.Layout{settings.LayoutBlend, settings.LayoutGlass} {
			for _, art := range contrastArtworks {
				k := contrastLook(s, th.ID, layout, art)
				thumb := nrgba(k.theme.Scrollbar)
				for on, ground := range map[string]color.NRGBA{
					"the theme's ground": nrgba(k.bg),
					"a white cover":      groundReadable(white, inksOf(&k)),
					"a black cover":      groundReadable(black, inksOf(&k)),
				} {
					if c := contrast(over(thumb, ground), ground); c < 1.7 {
						t.Errorf("%s, %s, with the cover %q: a scroll bar on %s has a contrast of %.2f, under 1.7", th.ID, layout, art, on, c)
					}
				}
			}
		}
	}
}

// TestFaintTitlesContrast checks that the page titles not chosen read as
// large text needs, and their counts as small text does, in every built-in
// theme, and that they stay fainter than the title chosen: in the dark
// themes, which read at 38%, as they were.
func TestFaintTitlesContrast(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		k := contrastLook(s, th.ID, settings.LayoutTiles, "")
		bg := nrgba(k.bg)
		on := func(c style.Color) style.Color { return col(over(nrgba(c), bg)) }
		title, tally := k.faint(0.38, 3), k.faint(0.38, 4.5)
		checkContrast(t, th.ID, []contrastRole{
			{"a title not chosen", on(title), k.bg, 3},
			{"its count", on(tally), k.bg, 4.5},
		})
		if own, chosen := contrast(nrgba(on(title)), bg), contrast(nrgba(k.text), bg); chosen < 2*own {
			t.Errorf("%s: a title not chosen reads at %.2f:1, too near the chosen one's %.2f:1", th.ID, own, chosen)
		}
		if k.dark && title != k.text.Alpha(0.38) {
			t.Errorf("%s: a title not chosen is %+v, not 38%% of the text", th.ID, title)
		}
	}
}

// TestFaintTitlesDrawn reads the titles not chosen, and their counts, off
// the Library drawn in the Tiles layout, in the theme with the palest text
// and in a dark one: the chosen title has more ink, and the pointer gives a
// title and its count the same.
func TestFaintTitlesDrawn(t *testing.T) {
	registerFonts()
	for _, id := range []string{"mochi", "mix"} {
		s := newTestShell(t)
		s.setPref(func(st *settings.Settings) { st.Layout, st.DynamicAccent = settings.LayoutTiles, false })
		tt := testerOf(t, s, 1100, 760)
		tt.SetScale(4) // for the strokes to be wider than a pixel
		wear(s, id, map[string]string{"sparkles": "off"})
		show(s, tt, "/library")
		// drawn is the contrast of a title and of its count with the ground.
		drawn := func(title string) (name, tally float64) {
			t.Helper()
			r, ok := tt.Find(title)
			if !ok {
				t.Fatalf("%s: no %s", id, title)
			}
			img := tt.Image()
			px := func(x0, x1 float32) float64 {
				return peakContrast(img, ui.Rect{X: 4 * x0, Y: 4 * r.Y, W: 4 * (x1 - x0), H: 4 * r.H})
			}
			// The count is the last 9 DIPs or so, a digit.
			return px(r.X, r.X+r.W-10), px(r.X+r.W-8, r.X+r.W)
		}
		chosen, _ := drawn("liked")
		title, tally := drawn("artists")
		if title < 3 || title > chosen/1.5 {
			t.Errorf("%s: a title not chosen reads at %.2f:1, the chosen one at %.2f:1", id, title, chosen)
		}
		if tally < 4.5 || tally > chosen/1.5 {
			t.Errorf("%s: its count reads at %.2f:1", id, tally)
		}
		if err := tt.Hover("artists"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if name, n := drawn("artists"); math.Abs(name-n) > 0.3 || name < tally {
			t.Errorf("%s: under the pointer the title reads at %.2f:1, its count at %.2f:1", id, name, n)
		}
	}
}
