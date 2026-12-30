package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// TestOutputDeviceOnPhone shows no choice of output device on a phone,
// whose system routes its audio, while it lists itself alone: no button
// beside the volume, no row in Settings › Playback, and no row a search
// finds. With a USB DAC plugged in, which Android 14 and later play to
// bit-perfect (#1198), or MixMusic's own driver (#1209), Settings ›
// Playback offers it, with Exclusive mode under it, saying first how loud
// each plays; the player bar still has no button.
func TestOutputDeviceOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	phone := app.OutputDevice{ID: output.PhoneDevice, Name: "This device", Default: true}
	s := outputShell(t, func() []app.OutputDevice { return []app.OutputDevice{phone} })
	tt := testerOf(t, s, 1280, 3200)
	outputFrames(s, tt)
	if _, ok := tt.Find("Output device: System default"); ok {
		t.Error("a device button on a phone")
	}
	show(s, tt, "/settings/playback")
	settleOutput(t, s, tt)
	if tt.HasText("Output device") || tt.HasText(outputDescription()) || tt.HasText(locales.ExclusiveTitle()) {
		t.Errorf("an output device row on a phone: %q", tt.Texts())
	}
	show(s, tt, settingsPath("", "output device"))
	outputFrames(s, tt)
	if tt.HasText("Output device") {
		t.Errorf("a search finds an output device on a phone: %q", tt.Texts())
	}

	dac := app.OutputDevice{ID: "usb:FiiO KA3", Name: "FiiO KA3"}
	s = outputShell(t, func() []app.OutputDevice { return []app.OutputDevice{phone, dac} })
	tt = testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	settleOutput(t, s, tt)
	if !tt.HasText("Output device") || !tt.HasText(locales.ExclusiveTitle()) || !tt.HasText(locales.ExclusiveNeedsDevice()) {
		t.Errorf("no output device row, or no Exclusive mode under it, with a DAC: %q", tt.Texts())
	}
	if _, ok := tt.Find("Output device: System default"); ok {
		t.Error("a device button on a phone with a DAC")
	}
	s.setPref(func(st *settings.Settings) { st.OutputDevice = settings.OutputDevice{ID: dac.ID, Name: dac.Name} })
	s.save()
	settleOutput(t, s, tt)
	if !tt.HasText(locales.ExclusiveDescriptionPhone()) {
		t.Errorf("Exclusive mode doesn't warn of a DAC's full volume: %q", tt.Texts())
	}
}

// TestOutputChoicesOnPhone lists a phone's own output as the system's
// default alone, and a USB DAC after it.
func TestOutputChoicesOnPhone(t *testing.T) {
	devices := []app.OutputDevice{{ID: output.PhoneDevice, Name: "This device", Default: true}, {ID: "usb:FiiO KA3", Name: "FiiO KA3"}}
	var got []string
	for _, c := range outputChoices(devices, true, settings.OutputDevice{}) {
		got = append(got, c.title())
	}
	if want := []string{"System default · This device", "FiiO KA3"}; !slices.Equal(got, want) {
		t.Errorf("choices %q, want %q", got, want)
	}
}

// TestMiniPlayerOnPhone shows the mini player's button beside the volume on
// a computer, and none on a phone, whose one window fills the screen.
func TestMiniPlayerOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 820)
		show(s, tt, "/")
		if _, ok := tt.Find(locales.PlayerMiniPlayer()); ok == phone {
			t.Errorf("on a phone %v, the mini player's button shows %v", phone, ok)
		}
	}
}

// TestYTDLPOnPhone offers no yt-dlp on a phone, which can't run it (#887):
// no word of it on Home, and in Settings › Playback no tools, no 5.1
// surround and no audio as the account, which take it. A computer shows
// them all.
func TestYTDLPOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
		show(s, tt, "/")
		if got := tt.HasText(locales.ToolsNeedTitle()); got == phone {
			t.Errorf("on a phone %v, Home asks for yt-dlp %v", phone, got)
		}
		show(s, tt, "/settings/playback")
		for _, text := range []string{locales.ToolSettingsNotFound(), locales.SurroundTitle(), audioAsAccountTitle()} {
			if got := tt.HasText(text); got == phone {
				t.Errorf("on a phone %v, Settings › Playback shows %q %v", phone, text, got)
			}
		}
	}
}
