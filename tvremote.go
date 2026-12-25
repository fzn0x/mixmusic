package main

// A TV's remote (#1014): its arrows move the focus, and its OK presses what
// has it. MyGo moves the focus by Tab, and by the arrows only inside a
// focus group, along its axis: a list's rows, a row of tabs. Its arrows
// otherwise scroll the page, as a browser's do. So on a TV the window
// takes the arrows that neither a focus group nor a text field takes, as
// its shortcuts, which keeps them from scrolling (a shortcut claims its
// key), and has the TV's remote module (phonetv.Remote) press Tab for them:
// Down and Right go on, Up and Left back. An arrow across a group leaves
// it so; along it, it moves through it. A slider, which takes all four from
// a keyboard, keeps the two along it (remoteLeaves). A dialog, behind which
// the window's shortcuts wait, takes them itself (remoteArrows). MyGo then
// scrolls the focus into view. OK is Enter (phonetv.Remote.Start). The arrows' own commands, seek
// and volume, give them up on a TV: the remote's own keys do those.

import "github.com/egoist/mygo/ui"

// tvFocusRing is how wide the focus ring is on a TV, in DIPs: 2 on a
// computer.
const tvFocusRing = 4

// tvArrows are the remote's arrows, each Tab or Shift+Tab (back).
var tvArrows = []struct {
	key  ui.Key
	back bool
}{{ui.KeyDown, false}, {ui.KeyRight, false}, {ui.KeyUp, true}, {ui.KeyLeft, true}}

// startRemote has the remote's OK press as Enter does, and pressTab
// presses Tab, or Shift+Tab when back: the TV build's module does (tv.go).
// Tests set them.
var (
	startRemote = func() {}
	pressTab    = func(back bool) {}
)

// remoteKeys moves the focus on a TV by the arrows the focus left.
func (s *shell) remoteKeys() {
	if !television() {
		return
	}
	startRemote()
	remoteArrows()
}

// remoteArrows has the remote's arrows that the focus leaves move it, in the
// window, or in the dialog that calls it.
func remoteArrows() {
	if !television() {
		return
	}
	for _, a := range tvArrows {
		ui.Shortcut(0, a.key, func() {
			pressTab(a.back)
		})
	}
}

// remoteLeaves has sl, a slider, or one that stands when up, keep only the
// arrows along it on a TV: those across it move the focus on, which couldn't
// leave the slider otherwise.
func remoteLeaves(sl ui.Element, up bool) ui.Element {
	if !television() {
		return sl
	}
	return sl.OnKey(func(ev ui.KeyEvent) bool {
		stands := ev.Key == ui.KeyLeft || ev.Key == ui.KeyRight
		if !remoteArrow(ev.Mods, ev.Key) || stands != up {
			return false
		}
		pressTab(ev.Key == ui.KeyUp || ev.Key == ui.KeyLeft)
		return true
	})
}

// remoteArrow tells whether a TV's remote takes key, with mods, from the
// commands: the plain arrows.
func remoteArrow(mods ui.Modifiers, key ui.Key) bool {
	if mods != 0 || !television() {
		return false
	}
	for _, a := range tvArrows {
		if a.key == key {
			return true
		}
	}
	return false
}
