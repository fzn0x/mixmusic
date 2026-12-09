package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestFloatingLyricsRows shows the switch of the floating lyrics in
// Settings › On the desktop, below Discord's rows, where a search for
// "click through" finds it; turned on, the rows of their lock, next line,
// text size, opacities and colour, which save what they choose.
func TestFloatingLyricsRows(t *testing.T) {
	const label = "Floating lyrics"
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	var above float32
	for _, text := range []string{"Show what plays on Discord", label, "Keep on top", "Start at login"} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("Settings › Desktop shows %q out of place: %q", text, tt.Texts())
		}
		above = r.Y
	}
	if tt.HasText("Next line") {
		t.Error("off, the rows under the switch show")
	}
	// Each switch is labelled as its row is titled.
	flip := func(label string) {
		t.Helper()
		reveal(tt, label)
		sw, ok := tt.AccessByRole(ui.RoleSwitch, label)
		if !ok {
			t.Fatalf("no switch %q: %q", label, tt.Texts())
		}
		tt.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
		s.drain()
		tt.Frame()
	}
	flip(label)
	if !s.svc.Preferences.Get().FloatingLyrics {
		t.Fatal("the switch didn't turn the floating lyrics on")
	}
	show(s, tt, "/settings/desktop")
	for _, want := range []string{"Lock", "Next line", "Text size", "32 px", "Text opacity", "100%", "Backdrop opacity", "0%", "Colour",
		"Accent colour"} {
		if !tt.HasText(want) {
			t.Errorf("on, Settings › Desktop doesn't show %q: %q", want, tt.Texts())
		}
	}
	flip("Lock")
	flip("Next line")
	if got := s.svc.Preferences.Get(); !got.FloatingLyricsLocked || got.FloatingLyricsNext {
		t.Errorf("the switches left them locked %v, with the next line %v", got.FloatingLyricsLocked, got.FloatingLyricsNext)
	}
	s.set.FloatingLyricsColor = "#ff8800"
	s.save()
	show(s, tt, "/settings/desktop")
	if _, ok := tt.Access("Your colour"); !ok {
		t.Errorf("a colour of the listener's has no well: %q", tt.Texts())
	}
	show(s, tt, settingsPath("", "click through"))
	if !tt.HasText(label) {
		t.Errorf("searching \"click through\" doesn't find the row: %q", tt.Texts())
	}
}
