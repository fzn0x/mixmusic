package main

import (
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneRowMenuOnTap opens a track's menu on a phone as a finger taps
// its more button, and not as a finger swipes from it, which scrolls the
// list instead (#1254), whether the finger moves at once or rests on the
// button first.
func TestPhoneRowMenuOnTap(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, rest := range []time.Duration{0, 200 * time.Millisecond} {
		s, tt, _ := touchAlbum(t, true, 390, 844)
		settle(tt)
		label := locales.TracksMoreFor("Lantern 4")
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no menu button on Lantern 4: %q", tt.Texts())
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		tt.FingerDown(pt(x, y))
		tt.Advance(rest)
		for i := float32(1); i <= 10; i++ {
			tt.FingerMove(pt(x, y-20*i))
			tt.Advance(16 * time.Millisecond)
			if menu := tt.Menu(); menu != nil {
				t.Fatalf("resting %v, a swipe from the more button opened %q", rest, menu)
			}
		}
		tt.FingerUp(pt(x, y-200))
		settle(tt)
		if menu := tt.Menu(); menu != nil {
			t.Fatalf("resting %v, a swipe from the more button opened %q", rest, menu)
		}
		now, ok := tt.Find(label)
		if !ok || now.Y > r.Y-100 {
			t.Fatalf("resting %v, a swipe of 200 DIPs from the more button moved it from %v to %v", rest, r.Y, now.Y)
		}

		tap(s, tt, now.X+now.W/2, now.Y+now.H/2)
		tt.Frame()
		if menu := tt.Menu(); !slices.Contains(menu, locales.TrackSelectItem()) {
			t.Fatalf("a tap on the more button opened %q, not the track's menu", menu)
		}
		if err := tt.ChooseMenuItem(locales.TrackSelectItem()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("1 selected") {
			t.Errorf("Select from the menu a tap opened selected nothing: %q", tt.Texts())
		}
	}
}
