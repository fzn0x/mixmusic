package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneSettingsRows stacks a settings row on a phone (#978): the
// language's description takes the page's width, and its select goes
// under it, at its start; a row of one switch keeps the switch beside its
// title. A wide window keeps them side by side.
func TestPhoneSettingsRows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	// Tall, so that every row of the section lays out.
	for _, size := range [][2]int{{390, 3000}, {360, 3000}} {
		s := newTestShell(t)
		tt := testerOf(t, s, size[0], size[1])
		show(s, tt, settingsPath("appearance", ""))
		desc, ok := tt.Find(locales.LanguageDescription())
		if !ok {
			t.Fatalf("%v: no language row: %q", size, tt.Texts())
		}
		sel, ok := tt.Find(locales.LanguageSystem())
		if !ok {
			t.Fatalf("%v: no language select", size)
		}
		if desc.W < float32(size[0])*0.75 {
			t.Errorf("%v: the language's description is %v wide", size, desc.W)
		}
		if sel.Y < desc.Y+desc.H || sel.X > desc.X+20 {
			t.Errorf("%v: the select at %v isn't under the description at %v", size, sel, desc)
		}
		follow, ok := tt.Find(locales.AppearanceFollowComputerDescription())
		if !ok {
			t.Fatalf("%v: no row of following the computer", size)
		}
		// The switch beside it keeps it narrower than a row's whole width.
		if follow.W == 0 || follow.W > desc.W-40 {
			t.Errorf("%v: the switch's row is %v wide, as wide as a row without one (%v)", size, follow.W, desc.W)
		}
	}

	onPhone = false
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, settingsPath("appearance", ""))
	desc, _ := tt.Find(locales.LanguageDescription())
	sel, _ := tt.Find(locales.LanguageSystem())
	if sel.Y >= desc.Y+desc.H || sel.X <= desc.X+desc.W {
		t.Errorf("a wide window's select at %v isn't beside the description at %v", sel, desc)
	}
}
