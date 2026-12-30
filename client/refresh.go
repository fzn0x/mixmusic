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
	// What shows it asks again (fetch).
	l.changed()
	return true
}

func (l *loaded[T]) isRefreshing() bool { return l.refreshing }

// panelPath is the path of the side panel's own page (pageCtx), whose
// loads a refresh asks again for with the page shown's.
const panelPath = ""

// shownKeys are the keys of what the page shown and the side panel fetched,
// which a refresh asks again for. Read in a binding, it follows the page
// shown.
func (s *shell) shownKeys() map[string]bool {
	keys := map[string]bool{}
	for pg := range s.pages {
		if !s.showsPage(pg) {
			continue
		}
		for key := range pg.keys {
			if _, ok := s.loads[key]; ok {
				keys[key] = true
			}
		}
	}
	return keys
}

// notRefreshed leaves key out of what a refresh of the page being built
// asks again for, as a picture that follows the player rather than the
// page.
func (s *shell) notRefreshed(key string) {
	if s.cur != nil {
		delete(s.cur.keys, key)
	}
}

// refreshPage asks again for what the page shown and the side panel
// fetched, which they go on showing until the answers come, and renders
// again the views of plugins the window shows. While a refresh is out, it
// does nothing.
func (s *shell) refreshPage() {
	if s.refreshing() {
		return
	}
	asked := false
	for key := range s.shownKeys() {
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
		s.loadsChanged()
	}
}

// refreshing tells whether a refresh asks again for what the page shows.
// Read in a binding, it follows the loads.
func (s *shell) refreshing() bool {
	s.loadsVer.Get()
	for key := range s.shownKeys() {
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
	s.tell(player.Notice{Message: locales.RefreshFailed(errorText(err)), Error: true})
}

// nothingToRefresh tells whether the page shows only what is always
// current: it fetched nothing, and shows no plugin's view. Read in a
// binding, it follows the loads, and the parts of the page as they come and go.
func (s *shell) nothingToRefresh() bool {
	s.loadsVer.Get()
	s.partsVer.Get()
	return len(s.shownKeys()) == 0 && len(s.mountedViews) == 0
}

// keepShown tells screen readers that a refresh ended: not one whose toast
// told it failed, which they hear, nor one of a page the user left
// meanwhile. It runs as the loads change (keepUp).
func (s *shell) keepShown() {
	if s.refreshAt == "" || s.refreshing() {
		return
	}
	if s.refreshAt == s.router.Location() && !s.refreshTold {
		ui.Current().Announce(locales.RefreshPageRefreshed())
	}
	s.refreshAt = ""
}

// refreshButton refreshes the page, after the history arrows. It turns to
// a spinner while the answers come, which leaves the clicks be, and is
// dimmed on a page that shows only what is always current, as the liked
// songs: there, it keeps its place.
func (s *shell) refreshButton() {
	k := &s.lk
	// The tooltip names the keys where the window shows keys (showsKeys).
	tip := locales.RefreshThisPage()
	if s.showsKeys() {
		if label := shortcutLabel(s.shortcutOf(command{id: "view.refresh", shortcut: refreshKeys})); label != "" {
			tip = locales.RefreshTipShortcut(label)
		}
	}
	b := s.buttonBase().Key("refresh").Style(style.Width(32), style.Height(32), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		style.TextColor(k.muted), s.hoverWhile(func() bool { return !s.refreshing() }, style.Background(k.hover), style.TextColor(k.text)), style.When(func() bool { return !s.refreshing() }, style.Pressed(style.Background(k.press))), k.dim(dimmed)).
		Label(locales.RefreshThisPage()).Tooltip(tip).Disabled(s.nothingToRefresh)
	b.OnClick(func() {
		if !s.refreshing() {
			s.refreshPage()
		}
	})
	// The same button, either way: the keyboard's focus stays on it.
	b.Children(func() {
		ui.Show(s.refreshing, func() {
			ui.Spinner().Style(style.Width(16), style.Height(16)).Label(locales.RefreshRefreshing())
		}, func() {
			ui.Icon(icon("refresh")).Style(style.FontSize(18))
		})
	})
}
