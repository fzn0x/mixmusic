package main

import (
	"testing"
	"unicode/utf8"

	"github.com/fzn0x/mixmusic/internal/settings"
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

// TestPhoneSettingsNothingSqueezed lays every section of the settings
// out on a phone, and finds no text squeezed into a column a few letters
// wide (#1062): a row built by hand, beside a wide control, wrapped the
// equalizer's Preset description one letter a line. Every row goes
// through settingRow, which puts a wide control under its text.
func TestPhoneSettingsNothingSqueezed(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	// The colour file's row shows while the colours come from a file.
	s.set.ColorSource = settings.ColorsFile
	const tall = 14000
	tt := testerOf(t, s, 360, tall)
	for _, tab := range shownSettingsTabs(true) {
		show(s, tt, settingsPath(tab, ""))
		for _, text := range tt.Texts() {
			if utf8.RuneCountInString(text) < 12 {
				continue
			}
			// A text squeezed out of its row is laid out no wide, or narrow and
			// tall; one past the window's foot isn't laid out at all.
			r, ok := tt.Find(text)
			if ok && r.Y < tall-600 && (r.W == 0 || r.W < 60 && r.H > 60) {
				t.Errorf("%s: %q is squeezed into %v", tab, text, r)
			}
		}
	}
}
