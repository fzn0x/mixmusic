package main

import (
	"slices"
	"strings"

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
	// tall is how tall the menu may be: it scrolls what it holds more.
	tall float32
	// keys is whether keys go through the menu that shows: a TV's remote's
	// always, and a keyboard's from the first one pressed.
	keys *ui.Signal[bool]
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
		pm.keys = ui.NewSignal(television())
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
	}).Content(func(on ui.MenuItemContent) {
		// Drawn, not told: a screen reader would read the mark out.
		ui.Row().Style(style.Gap(12), style.Grow(1), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(label).Style(style.SingleLine(true), style.MinWidth(0))
			ui.Text("›").Style(style.TextColor(s.menuInk(on, style.Palette.TextMuted)), style.NoShrink(true))
		})
	})
}

// menuInk is the color of words of a sheet's row that are in own: the
// accent's text while keys are on the row, whose ground is the accent then.
func (s *shell) menuInk(on ui.MenuItemContent, own style.Color) func() style.Color {
	keys := s.phoneMenu().keys
	return func() style.Color {
		if keys.Get() && on.Highlighted.Get() && !on.Disabled {
			return style.Palette.AccentText
		}
		return own
	}
}

// menuWords gives item, named label, a second line, detail, words at its
// end, trail, or a warning's color, danger. A sheet draws them itself:
// MyGo's would take the highlight's color as a finger goes down on the row,
// and keep it as the menu scrolls, with no highlight behind them (menuSheet).
func (s *shell) menuWords(item *ui.MenuItem, label, detail, trail string, danger bool) {
	if danger {
		item.Danger()
	}
	if !s.sheetMenus() {
		if detail != "" {
			item.Subtitle(detail)
		}
		if trail != "" {
			item.Trailing(trail)
		}
		return
	}
	if detail == "" && trail == "" && !danger {
		return
	}
	// For screen readers: it doesn't show where the content does.
	item.Subtitle(strings.TrimSpace(detail + "\n" + trail))
	item.Content(func(on ui.MenuItemContent) {
		name, muted := style.Palette.Text, style.Palette.TextMuted
		if danger {
			name = style.Palette.Danger
		}
		if on.Disabled {
			name = muted
		}
		small := ui.Current().Theme().FontSize - 1
		ui.Row().Style(style.Gap(12), style.Grow(1), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(label).Style(style.TextColor(s.menuInk(on, name)))
				if detail != "" {
					ui.Text(detail).Style(style.TextColor(s.menuInk(on, muted)), style.FontSize(small))
				}
			})
			if trail != "" {
				ui.Text(trail).Style(style.TextColor(s.menuInk(on, muted)), style.NoShrink(true))
			}
		})
	})
}

// menuHead starts a phone's or a tablet's menu with what it is of, as the
// sheet covers it: the menu of a computer shows beside it. It stays at the
// menu's top as the rest scrolls under it (#1586), but once keys go through
// the menu: MyGo brings the row they are on up to the menu's edge, under
// the head.
func (s *shell) menuHead(m *ui.Menu, title, about string) {
	if !s.sheetMenus() {
		return
	}
	k := &s.lk
	name := title
	if about != "" {
		name += ", " + about
	}
	words := func() {
		ui.Text(title).Style(style.FontSize(k.bodySize()+1), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.text), style.SingleLine(true))
		if about != "" {
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		}
	}
	m.Item(name).Disabled(true).Content(func(ui.MenuItemContent) {
		head, keys := ui.Column().Children(words), s.phoneMenu().keys
		whole := head.InView(ui.InViewOptions{Amount: 1})
		// It is in view from the first frame on, not before it.
		seen := ui.NewSignal(false)
		ui.Watch(whole.Get, func(in, _ bool) {
			if in {
				seen.Set(true)
			}
		})
		ui.Show(func() bool { return seen.Get() && !whole.Get() && !keys.Get() }, func() { s.pinnedHead(words) })
	})
	m.Separator()
}

// pinnedHead shows a menu's head, words, over the top of the menu, whose
// own has scrolled away: MyGo's menus scroll all they hold. A menu that
// scrolls is as tall as it may be, which tells where its top is.
func (s *shell) pinnedHead(words func()) {
	c, k, pm := ui.Current(), &s.lk, s.phoneMenu()
	size, safe := c.Size(), c.SafeArea()
	ui.Overlay(func() {
		ui.Column().Key("menu-head").Style(style.Dynamic(func() style.Attr {
			left, w := menuPlace(size.Get())
			foot := safe.Get().Bottom
			tall := min(pm.tall, size.Get().Height-foot)
			return style.Of(style.Position(style.Absolute), style.Bottom(foot+tall), style.Left(left), style.Width(w), style.Height(0))
		})).PassThrough(true).AccessHidden(true).Children(func() {
			ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.MinHeight(menuRowTall+menuPadY), style.Justify(style.Center), style.Padding(menuPadY+menuRowPadY, menuPadX+menuRowPadX, menuRowPadY),
				style.Background(s.dialogGround()), style.Radius(s.menuRound(), s.menuRound(), 0, 0), style.BorderWidth(0, 0, 1, 0), style.BorderColor(k.border)).
				// It takes the taps, which would choose the row under it.
				OnClick(func() {}).TabStop(false).Children(words)
		})
	})
}

// The room around a menu's rows, and in them.
const (
	menuPadY, menuPadX       = 10, 8
	menuRowPadY, menuRowPadX = 6, 14
)

// menuRound is the radius of a menu's top corners.
func (s *shell) menuRound() float32 { return max(s.lk.radius, 12) }

// menuPlace is where a menu starts in a window of size, and how wide it is:
// as wide as the window, to a tablet's limit.
func menuPlace(size ui.Size) (left, w float32) {
	w = min(size.Width, 480)
	return (size.Width - w) / 2, w
}

// openMenu shows the menu fill fills at the window's foot, for the button
// numbered from.
func (s *shell) openMenu(from int, fill func(m *ui.Menu)) {
	pm := s.phoneMenu()
	pm.from.Set(from)
	pm.keys.Set(television())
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
	round := s.menuRound()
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
						left, w := menuPlace(size.Get())
						return style.Of(style.Position(style.Absolute), style.Bottom(0), style.Left(left), style.Width(w), style.Height(safe.Get().Bottom+round))
					}), style.Background(s.dialogGround()))
				})
			})
		})
	})
	// MyGo highlights the row a finger goes down on, as the pointer's, and
	// leaves it so as the finger scrolls the menu (#1586). The highlight takes
	// the menu's own colors here, which shows none, and a row shows the press
	// itself, until keys go through the menu, whose place it shows.
	ui.Watch(func() bool { return pm.open.Get() && len(c.KeysDown()) > 0 }, func(held, _ bool) {
		if held {
			pm.keys.Set(true)
		}
	})
	still := ui.NewMemo(func() *ui.Theme {
		if pm.keys.Get() {
			return nil // the window's
		}
		t := *c.Theme()
		t.Accent, t.AccentText = s.dialogGround(), t.Text
		t.InactiveAccent = t.Accent // an iPad's window behind another
		return &t
	})
	ui.Themed(still).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(style.Transparent)).PassThrough(true).Children(func() {
		ui.Box().Key("menu-sheet").Style(style.Dynamic(func() style.Attr {
			left, w := menuPlace(size.Get())
			return style.Of(style.Position(style.Absolute), style.Bottom(safe.Get().Bottom), style.Left(left), style.Width(w), style.Height(0))
		})).PassThrough(true).AccessHidden(true).TabStop(false).PopoverMenuButton(func(m *ui.Menu) {
			// Leaving some of the page to tap.
			pm.tall = 0.8 * size.Peek().Height
			m.Style(style.Padding(menuPadY, menuPadX), style.MaxHeight(pm.tall))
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
			Item: style.Of(style.MinHeight(menuRowTall), style.Padding(menuRowPadY, menuRowPadX), style.FontSize(k.bodySize()+1), style.NoShrink(true),
				style.Pressed(style.Background(k.press))),
		})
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
