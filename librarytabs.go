package main

// Editing the Library's tabs: Edit tabs, at the end of the Library's
// tabs, lists them in their order, as Edit home lists Home's shelves, with
// the same rows (homeedit.go) and arrangement (homelayout.go): the user
// drags a tab onto another, or moves it with Alt+Up and Alt+Down, hides
// it, brings it back from the list under them, and Reset puts them back as
// they come. settings.json keeps them as libraryTabs, by their keys. A
// hidden tab still opens from a link or a command that leads to it, and
// shows among the tabs while it does. Tabs that don't apply stay out, as
// they do of the Library: Spotify and YouTube Music signed out, Disliked
// while empty.

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// tabsArrange is the state of Edit tabs: whether the Library shows it,
// whether Reset asks, and the tab the keys moved last, which takes the
// focus at its new place.
type tabsArrange struct {
	editing, resetting bool
	focus              string
}

// libraryTabRows are the Library's tabs as they come, by their keys and
// their labels.
func libraryTabRows() []homeRow {
	rows := make([]homeRow, len(librarySections))
	for i, sec := range librarySections {
		rows[i] = homeRow{key: sec.id, title: sec.label()}
	}
	return rows
}

// libraryTabs returns the Library's tabs in the order the user put them,
// each hidden or not: those the arrangement doesn't name after the
// others, in their own order. None of its own goes.
func (s *shell) libraryTabs() []settings.Arranged {
	return arranged(s.set.LibraryTabs, libraryTabRows(), func(string) bool { return false })
}

// setLibraryTabs keeps layout as the arrangement of the Library's tabs,
// by their keys: their labels are the language's.
func (s *shell) setLibraryTabs(layout []settings.Arranged) {
	out := make([]settings.Arranged, len(layout))
	for i, e := range layout {
		out[i] = settings.Arranged{Key: e.Key, Hidden: e.Hidden}
	}
	s.set.LibraryTabs = out
	s.save()
}

// editTabsButton opens Edit tabs, at the end of the Library's tabs.
func (s *shell) editTabsButton() {
	// TODO(mygo 1.0): this handler changes s.tabs.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	s.iconButton("library-edit-tabs", "edit", locales.LibraryEditTabs(), false, 18).OnClick(func() {
		s.tabs.editing = true
		s.pageScrolled().Y = 0
	})
}

// tabsEditor is the Library as the user edits its tabs, as the package's
// comment tells; applies tells the tabs that apply now, which it lists.
func (s *shell) tabsEditor(applies func(id string) bool) {
	c := ui.Current()
	k := &s.lk
	full := s.libraryTabs()
	var shown, hidden []settings.Arranged
	for _, e := range full {
		switch {
		case !applies(e.Key):
		case e.Hidden:
			hidden = append(hidden, e)
		default:
			shown = append(shown, e)
		}
	}
	a := arrangement{list: "tabs", full: full, shown: shown, set: s.setLibraryTabs, focus: &s.tabs.focus}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if systemBarNames(s) {
		ui.Box().Style(style.Height(16), style.NoShrink(true))
	}
	bar, _ := s.pinRow("tabs-edit-bar")
	bar.Gap(8).Wrap().Children(func() {
		// TODO(mygo 1.0): this handler changes s.tabs.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("tabs-done", locales.HomeEditDone(), true).OnClick(func() {
			s.tabs.editing = false
			s.pageScrolled().Y = 0
		})
		// TODO(mygo 1.0): this handler changes s.tabs.resetting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("tabs-reset", locales.LibraryEditTabsReset(), false).Disabled(len(s.set.LibraryTabs) == 0).OnClick(func() {
			s.tabs.resetting = true
		})
	})
	// Over a screen that only fingers touch, or in a window without the
	// sidebar, the hint names neither the keys nor the sidebar's Liked
	// songs.
	hint := nameKeys(runtime.GOOS, locales.LibraryEditTabsHint())
	if !s.showsKeys() || !s.hasSidebar() {
		hint = locales.LibraryEditTabsHintTouch()
		if television() && !s.showsKeys() {
			hint = locales.LibraryEditTabsHintRemote()
		}
	}
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(hint).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 24)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Key("library-tabs").Style(style.Gap(4)).Margin(0, 0, k.sections()).Children(func() {
		for i, e := range shown {
			s.arrangeRow(a, i, e, e.Title, nil, func() {
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if len(shown) > 1 && s.iconButton("tabs-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).Clicked() {
					s.arrangeHidden(a, e, true)
				}
			})
		}
	})
	if len(hidden) > 0 {
		s.sectionTitle(locales.HomeEditHidden())
		ui.Column().Key("tabs-hidden").Style(style.Gap(4)).Children(func() {
			for _, e := range hidden {
				s.arrangeHiddenRow(a, e, nil)
			}
		})
	}
	if s.confirm("tabs-reset", &s.tabs.resetting, locales.LibraryEditTabsReset(), locales.LibraryEditTabsResetBody(), locales.HomeEditResetButton()) {
		s.setLibraryTabs(nil)
		c.Announce(locales.ArrangeResetDone(locales.RailLibrary()))
	}
}
