package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/taste"
	"github.com/fzn0x/mixmusic/locales"
)

// boundsOf is where the control of role and label shows; without a label,
// the first of role.
func boundsOf(tt *ui.Tester, role ui.AccessRole, label string) func() (ui.Rect, bool) {
	return func() (ui.Rect, bool) {
		for _, a := range tt.AccessAll() {
			if a.Role == role && (label == "" || a.Name == label) {
				return a.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
}

// imageBox is r in the window's image, with its borders whole.
func imageBox(r ui.Rect) image.Rectangle {
	return image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)).Inset(-2)
}

// bringTo scrolls the page until what at finds is y down the window.
func bringTo(t *testing.T, tt *ui.Tester, at func() (ui.Rect, bool), y float32) {
	t.Helper()
	for range 40 {
		r, ok := at()
		if !ok {
			t.Fatalf("nothing to scroll to: %q", tt.Texts())
		}
		if abs32(r.Y-y) < 5 {
			return
		}
		tt.Wheel(pt(195, 300), 0, max(-300, min(300, r.Y-y)), true, 0)
		settle(tt)
	}
}

// scrolledOver has a finger scroll the page until what at finds is where
// the finger went down, and rest, runs during, and tells whether it looks
// otherwise than with no finger there.
func scrolledOver(t *testing.T, tt *ui.Tester, at func() (ui.Rect, bool), during func()) bool {
	t.Helper()
	const step, steps = 12, 10 // the finger's, of which the first starts the scroll
	a, ok := at()
	if !ok {
		t.Fatalf("not there: %q", tt.Texts())
	}
	// Down where it comes to, and up until it does.
	x, y := a.X+a.W/2, a.Y+a.H/2-step*(steps-1)
	tt.FingerDown(pt(x, y))
	for i := range steps {
		tt.FingerMove(pt(x, y-float32(i+1)*step))
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(300 * time.Millisecond)
	b, _ := at()
	if b.Y > y || b.Y+b.H < y {
		t.Fatalf("it came to %+v, not under the finger's start at %v", b, y)
	}
	under := cloneImage(tt.Image())
	if during != nil {
		during()
	}
	tt.FingerUp(pt(x, y-step*steps))
	tt.MoveTo(pt(-20, -20))
	settle(tt)
	if e, _ := at(); e != b {
		t.Fatalf("it moved from %+v to %+v as the finger lifted", b, e)
	}
	_, _, lit := differs(under, tt.Image(), imageBox(b), image.Rectangle{})
	return lit
}

// TestScrollLightsNothing scrolls phone pages by a finger, which rests
// where a control has come under the place it went down at, and holds that
// the control looks as it does with no finger there: MyGo's own controls
// lit up as the pointer were on them (#1234).
func TestScrollLightsNothing(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	plain := func(t *testing.T) *shell { return newTestShell(t) }
	for _, c := range []struct {
		name, path string
		shell      func(t *testing.T) *shell
		role       ui.AccessRole
		label      string
	}{
		{"a drop-down", "/settings/appearance", plain, ui.RolePopUpButton, "Language"},
		{"a search's order", "/search?q=kites", searchSortShell, ui.RolePopUpButton, "Sort by"},
		{"a link", "/settings/plugins", plain, ui.RoleLink, "reload"},
		{"a colour", "/settings/appearance", plain, ui.RoleColorWell, ""},
		{"a field", "/settings/accounts", plain, ui.RoleTextField, "Address"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := c.shell(t)
			tt := testerOf(t, s, 390, 540)
			show(s, tt, c.path)
			drain(s)
			settle(tt)
			at := boundsOf(tt, c.role, c.label)
			// Low enough that the page, whose height the fonts change, has room
			// to scroll on under the finger.
			bringTo(t, tt, at, 400)
			if scrolledOver(t, tt, at, nil) {
				t.Error("it looks touched while the page scrolls under a finger")
			}
		})
	}
}

// TestScrollLightsNoStats scrolls Stats by a finger: the constellations,
// their map and the chart of the days follow a pointer, and told of what
// came by a finger that scrolled (#1234). One that holds a star shows its
// tip.
func TestScrollLightsNoStats(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 390, 700)
	showTaste(s, tt)
	m := tasteMap(t, s, tt)
	settle(tt)
	tip, _ := tasteTip(m, 0)
	star := func() (ui.Rect, bool) {
		p, ok := tt.Find(locales.StatsTasteLabel(len(m.Stars)))
		x, y := p.X+m.Stars[0].X/taste.FieldW*p.W, p.Y+m.Stars[0].Y/taste.FieldH*p.H
		return ui.Rect{X: x - 8, Y: y - 8, W: 16, H: 16}, ok
	}
	days := func() (ui.Rect, bool) { return tt.Find(locales.StatsMinutesLabel()) }
	for name, at := range map[string]func() (ui.Rect, bool){
		"a constellation": func() (ui.Rect, bool) { return tt.Find(locales.StatsTasteGroup("Alpha")) },
		"a star":          star,
		"a day":           days,
	} {
		bringTo(t, tt, at, 420)
		if scrolledOver(t, tt, at, func() {
			if on := [3]int{s.taste.hover.Peek(), s.taste.over.Peek(), s.statsDay.over}; on != [3]int{} {
				t.Errorf("%s: a finger that scrolls is on the constellation, star and day %v", name, on)
			}
			if tt.HasText(tip) {
				t.Errorf("%s: a finger that scrolls shows %q", name, tip)
			}
		}) {
			t.Errorf("%s looks touched while the page scrolls under a finger", name)
		}
	}
	bringTo(t, tt, star, 420)
	r, _ := star()
	tt.FingerDown(pt(r.X+8, r.Y+8))
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(tip) {
		t.Errorf("a star held doesn't show %q", tip)
	}
	tt.FingerCancel()
}

// TestLinkShowsAPress underlines a link as a finger holds it, on a phone.
func TestLinkShowsAPress(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 540)
	show(s, tt, "/settings/plugins")
	drain(s)
	settle(tt)
	at := boundsOf(tt, ui.RoleLink, "reload")
	bringTo(t, tt, at, 300)
	r, _ := at()
	rest := cloneImage(tt.Image())
	tt.FingerDown(pt(r.X+r.W/2, r.Y+r.H/2))
	tt.Advance(200 * time.Millisecond)
	if _, _, shows := differs(rest, tt.Image(), imageBox(r), image.Rectangle{}); !shows {
		t.Error("a link looks the same as a finger holds it")
	}
	tt.FingerCancel()
}
