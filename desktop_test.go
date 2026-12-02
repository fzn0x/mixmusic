package main

import (
	"runtime"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
)

// TestMediaKeysRow shows the switch of the media keys in Settings › On
// the desktop, where a search for it finds it, on Windows and Linux. On
// macOS, where the media keys reach MixMusic through Now Playing, switch or
// not, it doesn't show.
func TestMediaKeysRow(t *testing.T) {
	const label = "Media keys"
	want := app.MediaKeysAsShortcuts(runtime.GOOS)
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	if got := tt.HasText(label); got != want {
		t.Errorf("on %s, the switch shows: %v, want %v: %q", runtime.GOOS, got, want, tt.Texts())
	}
	show(s, tt, settingsPath("", "media keys"))
	if got := tt.HasText(label); got != want {
		t.Errorf("on %s, a search finds the switch: %v, want %v: %q", runtime.GOOS, got, want, tt.Texts())
	}
}
