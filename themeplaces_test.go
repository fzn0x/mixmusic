package main

import (
	"fmt"
	"image/color"
	"slices"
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

// TestPhoneHomeChipsOneLine keeps Home's filters on one line of a phone,
// however long their names and large the text (#1572): the line scrolls
// across from edge to edge of the screen, and brings the one chosen into
// view, where it stays as the page is made again. A computer's narrow
// window, whose wheel goes up and down, still wraps them.
func TestPhoneHomeChipsOneLine(t *testing.T) {
	registerFonts()
	filters := func(tt *ui.Tester) []ui.AccessInfo {
		var out []ui.AccessInfo
		for _, f := range homeFilters {
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleButton && a.Name == f.label() {
					out = append(out, a)
				}
			}
		}
		if len(out) != len(homeFilters) {
			t.Fatalf("Home shows %d filters of %d: %q", len(out), len(homeFilters), places(tt))
		}
		return out
	}
	lines := func(tt *ui.Tester) int {
		ys := map[float32]bool{}
		for _, a := range filters(tt) {
			ys[a.UnclippedBounds.Y] = true
		}
		return len(ys)
	}
	whole := func(a ui.AccessInfo) bool { return a.Bounds.W >= a.UnclippedBounds.W-0.5 }

	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	tt := testerOf(t, s, 320, 700)
	show(s, tt, "/")
	if lines(tt) < 2 {
		t.Error("a computer's narrow window keeps the filters on one line")
	}

	const w = 320
	asDevice(t, "android", w, 700)
	s = newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.Layout, st.FontScale = settings.LayoutBlend, 1.3 })
	s.restyle()
	tt = testerOf(t, s, w, 700)
	show(s, tt, "/")
	answered(t, s, tt) // an answer makes the page again, under the finger too
	got := filters(tt)
	if n := lines(tt); n != 1 {
		t.Errorf("a phone's filters take %d lines", n)
	}
	last := len(got) - 1
	if !whole(got[0]) || whole(got[last]) {
		t.Fatalf("the filters aren't cut at the end: %+v", got)
	}
	// The one the edge cuts goes on to the screen's own.
	cut := false
	for _, a := range got {
		cut = cut || a.Bounds.W > 0 && a.Bounds.X+a.Bounds.W == w && !whole(a)
	}
	if !cut {
		t.Errorf("no filter is cut by the screen's edge: %+v", got)
	}

	fingerSwipe(tt, 280, got[0].Bounds.Y+16, 20, got[0].Bounds.Y+16)
	settle(tt)
	if got = filters(tt); !whole(got[last]) {
		t.Fatalf("a finger's swipe doesn't bring the last filter into view: %+v", got[last])
	}
	for _, i := range []int{last, 2, 1, 0} {
		was := filters(tt)
		b := was[i].Bounds
		if b.W == 0 {
			t.Fatalf("filter %d is out of view", i)
		}
		tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		answered(t, s, tt)
		// The line goes on from where it was, rather than start over.
		way := []float32{was[0].UnclippedBounds.X}
		for range 60 {
			way = append(way, filters(tt)[0].UnclippedBounds.X)
			tt.Frame()
		}
		settle(tt)
		from, to := way[0], filters(tt)[0].UnclippedBounds.X
		if slices.Min(way) < min(from, to)-0.5 || slices.Max(way) > max(from, to)+0.5 {
			t.Errorf("filter %d chosen, the line went from %v to %v by %v", i, from, to, way)
		}
		if got = filters(tt); !whole(got[i]) || !got[i].Selected {
			t.Errorf("filter %d, chosen, shows %+v", i, got[i])
		}
		at := got[i].Bounds.X
		s.touch()
		settle(tt)
		if got = filters(tt); got[i].Bounds.X != at {
			t.Errorf("filter %d moved from %v to %v as the page was made again", i, at, got[i].Bounds.X)
		}
	}
}

// TestTVHomeChipsRing: on a TV, whose focus ring is wider, the line of
// Home's filters leaves the ring of the one with the focus whole.
func TestTVHomeChipsRing(t *testing.T) {
	registerFonts()
	asTV(t)
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/")
	name := homeFilters[1].label()
	for range 60 {
		if tt.Focused(name) {
			break
		}
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(name) {
		t.Fatalf("Tab doesn't reach %q", name)
	}
	settle(tt)
	chip, _ := tt.AccessByRole(ui.RoleButton, name)
	b, th := chip.Bounds, s.lk.theme
	x := int(b.X + b.W/2)
	// The ring's outermost line, over the chip and under it.
	for _, y := range []int{int(b.Y - th.FocusRingOffset - th.FocusRingWidth + 1), int(b.Y + b.H + th.FocusRingOffset + th.FocusRingWidth - 2)} {
		got := color.NRGBAModel.Convert(tt.Image().At(x, y)).(color.NRGBA)
		inner := color.NRGBAModel.Convert(tt.Image().At(x, int(b.Y-th.FocusRingOffset-1))).(color.NRGBA)
		if got != inner {
			t.Errorf("the ring is cut at %d: %v there, %v by the chip at %v", y, got, inner, b)
		}
	}
}
