package main

import (
	"slices"
	"testing"
)

// TestWaylandSession tells a Wayland desktop apart from X11 and XWayland.
func TestWaylandSession(t *testing.T) {
	for _, tc := range []struct {
		name string
		goos string
		env  map[string]string
		want bool
	}{
		{"wayland by type", "linux", map[string]string{"XDG_SESSION_TYPE": "wayland"}, true},
		{"wayland by display", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, true},
		{"xwayland", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "GDK_BACKEND": "x11"}, false},
		{"x11", "linux", map[string]string{"XDG_SESSION_TYPE": "x11"}, false},
		{"bare", "linux", nil, false},
		{"windows", "windows", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, false},
		{"macos", "darwin", map[string]string{"XDG_SESSION_TYPE": "wayland"}, false},
	} {
		if got := waylandSession(tc.goos, func(k string) string { return tc.env[k] }); got != tc.want {
			t.Errorf("%s: waylandSession = %v, not %v", tc.name, got, tc.want)
		}
	}
}

// TestKeepOnTopHiddenOnWayland leaves out the command and the row where
// the desktop can't keep a window on top.
func TestKeepOnTopHiddenOnWayland(t *testing.T) {
	s := newTestShell(t)
	has := func() bool {
		return slices.ContainsFunc(s.commands(), func(c command) bool { return c.id == "view.keepOnTop" })
	}
	if !has() {
		t.Fatal("no Keep on top command where it works")
	}
	was := canKeepOnTop
	defer func() { canKeepOnTop = was }()
	canKeepOnTop = func() bool { return false }
	if has() {
		t.Error("Keep on top command on Wayland")
	}
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	if tt.HasText(keepOnTopTitle()) {
		t.Errorf("Keep on top row on Wayland: %q", tt.Texts())
	}
}

// TestMiniKeysPerSystem leaves Cmd+M to macOS's Minimize.
func TestMiniKeysPerSystem(t *testing.T) {
	for goos, want := range map[string]string{"windows": "Mod+M", "linux": "Mod+M", "ios": "Mod+M", "android": "Mod+M", "darwin": "Mod+Shift+M"} {
		if got := miniKeysOn(goos); got != want {
			t.Errorf("on %s the mini player's keys are %q, not %q", goos, got, want)
		}
	}
}

// TestMetaKeyLabel names the Windows key as each system does.
func TestMetaKeyLabel(t *testing.T) {
	for goos, want := range map[string]string{"windows": "Win+K", "linux": "Super+K", "android": "Meta+K"} {
		if got := shortcutLabelOn(goos, "Meta+K"); got != want {
			t.Errorf("on %s, Meta+K reads %q, not %q", goos, got, want)
		}
	}
}

// TestPhoneWindowCommands drops the sidebar command from a phone's window
// and names the library tab for the device.
func TestPhoneWindowCommands(t *testing.T) {
	s := newTestShell(t)
	find := func(id string) (command, bool) {
		i := slices.IndexFunc(s.commands(), func(c command) bool { return c.id == id })
		if i < 0 {
			return command{}, false
		}
		return s.commands()[i], true
	}
	if _, ok := find("view.sidebar"); !ok {
		t.Fatal("no sidebar command on a computer")
	}
	if c, _ := find("go.computer"); c.title != "On this computer" {
		t.Errorf("computer's tab command is %q", c.title)
	}
	defer func(was bool, on bool) { onPhone, s.phone.on = was, on }(onPhone, s.phone.on)
	onPhone, s.phone.on = true, true
	if _, ok := find("view.sidebar"); ok {
		t.Error("sidebar command in a phone's window")
	}
	if c, _ := find("go.computer"); c.title != "On this device" {
		t.Errorf("phone's tab command is %q", c.title)
	}
}
