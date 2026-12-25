package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// turnedOn tells whether screen readers read the toggle name of tt's window
// as on: false for one that is off, and for no toggle at all.
func turnedOn(tt *ui.Tester, name string) bool {
	a, ok := tt.AccessByRole(ui.RoleToggleButton, name)
	return ok && a.Checked
}

// toggledOn counts the toggles of tt's page that read as on.
func toggledOn(tt *ui.Tester) int {
	n := 0
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleToggleButton && a.Checked {
			n++
		}
	}
	return n
}

// buttonNamed is the button name of tt's window, a toggle or a plain one.
func buttonNamed(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	if a, ok := tt.AccessByRole(ui.RoleToggleButton, name); ok {
		return a, true
	}
	return tt.AccessByRole(ui.RoleButton, name)
}

// TestTogglesReadOnOrOff presses the player bar's toggles twice: each reads
// as on or off, under the same name (#1597). Before, each read as a plain
// button both ways.
func TestTogglesReadOnOrOff(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/library")
	for _, name := range []string{locales.PlayerShuffle(), locales.PlayerQueue(), s.lyricsTitle(), locales.PlayerLike()} {
		if _, ok := tt.AccessByRole(ui.RoleToggleButton, name); !ok {
			t.Errorf("%s doesn't read as a toggle", name)
			continue
		}
		// The queue shows from the start.
		for range 2 {
			was := turnedOn(tt, name)
			click(t, s, tt, name)
			until(t, s, tt, fmt.Sprintf("%s to read as on: %v", name, !was), func() bool { return turnedOn(tt, name) != was })
		}
	}
	// Repeat tells its mode in its name too.
	for _, want := range []struct {
		name string
		on   bool
	}{{locales.PlayerRepeatOff(), false}, {locales.PlayerRepeatAll(), true}, {locales.PlayerRepeatOne(), true}} {
		until(t, s, tt, want.name, func() bool { _, ok := tt.AccessByRole(ui.RoleToggleButton, want.name); return ok })
		if got := turnedOn(tt, want.name); got != want.on {
			t.Errorf("%s reads as on: %v", want.name, got)
		}
		click(t, s, tt, want.name)
	}
	// What opens a menu, or does something once, is a button still.
	for _, name := range []string{locales.PlayerNext(), locales.PlayerPrevious(), locales.VolumeMute()} {
		if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("%s is no plain button", name)
		}
	}
}

// TestToggleTakesEnter presses a toggle with the focus by Enter, as a TV
// remote's OK does: MyGo gives a toggle's Enter to the window's shortcuts
// first.
func TestToggleTakesEnter(t *testing.T) {
	asTV(t)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/")
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
		was := s.p.State().Shuffle
		if err := tt.Focus(locales.PlayerShuffle()); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, key)
		s.settle(t, func(st player.State) bool { return st.Shuffle != was })
	}
}

// TestToggleKeepsEnterFromACommand: a toggle that Tab reached takes Enter, as
// a button does, where the user gave plain Enter to a command.
func TestToggleKeepsEnterFromACommand(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.Shortcuts = map[string]string{"player.toggle": "Enter"} })
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/library")
	tabTo(t, tt, locales.PlayerShuffle(), "")
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { return st.Shuffle })
	if !s.p.State().Playing {
		t.Error("Enter on shuffle paused the music")
	}
}

// TestTogglesHaveADotWhileOn looks at the shuffle button of each layout: on,
// it has the accent at its foot, where off it has the bar's ground.
func TestTogglesHaveADotWhileOn(t *testing.T) {
	for _, layout := range settings.Layouts {
		s, tt := themed(t, "mix", layout)
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		tt.Frame()
		dotted := func() bool {
			t.Helper()
			r, ok := tt.Find(locales.PlayerShuffle())
			if !ok {
				t.Fatalf("%s: no shuffle button", layout)
			}
			at := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H-3))
			a := nrgba(s.lk.accentRaw)
			near := func(x, y uint8) bool { return max(x, y)-min(x, y) < 40 }
			return near(at.R, a.R) && near(at.G, a.G) && near(at.B, a.B)
		}
		if dotted() {
			t.Errorf("%s: off, the button has a dot", layout)
		}
		click(t, s, tt, locales.PlayerShuffle())
		s.settle(t, func(st player.State) bool { return st.Shuffle })
		tt.MoveTo(pt(1, 1))
		settle(tt)
		if !dotted() {
			t.Errorf("%s: on, the button has no dot", layout)
		}
	}
}
