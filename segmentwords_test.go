package main

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// segmentsOf are the segments of the control labelled group, in their
// order.
func segmentsOf(t *testing.T, tt *ui.Tester, group string) []ui.AccessInfo {
	t.Helper()
	g, ok := tt.AccessByRole(ui.RoleRadioGroup, group)
	if !ok {
		t.Fatalf("no segmented control %q: %q", group, tt.Texts())
	}
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if b := a.UnclippedBounds; a.Role == ui.RoleRadio && b.Y >= g.Bounds.Y-0.5 && b.Y+b.H <= g.Bounds.Y+g.Bounds.H+0.5 {
			out = append(out, a)
		}
	}
	return out
}

// TestSearchScopesOnPhones keeps the words of what to search whole on a
// phone, where a fifth of its width broke "Spotify" in two (#1651): the
// services keep to one line, which a finger scrolls across and which stays
// where it is as the page is made again with the one chosen.
func TestSearchScopesOnPhones(t *testing.T) {
	registerFonts()
	was := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	for _, lang := range []string{"en", "fr"} {
		for _, w := range []int{360, 411} {
			t.Run(fmt.Sprintf("%s at %d", lang, w), func(t *testing.T) {
				i18n.SetLocaleFunc(func() string { return lang })
				asDevice(t, "android", w, 890)
				s := newTestShell(t)
				s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
				s.restyle()
				s.loads["search:lofi"] = &loaded[app.SearchResponse]{done: true}
				tt := testerOf(t, s, w, 890)
				show(s, tt, searchPath("lofi"))
				scopes := func() []ui.AccessInfo { return segmentsOf(t, tt, locales.SearchServices()) }
				whole := func(a ui.AccessInfo) bool { return a.Bounds.W >= a.UnclippedBounds.W-0.5 }

				got := scopes()
				last := len(got) - 1
				if last < 4 {
					t.Fatalf("the search offers %+v", got)
				}
				for _, a := range got {
					if a.UnclippedBounds.H > 34 {
						t.Errorf("%q takes %v DIPs of height, more than a line", a.Name, a.UnclippedBounds.H)
					}
				}
				if !whole(got[0]) || whole(got[last]) {
					t.Fatalf("the services aren't cut at the end: %+v", got)
				}

				y := got[0].Bounds.Y + 17
				fingerSwipe(tt, float32(w)-60, y, 20, y)
				settle(tt)
				if got = scopes(); !whole(got[last]) {
					t.Fatalf("a finger's swipe doesn't bring %q into view: %+v", got[last].Name, got[last])
				}
				// Both show whole at the end of the line, which has no need
				// to move for them.
				for _, i := range []int{last - 1, last} {
					was := scopes()
					b := was[i].Bounds
					if !whole(was[i]) {
						t.Fatalf("%q isn't whole at the end of the line: %+v", was[i].Name, was[i])
					}
					tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
					drain(s)
					for range 40 {
						if now := scopes()[i]; math.Abs(float64(now.Bounds.X-b.X)) > 0.5 {
							t.Fatalf("%q, chosen, moved from %v to %v", now.Name, b, now.Bounds)
						}
						tt.Frame()
					}
					if now := scopes()[i]; !now.Checked {
						t.Errorf("%q isn't chosen: %+v", now.Name, now)
					}
				}
				// Scrolled away from it, the line stays there as the page
				// is made again, as it is when more results come.
				fingerSwipe(tt, 20, y, float32(w)-60, y)
				settle(tt)
				at := scopes()[0].UnclippedBounds.X
				if !whole(scopes()[0]) {
					t.Fatalf("a finger's swipe doesn't bring the first back: %+v", scopes())
				}
				s.touch()
				settle(tt)
				if now := scopes()[0].UnclippedBounds.X; now != at {
					t.Errorf("the line went from %v to %v as the page was made again", at, now)
				}
				// One cut by the start of the line comes in whole, chosen.
				fingerSwipe(tt, float32(w)-60, y, 20, y)
				settle(tt)
				i := slices.IndexFunc(scopes(), func(a ui.AccessInfo) bool { return a.Bounds.W > 20 && !whole(a) })
				if i < 0 {
					t.Fatalf("nothing is cut by the start of the line: %+v", scopes())
				}
				b := scopes()[i].Bounds
				tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
				drain(s)
				settle(tt)
				if now := scopes()[i]; !now.Checked || !whole(now) {
					t.Errorf("%q, chosen, shows %+v", now.Name, now)
				}
			})
		}
	}
}

// TestFewSegmentsKeepWords gives a segment on a phone no less than the
// width of its longest word, with two or three to share the row (#1651).
func TestFewSegmentsKeepWords(t *testing.T) {
	registerFonts()
	width := func(w int) float32 {
		asDevice(t, "android", w, 890)
		s := newTestShell(t)
		tt := partTester(t, s, func() {
			ui.Current().SetTheme(&s.lk.theme)
			ui.Row().Style(style.Padding(16), style.Width(style.Percent(100))).Children(func() {
				s.segmented("three", "three", ui.NewSignal(0), nil, "Rediscovering", "all that you played before", "all of the songs you like")
			})
		}, float32(w), 200)
		tt.Frame()
		got := segmentsOf(t, tt, "three")
		if len(got) != 3 {
			t.Fatalf("%d wide: the segments are %+v", w, got)
		}
		g, _ := tt.AccessByRole(ui.RoleRadioGroup, "three")
		if end := got[2].UnclippedBounds.X + got[2].UnclippedBounds.W; end > g.Bounds.X+g.Bounds.W+0.5 || g.Bounds.X+g.Bounds.W > float32(w)-15.5 {
			t.Errorf("%d wide: the last segment ends at %v, in a control at %v", w, end, g.Bounds)
		}
		return got[0].UnclippedBounds.W
	}
	// Its padding is 14 on each side in a wide window, and 8 on a phone.
	if wide, narrow := width(1280)-28, width(360)-16; narrow < wide-0.5 {
		t.Errorf("the segment has %v for a word of %v", narrow, wide)
	}
}
