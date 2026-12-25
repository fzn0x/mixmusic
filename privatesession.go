package main

// The private session (#662): its group at the top of Settings ›
// Accounts, which shows signed out too; its command in the palette, which
// Settings › Shortcuts can give a key; the mark in the player bar while it
// is on; the toast as it starts and ends, wherever it was turned on or
// off; and Remove from history, in the menu of a play of Library ›
// History. The tray's check is the app's (internal/app/private.go), which
// keeps the plays and the searches private.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The group comes first in Settings › Accounts, above the music services
// (services.go, at 5).
func init() { addSettings("accounts", 2, (*shell).privateSettings) }

// privateTold is what the main window told of the private session: told
// is set once it read the session at all, and on whether it was on then.
type privateTold struct {
	told, on bool
}

// privateSettings are the group Private session: the switch, Keep it on
// after a restart, the checks of what it covers, and what still saves.
func (s *shell) privateSettings() {
	words := []string{"private session", "incognito", "history", "scrobble", "discord", "last.fm", "listenbrainz", "libre.fm"}
	s.group(locales.PrivateSession(), func() {
		s.row(locales.PrivateSession(), locales.PrivateSessionAbout(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.Private.On }, locales.PrivateSession()).Key("private-session")
		}, words...)
		s.row(locales.PrivateSessionKeep(), locales.PrivateSessionKeepAbout(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.Private.Keep }, locales.PrivateSessionKeep()).Key("private-keep")
		}, words...)
		s.row(locales.PrivateSessionPlays(), locales.PrivateSessionPlaysAbout(), func() {
			s.privateCheck("private-plays", locales.PrivateSessionPlays(), func(st *settings.Settings) *bool { return &st.Private.Plays })
		}, words...)
		s.row(locales.PrivateSessionSearches(), locales.PrivateSessionSearchesAbout(), func() {
			s.privateCheck("private-searches", locales.PrivateSessionSearches(), func(st *settings.Settings) *bool { return &st.Private.Searches })
		}, words...)
		s.hint(locales.PrivateSessionStillSaved())
	})
}

// privateCheck is a check box of the private session's setting field gives,
// labelled label, which saves the settings as the user ticks it.
func (s *shell) privateCheck(key, label string, field func(*settings.Settings) *bool) {
	on := ui.NewSignal(*field(&s.set))
	s.pointerKeys(ui.Checkbox(on, "").Key(key)).Label(label).OnChange(func() {
		*field(&s.set) = on.Peek()
		s.save()
	})
}

// privateCommands are the palette's command of the private session, which
// starts it, or ends it.
func (s *shell) privateCommands() []command {
	return []command{{"privacy.privateSession", locales.PrivateSession(), "", locales.CmdGroupPlayback(), s.togglePrivate}}
}

// togglePrivate starts the private session, or ends it: the toast says
// which (privateToast).
func (s *shell) togglePrivate() {
	s.set.Private.On = !s.set.Private.On
	s.save()
}

// privateToast tells, in the main window, that the private session
// started or ended since the frame before: from the settings, the palette,
// a shortcut or the tray. A session on as MixMusic starts tells nothing:
// the player bar's mark shows it.
func (s *shell) privateToast() {
	on := s.set.Private.On
	t := &s.privateTold
	if !s.main || t.told && t.on == on {
		return
	}
	if t.told {
		msg := locales.PrivateSessionEnded()
		if on {
			msg = locales.PrivateSessionStarted()
		}
		s.tell(notice(msg))
	}
	t.told, t.on = true, on
}

// privateMark is the player bar's mark of the private session, while it
// keeps something private: it opens Settings › Accounts, where its group
// is.
func (s *shell) privateMark(size float32) {
	ui.Show(func() bool {
		p := s.prefs.Get().Private
		return p.CoversPlays() || p.CoversSearches()
	}, func() {
		// In the accent, without a dot: it shows only while it is on.
		accent := style.TextColor(s.lk.accent)
		s.iconButton("private-mark", "private", locales.PrivateSessionMark(), false, size).Style(accent, s.hover(accent)).OnClick(func() {
			s.navigate(settingsPath("accounts", ""))
		})
	})
}

// removeFromHistoryItem is Remove from history, in the menu of the play p
// of Library › History, of the track t: it takes that play out of the
// history and the stats, at once.
func (s *shell) removeFromHistoryItem(m *ui.Menu, p library.Play, t media.Track) {
	if p.Track.ID != t.ID {
		return
	}
	m.Separator()
	m.Item(locales.LibraryRemoveFromHistory()).OnClick(func() {
		go func() {
			err := s.svc.Collection.RemovePlay(p)
			s.update(func() {
				if err != nil {
					s.tell(noticeOf(err))
				}
			})
		}()
	})
}
