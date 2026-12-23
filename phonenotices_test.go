package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneNoticeRows shows New episodes on a phone, in Settings ›
// Playback, found by a search, and not on a computer, whose Settings ›
// Desktop holds it (#1304). A phone shows no switch for the computer's
// other notifications, as nothing it does notifies through them (#1401).
func TestPhoneNoticeRows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		got := paneTexts(t, s, settingsPath("", "notifications"))
		if phone && slices.Contains(got, locales.DesktopSettingsNotificationsAbout()) {
			t.Errorf("a phone finds the computer's notifications switch: %q", got)
		}
		if phone && slices.Contains(got, "Alerts") {
			t.Errorf("a phone still shows Alerts: %q", got)
		}
		if has := slices.Contains(got, locales.PhoneNotifyEpisodesAbout()); has != phone {
			t.Errorf("on a phone %v, a search for notifications finds New episodes %v", phone, has)
		}
		got = paneTexts(t, s, settingsPath("", "new episodes"))
		if has := slices.Contains(got, locales.PhoneNotifyEpisodesAbout()); has != phone {
			t.Errorf("on a phone %v, a search for new episodes finds the phone's row %v", phone, has)
		}
	}
}

// TestPhoneNoticeAsk asks the system's leave as a switch turns on, keeps it
// on when it is given, and turns it back off, with a toast that says why,
// when it is refused.
func TestPhoneNoticeAsk(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	wasAllow := allowNotifications
	t.Cleanup(func() { allowNotifications = wasAllow })
	for _, refuse := range []bool{false, true} {
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, "/settings/playback")
		asked := make(chan struct{}, 1)
		allowNotifications = func(*shell) error {
			asked <- struct{}{}
			if refuse {
				return errors.New("mygo: notifications are not allowed")
			}
			return nil
		}
		s.setPref(func(st *settings.Settings) { st.NewEpisodeNotices = true })
		s.askNotifications(&s.set.NewEpisodeNotices)
		<-asked
		until(t, s, tt, "the answer", func() bool { return tt.HasText(locales.PhoneNotifyRefused()) == refuse })
		if s.set.NewEpisodeNotices == refuse {
			t.Errorf("refused %v, and the switch is on %v", refuse, s.set.NewEpisodeNotices)
		}
	}
}
