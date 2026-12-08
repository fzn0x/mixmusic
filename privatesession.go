package main

// The private session (#662): its group at the top of Settings ›
// Accounts, which shows signed out too; its command in the palette, which
// Settings › Shortcuts can give a key; the mark in the player bar while it
// is on; the toast as it starts and ends, wherever it was turned on or
// off; and Remove from history, in the menu of a play of Library ›
// History. The tray's check is the app's (internal/app/private.go), which
// keeps the plays and the searches private.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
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
func (s *shell) privateSettings(c *ui.Context) {
	p := &s.set.Private
	words := []string{"private session", "incognito", "history", "scrobble", "discord", "last.fm", "listenbrainz", "libre.fm"}
	s.group(c, locales.PrivateSession(), func() {
		s.row(c, locales.PrivateSession(), locales.PrivateSessionAbout(), func() {
			if s.switchOf(c.Key("private-session"), &p.On).Label(locales.PrivateSession()).Changed() {
				s.save()
			}
		}, words...)
		s.row(c, locales.PrivateSessionKeep(), locales.PrivateSessionKeepAbout(), func() {
			if s.switchOf(c.Key("private-keep"), &p.Keep).Label(locales.PrivateSessionKeep()).Changed() {
				s.save()
			}
		}, words...)
		s.row(c, locales.PrivateSessionPlays(), locales.PrivateSessionPlaysAbout(), func() {
			if s.pointerKeys(ui.Checkbox(c.Key("private-plays"), &p.Plays, "")).Label(locales.PrivateSessionPlays()).Changed() {
				s.save()
			}
		}, words...)
		s.row(c, locales.PrivateSessionSearches(), locales.PrivateSessionSearchesAbout(), func() {
			if s.pointerKeys(ui.Checkbox(c.Key("private-searches"), &p.Searches, "")).Label(locales.PrivateSessionSearches()).Changed() {
				s.save()
			}
		}, words...)
		s.hint(c, locales.PrivateSessionStillSaved())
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
		s.notes = append(s.notes, notice(msg))
	}
	t.told, t.on = true, on
}

// privateMark is the player bar's mark of the private session, while it
// keeps something private: it opens Settings › Accounts, where its group
// is.
func (s *shell) privateMark(c *ui.Context, size float32) {
	if p := s.set.Private; !p.CoversPlays() && !p.CoversSearches() {
		return
	}
	if s.iconButton(c, "private-mark", "private", locales.PrivateSessionMark(), true, size).Clicked() {
		s.navigate(settingsPath("accounts", ""))
	}
}

// removeFromHistoryItem is Remove from history, in the menu of the play p
// of Library › History, of the track t: it takes that play out of the
// history and the stats, at once.
func (s *shell) removeFromHistoryItem(m *ui.Menu, p library.Play, t media.Track) {
	if p.Track.ID != t.ID {
		return
	}
	m.Separator()
	if !m.Item(locales.LibraryRemoveFromHistory()).Chosen() {
		return
	}
	go func() {
		err := s.svc.Collection.RemovePlay(p)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}()
}
