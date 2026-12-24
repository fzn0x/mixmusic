package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSuggestionsUnderTheirBox lines the search box's suggestions up with
// the box, on phones as wide as it, either way the lines go (#1574): from
// the first frame that shows them, and as the window changes its size.
func TestSuggestionsUnderTheirBox(t *testing.T) {
	const phone, computer = true, false
	for _, c := range []struct {
		w, h int
		on   bool
		way  ui.Direction
		// to is the width the window goes to while they show, 0 for none.
		to int
	}{
		{411, 890, phone, ui.LeftToRight, 0}, {360, 640, phone, ui.LeftToRight, 0}, {320, 568, phone, ui.LeftToRight, 0},
		{411, 890, phone, ui.RightToLeft, 0}, {360, 640, phone, ui.RightToLeft, 0},
		{820, 1180, phone, ui.LeftToRight, 0}, {1280, 800, computer, ui.LeftToRight, 0}, {1280, 800, computer, ui.RightToLeft, 0},
		{520, 800, computer, ui.LeftToRight, 480}, {560, 800, computer, ui.RightToLeft, 590},
		{2560, 1200, computer, ui.LeftToRight, 1920}, {2560, 1200, computer, ui.RightToLeft, 1920},
	} {
		t.Run(fmt.Sprintf("%dx%d %v to %d", c.w, c.h, c.way, c.to), func(t *testing.T) {
			if c.on == phone {
				asDevice(t, "android", c.w, c.h)
			}
			s := newTestShell(t)
			s.loads["suggest:"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{
				"jay chou", "a search with a name so long that it would widen the suggestions past the box they are under"}}}
			tt := testerOf(t, s, c.w, c.h)
			tt.SetDirection(c.way)
			show(s, tt, "/search")
			settle(tt)
			// under checks that they are under the box, in a window w wide.
			under := func(when string, w int) {
				t.Helper()
				// The box is around its text: the icon before it, and the
				// button that identifies a song after it.
				in := s.searchBox.Bounds()
				before, after := float32(40), float32(50)
				if c.way == ui.RightToLeft {
					before, after = after, before
				}
				box := ui.Rect{X: in.X - before, W: before + in.W + after}
				if w <= 520+2*phoneGutter && (box.X != phoneGutter || box.W != float32(w)-2*phoneGutter) {
					t.Fatalf("%s: the box is at %v, %v wide", when, box.X, box.W)
				}
				// A box on a wide window may be too narrow to read a title in.
				wide := box.W
				if w >= phoneWidth {
					wide = max(wide, 360)
				}
				start := box.X
				if c.way == ui.RightToLeft {
					start = box.X + box.W - wide
				}
				a, ok := tt.AccessByRole(ui.RoleListItem, "jay chou")
				if !ok {
					t.Fatalf("%s: no suggestions: %q", when, tt.Texts())
				}
				// Inside the menu's border and its padding.
				if x, got := a.UnclippedBounds.X-5, a.UnclippedBounds.W+10; abs32(x-start) > 0.5 || abs32(got-wide) > 0.5 {
					t.Errorf("%s: the suggestions are at %v, %v wide, and their box at %v, %v wide", when, x, got, box.X, box.W)
				}
			}
			if err := tt.Click(locales.TopbarSearch()); err != nil {
				t.Fatal(err)
			}
			under("in the first frame", c.w)
			drain(s)
			settle(tt)
			under("at rest", c.w)
			if c.to > 0 {
				tt.Resize(float32(c.to), float32(c.h))
				settle(tt)
				under("in a window of another size", c.to)
			}
		})
	}
}
