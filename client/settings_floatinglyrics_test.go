package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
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
		tt.ClickAt(pt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2))
		drain(s)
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
	s.setPref(func(st *settings.Settings) { st.FloatingLyricsColor = "#ff8800" })
	s.save()
	show(s, tt, "/settings/desktop")
	if _, ok := tt.AccessNamed("Your colour"); !ok {
		t.Errorf("a colour of the listener's has no well: %q", tt.Texts())
	}
	show(s, tt, settingsPath("", "click through"))
	if !tt.HasText(label) {
		t.Errorf("searching \"click through\" doesn't find the row: %q", tt.Texts())
	}
}

// TestNoLayerShell tells GNOME's Wayland session, whose compositor has no
// layer shell, from the sessions where the strip floats: other Wayland
// desktops, X11 and the other systems.
func TestNoLayerShell(t *testing.T) {
	env := func(session, display, desktop string) func(string) string {
		return func(k string) string {
			return map[string]string{"XDG_SESSION_TYPE": session, "WAYLAND_DISPLAY": display, "XDG_CURRENT_DESKTOP": desktop}[k]
		}
	}
	for _, c := range []struct {
		name string
		goos string
		env  func(string) string
		want bool
	}{
		{"GNOME on Wayland", "linux", env("wayland", "wayland-0", "GNOME"), true},
		{"Ubuntu's GNOME", "linux", env("wayland", "", "ubuntu:GNOME"), true},
		{"a display alone", "linux", env("", "wayland-0", "gnome"), true},
		{"GNOME on X11", "linux", env("x11", "", "GNOME"), false},
		{"KDE on Wayland", "linux", env("wayland", "wayland-0", "KDE"), false},
		{"Sway", "linux", env("wayland", "wayland-1", "sway"), false},
		{"COSMIC", "linux", env("wayland", "wayland-1", "COSMIC"), false},
		{"no desktop", "linux", env("wayland", "wayland-0", ""), false},
		{"Windows", "windows", env("wayland", "wayland-0", "GNOME"), false},
		{"macOS", "darwin", env("", "", "GNOME"), false},
	} {
		if got := noLayerShell(c.goos, c.env); got != c.want {
			t.Errorf("%s: noLayerShell = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestFloatingLyricsAbout words the switch's description for GNOME under
// Wayland, and keeps the usual text elsewhere.
func TestFloatingLyricsAbout(t *testing.T) {
	gnome := func(k string) string {
		return map[string]string{"XDG_SESSION_TYPE": "wayland", "XDG_CURRENT_DESKTOP": "GNOME"}[k]
	}
	if got := floatingLyricsAbout("linux", gnome); !strings.Contains(got, "layer shell") {
		t.Errorf("on GNOME under Wayland the description is %q, which doesn't say other windows can cover the strip", got)
	}
	if got := floatingLyricsAbout("linux", func(string) string { return "" }); strings.Contains(got, "layer shell") {
		t.Errorf("elsewhere the description is %q, which names the layer shell", got)
	}
	if got := floatingLyricsAbout("darwin", func(string) string { return "" }); !strings.Contains(got, "menu bar") || strings.Contains(got, "tray") {
		t.Errorf("on macOS the description is %q, which doesn't say menu bar", got)
	}
}

// TestDiscordAbout adds the Flatpak's limit to the Discord switch's
// description there alone.
func TestDiscordAbout(t *testing.T) {
	if got := discordAbout(true); !strings.Contains(got, "Flatpak") {
		t.Errorf("in the Flatpak the description is %q, which doesn't name it", got)
	}
	if got := discordAbout(false); strings.Contains(got, "Flatpak") {
		t.Errorf("outside the Flatpak the description is %q, which names it", got)
	}
}
