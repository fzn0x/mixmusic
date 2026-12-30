package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/portal"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Inside a Flatpak's sandbox, the autostart entry MyGo writes lands in the
// sandbox's own config folder, which the desktop never reads, and a
// desktop that watches the apps running without a window, as GNOME does,
// may stop MixMusic once it is closed to the tray: the desktop's
// Background portal decides both (#79). Every request of it writes or
// removes the autostart entry, so each one carries the Start at login
// choice.

var (
	// inFlatpak tells whether MixMusic runs in a Flatpak, whose sandbox
	// has /.flatpak-info at its root.
	inFlatpak = sync.OnceValue(func() bool {
		_, err := os.Stat("/.flatpak-info")
		return err == nil
	})
	// askBackground asks the Background portal to let MixMusic run in the
	// background, and to start it at login or not.
	askBackground = func(autostart bool) (portal.Answer, error) {
		ctx, cancel := context.WithTimeout(context.Background(), backgroundWait)
		defer cancel()
		// The desktop shows the reason as it asks the user.
		reason := locales.DesktopSettingsBackgroundReason()
		if autostart {
			reason = locales.DesktopSettingsAutostartReason()
		}
		return portal.RequestBackground(ctx, portal.Background{Reason: reason, Autostart: autostart, Commandline: loginCommand})
	}
	// setOpenAtLogin and openAtLogin are MyGo's, which in a Flatpak keep
	// the choice in the sandbox's autostart entry.
	setOpenAtLogin = func(open bool) error { return mygo.App.SetOpenAtLogin(open) }
	openAtLogin    = func() bool { return mygo.App.OpenAtLogin() }
	// background asks the portal one request at a time, so that each
	// carries the Start at login choice of the one before.
	background sync.Mutex
)

// backgroundWait is how long a request of the Background portal waits for
// the desktop, which may ask the user.
const backgroundWait = 2 * time.Minute

// loginCommand starts MixMusic at login, in the tray: the Flatpak's command,
// which the portal runs in its sandbox, with the argument of MyGo's own
// autostart entries, which mygo.App.WasOpenedAtLogin tells of.
var loginCommand = []string{"mixmusic", "--mygo-opened-at-login"}

// setLogin makes MixMusic start when the user logs in, or not: in a
// Flatpak, through the Background portal, and then in MyGo's entry, which
// OpenAtLogin reads back. When the desktop refuses, the entry stays as it
// was.
func setLogin(open bool) error {
	if !inFlatpak() {
		return setOpenAtLogin(open)
	}
	background.Lock()
	defer background.Unlock()
	answer, err := askBackground(open)
	switch {
	case errors.Is(err, portal.ErrNoBackground):
		if open {
			return worded("this desktop has no Background portal, which starts MixMusic at login from its Flatpak: add MixMusic to the apps your desktop starts at login instead",
				locales.DesktopSettingsNoBackgroundPortal(), nil)
		}
		// Nothing the portal wrote to remove.
	case err != nil:
		return wordedLater("asking the desktop to start MixMusic at login: "+err.Error(),
			func() string { return locales.DesktopSettingsAutostartAskFailed(ErrorText(err)) }, err)
	case answer.Autostart != open && open:
		return worded("the desktop didn't let MixMusic start at login: allow it to run in the background in your system's settings for apps, then turn this on again",
			locales.DesktopSettingsAutostartRefused(), nil)
	case answer.Autostart != open:
		return worded("the desktop still starts MixMusic at login", locales.DesktopSettingsAutostartStays(), nil)
	}
	return setOpenAtLogin(open)
}

// errBackgroundDenied is what keepInBackground returns when the desktop
// answered that MixMusic may not run in the background.
var errBackgroundDenied = errors.New("the desktop doesn't let MixMusic run in the background: closing its window may stop it")

// keepInBackground asks the desktop to let MixMusic play on in the tray,
// with no window, in a Flatpak. It waits for the answer.
func keepInBackground() error {
	background.Lock()
	defer background.Unlock()
	return keepInBackgroundLocked()
}

// keepInBackgroundLocked is keepInBackground, with background held.
func keepInBackgroundLocked() error {
	if !inFlatpak() {
		return nil
	}
	answer, err := askBackground(openAtLogin())
	switch {
	case errors.Is(err, portal.ErrNoBackground):
		return nil // nothing stops apps without a window there
	case err != nil:
		return fmt.Errorf("asking the desktop to let MixMusic run in the background: %w", err)
	case !answer.Background:
		return errBackgroundDenied
	}
	return nil
}

// tellDesktop has the windows tell n, through the player, once it's
// there.
var tellDesktop = func(a *App, n player.Notice) {
	if p := a.goPlayer.Load(); p != nil {
		p.Tell(n)
	}
}

// backgroundAsks is what became of asking the desktop to let MixMusic
// run in the background (#1294).
type backgroundAsks struct {
	// gen counts the changes of Close to the tray: the answer to a request
	// that a newer change of the setting superseded leaves it as it is.
	gen atomic.Uint64
	// refused is set while the desktop's last answer was no. Closing the
	// window quits then, whatever the setting says: one that couldn't be
	// saved off stays on in settings.json.
	refused atomic.Bool
}

// runInBackground asks, beside the main thread, to let MixMusic play on in
// the tray, where close to the tray is on. A desktop that refuses is told
// to the listener, closing the window quits until it allows it, and the
// setting goes back off: a window closed to the tray would stop the music
// (#1294). A refusal that comes once the user
// turned the setting off, or off and on again, changes nothing: the
// request of the newer choice answers it.
func (a *App) runInBackground() {
	gen := a.backgroundAsks.gen.Add(1)
	go func() {
		// The answer is taken before the next request asks, so that
		// answers are taken in the order asked.
		background.Lock()
		defer background.Unlock()
		err := keepInBackgroundLocked()
		denied := errors.Is(err, errBackgroundDenied)
		if err == nil || denied {
			// The desktop's last answer holds, whichever choice asked.
			a.backgroundAsks.refused.Store(denied)
		}
		if err == nil {
			return
		}
		log.Printf("mixmusic: %v", err)
		if !denied {
			return
		}
		if a.backgroundAsks.gen.Load() != gen {
			log.Printf("mixmusic: Close to the tray changed since it asked: the refusal is left to the newer request")
			return
		}
		a.backgroundDenied()
	}()
}

// backgroundDenied turns Close to the tray off, says why, and shows the
// main window where it hid in the tray. Where the settings can't be saved,
// the setting stays on in settings.json, and the notice says so: closing the
// window quits all the same (refused).
func (a *App) backgroundDenied() {
	message := locales.DesktopSettingsBackgroundDenied()
	_, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.CloseToTray = false })
	if err == nil {
		err = a.settings.SaveWaiting()
	}
	if err != nil {
		log.Printf("mixmusic: turning close to the tray off: %v", err)
		message = locales.DesktopSettingsBackgroundDeniedUnsaved(ErrorText(err))
	}
	tellDesktop(a, player.Notice{Message: message, Error: true})
	a.showRefused()
}

// showRefused shows the main window hidden in the tray, as by a start at
// login or a close, once the desktop refused to let MixMusic run in the
// background: the desktop may stop an app with no window then, and the
// notice shows in the window. A window shown stays as it is, and a closed
// one closed. It runs on the main thread, where MyGo still runs and
// MixMusic doesn't quit.
func (a *App) showRefused() {
	mainLater(func() {
		if a.quitting.Load() {
			return
		}
		a.mu.Lock()
		win := a.main
		a.mu.Unlock()
		if win == nil || win.IsVisible() && !a.trayHide.pending() {
			return
		}
		a.showMain()
	})
}

// mainLater runs fn on the main thread, once MyGo is ready: WhenReady
// posts it there, and drops it once the loop stopped. Tests count what it
// gets.
var mainLater = func(fn func()) { mygo.App.WhenReady(fn) }
