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
	resetBar, resetSide bool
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
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.SwapSides).Label(locales.ArrangeSwap()).Changed() {
				s.save()
			}
		}, windowWords)
		reveal := s.arr.reveal && !s.find.on()
		s.arr.reveal = false
		s.found(locales.ArrangePlayerBar(), windowWords, func() {
			col := ui.Column().Key("arrange-bar")
			if reveal {
				// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
				col.ScrollIntoView()
			}
			col.Children(func() {
				s.windowEditor(windowEditor{
					list: "bar", title: locales.ArrangePlayerBar(), parts: s.barParts(), stored: s.set.PlayerBar,
					set: func(l []settings.Arranged) { s.set.PlayerBar = l; s.save() }, focus: &s.arr.barFocus, resetting: &s.arr.resetBar,
					resetLabel: locales.ArrangeResetBar(), resetBody: locales.ArrangeResetBarBody(),
				})
			})
		})
		s.found(locales.ArrangeSidebar(), windowWords, func() {
			ui.Column().Key("arrange-side").Children(func() {
				s.windowEditor(windowEditor{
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
	}
	a := arrangement{list: w.list, full: full, shown: shown, set: set, focus: w.focus}
	s.sectionTitle(w.title)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 16).Children(func() {
		// TODO(mygo 1.0): this handler changes *w.resetting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button(w.list+"-reset", w.resetLabel, false).Disabled(atDefault(full, w.parts) && len(w.stored) == 0).OnClick(func() {
			*w.resetting = true
		})
	})
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(s.hintFor(locales.ArrangeHint, locales.ArrangeHintTouch, locales.ArrangeHintRemote)).
		Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 24)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Key(w.list+"-parts").Style(style.Gap(4)).Margin(0, 0, k.sections()).Children(func() {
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
		s.sectionTitle(locales.HomeEditHidden())
		ui.Column().Key(w.list + "-hidden").Style(style.Gap(4)).Children(func() {
			for _, e := range hidden {
				s.arrangeHiddenRow(a, e, partOf(e.Key).about)
			}
		})
	}
	if s.confirm(w.list+"-reset", w.resetting, w.resetLabel, w.resetBody, locales.HomeEditResetButton()) {
		a.set(nil)
		c.Announce(locales.ArrangeResetDone(w.title))
	}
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
	// TODO(mygo 1.0): .PaddingStart(padStart) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(a.list+"-row-"+e.Key).Style(style.Height(rowHeight(sub)), style.PaddingStart(padStart), style.PaddingEnd(8), style.Gap(gap), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(label)
	row.Children(func() {
		// TODO(mygo 1.0): .Size(leadW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(leadW), style.Height(16), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			for _, line := range sub {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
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
