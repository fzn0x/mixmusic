package app

import (
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/portal"
)

// Tray icons reach the panel through the StatusNotifierWatcher, which the
// shell owns on KDE and most desktops. MyGo's tray on Linux fails only
// where libayatana-appindicator is missing: on a desktop with the library
// and no watcher, as GNOME without its AppIndicator extension, it succeeds
// and shows no icon. A window closed to such a tray would leave MixMusic
// running with no way back (#1294), so the app asks the session bus,
// where the tray belongs, whether anything shows the icon.
//
// The bus is asked beside the main thread, one ask at a time: a bus that
// hangs may take the call's whole timeout to answer, and the windows
// would stop for that long.

// statusNotifierWatcher is the bus name of the program that shows tray
// icons.
const statusNotifierWatcher = "org.kde.StatusNotifierWatcher"

// trayHostAsk asks the session bus whether a watcher is there.
var trayHostAsk = func() (bool, error) { return portal.NameHasOwner(statusNotifierWatcher) }

// trayHostWait is how long an answer holds for the settings page, which
// reads it every frame: the watcher comes and goes with the shell, so an
// answer is never kept for long.
const trayHostWait = 3 * time.Second

// trayHostNowWait is how long closing the window, or a start at login,
// waits for the bus. It answers within a moment; one that hangs leaves the
// answer it gave before.
var trayHostNowWait = time.Second

// trayHostCache keeps the bus's last answer, and the ask in flight.
var trayHostCache struct {
	sync.Mutex
	// at is when answer came, zero before the first.
	at     time.Time
	answer bool
	// asking is closed once the ask in flight ends, nil with none.
	asking chan struct{}
	// changed redraws the settings page that read the answer last, when
	// an answer differs from the one it read.
	changed func()
}

// hostShowsTray tells whether something shows the tray icon on goos. Only
// Linux has a tray without a host to show it. Where the bus can't be
// asked, the icon is taken as shown, as before.
func hostShowsTray(goos string, ask func() (bool, error)) bool {
	if goos != "linux" {
		return true
	}
	owned, err := ask()
	return err != nil || owned
}

// trayHostKept is the answer kept, the icon taken as shown before the
// first. Called with trayHostCache held.
func trayHostKept() bool { return trayHostCache.answer || trayHostCache.at.IsZero() }

// askTrayHost asks the bus in a goroutine, unless an ask is in flight
// already, and returns what closes once the ask ends. Called with
// trayHostCache held.
func askTrayHost(goos string) <-chan struct{} {
	c := &trayHostCache
	if c.asking != nil {
		return c.asking
	}
	done := make(chan struct{})
	c.asking = done
	ask := trayHostAsk
	go func() {
		answer := hostShowsTray(goos, ask)
		c.Lock()
		changed := answer != trayHostKept()
		c.answer, c.at, c.asking = answer, time.Now(), nil
		redraw := c.changed
		c.Unlock()
		close(done)
		if changed && redraw != nil {
			redraw()
		}
	}()
	return done
}

// TrayHostPresent tells whether the desktop shows tray icons, for the
// settings page: on Linux, when a StatusNotifierWatcher owned its name a
// moment ago. Without it, a tray shows nothing, and closing the window
// quits. It never waits for the bus: an answer older than trayHostWait is
// asked again in the background, and changed runs once the answer it gets
// differs from the one returned.
func TrayHostPresent(changed func()) bool { return trayHostPresent(runtime.GOOS, changed) }

func trayHostPresent(goos string, changed func()) bool {
	if goos != "linux" {
		return true
	}
	c := &trayHostCache
	c.Lock()
	defer c.Unlock()
	c.changed = changed
	if c.at.IsZero() || time.Since(c.at) >= trayHostWait {
		askTrayHost(goos)
	}
	return trayHostKept()
}

// TrayHostNow tells whether the desktop shows tray icons now, asking the
// session bus at once rather than taking the answer TrayHostPresent keeps:
// a window that closes a moment after the watcher went must quit, not hide
// with no icon to bring it back (#1294). It waits trayHostNowWait at most,
// and keeps the answer for TrayHostPresent too.
func TrayHostNow() bool { return trayHostNow(runtime.GOOS) }

func trayHostNow(goos string) bool {
	if goos != "linux" {
		return true
	}
	c := &trayHostCache
	c.Lock()
	done := askTrayHost(goos)
	c.Unlock()
	timer := time.NewTimer(trayHostNowWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		log.Printf("mixmusic: the session bus didn't tell within %v whether the desktop shows the tray icon", trayHostNowWait)
	}
	c.Lock()
	defer c.Unlock()
	return trayHostKept()
}

// onWayland tells whether the session is Wayland's, the way MyGo tells:
// WAYLAND_DISPLAY is set, even for a window on XWayland.
func onWayland(goos string, getenv func(string) string) bool {
	return goos == "linux" && getenv("WAYLAND_DISPLAY") != ""
}

// OnWayland tells whether MixMusic runs in a Wayland session.
func OnWayland() bool { return onWayland(runtime.GOOS, os.Getenv) }
