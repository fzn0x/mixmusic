package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rowMenuOpen is the menu of a row's more button opened by a tap on a
// phone or a tablet (rowMenu): the button's key, and whether it shows.
type rowMenuOpen struct {
	key  *ui.Signal[string]
	open *ui.Signal[bool]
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
	rm := &s.rowMenus
	if rm.key == nil {
		rm.key, rm.open = ui.NewSignal(""), ui.NewSignal(false)
	}
	mine := func() bool { return rm.key.Get() == key }
	b.OnClick(func() {
		rm.key.Set(key)
		rm.open.Set(true)
	})
	b.Role(ui.RoleMenuButton).Expanded(func() bool { return mine() && rm.open.Get() })
	b.Children(func() {
		ui.Show(mine, func() {
			ui.Box().Key("menu").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).AccessHidden(true).TabStop(false).
				PopoverMenuButton(build, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Align: style.End}, Open: rm.open})
		})
	})
	return b
}
