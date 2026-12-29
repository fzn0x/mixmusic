package main

// The places besides Settings that show, hide and lock the floating
// lyrics (#607): the command palette, whose commands the global shortcuts
// of the same IDs run (internal/app/shortcuts.go), the mini player's menu
// and the lyrics panel's button. The tray's menu is the app's
// (internal/app/floatinglyrics.go).

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// floatingLyricsCommands show or hide the floating lyrics, and lock or
// unlock them, from the command palette, and from the global shortcuts of
// the same IDs. A phone has none.
func (s *shell) floatingLyricsCommands() []command {
	if onPhone {
		return nil
	}
	return []command{
		{"view.floatingLyrics", locales.CmdViewFloatingLyrics(), "", locales.CmdGroupView(), s.toggleFloatingLyrics},
		{"view.floatingLyricsLock", locales.CmdViewFloatingLyricsLock(), "", locales.CmdGroupView(), s.toggleFloatingLock},
	}
}

// toggleFloatingLyrics shows the floating lyrics, or hides them.
func (s *shell) toggleFloatingLyrics() {
	s.set.FloatingLyrics = !s.set.FloatingLyrics
	s.save()
}

// toggleFloatingLock locks the floating lyrics, which lets the clicks
// through them, or unlocks them.
func (s *shell) toggleFloatingLock() {
	s.set.FloatingLyricsLocked = !s.set.FloatingLyricsLocked
	s.save()
}

// floatingLyricsItems are the mini player's menu's checks of whether the
// floating lyrics show and are locked.
func (s *shell) floatingLyricsItems(m *ui.Menu) {
	if onPhone {
		return
	}
	m.Separator()
	m.Item(locales.FloatingLyricsTitle()).Checked(s.set.FloatingLyrics).OnClick(func() {
		s.toggleFloatingLyrics()
	})
	m.Item(locales.FloatingLyricsLock()).Checked(s.set.FloatingLyricsLocked).OnClick(func() {
		s.toggleFloatingLock()
	})
}

// floatingLyricsButton is the lyrics panel's button that shows or hides
// the floating lyrics, in the accent while they show.
func (s *shell) floatingLyricsButton() {
	if onPhone {
		return
	}
	// Read as it changes: the panel's head is made again only with the song.
	on := func() bool { return s.prefs.Get().FloatingLyrics }
	s.asToggle(s.iconButtonLive("lyrics-floating", is("floating"), is(locales.FloatingLyricsTitle()), on, 16), on, func() {
		s.toggleFloatingLyrics()
	})
}
