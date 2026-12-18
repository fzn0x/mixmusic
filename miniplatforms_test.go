package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestMiniWayland tells the sessions whose windows can't stay above others
// from those that can (#1298).
func TestMiniWayland(t *testing.T) {
	for _, d := range []struct {
		name string
		goos string
		env  map[string]string
		want bool
	}{
		{"Wayland by type", "linux", map[string]string{"XDG_SESSION_TYPE": "wayland"}, true},
		{"Wayland by display", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, true},
		{"Wayland with GTK on X11", "linux", map[string]string{"XDG_SESSION_TYPE": "wayland", "GDK_BACKEND": "x11"}, false},
		{"Wayland with GTK on X11 first", "linux", map[string]string{"XDG_SESSION_TYPE": "wayland", "GDK_BACKEND": "x11,wayland", "DISPLAY": ":0"}, false},
		{"Wayland with GTK on X11 first but no X server", "linux", map[string]string{"XDG_SESSION_TYPE": "wayland", "GDK_BACKEND": "x11,wayland"}, true},
		{"Wayland with GTK on Wayland first", "linux", map[string]string{"XDG_SESSION_TYPE": "wayland", "GDK_BACKEND": "wayland,x11"}, true},
		{"X11", "linux", map[string]string{"XDG_SESSION_TYPE": "x11"}, false},
		{"no session", "linux", nil, false},
		{"Windows", "windows", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, false},
		{"macOS", "darwin", map[string]string{"XDG_SESSION_TYPE": "wayland"}, false},
	} {
		t.Run(d.name, func(t *testing.T) {
			if got := miniWayland(d.goos, func(k string) string { return d.env[k] }); got != d.want {
				t.Errorf("miniWayland = %v, want %v", got, d.want)
			}
		})
	}
}

// TestMiniPinWayland leaves the pin out of the mini player where the desktop
// ignores keeping above, and shows it elsewhere.
func TestMiniPinWayland(t *testing.T) {
	for _, can := range []bool{true, false} {
		was := miniCanStayOnTop
		miniCanStayOnTop = func() bool { return can }
		s, tt, _, _, _ := miniVideoShell(t, settings.MiniBar, true, 420, 132)
		tt.Frame()
		if _, ok := tt.Find(locales.KeepOnTopTitle()); ok != can {
			t.Errorf("with the desktop keeping above %v, the pin shows: %v", can, ok)
		}
		_ = s
		miniCanStayOnTop = was
	}
}

// TestMiniRowsOnIPad shows an iPad the mini player's shape and video rows in
// Appearance, where Settings has no On the desktop, and shows a phone and a
// computer none there.
func TestMiniRowsOnIPad(t *testing.T) {
	for _, d := range []struct {
		name string
		goos string
		w, h int
		want bool
	}{
		{"an iPad", "ios", 820, 1180, true},
		{"an iPhone", "ios", 430, 932, false},
		{"an Android tablet", "android", 800, 1280, false},
	} {
		t.Run(d.name, func(t *testing.T) {
			asDevice(t, d.goos, d.w, d.h)
			s := newTestShell(t)
			tt := testerOf(t, s, 1280, 3000)
			show(s, tt, "/settings/appearance")
			for _, title := range []string{locales.DesktopSettingsMiniShapeTitle(), locales.DesktopSettingsMiniVideoTitle()} {
				if got := tt.HasText(title); got != d.want {
					t.Errorf("Appearance shows %q: %v", title, got)
				}
			}
		})
	}
	t.Run("a computer", func(t *testing.T) {
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 3000)
		show(s, tt, "/settings/appearance")
		if tt.HasText(locales.DesktopSettingsMiniShapeTitle()) {
			t.Error("Appearance shows the mini player's shape on a computer")
		}
		show(s, tt, "/settings/desktop")
		if !tt.HasText(locales.DesktopSettingsMiniShapeTitle()) || !tt.HasText(locales.DesktopSettingsMiniVideoTitle()) {
			t.Error("On the desktop lacks the mini player's rows")
		}
	})
}
