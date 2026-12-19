package main

// Arranging the window (#588): Settings › Appearance › Player bar and
// sidebar lists the buttons at the end of the player bar and the sidebar's
// pages in the order they show, with the rows of Edit home (homeedit.go):
// the user drags one onto another, or moves it with Alt+Up and Alt+Down,
// hides it with its ×, brings it back from under Hidden with Show, and
// Reset puts them back as they come, once it asks. A switch swaps the
// sidebar and the side panel. Arrange… in the right-click menu of the
// player bar's end and of the sidebar, and the command palette, open it;
// so does the palette's Swap the sides turn the switch. Every change is
// kept at once in settings.json (windowlayout.go) and read out to screen
// readers.

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// windowArrange is the state of the editor: whether the next frame of the
// settings scrolls it into view, the key of the row each list's keys moved
// last, which takes the focus at its new place, and whether each list's
// Reset asks.
type windowArrange struct {
	reveal              bool
	barFocus, sideFocus string
	resetBar, resetSide bool
}

func init() { addSettings("appearance", 50, (*shell).windowSettings) }

// windowWords find the rows of the editor in the search of the settings.
const windowWords = "arrange player bar buttons sidebar pages move hide order left right swap sides resize width panel"

// windowSettings are the group of Settings › Appearance that arranges the
// window. A phone's window has neither a sidebar nor this player bar.
func (s *shell) windowSettings(c *ui.Context) {
	if s.phoneWindow() {
		return
	}
	s.group(c, locales.ArrangeTitle(), func() {
		s.row(c, locales.ArrangeSwap(), locales.ArrangeSwapAbout(), func() {
			if s.switchOf(c.Key("swap-sides"), &s.set.SwapSides).Label(locales.ArrangeSwap()).Changed() {
				s.save()
			}
		}, windowWords)
		reveal := s.arr.reveal && !s.find.on()
		s.arr.reveal = false
		s.found(c, locales.ArrangePlayerBar(), windowWords, func() {
			col := ui.Column(c.Key("arrange-bar"))
			if reveal {
				col.ScrollIntoView()
			}
			col.Children(func() {
				s.windowEditor(c, windowEditor{
					list: "bar", title: locales.ArrangePlayerBar(), parts: s.barParts(), stored: s.set.PlayerBar,
					set: func(l []settings.Arranged) { s.set.PlayerBar = l; s.save() }, focus: &s.arr.barFocus, resetting: &s.arr.resetBar,
					resetLabel: locales.ArrangeResetBar(), resetBody: locales.ArrangeResetBarBody(),
				})
			})
		})
		s.found(c, locales.ArrangeSidebar(), windowWords, func() {
			ui.Column(c.Key("arrange-side")).Children(func() {
				s.windowEditor(c, windowEditor{
					list: "side", title: locales.ArrangeSidebar(), parts: s.sidebarParts(), stored: s.set.SidebarPages,
					set: func(l []settings.Arranged) { s.set.SidebarPages = l; s.save() }, focus: &s.arr.sideFocus, resetting: &s.arr.resetSide,
					resetLabel: locales.ArrangeResetSidebar(), resetBody: locales.ArrangeResetSidebarBody(),
				})
			})
		})
	})
}

// windowEditor is one of the two lists the editor arranges: its name and
// title, the parts it lists as they come, the arrangement settings.json
// keeps now and what keeps a new one, the key of the row the keys moved
// last, and the words of its Reset.
type windowEditor struct {
	list, title           string
	parts                 []windowPart
	stored                []settings.Arranged
	set                   func(layout []settings.Arranged)
	focus                 *string
	resetting             *bool
	resetLabel, resetBody string
}

// atDefault reports whether full lists the movable parts in the order
// they come in, none hidden: what Reset puts back, and what settings.json
// keeps as nothing.
func atDefault(full []settings.Arranged, parts []windowPart) bool {
	var defaults, keys []string
	fixed := map[string]bool{}
	for _, p := range parts {
		if p.fixed {
			fixed[p.key] = true
		} else {
			defaults = append(defaults, p.key)
		}
	}
	for _, e := range full {
		if e.Hidden {
			return false
		}
		if !fixed[e.Key] {
			keys = append(keys, e.Key)
		}
	}
	return slices.Equal(keys, defaults)
}

// windowEditor builds the list w: its title, its Reset, its hint, the
// parts that show, those hidden, and Reset's question.
func (s *shell) windowEditor(c *ui.Context, w windowEditor) {
	k := &s.lk
	full := windowFull(w.stored, w.parts)
	partOf := func(key string) windowPart {
		for _, p := range w.parts {
			if p.key == key {
				return p
			}
		}
		return windowPart{}
	}
	var shown, fixed, hidden []settings.Arranged
	for _, e := range full {
		switch p := partOf(e.Key); {
		case e.Hidden:
			hidden = append(hidden, e)
		case p.fixed:
			fixed = append(fixed, e)
		default:
			shown = append(shown, e)
		}
	}
	// A new arrangement keeps the entries of keys no part has, and nothing
	// at all where it is the default.
	set := func(layout []settings.Arranged) {
		if atDefault(layout, w.parts) {
			layout = nil
		}
		w.set(windowKept(w.stored, layout, w.parts))
	}
	a := arrangement{list: w.list, full: full, shown: shown, set: set, focus: w.focus}
	s.sectionTitle(c, w.title)
	ui.Row(c).Gap(8).Wrap().Margin(0, 0, 16).Children(func() {
		if s.button(c, w.list+"-reset", w.resetLabel, false).Disabled(atDefault(full, w.parts) && len(w.stored) == 0).Clicked() {
			*w.resetting = true
		}
	})
	ui.Text(c, s.hintFor(locales.ArrangeHint, locales.ArrangeHintTouch, locales.ArrangeHintRemote)).
		FontSize(k.bodySize()).TextColor(k.muted).MaxWidth(640).Margin(0, 0, 24)
	ui.Column(c.Key(w.list+"-parts")).Gap(4).Margin(0, 0, k.sections()).Children(func() {
		for i, e := range shown {
			p := partOf(e.Key)
			s.arrangeRow(c, a, i, e, locales.HomeEditRowLabel(e.Title, w.title), p.about, func() {
				if !p.keep {
					s.hideButton(c, a, e)
				}
			})
		}
		// The parts that keep their places can only be hidden.
		for _, e := range fixed {
			s.arrangeFixedRow(c, a, e, locales.HomeEditRowLabel(e.Title, w.title), partOf(e.Key).about)
		}
	})
	if len(hidden) > 0 {
		s.sectionTitle(c, locales.HomeEditHidden())
		ui.Column(c.Key(w.list + "-hidden")).Gap(4).Children(func() {
			for _, e := range hidden {
				s.arrangeHiddenRow(c, a, e, partOf(e.Key).about)
			}
		})
	}
	if s.confirm(c, w.list+"-reset", w.resetting, w.resetLabel, w.resetBody, locales.HomeEditResetButton()) {
		a.set(nil)
		c.Announce(locales.ArrangeResetDone(w.title))
	}
}

// hideButton is the × of the row of e, which hides it.
func (s *shell) hideButton(c *ui.Context, a arrangement, e settings.Arranged) {
	if s.iconButton(c, a.list+"-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).Clicked() {
		s.arrangeHidden(c, a, e, true)
	}
}

// arrangeFixedRow is the row of e, a part that keeps its place and which
// the user can only hide.
func (s *shell) arrangeFixedRow(c *ui.Context, a arrangement, e settings.Arranged, label string, sub []string) {
	k := &s.lk
	padStart, gap, leadW := arrangeLead()
	row := ui.Row(c.Key(a.list + "-row-" + e.Key)).Height(rowHeight(sub)).PaddingStart(padStart).PaddingEnd(8).Gap(gap).Radius(k.radiusSm).
		Background(k.surface2).Label(label)
	row.Children(func() {
		ui.Box(c).Size(leadW, 16).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, e.Title).FontSize(k.bodySize()).SingleLine().MinWidth(0)
			for _, line := range sub {
				ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
			}
		})
		s.hideButton(c, a, e)
	})
}

// arrangeMoved moves the row of key onto the row of onto, as the drag and
// the keys do, and tells screen readers where it went.
func (s *shell) arrangeMoved(c *ui.Context, a arrangement, key, onto string) {
	layout := movedOnto(a.full, key, onto)
	a.set(layout)
	title := key
	if i := shelfAt(a.shown, key); i >= 0 {
		title = a.shown[i].Title
	}
	place, total := placeAmong(layout, a.shown, key)
	c.Announce(locales.ArrangeMoved(title, place, total))
}

// arrangeHidden hides the row of e, or shows it again where it was, and
// tells screen readers.
func (s *shell) arrangeHidden(c *ui.Context, a arrangement, e settings.Arranged, hide bool) {
	a.set(withHidden(a.full, e.Key, hide))
	if hide {
		c.Announce(locales.ArrangeHidden(e.Title))
	} else {
		c.Announce(locales.ArrangeShown(e.Title))
	}
}

// arrangeMenu is the menu of the player bar's end and of the sidebar,
// which a right click opens: Arrange… opens the editor.
func (s *shell) arrangeMenu(m *ui.Menu) {
	if m.Item(locales.ArrangeMenu()).Chosen() {
		s.openArrange()
	}
}

// openArrange opens the editor, Settings › Appearance, at its group.
func (s *shell) openArrange() {
	s.arr.reveal = true
	s.navigate(settingsPath("appearance", ""))
}

// toggleSwap swaps the sidebar and the side panel, or puts them back.
func (s *shell) toggleSwap() {
	s.set.SwapSides = !s.set.SwapSides
	s.save()
}

// arrangeCommands are the palette's commands to arrange the window and to
// swap its sides; a phone's window has neither.
func (s *shell) arrangeCommands() []command {
	if s.phoneWindow() {
		return nil
	}
	group := locales.CmdGroupView()
	return []command{
		{"view.arrange", locales.ArrangeCommand(), "", group, s.openArrange},
		{"view.swapSides", locales.ArrangeSwap(), "", group, s.toggleSwap},
	}
}
