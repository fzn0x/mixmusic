package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// splitWidths are the widths an iPad's window takes as the user drags
// Split View's divider, from the whole screen down to Slide Over's and back
// (#896), with the height of an iPad in landscape: each layout, and each
// crossing of phoneWidth and tabletWidth, both ways.
var splitWidths = []int{1180, 980, 940, 939, 820, 694, 600, 599, 507, 375, 320, 375, 507, 694, 939, 940, 1180}

// shellLayout names the layout the shell laid the window out in.
func shellLayout(s *shell) int {
	switch {
	case s.phone.on:
		return phoneLayout
	case s.twoPanes:
		return twoPanesLayout
	}
	return computerLayout
}

// layoutFor is the layout a window w wide takes.
func layoutFor(w int) int {
	switch {
	case w < phoneWidth:
		return phoneLayout
	case w < tabletWidth:
		return twoPanesLayout
	}
	return computerLayout
}

// dragSplit resizes the window to each of splitWidths, a frame each, as a
// drag of the divider does, and calls check at each.
func dragSplit(t *testing.T, s *shell, tt *ui.Tester, check func(w int)) {
	t.Helper()
	for _, w := range splitWidths {
		tt.Resize(float32(w), 820)
		tt.Frame()
		if got, want := shellLayout(s), layoutFor(w); got != want {
			t.Errorf("%d wide: layout %d, want %d", w, got, want)
		}
		check(w)
	}
}

// TestSplitViewKeepsTheSearch keeps the search box's text and its focus
// as the window crosses into the phone's layout and out (#896): the user
// types on as Split View's divider moves.
func TestSplitViewKeepsTheSearch(t *testing.T) {
	s, tt := tabletShell(t, 1180, 820)
	show(s, tt, "/search")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("lua")
	tt.Frame()
	label := locales.TopbarSearch()
	if !tt.Focused(label) {
		t.Fatal("the search box doesn't have the focus")
	}
	dragSplit(t, s, tt, func(w int) {
		if !tt.Focused(label) {
			t.Errorf("%d wide: the search box lost the focus", w)
		}
		if s.query != "lua" {
			t.Errorf("%d wide: the search box holds %q, want lua", w, s.query)
		}
	})
	tt.Type(" dipa")
	redraw(s)
	if s.query != "lua dipa" {
		t.Errorf("typed on after the drag, the search box holds %q", s.query)
	}
}

// TestSplitViewKeepsThePage keeps the page, where it is scrolled, and the
// focus of a field in it, its settings' search, as the window takes each
// layout (#896).
func TestSplitViewKeepsThePage(t *testing.T) {
	// The phone's layout has the system's bar, which one set of pages has at
	// a time (mainPane).
	defer func(names func(*shell) bool) { systemBarNames = names }(systemBarNames)
	systemBarNames = func(s *shell) bool { return s.router.SystemStack }
	s, tt := tabletShell(t, 1180, 820)
	show(s, tt, "/settings")
	label := locales.SettingsSearchLabel()
	tt.Click(label)
	tt.Frame()
	if !tt.Focused(label) {
		t.Fatal("the settings' search doesn't have the focus")
	}
	tt.Scroll(pt(600, 400), 0, 600)
	tt.Frame()
	tt.Frame()
	y := s.pageY()
	if y == 0 {
		t.Fatal("the settings didn't scroll")
	}
	dragSplit(t, s, tt, func(w int) {
		if got := s.router.Path(); got != "/settings" {
			t.Errorf("%d wide: the page is %s, want /settings", w, got)
		}
		if !tt.Focused(label) {
			t.Errorf("%d wide: the settings' search lost the focus", w)
		}
		if got := s.pageY(); got != y {
			t.Errorf("%d wide: the page is scrolled to %v, want %v", w, got, y)
		}
	})
}

// TestSplitViewKeepsTheDialog keeps a dialog open, and the focus on its
// button, as the window takes each layout (#896).
func TestSplitViewKeepsTheDialog(t *testing.T) {
	s, tt := tabletShell(t, 1180, 820)
	offer := testOffer
	s.setOffer(&offer)
	tt.Frame()
	if !tt.Focused("later") {
		t.Fatal("the offer opened with the focus elsewhere than on later")
	}
	dragSplit(t, s, tt, func(w int) {
		if s.offer == nil || !tt.HasText("later") {
			t.Errorf("%d wide: the offer closed", w)
		}
		if !tt.Focused("later") {
			t.Errorf("%d wide: the offer's later lost the focus", w)
		}
	})
}

// TestSlideOverKeepsTheSheet keeps the now playing sheet open on its page
// as the window crosses between the phone's layout and two panes, which
// both show it (#896). From tabletWidth its page moves to the side panel
// (TestTabletPanelsAsSheets).
func TestSlideOverKeepsTheSheet(t *testing.T) {
	s, tt := tabletShell(t, 375, 820)
	s.toggleSheetPage(panelQueue)
	tt.Frame()
	for _, w := range []int{375, 507, 599, 600, 694, 939, 694, 599, 320} {
		tt.Resize(float32(w), 820)
		tt.Frame()
		if !s.phone.sheet.Peek() || panelOfPage(s.phone.pages.Peek()) != panelQueue {
			t.Errorf("%d wide: the sheet is open %v on page %d, want the queue", w, s.phone.sheet.Peek(), s.phone.pages.Peek())
		}
	}
}
