package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// places tells where each thing the window shows is, the last frame, in the
// order of the page: its role, its name and its box, cut by nothing.
func places(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		b := a.UnclippedBounds
		out = append(out, fmt.Sprintf("%v %q at %.1f, %.1f, %.1f by %.1f", a.Role, a.Name, b.X, b.Y, b.W, b.H))
	}
	return out
}

// TestPhoneThemesKeepPlaces lays the same pages out in every theme on a
// phone: a theme changes the colours, and nothing moves (#1572).
func TestPhoneThemesKeepPlaces(t *testing.T) {
	registerFonts()
	for _, c := range []struct {
		w, h   int
		layout settings.Layout
	}{{360, 780, settings.LayoutBlend}, {411, 890, settings.LayoutBlend}, {390, 844, settings.LayoutTiles}} {
		t.Run(fmt.Sprintf("%s at %d", c.layout, c.w), func(t *testing.T) {
			asDevice(t, "android", c.w, c.h)
			s := newTestShell(t)
			s.setPref(func(st *settings.Settings) { st.Layout = c.layout })
			tt := testerOf(t, s, c.w, c.h)
			pages := []string{"/", "/library", "/settings/playback"}
			for _, page := range pages {
				show(s, tt, page) // once, for what loads to be there
			}
			was := map[string][]string{}
			for _, th := range s.inv.Themes {
				wear(s, th.ID, nil)
				for _, page := range pages {
					show(s, tt, page)
					got := places(tt)
					if was[page] == nil {
						was[page] = got
						continue
					}
					if len(got) != len(was[page]) {
						t.Errorf("%s: %s shows %d things, and %d in %s", th.ID, page, len(got), len(was[page]), s.inv.Themes[0].ID)
						continue
					}
					for i := range got {
						if got[i] != was[page][i] {
							t.Errorf("%s: %s has %s, not %s as in %s", th.ID, page, got[i], was[page][i], s.inv.Themes[0].ID)
							break
						}
					}
				}
			}
		})
	}
}
