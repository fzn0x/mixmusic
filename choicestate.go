package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What tells screen readers of the choices of a list, and of the filters
// over a page, which one is chosen (#1598), and what Tab and the arrows do
// in them.

// oneStop makes the controls in group, made with pointerKeys, one stop of
// Tab, which the arrows of o, Home and End move among. While the focus shows
// no ring, as after a click, those keys do what they do in the window: seek,
// turn the volume and scroll.
func (s *shell) oneStop(group ui.Element, o ui.Orientation) {
	c := ui.Current()
	group.FocusGroup(o).OnKey(func(ev ui.KeyEvent) bool {
		if s.pointed && ev.Mods == 0 && ev.Key != ui.KeyTab {
			// MyGo asks the group for its keys once this returns, before the
			// window's shortcuts: it is none until the key went through.
			group.FocusGroup(0)
			c.Post(func() { group.FocusGroup(o) })
		}
		return false
	})
}

// asTab has screen readers read b, which shows one of a few parts of a page
// or keeps to some of its items, as chosen while on: as a tab on a computer,
// whose screen readers aren't told it of a plain button. On a phone or a TV it
// stays a button: MyGo never tells Android which tab is chosen, and phones stop
// at a list of tabs as at a thing without a name, as the bar along their foot
// did (footTabs).
func asTab(b ui.Element, on func() bool) ui.Element {
	if onPhone {
		return b.AccessSelected(on)
	}
	return b.Role(ui.RoleTab).Checked(on)
}

// tabRow is a row, of look, of the tabs that tabs makes (asTab), which goes
// on over lines where it wraps, and of end after them, if set. The row is
// one stop of Tab, the tab chosen, and Left and Right move along it, to end
// too: Space and Enter choose, so that passing a tab changes nothing.
func (s *shell) tabRow(look style.Attr, wraps bool, end, tabs func()) {
	row := ui.Row().Style(look, style.Wrap(wraps))
	if !onPhone {
		s.oneStop(row.Role(ui.RoleTabList), ui.Horizontal)
	}
	row.Children(func() {
		tabs()
		if end != nil {
			end()
		}
	})
}

// asChoices has screen readers read group, which holds the choices of label
// (asChoice), as a group of radio buttons. It is one stop of Tab, the one
// chosen, and the arrows of o move among them, for Space or Enter to choose.
// On a TV each is a stop: its remote has only arrows, which would never leave
// the group.
func (s *shell) asChoices(group ui.Element, label string, o ui.Orientation) ui.Element {
	group.Role(ui.RoleRadioGroup).Label(label)
	if !television() {
		s.oneStop(group, o)
	}
	return group
}

// asChoice has screen readers read b, which chooses one of a group's choices
// (asChoices), as a radio button, chosen while on. click chooses it.
func (s *shell) asChoice(b ui.Element, on func() bool, click func()) ui.Element {
	return b.Role(ui.RoleRadio).Checked(on).OnClick(click).OnKey(func(ev ui.KeyEvent) bool {
		// MyGo gives a radio button's Enter to the window's shortcuts first,
		// where it gives a button's to the button: a command the user gave
		// Enter would run in place of what Tab reached (pointerKeys).
		if ev.Key != ui.KeyEnter || ev.Mods != 0 || !b.FocusVisible() ||
			!slices.ContainsFunc(s.plainKeys, func(k plainKey) bool { return k.key == ui.KeyEnter }) {
			return false
		}
		if !ev.Repeat {
			click()
		}
		return true
	})
}
