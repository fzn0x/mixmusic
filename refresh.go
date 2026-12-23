package main

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// refreshKeys are the keys of Refresh this page: F5, but ⇧⌘R on macOS,
// where F5 takes Fn on most keyboards, and on an iPad, whose keyboards
// have no F5 (#898). Mod+R stays Repeat's.
var refreshKeys = refreshKeysOn(runtime.GOOS)

// refreshKeysOn are refreshKeys on goos.
func refreshKeysOn(goos string) string {
	if macKeys(goos) {
		return "Mod+Shift+R"
	}
	return "F5"
}

// refresher is a loaded of any type, as a refresh sees it.
type refresher interface {
	refresh() bool
	isRefreshing() bool
}

// refresh has fetch ask again for what a refresh refreshes, unless the
// first answer or a refresh's is still to come: it tells whether fetch
// will.
func (l *loaded[T]) refresh() bool {
	if !l.done || l.refreshing {
		return false
	}
	l.again, l.refreshing = true, true
	return true
}

func (l *loaded[T]) isRefreshing() bool { return l.refreshing }

// refreshPage asks again for what the page shown and the side panel
// fetched in the frame before, which they go on showing until the answers
// come, and renders again the views of plugins the window shows. While a
// refresh is out, it does nothing.
func (s *shell) refreshPage() {
	if s.refreshing() {
		return
	}
	asked := false
	for key := range s.shown {
		if l, ok := s.loads[key].(refresher); ok && l.refresh() {
			asked = true
		}
	}
	for v := range s.mountedViews {
		v.Remount()
		asked = true
	}
	if asked {
		s.refreshAt, s.refreshTold = s.router.Location(), false
		s.ai.reload()
	}
}

// refreshing tells whether a refresh asks again for what the page shows.
func (s *shell) refreshing() bool {
	for key := range s.shown {
		if s.refreshingKey(key) {
			return true
		}
	}
	return false
}

// refreshingKey tells whether a refresh asks again for key.
func (s *shell) refreshingKey(key string) bool {
	l, ok := s.loads[key].(refresher)
	return ok && l.isRefreshing()
}

// refreshFailed tells why what the page showed couldn't be refreshed, by
// the first answer of a refresh that failed: one toast a refresh.
func (s *shell) refreshFailed(err error) {
	if s.refreshTold {
		return
	}
	s.refreshTold = true
	s.notes = append(s.notes, player.Notice{Message: locales.RefreshFailed(errorText(err)), Error: true})
}

// nothingToRefresh tells whether the page shows only what is always
// current: it fetched nothing, and shows no plugin's view.
func (s *shell) nothingToRefresh() bool { return len(s.shown) == 0 && len(s.mountedViews) == 0 }

// keepShown keeps what the page shown and the side panel fetched in the
// frame, which a refresh asks again for, and tells screen readers that a
// refresh ended: not one whose toast told it failed, which they hear, nor
// one of a page the user left meanwhile. The refresh button, built before
// the page, shows what this frame found in the next, which it asks for.
func (s *shell) keepShown() {
	c := ui.Current()
	s.shown, s.showing = s.showing, s.shown
	clear(s.showing)
	// It keeps what it found too: a phone builds no refresh button, and a
	// frame asked for each frame would never let the window rest.
	if off, busy := s.nothingToRefresh(), s.refreshing(); off != s.refreshOff || busy != s.refreshBusy {
		s.refreshOff, s.refreshBusy = off, busy
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	if s.refreshAt == "" || s.refreshing() {
		return
	}
	if s.refreshAt == s.router.Location() && !s.refreshTold {
		c.Announce(locales.RefreshPageRefreshed())
	}
	s.refreshAt = ""
}

// refreshButton refreshes the page, after the history arrows. It turns to
// a spinner while the answers come, which leaves the clicks be, and is
// dimmed on a page that shows only what is always current, as the liked
// songs: there, it keeps its place.
func (s *shell) refreshButton() {
	k := &s.lk
	busy, off := s.refreshing(), s.nothingToRefresh()
	s.refreshBusy, s.refreshOff = busy, off
	// The tooltip names the keys where the window shows keys (showsKeys),
	// written again once they changed.
	keys := ""
	if s.showsKeys() {
		keys = s.shortcutOf(command{id: "view.refresh", shortcut: refreshKeys})
	}
	if keys != s.refreshTipOf || s.refreshTip == "" {
		s.refreshTip, s.refreshTipOf = locales.RefreshThisPage(), keys
		if label := shortcutLabel(keys); label != "" {
			s.refreshTip = locales.RefreshTipShortcut(label)
		}
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Width(32), style.Height(32), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(locales.RefreshThisPage()).Tooltip(s.refreshTip).
		Disabled(off)
	ink := k.muted
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case busy:
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	case b.Hovered():
		ink = k.text
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() && !busy {
		s.refreshPage()
	}
	// The same button, either way: the keyboard's focus stays on it.
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if busy {
			ui.Spinner().Style(style.Width(16), style.Height(16)).Label(locales.RefreshRefreshing())
			return
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("refresh")).Style(style.FontSize(18), style.TextColor(ink))
	})
}
