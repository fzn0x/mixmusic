package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSuggestionsUnderTheirBox lines the search box's suggestions up with
// the box, on phones as wide as it, either way the lines go (#1574).
func TestSuggestionsUnderTheirBox(t *testing.T) {
	for _, c := range []struct {
		w, h  int
		phone bool
		way   ui.Direction
	}{
		{411, 890, true, ui.LeftToRight}, {360, 640, true, ui.LeftToRight}, {320, 568, true, ui.LeftToRight},
		{411, 890, true, ui.RightToLeft}, {360, 640, true, ui.RightToLeft},
		{820, 1180, true, ui.LeftToRight}, {1280, 800, false, ui.LeftToRight}, {1280, 800, false, ui.RightToLeft},
		{520, 800, false, ui.LeftToRight},
	} {
		if c.phone {
			asDevice(t, "android", c.w, c.h)
		}
		s := newTestShell(t)
		s.loads["suggest:"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{
			"jay chou", "a search with a name so long that it would widen the suggestions past the box they are under"}}}
		tt := testerOf(t, s, c.w, c.h)
		tt.SetDirection(c.way)
		show(s, tt, "/search")
		settle(tt)
		if err := tt.Click(locales.TopbarSearch()); err != nil {
			t.Fatal(err)
		}
		drain(s)
		settle(tt)
		// The box is around its text: the icon before it, and the button
		// that identifies a song after it.
		in := s.searchBox.Bounds()
		before, after := float32(40), float32(50)
		if c.way == ui.RightToLeft {
			before, after = after, before
		}
		box := ui.Rect{X: in.X - before, W: before + in.W + after}
		if c.w < phoneWidth && (box.X != phoneGutter || box.W != float32(c.w)-2*phoneGutter) {
			t.Fatalf("%dx%d %v: the box is at %v, %v wide", c.w, c.h, c.way, box.X, box.W)
		}
		rows := 0
		for _, a := range tt.AccessAll() {
			if a.Role != ui.RoleListItem || a.Name != "jay chou" {
				continue
			}
			rows++
			// Inside the menu's border and its padding. A box on a wide
			// window may be too narrow to read a title in.
			w := box.W
			if c.w >= phoneWidth {
				w = max(w, 360)
			}
			start := box.X
			if c.way == ui.RightToLeft {
				start = box.X + box.W - w
			}
			if x, wide := a.Bounds.X-5, a.Bounds.W+10; abs32(x-start) > 0.5 || abs32(wide-w) > 0.5 {
				t.Errorf("%dx%d %v: the suggestions are at %v, %v wide, and their box at %v, %v wide", c.w, c.h, c.way, x, wide, box.X, box.W)
			}
		}
		if rows != 1 {
			t.Errorf("%dx%d %v: %d suggestions: %q", c.w, c.h, c.way, rows, tt.Texts())
		}
	}
}
