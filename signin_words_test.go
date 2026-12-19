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

// TestSpotifySignInSaysPageOnPhones has a phone, a tablet or a TV wait for
// Spotify's page of MixMusic, and say nothing of the browser, where a
// computer waits for the browser and is told to finish there (#1401).
func TestSpotifySignInSaysPageOnPhones(t *testing.T) {
	for _, tc := range []struct {
		name                string
		phone               bool
		waiting, otherLabel string
	}{
		{"computer", false, locales.AccountSettingsWaitingBrowser(), locales.AccountSettingsWaitingWindowDevice()},
		{"phone", true, locales.AccountSettingsWaitingWindowDevice(), locales.AccountSettingsWaitingBrowser()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			f := &fakeSignIns{result: make(chan error, 1)}
			s := signInsShell(t, f)
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
			s.set.SpotifyClientID = "x"
			s.spotifyMethod, s.spotifyMethodPicked = 1, true
			s.signingIn = "spotify"
			tt := testerOf(t, s, 390, 4000)
			show(s, tt, "/settings/accounts")
			if !tt.HasText(tc.waiting) || tt.HasText(tc.otherLabel) {
				t.Errorf("the button wants %q, not %q: %q", tc.waiting, tc.otherLabel, tt.Texts())
			}

			s.signingIn = ""
			s.notes = nil
			tt.Frame()
			if err := tt.Click(locales.AccountSettingsSignInSpotify()); err != nil {
				t.Fatalf("click sign in to spotify: %v", err)
			}
			// Notice is drained into the toast overlay on the next frame, so
			// check tt.HasText after framing.
			tt.Frame()
			sawFinish := tt.HasText(locales.AccountSettingsFinishSpotify())
			if !sawFinish {
				for _, n := range s.notes {
					if n.Message == locales.AccountSettingsFinishSpotify() {
						sawFinish = true
					}
				}
			}
			if wantFinish := !tc.phone; sawFinish != wantFinish {
				t.Errorf("finish-in-browser notice = %v, want %v (texts: %q, notes: %+v)", sawFinish, wantFinish, tt.Texts(), s.notes)
			}
		})
	}
}
