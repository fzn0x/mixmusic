package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// homeTabs are Home's filters as tt shows them, in their order.
func homeTabs(t *testing.T, tt *ui.Tester) []ui.AccessInfo {
	t.Helper()
	var out []ui.AccessInfo
	for _, f := range homeFilters {
		for _, a := range tt.AccessAll() {
			if a.Role == tabRole() && a.Name == f.label() {
				out = append(out, a)
			}
		}
	}
	if len(out) != len(homeFilters) {
		t.Fatalf("Home shows %d filters of %d: %q", len(out), len(homeFilters), places(tt))
	}
	return out
}

// wholeTab tells whether no edge cuts a.
func wholeTab(a ui.AccessInfo) bool { return a.Bounds.W >= a.UnclippedBounds.W-0.5 }

// phoneHome is Home on a phone whose filters don't fit its width, with every
// answer it waits for in.
func phoneHome(t *testing.T) (*shell, *ui.Tester) {
	registerFonts()
	const w = 320
	asDevice(t, "android", w, 700)
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.Layout, st.FontScale = settings.LayoutBlend, 1.3 })
	s.restyle()
	tt := testerOf(t, s, w, 700)
	show(s, tt, "/")
	answered(t, s, tt)
	return s, tt
}

// TestPhoneHomeFiltersSwipeKept: an answer that comes while a finger is on
// Home's line of filters makes the page again, and the line still goes on to
// where the finger lets go (#1920).
func TestPhoneHomeFiltersSwipeKept(t *testing.T) {
	swipe := func(t *testing.T, remade ...float32) float32 {
		s, tt := phoneHome(t)
		y := homeTabs(t, tt)[0].Bounds.Y + 16
		tt.FingerDown(pt(280, y))
		for i := float32(1); i <= 10; i++ {
			tt.FingerMove(pt(280-26*i, y))
			tt.Advance(16 * time.Millisecond)
			if slices.Contains(remade, i) {
				s.touch()
				tt.Frame()
			}
		}
		tt.FingerUp(pt(20, y))
		settle(tt)
		got := homeTabs(t, tt)
		if !wholeTab(got[len(got)-1]) {
			t.Errorf("made again after moves %v, the swipe leaves the last filter cut: %+v", remade, got[len(got)-1])
		}
		return got[0].UnclippedBounds.X
	}
	calm := swipe(t)
	for _, remade := range [][]float32{{1}, {3}, {9}, {2, 4, 6, 8}} {
		if got := swipe(t, remade...); got != calm {
			t.Errorf("made again after moves %v of 10, the line ends at %v, and at %v left alone", remade, got, calm)
		}
	}
}

// TestPhoneHomeFilterChosenWhole: a filter chosen ends whole, by the
// shortest way, whenever an answer makes the page again meanwhile (#1920).
func TestPhoneHomeFilterChosenWhole(t *testing.T) {
	for _, frame := range []int{0, 1, 2, 4, 8} {
		for pick := range homeFilters {
			t.Run(fmt.Sprintf("filter %d, %d frames after", pick, frame), func(t *testing.T) {
				s, tt := phoneHome(t)
				y := homeTabs(t, tt)[0].Bounds.Y + 16
				if pick > 0 {
					fingerSwipe(tt, 280, y, 20, y)
				}
				was := homeTabs(t, tt)
				b := was[pick].Bounds
				if b.W == 0 {
					t.Fatalf("out of view: %+v", was[pick])
				}
				tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
				way := []float32{was[0].UnclippedBounds.X}
				for i := range 60 {
					if i == frame {
						s.touch()
					}
					tt.Frame()
					way = append(way, homeTabs(t, tt)[0].UnclippedBounds.X)
				}
				answered(t, s, tt)
				settle(tt)
				got := homeTabs(t, tt)
				from, to := way[0], got[0].UnclippedBounds.X
				if slices.Min(way) < min(from, to)-0.5 || slices.Max(way) > max(from, to)+0.5 {
					t.Errorf("the line went from %v to %v by %v", from, to, way)
				}
				if !wholeTab(got[pick]) || !got[pick].Selected {
					t.Errorf("chosen, it shows %+v", got[pick])
				}
			})
		}
	}
}
