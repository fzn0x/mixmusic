package main

// The keys of shortcuts on a phone or a tablet (#898): they show once a
// keyboard is attached, as an iPad's or an Android tablet's, and not over
// a screen that only fingers touch. MyGo tells no keyboard apart from the
// system's on-screen one, so MixMusic takes the first key only a keyboard
// sends (keyboardKeys), or Control, Alt or Command held, as a shortcut's.
// On-screen keyboards type their text, and send Return and Backspace, and
// Shift for a capital; Android's back sends Escape, then Back. Computers
// always show the keys.
//
// The window observes each key as it comes (noteKeyEvent), which a key
// pressed and let go between two frames can't escape, while the focus is
// in it, as on a page; and each frame reads the keys held, for the keys
// that come while nothing has the focus.

import "github.com/egoist/mygo/ui"

// keyboardKeys are keys that only a keyboard sends: they type nothing.
var keyboardKeys = map[ui.Key]bool{
	ui.KeyTab: true, ui.KeyUp: true, ui.KeyDown: true, ui.KeyLeft: true, ui.KeyRight: true,
	ui.KeyHome: true, ui.KeyEnd: true, ui.KeyPageUp: true, ui.KeyPageDown: true, ui.KeyInsert: true,
	ui.KeyContextMenu: true, ui.KeyF1: true, ui.KeyF2: true, ui.KeyF3: true, ui.KeyF4: true, ui.KeyF5: true,
	ui.KeyF6: true, ui.KeyF7: true, ui.KeyF8: true, ui.KeyF9: true, ui.KeyF10: true, ui.KeyF11: true, ui.KeyF12: true,
}

// shortcutMods are the modifiers that only a keyboard holds.
const shortcutMods = ui.Ctrl | ui.Alt | ui.Super

// noteKeyboard notes a keyboard attached to a phone or a tablet, from the
// keys held in the window, and has root observe those that come: then the
// window shows the keys of shortcuts (showsKeys), until MixMusic quits.
func (s *shell) noteKeyboard(c *ui.Context, root ui.Element) {
	if !onPhone || s.keyboardSeen {
		return
	}
	root.ObserveInput(s.noteKeyEvent)
	if c.Modifiers()&shortcutMods != 0 {
		s.keyboardSeen = true
		return
	}
	for _, k := range c.KeysDown() {
		if keyboardKey(k) {
			s.keyboardSeen = true
			return
		}
	}
}

// keyboardKey tells whether only a keyboard sends k. A TV's remote sends
// the arrows, and the Tab they press (#1014): there, those aren't a
// keyboard's.
func keyboardKey(k ui.Key) bool {
	if television() && (k == ui.KeyTab || remoteArrow(0, k)) {
		return false
	}
	return keyboardKeys[k]
}

// noteKeyEvent notes a keyboard from the input that comes to the window: a
// key only a keyboard sends, or any input with Control, Alt or Command
// held, as a click is.
func (s *shell) noteKeyEvent(ev ui.InputEvent) {
	if keyboardKey(ev.Key) || ev.Mods&shortcutMods != 0 {
		s.keyboardSeen = true
	}
}

// showsKeys tells whether the window shows the keys of shortcuts: always on
// a computer, and on a phone or a tablet once a keyboard is attached.
func (s *shell) showsKeys() bool { return !onPhone || s.keyboardSeen }

// keysOr is text, which names keys, where the window shows them
// (showsKeys), and touch, which tells the same without them, over a
// screen that only fingers touch, where no key is pressed (#1106).
func (s *shell) keysOr(text, touch func() string) string {
	if s.showsKeys() {
		return text()
	}
	return touch()
}
