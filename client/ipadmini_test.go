package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// asDevice has the tests run as on goos, a phone or tablet whose screen is
// w by h, until they end.
func asDevice(t *testing.T, goos string, w, h int) {
	t.Helper()
	wasOS, wasPhone, wasScreen := deviceOS, onPhone, screenSize
	deviceOS, onPhone = goos, true
	screenSize = func() (int, int, bool) { return w, h, true }
	t.Cleanup(func() { deviceOS, onPhone, screenSize = wasOS, wasPhone, wasScreen })
}

// TestIPadMiniPlayer shows an iPad the mini player's button and command
// (#913), which open it in a window of the system's own; an iPhone and an
// Android tablet show neither, as their one window fills the screen.
func TestIPadMiniPlayer(t *testing.T) {
	for _, d := range []struct {
		name string
		goos string
		w, h int
		mini bool
	}{
		{"an iPad", "ios", 820, 1180, true},
		{"an iPad mini, turned", "ios", 1133, 744, true},
		{"an iPhone", "ios", 430, 932, false},
		{"an Android tablet", "android", 800, 1280, false},
	} {
		t.Run(d.name, func(t *testing.T) {
			asDevice(t, d.goos, d.w, d.h)
			want := d.mini
			if got := miniScene(); got != want {
				t.Fatalf("miniScene() = %v", got)
			}
			s := newTestShell(t)
			if got := s.miniWindow().OwnScene; got != want {
				t.Errorf("the mini player's window is of its own scene: %v", got)
			}
			has := false
			for _, cmd := range s.commands() {
				has = has || cmd.id == "view.mini"
			}
			if has != want {
				t.Errorf("the palette has the mini player's command: %v", has)
			}
			// A wide window, which shows the player bar of the computer's
			// layout, as an iPad turned does.
			tt := testerOf(t, s, 1280, 800)
			show(s, tt, "/")
			if _, ok := tt.Find(locales.PlayerMiniPlayer()); ok != want {
				t.Errorf("the player bar has the mini player's button: %v", ok)
			}
		})
	}
}

// TestComputerMiniPlayer keeps a computer's mini player, a window over the
// others, of no scene of its own.
func TestComputerMiniPlayer(t *testing.T) {
	if onPhone {
		t.Skip("the tests run as a phone")
	}
	if !hasMini() || miniScene() || newTestShell(t).miniWindow().OwnScene {
		t.Errorf("a computer: hasMini %v, miniScene %v", hasMini(), miniScene())
	}
}

// TestIPadMultipleWindows keeps ios.multipleWindows on in mygo.config.ts:
// without it, OwnScene opens the mini player over MixMusic's window, as
// on a phone, rather than beside it (#913).
func TestIPadMultipleWindows(t *testing.T) {
	config, err := os.ReadFile("../mygo.config.ts")
	if err != nil {
		t.Fatal(err)
	}
	ios := regexp.MustCompile(`(?s)\bios: \{.*`).Find(config)
	if !regexp.MustCompile(`(?m)^\s*multipleWindows: true,`).Match(ios) {
		t.Error("mygo.config.ts's ios has no multipleWindows: true")
	}
}
