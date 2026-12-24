package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// The menus of a phone, a tablet or a TV show at the window's foot, as a
// sheet, one level at a time (#1235). The system's have one level, which
// listed each mix of Add to mix among a track's own items, and MyGo draws a
// submenu beside its menu, for which a phone has no room. Below, a phone's
// stands for all three.

// menuRowTall is how tall a row of such a menu is, for a thumb.
const menuRowTall = 46

// sheetMenus tells whether the window's menus show so: a phone's, a
// tablet's and a TV's, but for an iPad's mini player, whose small window has
// no room for a sheet, and shows its menus as a computer's does.
func (s *shell) sheetMenus() bool { return onPhone && !s.isMini() }

// phoneMenus is the menu shown at the foot of a phone's window.
type phoneMenus struct {
	open *ui.Signal[bool]
	// dims is whether the page under it is dimmed: from before the menu
	// opens until the press that closed it is over.
	dims *ui.Signal[bool]
	// going is set while another level is about to show in place of the
	// one that closed.
	going bool
	// from is the button that opened it, by the number it got as it was
	// made, 0 for a menu of a row's; made is the last number given.
	from *ui.Signal[int]
	made int
	// levels are the menu opened, then each submenu gone into: the last
	// one shows.
	levels []menuLevel
}

// menuLevel is a menu, by what fills it, and a submenu's name.
type menuLevel struct {
	name string
	fill func(m *ui.Menu)
}

func (s *shell) phoneMenu() *phoneMenus {
	pm := &s.menus
	if pm.open == nil {
		pm.open, pm.dims, pm.from = ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(0)
	}
	return pm
}

// menuOn gives the button b the menu fill fills. On a computer it opens as
// the pointer goes down on b. On a phone or a tablet it opens on a tap, as
// the finger lifts without having moved, as Android's buttons act (#1254):
// a swipe from b scrolls.
func (s *shell) menuOn(b ui.Element, fill func(m *ui.Menu)) ui.Element {
	if !s.sheetMenus() {
		return b.Menu(fill)
	}
	pm := s.phoneMenu()
	pm.made++
	id := pm.made
	b.OnClick(func() { s.openMenu(id, fill) })
	return b.Role(ui.RoleMenuButton).Expanded(func() bool { return pm.open.Get() && pm.from.Get() == id })
}

// contextMenu gives e the menu fill fills, for the pointer's other button,
// and for a finger that rests on e.
func (s *shell) contextMenu(e ui.Element, fill func(m *ui.Menu)) ui.Element {
	if !s.sheetMenus() {
		return e.ContextMenu(fill)
	}
	c := ui.Current()
	// MyGo's own menu stays empty, which shows none.
	return e.ContextMenu(func(*ui.Menu) {
		c.Post(func() { s.openMenu(0, fill) })
	})
}

// submenu adds the item label to m, which opens the menu fill fills: beside
// m on a computer, and in its place on a phone or a tablet.
func (s *shell) submenu(m *ui.Menu, label string, fill func(m *ui.Menu)) *ui.MenuItem {
	if !s.sheetMenus() {
		return m.Submenu(label, fill)
	}
	return m.Item(label).OnClick(func() {
		s.goToMenu(append(slices.Clip(s.menus.levels), menuLevel{label, fill}))
	}).Content(func(ui.MenuItemContent) {
		// Drawn, not told: a screen reader would read the mark out.
		ui.Row().Style(style.Gap(12), style.Grow(1), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(label).Style(style.SingleLine(true), style.MinWidth(0))
			ui.Text("›").Style(style.TextColor(s.lk.muted), style.NoShrink(true))
		})
	})
}

// menuHead starts a phone's or a tablet's menu with what it is of, as the
// sheet covers it: the menu of a computer shows beside it.
func (s *shell) menuHead(m *ui.Menu, title, about string) {
	if !s.sheetMenus() {
		return
	}
	k := &s.lk
	name := title
	if about != "" {
		name += ", " + about
	}
	m.Item(name).Disabled(true).Content(func(ui.MenuItemContent) {
		ui.Text(title).Style(style.FontSize(k.bodySize()+1), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.text), style.SingleLine(true))
		if about != "" {
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		}
	})
	m.Separator()
}

// openMenu shows the menu fill fills at the window's foot, for the button
// numbered from.
func (s *shell) openMenu(from int, fill func(m *ui.Menu)) {
	s.phoneMenu().from.Set(from)
	s.goToMenu([]menuLevel{{fill: fill}})
}

// goToMenu shows the last of levels, once the menu that shows closed, over
// the dimmed page.
func (s *shell) goToMenu(levels []menuLevel) {
	pm := s.phoneMenu()
	pm.going = true
	pm.dims.Set(true)
	s.ctx.Post(func() {
		pm.going = false
		s.menus.levels = levels
		s.menus.open.Set(true)
	})
}

// menuSheet is where a phone's or a tablet's menus show, over all else in
// the window, which it dims: as wide as the window, to a tablet's limit,
// and clear of the home bar, or of the keyboard until it goes, as its
// field loses the focus to the menu.
func (s *shell) menuSheet() {
	c, k, pm := ui.Current(), &s.lk, s.phoneMenu()
	size, safe := c.Size(), c.SafeArea()
	round := max(k.radius, 12)
	place := func() (left, w float32) {
		all := size.Get().Width
		w = min(all, 480)
		return (all - w) / 2, w
	}
	// The page dims under a layer of its own, which takes the tap that
	// closes the menu: MyGo's menus let it through to what is under it. The
	// layer isn't modal, which would take the focus from the button, and a
	// dialog the menu opened would have none to give back (underMenu).
	ui.Watch(pm.open.Get, func(on, _ bool) {
		if !on {
			c.Post(func() {
				if !pm.going && !pm.open.Peek() {
					pm.dims.Set(false)
				}
			})
		}
	})
	ui.Show(pm.dims, func() {
		ui.Overlay(func() {
			ui.Box().Key("menu-dim").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(func() style.Color {
				if pm.open.Get() {
					return style.RGBA(0, 0, 0, 0.5)
				}
				return style.RGBA(0, 0, 0, 0)
			}), ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true})).OnClick(func() {}).Children(func() {
				// The sheet goes on under the home bar.
				ui.Show(pm.open, func() {
					ui.Box().Key("menu-foot").Style(style.Dynamic(func() style.Attr {
						left, w := place()
						return style.Of(style.Position(style.Absolute), style.Bottom(0), style.Left(left), style.Width(w), style.Height(safe.Get().Bottom+round))
					}), style.Background(s.dialogGround()))
				})
			})
		})
	})
	ui.Box().Key("menu-sheet").Style(style.Dynamic(func() style.Attr {
		left, w := place()
		return style.Of(style.Position(style.Absolute), style.Bottom(safe.Get().Bottom), style.Left(left), style.Width(w), style.Height(0))
	})).PassThrough(true).AccessHidden(true).TabStop(false).PopoverMenuButton(func(m *ui.Menu) {
		// Leaving some of the page to tap.
		m.Style(style.Padding(10, 8), style.MaxHeight(0.8*size.Peek().Height))
		if n := len(pm.levels); n > 1 {
			back := pm.levels[:n-1]
			m.Item(pm.levels[n-1].name).Tooltip(locales.TopbarBack()).OnClick(func() { s.goToMenu(back) }).Content(func(ui.MenuItemContent) {
				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Icon(lineIcon("back")).Style(style.FontSize(18), style.NoShrink(true))
					ui.Text(pm.levels[n-1].name).Style(style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true))
				})
			})
			m.Separator()
		}
		if n := len(pm.levels); n > 0 {
			pm.levels[n-1].fill(m)
		}
	}, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Side: ui.SideTop, MatchWidth: true, Offset: 0.01, EdgeMargin: -1},
		Open:      pm.open,
		Panel:     style.Of(style.Background(s.dialogGround()), style.BorderWidth(0), style.Radius(round, round, 0, 0), style.Shadow(style.BoxShadow{})),
		Item:      style.Of(style.MinHeight(menuRowTall), style.Padding(6, 14), style.FontSize(k.bodySize()+1), style.NoShrink(true)),
	})
}

// underMenu hides e, which a menu may show over, from screen readers while
// one does: the page, a dialog, the now playing sheet or the full-screen
// lyrics.
func (s *shell) underMenu(e ui.Element) {
	if onPhone {
		e.AccessHidden(s.phoneMenu().dims)
	}
}

// phoneToasts places the toasts of a phone or a tablet: near the window's
// foot, as MyGo does, and at its top while a menu shows, which they would
// cover.
func (s *shell) phoneToasts() {
	safe, pm := ui.Current().SafeArea(), s.phoneMenu()
	ui.ToastViewport(func(v ui.Element) {
		v.Style(style.AlignSelf(style.Center), style.Dynamic(func() style.Attr {
			if pm.open.Get() {
				return style.Margin(safe.Get().Top+16, 16, 0, 16)
			}
			return style.Margin(style.AutoMargin, 16, 16, 16)
		}))
	})
}

// menuRest holds back what a track's menu shows under More on a phone or a
// tablet, whose menu then fits its window: what's asked for less (#1235).
// On a computer, all of it shows in its place.
type menuRest []func(m *ui.Menu)

// add adds what fill does to m, a menu of s, or keeps it for more.
func (r *menuRest) add(s *shell, m *ui.Menu, fill func(m *ui.Menu)) {
	if !s.sheetMenus() {
		fill(m)
		return
	}
	*r = append(*r, fill)
}
