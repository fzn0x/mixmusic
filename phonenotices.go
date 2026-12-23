package main

import (
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 97, (*shell).phoneNoticeSettings) }

// allowNotifications asks the system to let MixMusic show notifications, as
// a switch of phoneNoticeSettings turns on: Android 13 and later and iOS
// ask the user in a sheet of their own. Tests replace it.
var allowNotifications = func(s *shell) error { return s.svc.Preferences.AllowNotifications() }

// phoneNoticeSettings are the notifications' switches on a phone, a tablet
// or a TV (#1304), which have no Settings › Desktop to hold them. Turning
// one on asks the system's leave for notifications, and when it is
// refused, the switch turns back off and says why. Only New episodes shows
// here: nothing a phone does notifies through the computer's other switch
// (#1401). Its track starts show in the media notification; likes from
// outside the app come from global shortcuts, songs named in the
// background from the tray or a global shortcut, and requests from rooms,
// none of which a phone has, and download checks skip phones.
func (s *shell) phoneNoticeSettings() {
	if !onPhone {
		return
	}
	s.group(locales.PhoneNotifyGroup(), func() {
		switchRow := func(key, title, about string, field func(*settings.Settings) *bool, words ...string) {
			s.row(title, about, func() {
				s.toggle(field, title, func() {
					if *field(&s.set) {
						s.askNotifications(field(&s.set))
					}
				}).Key(key)
			}, words...)
		}
		switchRow("new-episodes", locales.DesktopSettingsNewEpisodesTitle(), locales.PhoneNotifyEpisodesAbout(), func(st *settings.Settings) *bool { return &st.NewEpisodeNotices },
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
			s.touch()
			s.tell(player.Notice{Message: locales.PhoneNotifyRefused(), Error: true})
		})
	}()
}
