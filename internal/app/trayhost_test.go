package app

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/portal"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Only Linux has a tray with no host to show it, and a bus that can't be
// asked leaves the icon taken as shown, as before.
func TestHostShowsTray(t *testing.T) {
	owned := func(v bool, err error) func() (bool, error) {
		return func() (bool, error) { return v, err }
	}
	for _, c := range []struct {
		goos string
		ask  func() (bool, error)
		want bool
	}{
		{"linux", owned(true, nil), true},
		{"linux", owned(false, nil), false},
		{"linux", owned(false, portal.ErrUnsupported), true},
		{"linux", owned(false, errors.New("no bus")), true},
		{"windows", owned(false, nil), true},
		{"darwin", owned(false, nil), true},
	} {
		if got := hostShowsTray(c.goos, c.ask); got != c.want {
			t.Errorf("%s: hostShowsTray = %v, want %v", c.goos, got, c.want)
		}
	}
}

// Closing the window asks the bus at once: a watcher gone a moment ago,
// whose answer the settings page still keeps, has the window quit, and
// the settings page then reads the new answer too (#1294).
func TestTrayHostNowAsksAtOnce(t *testing.T) {
	savedAsk := trayHostAsk
	t.Cleanup(func() {
		trayHostAsk = savedAsk
		trayHostCache.Lock()
		trayHostCache.at = time.Time{}
		trayHostCache.Unlock()
	})
	trayHostCache.Lock()
	trayHostCache.answer, trayHostCache.at = true, time.Now()
	trayHostCache.Unlock()
	trayHostAsk = func() (bool, error) { return false, nil }
	if trayHostNow("linux") {
		t.Error("the host gone a moment ago still shows the icon")
	}
	trayHostCache.Lock()
	kept := trayHostCache.answer
	trayHostCache.Unlock()
	if kept {
		t.Error("the settings page still reads the host there")
	}
	if !trayHostNow("windows") {
		t.Error("Windows has no tray host to ask, and its icon shows")
	}
}

// A Wayland session is one with WAYLAND_DISPLAY set, as MyGo tells.
func TestOnWayland(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if !onWayland("linux", env(map[string]string{"WAYLAND_DISPLAY": "wayland-0"})) {
		t.Error("WAYLAND_DISPLAY set, not Wayland")
	}
	if onWayland("linux", env(nil)) || onWayland("windows", env(map[string]string{"WAYLAND_DISPLAY": "x"})) {
		t.Error("Wayland without WAYLAND_DISPLAY, or off Linux")
	}
}

// The media keys are global shortcuts on X11, Windows; not on Wayland,
// where the desktop gives them to MPRIS, nor on macOS.
func TestMediaKeysOnWayland(t *testing.T) {
	for _, c := range []struct {
		goos    string
		wayland bool
		want    bool
	}{
		{"linux", false, true},
		{"linux", true, false},
		{"windows", false, true},
		{"darwin", false, false},
		{"android", false, false},
	} {
		if got := mediaKeysAsShortcuts(c.goos, c.wayland); got != c.want {
			t.Errorf("%s wayland=%v: %v, want %v", c.goos, c.wayland, got, c.want)
		}
	}
}

// Closing the window hides it only while the desktop shows the tray icon,
// asked as it closes: a host that goes away, or never came, leaves the
// close to quit.
func TestCloseHidesWhereTheTrayShows(t *testing.T) {
	host := true
	saved := trayHost
	trayHost = func() bool { return host }
	t.Cleanup(func() { trayHost = saved })
	a := &App{settings: testSettings(t, func(s *settings.Settings) { s.CloseToTray = true })}
	if a.closeHides() {
		t.Error("closing hid the window with no tray at all")
	}
	a.tray = &mygo.Tray{}
	if !a.closeHides() {
		t.Error("closing didn't hide the window in a tray the desktop shows")
	}
	host = false
	if a.closeHides() {
		t.Error("closing hid the window while no host shows the tray icon")
	}
	host = true
	a.quitting.Store(true)
	if a.closeHides() {
		t.Error("closing hid the window as MixMusic quits")
	}
}

// A desktop that refuses to let MixMusic run in the background turns
// Close to the tray off and tells the listener in words.
func TestBackgroundDeniedIsTold(t *testing.T) {
	d := useFakeDesktop(t, true)
	d.answer = portal.Answer{}
	dir := t.TempDir()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Version: "test", ProblemWait: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	told := make(chan player.Notice, 4)
	savedTell := tellDesktop
	tellDesktop = func(_ *App, n player.Notice) { told <- n }
	t.Cleanup(func() { tellDesktop = savedTell })
	// Turning the setting on asks the portal, and the refusal comes back.
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.CloseToTray = true }); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-told:
		if n.Message != locales.DesktopSettingsBackgroundDenied() || !n.Error {
			t.Errorf("told %+v", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a refused background said nothing")
	}
	if a.settings.Get().CloseToTray {
		t.Error("Close to the tray stayed on after the desktop refused")
	}
}
