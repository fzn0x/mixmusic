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

	"github.com/egoist/mygo/style"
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
	resetBar, resetSide *ui.Signal[bool]
}

func init() { addSettings("appearance", 50, (*shell).windowSettings) }

// windowWords find the rows of the editor in the search of the settings.
const windowWords = "arrange player bar buttons sidebar pages move hide order left right swap sides resize width panel"

// windowSettings are the group of Settings › Appearance that arranges the
// window. A phone's window has neither a sidebar nor this player bar.
func (s *shell) windowSettings() {
	if s.phoneWindow() {
		return
	}
	s.group(locales.ArrangeTitle(), func() {
		s.row(locales.ArrangeSwap(), locales.ArrangeSwapAbout(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.SwapSides }, locales.ArrangeSwap()).Key("swap-sides")
		}, windowWords)
		reveal := s.arr.reveal && !s.find.on()
		s.arr.reveal = false
		s.found(locales.ArrangePlayerBar(), windowWords, func() {
			col := ui.Column().Key("arrange-bar")
			if reveal {
				s.scrollTo(col, ui.ScrollIntoViewOptions{})
			}
			col.Children(func() {
				s.windowEditor(windowEditor{
					list: "bar", title: locales.ArrangePlayerBar(), parts: s.barParts(), stored: s.set.PlayerBar,
					set: func(l []settings.Arranged) { s.set.PlayerBar = l; s.save() }, focus: &s.arr.barFocus, resetting: s.resetOf(&s.arr.resetBar),
					resetLabel: locales.ArrangeResetBar(), resetBody: locales.ArrangeResetBarBody(),
				})
			})
		})
		s.found(locales.ArrangeSidebar(), windowWords, func() {
			ui.Column().Key("arrange-side").Children(func() {
				s.windowEditor(windowEditor{
					list: "side", title: locales.ArrangeSidebar(), parts: s.sidebarParts(), stored: s.set.SidebarPages,
					set: func(l []settings.Arranged) { s.set.SidebarPages = l; s.save() }, focus: &s.arr.sideFocus, resetting: s.resetOf(&s.arr.resetSide),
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
	resetting             *ui.Signal[bool]
	resetLabel, resetBody string
}

// atDefault reports whether full lists the movable parts in the order
// they come in, none hidden but those that come so: what Reset puts back, and what settings.json
// keeps as nothing.
func atDefault(full []settings.Arranged, parts []windowPart) bool {
	var defaults, keys []string
	fixed, off := map[string]bool{}, windowOff(parts)
	for _, p := range parts {
		if p.fixed {
			fixed[p.key] = true
		} else {
			defaults = append(defaults, p.key)
		}
	}
	for _, e := range full {
		if e.Hidden != slices.Contains(off, e.Key) {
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
func (s *shell) windowEditor(w windowEditor) {
	c := ui.Current()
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
		s.touch()
	}
	a := arrangement{list: w.list, full: full, shown: shown, set: set, focus: w.focus}
	// The lists are parts of the group that holds the two.
	s.sectionHeadAt(w.title, headPart, nil)
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(0, 0, 16)).Children(func() {
		s.button(w.list+"-reset", w.resetLabel, false).Disabled(atDefault(full, w.parts) && len(w.stored) == 0).OnClick(func() {
			w.resetting.Set(true)
		})
	})
	ui.Text(s.hintFor(locales.ArrangeHint, locales.ArrangeHintTouch, locales.ArrangeHintRemote)).
		Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640), style.Margin(0, 0, 24))
	ui.Column().Key(w.list+"-parts").Style(style.Gap(4), style.Margin(0, 0, k.sections())).Children(func() {
		for i, e := range shown {
			p := partOf(e.Key)
			s.arrangeRow(a, i, e, locales.HomeEditRowLabel(e.Title, w.title), p.about, func() {
				if !p.keep {
					s.hideButton(a, e)
				}
			})
		}
		// The parts that keep their places can only be hidden.
		for _, e := range fixed {
			s.arrangeFixedRow(a, e, locales.HomeEditRowLabel(e.Title, w.title), partOf(e.Key).about)
		}
	})
	if len(hidden) > 0 {
		s.sectionHeadAt(locales.HomeEditHidden(), headPart, nil)
		ui.Column().Key(w.list + "-hidden").Style(style.Gap(4)).Children(func() {
			for _, e := range hidden {
				s.arrangeHiddenRow(a, e, partOf(e.Key).about)
			}
		})
	}
	s.confirm(w.list+"-reset", w.resetting, w.resetLabel, w.resetBody, locales.HomeEditResetButton(), func() {
		a.set(nil)
		c.Announce(locales.ArrangeResetDone(w.title))
	})
}

// hideButton is the × of the row of e, which hides it.
func (s *shell) hideButton(a arrangement, e settings.Arranged) {
	s.iconButton(a.list+"-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).OnClick(func() {
		s.arrangeHidden(a, e, true)
	})
}

// arrangeFixedRow is the row of e, a part that keeps its place and which
// the user can only hide.
func (s *shell) arrangeFixedRow(a arrangement, e settings.Arranged, label string, sub []string) {
	k := &s.lk
	padStart, gap, leadW := arrangeLead()
	row := ui.Row().Key(a.list+"-row-"+e.Key).Style(k.arrangedRow(sub), style.PaddingStart(padStart), style.PaddingEnd(8), style.Gap(gap), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(label)
	row.Children(func() {
		ui.Box().Style(style.Width(leadW), style.Height(16), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), k.wholeLines(1), style.MinWidth(0))
			for _, line := range sub {
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(1))
			}
		})
		s.hideButton(a, e)
	})
}

// arrangeMoved moves the row of key onto the row of onto, as the drag and
// the keys do, and tells screen readers where it went.
func (s *shell) arrangeMoved(a arrangement, key, onto string) {
	c := ui.Current()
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
func (s *shell) arrangeHidden(a arrangement, e settings.Arranged, hide bool) {
	c := ui.Current()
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
	m.Item(locales.ArrangeMenu()).OnClick(func() {
		s.openArrange()
	})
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

// resetOf is the signal that tells a list's Reset asks, made as the
// settings show the editor first.
func (s *shell) resetOf(p **ui.Signal[bool]) *ui.Signal[bool] {
	if *p == nil {
		*p = ui.NewSignal(false)
	}
	return *p
}
