package main

import "github.com/egoist/mygo/ui"

// rowMenuOpen is the menu of a row's more button opened by a tap on a
// phone or a tablet (rowMenu): the button's key, and whether it shows.
type rowMenuOpen struct {
	key  string
	open bool
}

// rowMenu gives b, the more button of a row in a list, keyed key, the menu
// build fills. On a computer it opens as the pointer goes down on it, as a
// menu button's does. On a phone or a tablet it opens on a tap, as the
// finger lifts without having moved, as Android's buttons act (#1254): a
// menu button opens as the finger goes down, so a swipe from it opened the
// menu and didn't scroll. The menu is MyGo's, drawn in the window, which
// the app opens: a button of its own fills b without taking the finger.
func (s *shell) rowMenu(c *ui.Context, b ui.Element, key string, build func(m *ui.Menu)) ui.Element {
	if !onPhone {
		return b.Menu(build)
	}
	if b.Clicked() {
		s.rowMenus = rowMenuOpen{key: key, open: true}
	}
	b.Role(ui.RoleMenuButton).Expanded(s.rowMenus.key == key && s.rowMenus.open)
	if s.rowMenus.key != key {
		return b
	}
	b.Children(func() {
		ui.Box(c.Key("menu")).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().AccessHidden(true).TabStop(false).
			PopoverMenuButton(build, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd, Open: &s.rowMenus.open})
	})
	return b
}
