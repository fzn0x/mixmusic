package main

// The keys of shortcuts on a phone or a tablet (#898): they show once a
// keyboard is attached, as an iPad's or an Android tablet's, and not over
// a screen that only fingers touch. MyGo tells no keyboard apart from the
// system's on-screen one, so MixMusic takes the first key only a keyboard
// sends (keyboardKeys), or a modifier held. On-screen keyboards type their
// text, and send Return and Backspace; Android's back sends Escape, then
// Back. Computers always show the keys.

import "github.com/egoist/mygo/ui"

// keyboardKeys are keys that only a keyboard sends: they type nothing.
var keyboardKeys = map[ui.Key]bool{
	ui.KeyTab: true, ui.KeyUp: true, ui.KeyDown: true, ui.KeyLeft: true, ui.KeyRight: true,
	ui.KeyHome: true, ui.KeyEnd: true, ui.KeyPageUp: true, ui.KeyPageDown: true, ui.KeyInsert: true,
	ui.KeyContextMenu: true, ui.KeyF1: true, ui.KeyF2: true, ui.KeyF3: true, ui.KeyF4: true, ui.KeyF5: true,
	ui.KeyF6: true, ui.KeyF7: true, ui.KeyF8: true, ui.KeyF9: true, ui.KeyF10: true, ui.KeyF11: true, ui.KeyF12: true,
}

// noteKeyboard notes a keyboard attached to a phone or a tablet, from the
// keys held in the window: then the window shows the keys of shortcuts
// (showsKeys), until MixMusic quits.
func (s *shell) noteKeyboard(c *ui.Context) {
	if !onPhone || s.keyboardSeen {
		return
	}
	if c.Modifiers()&(ui.Ctrl|ui.Alt|ui.Super|ui.Shift) != 0 {
		s.keyboardSeen = true
		return
	}
	for _, k := range c.KeysDown() {
		if keyboardKeys[k] {
			s.keyboardSeen = true
			return
		}
	}
}

// showsKeys tells whether the window shows the keys of shortcuts: always on
// a computer, and on a phone or a tablet once a keyboard is attached.
func (s *shell) showsKeys() bool { return !onPhone || s.keyboardSeen }
