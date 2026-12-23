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
func (s *shell) privateSettings() {
	p := &s.set.Private
	words := []string{"private session", "incognito", "history", "scrobble", "discord", "last.fm", "listenbrainz", "libre.fm"}
	s.group(locales.PrivateSession(), func() {
		s.row(locales.PrivateSession(), locales.PrivateSessionAbout(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&p.On).Label(locales.PrivateSession()).Changed() {
				s.save()
			}
		}, words...)
		s.row(locales.PrivateSessionKeep(), locales.PrivateSessionKeepAbout(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&p.Keep).Label(locales.PrivateSessionKeep()).Changed() {
				s.save()
			}
		}, words...)
		s.row(locales.PrivateSessionPlays(), locales.PrivateSessionPlaysAbout(), func() {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep p.Plays in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.pointerKeys(ui.Checkbox(&p.Plays, "").Key("private-plays")).Label(locales.PrivateSessionPlays()).Changed() {
				s.save()
			}
		}, words...)
		s.row(locales.PrivateSessionSearches(), locales.PrivateSessionSearchesAbout(), func() {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep p.Searches in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.pointerKeys(ui.Checkbox(&p.Searches, "").Key("private-searches")).Label(locales.PrivateSessionSearches()).Changed() {
				s.save()
			}
		}, words...)
		s.hint(locales.PrivateSessionStillSaved())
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
func (s *shell) privateMark(size float32) {
	if p := s.set.Private; !p.CoversPlays() && !p.CoversSearches() {
		return
	}
	s.iconButton("private-mark", "private", locales.PrivateSessionMark(), true, size).OnClick(func() {
		s.navigate(settingsPath("accounts", ""))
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
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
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
