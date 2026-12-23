package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestExclusiveAskBodyPerSystem words the dialog before exclusive mode
// turns on for the system: Android's for a phone, a tablet or a TV, Linux's,
// and the computers' that name Spotify played in MixMusic.
func TestExclusiveAskBodyPerSystem(t *testing.T) {
	for _, c := range []struct {
		goos  string
		phone bool
		want  string
	}{
		{"windows", false, locales.ExclusiveAskBody("DAC")},
		{"darwin", false, locales.ExclusiveAskBody("DAC")},
		{"linux", false, locales.ExclusiveAskBodyLinux("DAC")},
		{"android", true, locales.ExclusiveAskBodyPhone("DAC")},
		{"linux", true, locales.ExclusiveAskBodyPhone("DAC")},
	} {
		got := exclusiveAskBody(c.goos, c.phone)("DAC")
		if got != c.want {
			t.Errorf("%s, phone %v: %q, want %q", c.goos, c.phone, got, c.want)
		}
	}
	linux := exclusiveAskBody("linux", false)("DAC")
	if strings.Contains(linux, "Spotify") {
		t.Errorf("Linux has no Spotify played in MixMusic, yet its dialog says %q", linux)
	}
	if got := exclusiveAskBody("android", true)("DAC"); strings.Contains(got, "phone") {
		t.Errorf("a tablet or a TV isn't a phone, yet its dialog says %q", got)
	}
	for _, got := range []string{locales.ExclusiveMixer("DAC", "48 kHz"), locales.ExclusiveDescriptionPhone(),
		locales.ExclusiveUsbAsking("DAC"), locales.ExclusiveUsbRefused("DAC")} {
		if strings.Contains(got, "phone") {
			t.Errorf("a tablet or a TV isn't a phone, yet a line of Exclusive mode says %q", got)
		}
	}
}

// TestOtherAppsDescriptionPerSystem says what the switch hears on each
// system: Windows, the sound that plays; macOS and Linux, a stream that
// opens, a silent one too (docs/playing-music.md).
func TestOtherAppsDescriptionPerSystem(t *testing.T) {
	for goos, want := range map[string]string{
		"windows": locales.OtherAppsPauseDescription(),
		"darwin":  locales.OtherAppsPauseDescriptionStreams(),
		"linux":   locales.OtherAppsPauseDescriptionStreams(),
	} {
		if got := otherAppsDescription(goos); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

// TestExclusiveDescriptionPerSystem words the row under the switch for the
// system, as the dialog is.
func TestExclusiveDescriptionPerSystem(t *testing.T) {
	for _, c := range []struct {
		goos  string
		phone bool
		want  string
	}{
		{"windows", false, locales.ExclusiveDescription()},
		{"darwin", false, locales.ExclusiveDescription()},
		{"linux", false, locales.ExclusiveDescriptionLinux()},
		{"android", true, locales.ExclusiveDescriptionPhone()},
		{"linux", true, locales.ExclusiveDescriptionPhone()},
	} {
		if got := exclusiveDescription(c.goos, c.phone); got != c.want {
			t.Errorf("%s, phone %v: %q, want %q", c.goos, c.phone, got, c.want)
		}
	}
}

// TestExclusiveRowWords words the row under the switch: that Android
// didn't take a USB DAC back from MixMusic's own driver first, whatever the
// switch and the device chosen (#1209); then that a device is to be
// chosen, how the player plays on it while the switch is on, and what the
// switch does.
func TestExclusiveRowWords(t *testing.T) {
	playing := app.Exclusive{On: true, Told: true, Device: settings.OutputDevice{ID: "usb:DAC", Name: "DAC"},
		Mode: output.Mode{Exclusive: true, Rate: 48000, Bits: 24, Channels: 2}}
	notBack := playing
	notBack.NotBack = "Tiny DAC"
	description := exclusiveDescription("android", true)
	for _, c := range []struct {
		name     string
		x        app.Exclusive
		none, on bool
		want     string
	}{
		{"not back, playing", notBack, false, true, locales.ExclusiveUsbNotBack("Tiny DAC")},
		{"not back, switch off, no device", app.Exclusive{NotBack: "Tiny DAC"}, true, false, locales.ExclusiveUsbNotBack("Tiny DAC")},
		{"playing", playing, false, true, exclusiveStatus(playing)},
		{"switch off", playing, false, false, description},
		{"no device", app.Exclusive{}, true, false, locales.ExclusiveNeedsDevice()},
	} {
		if got := exclusiveRowWords(c.x, c.none, c.on, "android", true); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if exclusiveStatus(playing) == description {
		t.Fatal("the status and the description are the same words")
	}
}
