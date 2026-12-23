package main

import (
	"fmt"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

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
		desc, ok := tt.Find(deviceWords(locales.LanguageDescription, locales.LanguageDescriptionDevice))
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
		follow, ok := tt.Find(deviceWords(locales.AppearanceFollowComputerDescription, locales.AppearanceFollowDeviceDescription))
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
	desc, _ := tt.Find(deviceWords(locales.LanguageDescription, locales.LanguageDescriptionDevice))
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
	s.setPref(func(st *settings.Settings) { st.ColorSource = settings.ColorsFile })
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

// TestColourAndTypeAtPhoneWidths lays Colour and type out in windows 360
// and 392 wide, as phones are, in a layout of cards and in one without,
// while the colours come from a file of the user's own (#1104): the colour
// file's words take the row's width, its path and Choose stay inside the
// row, side by side, and the typeface's Titles menu goes under its Text
// menu (#602), rather than past the screen's edge. settingRow lays a row
// out by the window's width alone: a computer's window this narrow takes
// a phone's rows.
func TestColourAndTypeAtPhoneWidths(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutBlend} {
		for _, w := range []int{360, 392} {
			s := newTestShell(t)
			st := s.svc.Preferences.Get()
			st.Layout, st.ColorSource = layout, settings.ColorsFile
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			// Tall, so that every row of the section lays out.
			tt := testerOf(t, s, w, 9000)
			show(s, tt, settingsPath("appearance", ""))
			at := fmt.Sprintf("%s, %d wide", layout, w)
			// The description of Colours from a file takes the row's width.
			desc, ok := tt.Find(locales.ColorFileSourceDescription())
			if !ok {
				t.Fatalf("%s: no row of Colours from a file: %q", at, tt.Texts())
			}
			end := desc.X + desc.W
			if note, ok := tt.Find(locales.ColorFileNoPath()); !ok || note.W < desc.W-1 {
				t.Errorf("%s: the colour file's note is %v, in a row %v wide", at, note, desc.W)
			}
			choose, ok := tt.Find(locales.ColorFileChooseTitle())
			if !ok || choose.X+choose.W > end+0.5 {
				t.Errorf("%s: Choose is at %v, past the row's end at %v", at, choose, end)
			}
			path, ok := tt.AccessByRole(ui.RoleTextField, locales.ColorFileTitle())
			if p := path.Bounds; !ok || p.W < 120 || p.X+p.W > choose.X || p.Y+p.H < choose.Y {
				t.Errorf("%s: the colour file's path is at %v, Choose at %v", at, p, choose)
			}
			text, ok := tt.AccessByRole(ui.RolePopUpButton, locales.AppearanceTypefaceText())
			titles, ok2 := tt.AccessByRole(ui.RolePopUpButton, locales.AppearanceTypefaceTitles())
			if !ok || !ok2 {
				t.Fatalf("%s: no menus of the typeface", at)
			}
			if r := titles.Bounds; r.X+r.W > end+0.5 || r.Y < text.Bounds.Y+text.Bounds.H {
				t.Errorf("%s: the titles' face is at %v, the text's at %v, in a row ending at %v", at, r, text.Bounds, end)
			}
		}
	}
}
