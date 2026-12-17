package app

import (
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

// statusNotifierWatcher is the bus name of the program that shows tray
// icons.
const statusNotifierWatcher = "org.kde.StatusNotifierWatcher"

// trayHostAsk asks the session bus whether a watcher is there.
var trayHostAsk = func() (bool, error) { return portal.NameHasOwner(statusNotifierWatcher) }

// trayHostWait is how long an answer holds for the settings page, which
// asks every frame: the watcher comes and goes with the shell, so an
// answer is never kept for long. Closing the window asks at once
// (TrayHostNow).
const trayHostWait = 3 * time.Second

var trayHostCache struct {
	sync.Mutex
	at     time.Time
	answer bool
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

// TrayHostPresent tells whether the desktop shows tray icons now: on
// Linux, when a StatusNotifierWatcher owns its name. Without it, a tray
// shows nothing, and closing the window must quit.
func TrayHostPresent() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	trayHostCache.Lock()
	defer trayHostCache.Unlock()
	if !trayHostCache.at.IsZero() && time.Since(trayHostCache.at) < trayHostWait {
		return trayHostCache.answer
	}
	trayHostCache.answer = hostShowsTray(runtime.GOOS, trayHostAsk)
	trayHostCache.at = time.Now()
	return trayHostCache.answer
}

// TrayHostNow tells whether the desktop shows tray icons now, asking the
// session bus at once rather than taking the answer TrayHostPresent keeps:
// a window that closes a moment after the watcher went must quit, not hide
// with no icon to bring it back (#1294). The answer is kept for
// TrayHostPresent too.
func TrayHostNow() bool { return trayHostNow(runtime.GOOS) }

func trayHostNow(goos string) bool {
	if goos != "linux" {
		return true
	}
	answer := hostShowsTray(goos, trayHostAsk)
	trayHostCache.Lock()
	trayHostCache.answer, trayHostCache.at = answer, time.Now()
	trayHostCache.Unlock()
	return answer
}

// onWayland tells whether the session is Wayland's, the way MyGo tells:
// WAYLAND_DISPLAY is set, even for a window on XWayland.
func onWayland(goos string, getenv func(string) string) bool {
	return goos == "linux" && getenv("WAYLAND_DISPLAY") != ""
}

// OnWayland tells whether MixMusic runs in a Wayland session.
func OnWayland() bool { return onWayland(runtime.GOOS, os.Getenv) }
