package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/portal"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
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
	useTrayHost(t)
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

// useTrayHost has the test ask a bus of its own, and forgets its answers
// once it ends.
func useTrayHost(t *testing.T) {
	t.Helper()
	savedAsk, savedWait := trayHostAsk, trayHostNowWait
	t.Cleanup(func() {
		trayHostCache.Lock()
		asking := trayHostCache.asking
		trayHostCache.Unlock()
		if asking != nil {
			<-asking
		}
		trayHostAsk, trayHostNowWait = savedAsk, savedWait
		trayHostCache.Lock()
		trayHostCache.at, trayHostCache.answer, trayHostCache.changed = time.Time{}, false, nil
		trayHostCache.Unlock()
	})
}

// useShowRefused keeps what a refusal leaves the main thread to do, to
// show the main window.
func useShowRefused(t *testing.T) chan func() {
	t.Helper()
	shown := make(chan func(), 4)
	saved := mainLater
	mainLater = func(fn func()) { shown <- fn }
	t.Cleanup(func() { mainLater = saved })
	return shown
}

// hungBus is a session bus that answers owned once let go.
func hungBus(owned bool) (ask func() (bool, error), asked chan struct{}, letGo func()) {
	asked = make(chan struct{}, 8)
	release := make(chan struct{})
	ask = func() (bool, error) {
		asked <- struct{}{}
		<-release
		return owned, nil
	}
	return ask, asked, sync.OnceFunc(func() { close(release) })
}

// The settings page never waits for the bus, which may hang: it reads the
// answer kept, the icon shown before the first, and the ask in the
// background redraws it once the answer changes (#1294).
func TestTrayHostPresentNeverWaits(t *testing.T) {
	useTrayHost(t)
	ask, asked, letGo := hungBus(false)
	t.Cleanup(letGo)
	trayHostAsk = ask
	redrawn := make(chan struct{}, 8)
	redraw := func() { redrawn <- struct{}{} }
	start := time.Now()
	for range 3 {
		if !trayHostPresent("linux", redraw) {
			t.Error("before the bus answered, the page said no tray")
		}
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("the page waited %v for a bus that hangs", took)
	}
	<-asked
	letGo()
	select {
	case <-redrawn:
	case <-time.After(10 * time.Second):
		t.Fatal("the answer that changed redrew nothing")
	}
	if trayHostPresent("linux", redraw) {
		t.Error("the page kept the icon shown once the bus said no host")
	}
	if n := len(asked); n != 0 {
		t.Errorf("the bus was asked %d more times while one ask was in flight or its answer fresh", n)
	}
	if !trayHostPresent("windows", redraw) {
		t.Error("Windows has no tray host to ask, and its icon shows")
	}
}

// Closing the window waits a moment at most for a bus that hangs, and
// takes the answer the bus gave before (#1294).
func TestTrayHostNowWaitsAMoment(t *testing.T) {
	useTrayHost(t)
	trayHostNowWait = 50 * time.Millisecond
	trayHostCache.Lock()
	trayHostCache.answer, trayHostCache.at = false, time.Now().Add(-time.Minute)
	trayHostCache.Unlock()
	ask, _, letGo := hungBus(true)
	t.Cleanup(letGo)
	trayHostAsk = ask
	start := time.Now()
	if trayHostNow("linux") {
		t.Error("a bus that hangs brought back a host it said wasn't there")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("closing the window waited %v for a bus that hangs", took)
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
	a.backgroundAsks.refused.Store(true)
	if a.closeHides() {
		t.Error("closing hid the window while the desktop refused to let MixMusic run in the background")
	}
	a.backgroundAsks.refused.Store(false)
	a.quitting.Store(true)
	if a.closeHides() {
		t.Error("closing hid the window as MixMusic quits")
	}
}

// A refusal whose setting can't be saved off leaves Close to the tray on,
// and says so, with why: closing the window quits all the same (#1294).
func TestRefusalUnsavedSaysSo(t *testing.T) {
	host := true
	saved := trayHost
	trayHost = func() bool { return host }
	t.Cleanup(func() { trayHost = saved })
	told := make(chan player.Notice, 4)
	savedTell := tellDesktop
	tellDesktop = func(_ *App, n player.Notice) { told <- n }
	t.Cleanup(func() { tellDesktop = savedTell })
	shown := useShowRefused(t)
	dir := filepath.Join(t.TempDir(), "data")
	on := settings.Default()
	on.CloseToTray = true
	file, err := store.Open(filepath.Join(dir, "settings.json"), on)
	if err != nil {
		t.Fatal(err)
	}
	// A file where the folder of settings.json was: nothing saves there.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: file, tray: &mygo.Tray{}}
	a.backgroundAsks.refused.Store(true)
	a.backgroundDenied()
	n := <-told
	unsaved := locales.DesktopSettingsBackgroundDeniedUnsaved("")
	if !n.Error || n.Message == unsaved || !strings.HasPrefix(n.Message, unsaved) {
		t.Errorf("told %+v, want %q and why", n, unsaved)
	}
	if !a.settings.Get().CloseToTray {
		t.Error("Close to the tray went off, unsaved")
	}
	if a.closeHides() {
		t.Error("closing hid the window the desktop won't let run in the background")
	}
	if len(shown) != 1 {
		t.Fatal("the main window hidden in the tray stayed hidden")
	}
	// With no main window, which closed, none opens.
	(<-shown)()
}

// A desktop that refuses to let MixMusic run in the background turns
// Close to the tray off and tells the listener in words, in the main
// window, which shows where it hid in the tray.
func TestBackgroundDeniedIsTold(t *testing.T) {
	d := useFakeDesktop(t, true)
	shown := useShowRefused(t)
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
	select {
	case <-shown:
	case <-time.After(10 * time.Second):
		t.Error("the main window hidden in the tray stayed hidden")
	}
}

// A refusal of a request that a newer change of Close to the tray
// superseded, off and on again, leaves the newer choice on and says
// nothing: the newer request answers it (#1294).
func TestSupersededRefusalKeepsTheNewerChoice(t *testing.T) {
	useFakeDesktop(t, true)
	dir := t.TempDir()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Version: "test", ProblemWait: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	asked := make(chan bool, 4)
	answers := make(chan portal.Answer)
	over := make(chan struct{})
	askBackground = func(autostart bool) (portal.Answer, error) {
		asked <- autostart
		select {
		case answer := <-answers:
			return answer, nil
		case <-over:
			return portal.Answer{}, errors.New("the test is over")
		}
	}
	// Before a.Close: a request still waiting gives up.
	t.Cleanup(func() { close(over) })
	shown := useShowRefused(t)
	told := make(chan player.Notice, 4)
	savedTell := tellDesktop
	tellDesktop = func(_ *App, n player.Notice) { told <- n }
	t.Cleanup(func() { tellDesktop = savedTell })
	set := func(on bool) {
		t.Helper()
		if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.CloseToTray = on }); err != nil {
			t.Fatal(err)
		}
	}
	waitAsked := func() {
		t.Helper()
		select {
		case <-asked:
		case <-time.After(10 * time.Second):
			t.Fatal("the portal wasn't asked")
		}
	}
	set(true)
	waitAsked()
	set(false)
	set(true)
	answers <- portal.Answer{} // the first request refused
	// The second request asks once the first one's answer was taken.
	waitAsked()
	if !a.settings.Get().CloseToTray {
		t.Error("an older request's refusal turned the newer choice off")
	}
	if !a.backgroundAsks.refused.Load() {
		t.Error("closing hides the window while the desktop's last answer was no")
	}
	select {
	case n := <-told:
		t.Errorf("an older request's refusal told %+v", n)
	default:
	}
	answers <- portal.Answer{Background: true}
	// The second request's answer is taken once it lets the portal go.
	background.Lock()
	defer background.Unlock()
	if a.backgroundAsks.refused.Load() {
		t.Error("closing still quits once the desktop let MixMusic run in the background")
	}
	if len(shown) != 0 {
		t.Error("an older request's refusal showed the main window")
	}
	if !a.settings.Get().CloseToTray || len(told) != 0 {
		t.Errorf("the newer request let MixMusic run in the background: Close to the tray %v, %d notices", a.settings.Get().CloseToTray, len(told))
	}
}
