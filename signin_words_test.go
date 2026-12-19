package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// TestYouTubeSignInSaysPageOnPhones has a phone, a tablet or a TV call
// the sign-in a page of MixMusic, in its hint and in the button that
// waits, where a computer says a window (#1401).
func TestYouTubeSignInSaysPageOnPhones(t *testing.T) {
	for _, tc := range []struct {
		name          string
		phone         bool
		hint, waiting string
		otherHint     string
		otherWaiting  string
	}{
		{"computer", false, locales.AccountSettingsYouTubeSession(secretWhere()), locales.AccountSettingsWaitingWindow(),
			locales.AccountSettingsYouTubeSessionDevice(secretWhere()), locales.AccountSettingsWaitingWindowDevice()},
		{"phone", true, locales.AccountSettingsYouTubeSessionDevice(secretWhere()), locales.AccountSettingsWaitingWindowDevice(),
			locales.AccountSettingsYouTubeSession(secretWhere()), locales.AccountSettingsWaitingWindow()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			f := &fakeSignIns{result: make(chan error, 1)}
			s := signInsShell(t, f)
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
			tt := testerOf(t, s, 390, 4000)
			show(s, tt, "/settings/accounts")
			if !tt.HasText(tc.hint) || tt.HasText(tc.otherHint) {
				t.Errorf("the hint wants %q, not %q: %q", tc.hint, tc.otherHint, tt.Texts())
			}
			s.signingIn = "youtube"
			tt.Frame()
			if !tt.HasText(tc.waiting) || tt.HasText(tc.otherWaiting) {
				t.Errorf("the button wants %q, not %q: %q", tc.waiting, tc.otherWaiting, tt.Texts())
			}
		})
	}
}

// TestSpotifyPhoneWhyNamesNoPhone has the hint of Settings › Accounts
// say this device, as it shows on tablets and TVs too (#1401).
func TestSpotifyPhoneWhyNamesNoPhone(t *testing.T) {
	if why := locales.AccountSettingsSpotifyPhoneWhy(); strings.Contains(why, "phone") || !strings.Contains(why, "this device") {
		t.Errorf("the hint says %q, not this device", why)
	}
}
