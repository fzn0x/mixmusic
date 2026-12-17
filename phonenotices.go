package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 97, (*shell).phoneNoticeSettings) }

// allowNotifications asks the system to let MixMusic show notifications, as
// a switch of phoneNoticeSettings turns on: Android 13 and later and iOS
// ask the user in a sheet of their own. Tests replace it.
var allowNotifications = func(s *shell) error { return s.svc.Preferences.AllowNotifications() }

// phoneNoticeSettings are the notifications' switches on a phone (#1304),
// which has no Settings › Desktop to hold them: the same two settings
// computers have. Turning one on asks the system's leave for notifications,
// and when it is refused, the switch turns back off and says why. The track
// that starts has no notification here, for the media notification shows
// it, so the first switch covers what else notifies: a room's asks and a
// like from outside the app.
func (s *shell) phoneNoticeSettings(c *ui.Context) {
	if !onPhone {
		return
	}
	s.group(c, locales.PhoneNotifyGroup(), func() {
		switchRow := func(key, title, about string, v *bool, words ...string) {
			s.row(c, title, about, func() {
				if !s.switchOf(c.Key(key), v).Label(title).Changed() {
					return
				}
				on := *v
				s.save()
				if on {
					s.askNotifications(v)
				}
			}, words...)
		}
		switchRow("notifications", locales.PhoneNotifyTitle(), locales.PhoneNotifyAbout(), &s.set.Notifications,
			"notifications likes rooms background")
		switchRow("new-episodes", locales.DesktopSettingsNewEpisodesTitle(), locales.PhoneNotifyEpisodesAbout(), &s.set.NewEpisodeNotices,
			"podcasts shows notifications")
	})
}

// askNotifications asks the system to allow notifications beside the main
// thread, as a switch turned on. A refusal turns it off again and
// tells so.
func (s *shell) askNotifications(v *bool) {
	go func() {
		err := allowNotifications(s)
		s.update(func() {
			if err == nil {
				return
			}
			*v = false
			s.save()
			s.notes = append(s.notes, player.Notice{Message: locales.PhoneNotifyRefused(), Error: true})
		})
	}()
}
