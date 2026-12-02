package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// TestOutputDeviceOnPhone shows no choice of output device on a phone,
// whose system routes its audio: no button beside the volume, though there
// are two devices, no row in Settings › Playback, and no row a search
// finds. It never asks for the devices.
func TestOutputDeviceOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := outputShell(t, func() []app.OutputDevice {
		return []app.OutputDevice{{ID: "hp", Name: "Headphones"}, {ID: "sp", Name: "Speakers", Default: true}}
	})
	tt := testerOf(t, s, 1280, 3200)
	outputFrames(s, tt)
	if _, ok := tt.Find("Output device: System default"); ok {
		t.Error("a device button on a phone")
	}
	show(s, tt, "/settings/playback")
	outputFrames(s, tt)
	if tt.HasText("Output device") || tt.HasText(outputDescription()) {
		t.Errorf("an output device row on a phone: %q", tt.Texts())
	}
	show(s, tt, settingsPath("", "output device"))
	if tt.HasText("Output device") {
		t.Errorf("a search finds an output device on a phone: %q", tt.Texts())
	}
	if s.loads[outputDevicesKey] != nil {
		t.Error("the window asked for the output devices on a phone")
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
