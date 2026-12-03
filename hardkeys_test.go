package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// paletteKeys is the label of the palette's button with its keys.
var paletteKeys = shortcutLabel("Mod+K")

// TestTabletShowsKeysWithAKeyboard shows the keys of shortcuts on a tablet
// once a keyboard is attached (#898): before, the palette's button shows
// an icon, its rows no keys, and Settings no Shortcuts. What an on-screen
// keyboard sends, and Android's back, which sends Escape then Back, tell
// no keyboard; Tab does.
func TestTabletShowsKeysWithAKeyboard(t *testing.T) {
	s, tt := tabletShell(t, 1180, 820)
	shortcuts := func() bool { return slices.Contains(shownSettingsTabs(s.showsKeys()), "shortcuts") }
	for _, k := range []ui.Key{ui.KeyEnter, ui.KeyBackspace, ui.KeySpace, ui.KeyA, ui.Key1, ui.KeyEscape, ui.KeyBack} {
		tt.Key(0, k)
		tt.Frame()
	}
	if tt.HasText(paletteKeys) || shortcuts() {
		t.Fatalf("a tablet without a keyboard shows the keys of shortcuts: %q on the palette's button %v, Shortcuts %v",
			paletteKeys, tt.HasText(paletteKeys), shortcuts())
	}
	s.paletteOpen = true
	tt.Frame()
	if tt.HasText(shortcutLabel("Space")) {
		t.Error("the palette shows the keys of its commands without a keyboard")
	}
	s.paletteOpen = false
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.HasText(paletteKeys) || !shortcuts() {
		t.Errorf("after Tab, the keys show: %v on the palette's button, Shortcuts %v", tt.HasText(paletteKeys), shortcuts())
	}
}

// TestTabletKeyboardChord tells a keyboard by its first shortcut, as ⌘K on
// an iPad, which opens the palette with the keys of its commands (#898).
func TestTabletKeyboardChord(t *testing.T) {
	s, tt := tabletShell(t, 1180, 820)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !s.paletteOpen {
		t.Fatal("⌘K didn't open the palette")
	}
	if !s.showsKeys() {
		t.Error("the palette's shortcut told no keyboard")
	}
}

// TestComputerAlwaysShowsKeys shows the keys of shortcuts on a computer,
// keyboard or not.
func TestComputerAlwaysShowsKeys(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1180, 820)
	if !tt.HasText(paletteKeys) || !slices.Contains(shownSettingsTabs(s.showsKeys()), "shortcuts") {
		t.Error("a computer hides the keys of shortcuts")
	}
}
