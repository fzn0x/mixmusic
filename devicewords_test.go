package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSettingsNameTheDevice has a phone or a tablet read its settings as of
// this device, where a computer reads them as of the computer (#1300): the
// theme's follow switch, the language, the typeface, the battery row, the
// moving covers, the lyrics' timing, the downloads and the equalizer's note.
func TestSettingsNameTheDevice(t *testing.T) {
	type pair struct{ computer, device string }
	for _, page := range []struct {
		path  string
		pairs map[string]pair
	}{
		{"/settings/appearance", map[string]pair{
			"follow label":  {locales.AppearanceFollowComputer(), locales.AppearanceFollowDevice()},
			"follow desc":   {locales.AppearanceFollowComputerDescription(), locales.AppearanceFollowDeviceDescription()},
			"language desc": {locales.LanguageDescription(), locales.LanguageDescriptionDevice()},
			"typeface desc": {locales.AppearanceTypefaceDescription(), locales.AppearanceTypefaceDescriptionDevice()},
			"battery desc":  {locales.LighterBatteryDescription(""), locales.LighterBatteryDescriptionDevice("")},
		}},
		{"/settings/playback", map[string]pair{
			"moving covers":  {locales.MovingCoversDesc(), locales.MovingCoversDescDevice()},
			"lyrics timing":  {locales.LyricsTimeVideosDescription(), locales.LyricsTimeVideosDescriptionDevice()},
			"delete played":  {locales.DownloadDeletePlayedDesc(), locales.DownloadDeletePlayedDescDevice()},
			"loudness (old)": {locales.LoudnessMeasureDesc(), locales.LoudnessMeasureDescDevice()},
		}},
	} {
		for _, phone := range []bool{false, true} {
			name := "computer"
			if phone {
				name = "phone"
			}
			t.Run(page.path+" "+name, func(t *testing.T) {
				defer func(was bool) { onPhone = was }(onPhone)
				onPhone = phone
				s := newTestShell(t)
				tt := testerOf(t, s, 1280, 6000)
				show(s, tt, page.path)
				for what, p := range page.pairs {
					want, other := p.computer, p.device
					if phone {
						want, other = other, want
					}
					// A Mac names the notch's bars, which the computer's
					// words of the battery row leave out.
					if what == "battery desc" && !phone && onAMac() {
						want = batteryWords("")
					}
					if !tt.HasText(want) || tt.HasText(other) {
						t.Errorf("%s wants %q, not %q: %q", what, want, other, tt.Texts())
					}
				}
			})
		}
	}
}

// TestWelcomeNamesTheDevice has the first start's lead say the music is on
// your device on a phone or a tablet, and on your computer on a computer
// (#1300).
func TestWelcomeNamesTheDevice(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name, want, other := "computer", locales.WelcomeLead(), locales.WelcomeLeadDevice()
		if phone {
			name, want, other = "phone", other, want
		}
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			tt := testerOf(t, s, 1280, 2400)
			s.setPref(func(st *settings.Settings) { st.ServicesOffered = false })
			s.save()
			s.offerServices()
			tt.Frame()
			if !tt.HasText(want) || tt.HasText(other) {
				t.Errorf("the first start wants %q, not %q: %q", want, other, tt.Texts())
			}
		})
	}
}

// TestBatteryWordsByDevice names the notch's bars on a Mac alone, and this
// device on a phone or a tablet (#1300).
func TestBatteryWordsByDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	if got, want := batteryWords("battery"), locales.LighterBatteryDescriptionDevice("battery"); got != want {
		t.Errorf("a phone says %q, want %q", got, want)
	}
	onPhone = false
	want := locales.LighterBatteryDescription("battery")
	if onAMac() {
		want = locales.LighterBatteryDescriptionNotch("battery")
	}
	if got := batteryWords("battery"); got != want {
		t.Errorf("a computer says %q, want %q", got, want)
	}
	if words := locales.LighterBatteryDescription(""); containsNotch(words) {
		t.Errorf("the computer's words name the notch outside a Mac: %q", words)
	}
	if !containsNotch(locales.LighterBatteryDescriptionNotch("")) {
		t.Errorf("a Mac's words lack the notch: %q", locales.LighterBatteryDescriptionNotch(""))
	}
	if containsNotch(locales.LighterBatteryDescriptionDevice("")) {
		t.Errorf("a phone's words name the notch: %q", locales.LighterBatteryDescriptionDevice(""))
	}
}

// containsNotch tells whether English words name the notch.
func containsNotch(s string) bool { return strings.Contains(strings.ToLower(s), "notch") }

// TestDeviceWordsPick chooses a text of a phone or a tablet on one, and a
// text of a computer on a computer (#1300).
func TestDeviceWordsPick(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone bool
		want  string
	}{
		{false, locales.CopiesFindLabel()},
		{true, locales.CopiesFindLabelDevice()},
	} {
		onPhone = tc.phone
		if got := deviceWords(locales.CopiesFindLabel, locales.CopiesFindLabelDevice); got != tc.want {
			t.Errorf("phone %v says %q, want %q", tc.phone, got, tc.want)
		}
	}
}

// TestCopiesFindPlaceholderNamesTheDevice has the box that finds a song of
// the device say so while empty on a phone, as its label does (#1300).
func TestCopiesFindPlaceholderNamesTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	if got := deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice); strings.Contains(got, "computer") {
		t.Errorf("a phone's placeholder says %q", got)
	}
	onPhone = false
	if got := deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice); got != locales.CopiesFindPlaceholder() {
		t.Errorf("a computer's placeholder says %q", got)
	}
}
