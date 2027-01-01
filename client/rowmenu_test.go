package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
			if menu := drawnMenu(tt); menu != nil {
				t.Fatalf("resting %v, a swipe from the more button opened %q", rest, menu)
			}
		}
		tt.FingerUp(pt(x, y-200))
		settle(tt)
		if menu := drawnMenu(tt); menu != nil {
			t.Fatalf("resting %v, a swipe from the more button opened %q", rest, menu)
		}
		now, ok := tt.Find(label)
		if !ok || now.Y > r.Y-100 {
			t.Fatalf("resting %v, a swipe of 200 DIPs from the more button moved it from %v to %v", rest, r.Y, now.Y)
		}

		tap(s, tt, now.X+now.W/2, now.Y+now.H/2)
		if menu := drawnMenu(tt); !slices.Contains(menu, locales.TrackSelectItem()) {
			t.Fatalf("a tap on the more button opened %q, not the track's menu", menu)
		}
		chooseDrawn(t, s, tt, locales.TrackSelectItem())
		tt.Frame()
		if !tt.HasText("1 selected") {
			t.Errorf("Select from the menu a tap opened selected nothing: %q", tt.Texts())
		}
	}
}

// TestPhoneRowMenuHeldOpensOne opens one menu as a finger holds the more
// button of a row, where the row's own menu came over the button's
// (#1221): the button's waits for a tap, and a hold on it while its menu
// shows opens no other over it. A song that comes up next takes the hold
// to be dragged too.
func TestPhoneRowMenuHeldOpensOne(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	album := func(w, h int) func(*testing.T) (*shell, *ui.Tester) {
		return func(t *testing.T) (*shell, *ui.Tester) {
			s, tt, _ := touchAlbum(t, true, w, h)
			return s, tt
		}
	}
	queue := func(t *testing.T) (*shell, *ui.Tester) {
		onPhone = true
		s, tt := sheetShell(t)
		s.phone.pageSig().Set(sheetQueue)
		return s, tt
	}
	for _, c := range []struct {
		name, title string
		open        func(*testing.T) (*shell, *ui.Tester)
	}{
		{"an album", "Lantern 1", album(390, 844)},
		{"an album on a tablet", "Lantern 1", album(1180, 820)},
		{"the queue, playing", testTracks[0].Title, queue},
		{"the queue, next", testTracks[1].Title, queue},
	} {
		s, tt := c.open(t)
		drain(s)
		settle(tt)
		r, ok := tt.Find(locales.TracksMoreFor(c.title))
		if !ok {
			t.Fatalf("%s has no menu button on %s: %q", c.name, c.title, tt.Texts())
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		tt.FingerDown(pt(x, y))
		tt.Advance(300 * time.Millisecond)
		if n := menusShown(tt); n != 0 {
			t.Errorf("%s: a finger that came down on the more button opened %d menus", c.name, n)
		}
		tt.Advance(400 * time.Millisecond)
		tt.FingerUp(pt(x, y))
		settle(tt)
		if n := menusShown(tt); n != 1 {
			t.Errorf("%s: holding the more button opened %d menus", c.name, n)
		}
		// Afresh, for the menu a tap opens.
		s, tt = c.open(t)
		drain(s)
		settle(tt)
		tapOn(t, s, tt, locales.TracksMoreFor(c.title))
		settle(tt)
		if n := menusShown(tt); n != 1 {
			t.Errorf("%s: a tap on the more button opened %d menus", c.name, n)
		}
		tt.FingerDown(pt(x, y))
		tt.Advance(700 * time.Millisecond)
		if n := menusShown(tt); n > 1 {
			t.Errorf("%s: holding it again with its menu open shows %d menus", c.name, n)
		}
		tt.FingerUp(pt(x, y))
		settle(tt)
		if n := menusShown(tt); n > 1 {
			t.Errorf("%s: after it was held again, %d menus show", c.name, n)
		}
	}
}

// menusShown is how many menus show, the system's and those drawn in the
// window.
func menusShown(tt *ui.Tester) int {
	n := 0
	if tt.SystemMenu() != nil {
		n++
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenu {
			n++
		}
	}
	return n
}
