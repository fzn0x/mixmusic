package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestPauseAtZeroRow turns Pause at volume 0 on in Settings › Playback ›
// Volume, where a computer shows it, and a phone, whose own buttons set
// the volume, doesn't.
func TestPauseAtZeroRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3000)
	show(s, tt, "/settings/playback")
	if s.svc.Preferences.Get().PauseAtZero {
		t.Fatal("it is on at first")
	}
	toggle(t, s, tt, locales.VolumePauseAtZero(), locales.VolumePauseAtZeroDescription())
	until(t, s, tt, "Pause at volume 0 on", func() bool { return s.svc.Preferences.Get().PauseAtZero })

	asDevice(t, "android", 393, 873)
	s = newTestShell(t)
	tt = testerOf(t, s, 393, 3000)
	show(s, tt, "/settings/playback")
	if tt.HasText(locales.VolumePauseAtZero()) {
		t.Error("a phone shows Pause at volume 0")
	}
}
