package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// rowMenuOpen is the menu of a row's more button opened by a tap on a
	// phone or a tablet (rowMenu): the button's key, and whether it shows.
)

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
func (s *shell) rowMenu(b ui.Element, key string, build func(m *ui.Menu)) ui.Element {
	if !onPhone {
		return b.Menu(build)
	}
	// TODO(mygo 1.0): this handler changes s.rowMenus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.rowMenus = rowMenuOpen{key: key, open: true}
	})
	b.Role(ui.RoleMenuButton).Expanded(s.rowMenus.key == key && s.rowMenus.open)
	if s.rowMenus.key != key {
		return b
	}
	b.Children(func() {
		ui.Box().Key("menu").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).AccessHidden(true).TabStop(false).
			PopoverMenuButton(build, ui.PopoverMenuButtonOptions{At: style.AnchorBottomEnd, Self: style.AnchorTopEnd, Open: &s.rowMenus.open})
	})
	return b
}
