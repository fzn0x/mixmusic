package main

// A TV's remote (#1014): its arrows move the focus, and its OK presses what
// has it. MyGo moves the focus by Tab, and by the arrows only inside a
// focus group, along its axis: a list's rows, a row of tabs. Its arrows
// otherwise scroll the page, as a browser's do. So on a TV the window
// takes the arrows that neither a focus group nor a text field takes, as
// its shortcuts, which keeps them from scrolling (a shortcut claims its
// key), and has the TV's remote module (phonetv.Remote) press Tab for them:
// Down and Right go on, Up and Left back. An arrow across a group leaves
// it so; along it, it moves through it. MyGo then scrolls the focus into
// view. OK is Enter (phonetv.Remote.Start). The arrows' own commands, seek
// and volume, give them up on a TV: the remote's own keys do those.
//
// What takes more of the arrows than that would hold the focus for good, as a
// remote has no Tab, so each lets go of some: a slider, a segmented choice and a
// drop-down, of the two across it
// (remoteLeaves), a text area and the search box, past their ends
// (remoteLeavesText, remoteLeavesSearch), and the body of a dialog, once it is
// scrolled as far as it goes (remoteScrolls). A dialog and a sheet, behind
// which the window's shortcuts wait, take the arrows themselves (remoteArrows).

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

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

// remoteLeaves has el, a slider, a segmented choice or a drop-down, or a slider
// that stands when up, keep only the arrows along it on a TV: those across it
// move the focus on, which couldn't leave el otherwise.
func remoteLeaves(el ui.Element, up bool) ui.Element {
	if !television() {
		return el
	}
	return el.OnKey(func(ev ui.KeyEvent) bool {
		stands := ev.Key == ui.KeyLeft || ev.Key == ui.KeyRight
		if !remoteArrow(ev.Mods, ev.Key) || stands != up {
			return false
		}
		pressTab(ev.Key == ui.KeyUp || ev.Key == ui.KeyLeft)
		return true
	})
}

// remoteLeavesText has the remote's Up at the start of a text area, and its Down
// at the end, move the focus on: the area moves its caret there first.
func remoteLeavesText(in *ui.TextAreaElement) *ui.TextAreaElement {
	if !television() {
		return in
	}
	return in.OnTextKey(func(k ui.TextKey) bool {
		from, to := in.TextSelection()
		if k.Mods != 0 || from != to || (k.Key != ui.KeyUp || to > 0) && (k.Key != ui.KeyDown || to < utf8.RuneCountInString(k.Text())) {
			return false
		}
		pressTab(k.Key == ui.KeyUp)
		return true
	})
}

// remoteLeavesSearch has the remote's Up and Down move the focus on from the
// search box, whose suggestions, of the values shown, keep them while there is
// one more that way. Down no longer opens the recent searches of the empty box,
// so OK does.
func remoteLeavesSearch(cb *ui.ComboboxParts, text *ui.Signal[string], shown func() []string) {
	if !television() {
		return
	}
	cb.Input.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 || ui.Untrack(cb.Input.Composing) {
			return false
		}
		if ev.Key == ui.KeyEnter && text.Peek() == "" && !ui.Untrack(cb.Open) {
			cb.SetOpen(true)
			return true
		}
		back := ev.Key == ui.KeyUp
		if !back && ev.Key != ui.KeyDown {
			return false
		}
		if values := shown(); len(values) > 0 && ui.Untrack(cb.Open) {
			at, end := "", values[len(values)-1]
			ui.Untrack(func() bool { at, _ = cb.Highlighted(); return true })
			if back {
				end = values[0]
			}
			if at != end && (at != "" || !back) {
				return false
			}
		}
		pressTab(back)
		return true
	})
}

// remoteScrolls has the remote's Down and Up scroll body, which sc tracks,
// while it has the focus itself, by most of what shows of it, and move the
// focus on once it ends that way.
func remoteScrolls(body ui.Element, sc *ui.ScrollState) {
	if !television() {
		return
	}
	body.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 || ev.Key != ui.KeyUp && ev.Key != ui.KeyDown || !ui.Untrack(body.Focused) {
			return false
		}
		at, end, step := ui.Untrack(sc.Y), ui.Untrack(sc.MaxY), 0.7*ui.Untrack(body.Bounds).H
		if ev.Key == ui.KeyUp {
			step = -step
		}
		to := min(max(at+step, 0), end)
		if to > at-0.5 && to < at+0.5 {
			return false
		}
		sc.ScrollTo(0, to)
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
