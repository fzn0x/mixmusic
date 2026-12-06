package app

// The floating lyrics (#607): the lyrics sung, in a see-through strip of
// their own above the other windows, a window of the root package, which
// Options.FloatingLyrics opens. It shows while the setting is on, the main
// window is open, in the tray too, and a track is loaded. It closes with
// the main window, so it alone never keeps MixMusic running. The tray's
// menu and the global shortcuts show and hide it, and lock it, as the
// windows do.

import (
	"log"
	"runtime"
	"sync"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// floatingLyrics is the floating lyrics: their window while it shows.
type floatingLyrics struct {
	once sync.Once
	mu   sync.Mutex
	win  *mygo.Window
	// asked is set while placeFloatingLyrics waits for the main thread.
	asked bool
	// closing is the window the app closes itself, which leaves the
	// setting as it is.
	closing *mygo.Window
}

// followFloatingLyrics shows and hides the floating lyrics as the setting
// and the player change, from the main window's opening. A phone shows
// one window: it does nothing there.
func (a *App) followFloatingLyrics() {
	if a.opts.FloatingLyrics == nil || onPhone {
		return
	}
	a.floating.once.Do(func() {
		if p := a.goPlayer.Load(); p != nil {
			p.Subscribe(func(e player.Event) {
				if e != player.Progress {
					a.placeFloatingLyrics()
				}
			})
		}
		// The settings, from a window or from settings.json (#153).
		a.Watch(a.placeFloatingLyrics)
	})
	a.placeFloatingLyrics()
}

// placeFloatingLyrics has the main thread open or close the floating
// lyrics, as floatingShows says. It runs from any goroutine, the
// player's too, and returns at once.
func (a *App) placeFloatingLyrics() {
	f := &a.floating
	f.mu.Lock()
	asked := f.asked
	f.asked = true
	f.mu.Unlock()
	if !asked {
		mygo.App.WhenReady(a.applyFloatingLyrics)
	}
}

// applyFloatingLyrics opens or closes the floating lyrics, on the main
// thread.
func (a *App) applyFloatingLyrics() {
	f := &a.floating
	f.mu.Lock()
	f.asked = false
	win := f.win
	f.mu.Unlock()
	a.mu.Lock()
	main := a.main != nil
	a.mu.Unlock()
	p := a.goPlayer.Load()
	shows := p != nil && !a.quitting.Load() && floatingShows(a.settings.Get().FloatingLyrics, main, p.State())
	switch {
	case shows && win == nil:
		if win = a.opts.FloatingLyrics(a); win == nil {
			return
		}
		f.mu.Lock()
		f.win = win
		f.mu.Unlock()
		win.OnClosed(func() { a.floatingClosed(win) })
	case !shows && win != nil:
		a.closeFloatingLyrics()
	}
}

// floatingShows reports whether the floating lyrics show: with the
// setting on, while the main window is open, hidden in the tray too, and
// a track is loaded.
func floatingShows(on, main bool, st player.State) bool {
	_, loaded := st.Current()
	return on && main && loaded
}

// closeFloatingLyrics closes the floating lyrics, as the main window
// closes for good, or the setting turns off.
func (a *App) closeFloatingLyrics() {
	f := &a.floating
	f.mu.Lock()
	win := f.win
	f.win = nil
	if win != nil {
		f.closing = win
	}
	f.mu.Unlock()
	if win != nil {
		win.Close()
	}
}

// floatingClosed forgets the window of the floating lyrics, once it
// closed. Closed otherwise than by the app, as by the keys the system
// closes windows with, it turns the floating lyrics off: they would open
// again at the player's next event. As MixMusic quits, they stay on for
// its next start.
func (a *App) floatingClosed(win *mygo.Window) {
	f := &a.floating
	f.mu.Lock()
	asked := f.closing == win
	if asked {
		f.closing = nil
	}
	if f.win == win {
		f.win = nil
	}
	f.mu.Unlock()
	if !asked && !a.quitting.Load() {
		a.changeFloatingLyrics(func(s *settings.Settings) { s.FloatingLyrics = false })
	}
}

// changeFloatingLyrics changes the settings of the floating lyrics with
// fn, from outside the windows: the tray's menu and the global shortcuts.
func (a *App) changeFloatingLyrics(fn func(s *settings.Settings)) {
	if _, err := (&Preferences{a}).Update(fn); err != nil {
		log.Printf("mixmusic: floating lyrics: %v", err)
	}
}

// toggleFloatingLyrics shows the floating lyrics, or hides them.
func (a *App) toggleFloatingLyrics() {
	a.changeFloatingLyrics(func(s *settings.Settings) { s.FloatingLyrics = !s.FloatingLyrics })
}

// toggleFloatingLock locks the floating lyrics, which lets the clicks
// through them, or unlocks them.
func (a *App) toggleFloatingLock() {
	a.changeFloatingLyrics(func(s *settings.Settings) { s.FloatingLyricsLocked = !s.FloatingLyricsLocked })
}

// floatingTrayItems are the tray menu's items of the floating lyrics:
// checks of whether they show and are locked. Linux makes the menu once,
// and again only as the language changes: there they are commands that
// show or hide them, and lock or unlock them, which say no state.
func (a *App) floatingTrayItems() []*mygo.MenuItem {
	if onPhone {
		return nil
	}
	show := func(*mygo.MenuItem, *mygo.Window) { a.toggleFloatingLyrics() }
	lock := func(*mygo.MenuItem, *mygo.Window) { a.toggleFloatingLock() }
	if runtime.GOOS == "linux" {
		return []*mygo.MenuItem{
			{Label: locales.CmdViewFloatingLyrics(), Click: show},
			{Label: locales.CmdViewFloatingLyricsLock(), Click: lock},
		}
	}
	var s settings.Settings
	if a.settings != nil {
		s = a.settings.Get()
	}
	return []*mygo.MenuItem{
		{Label: locales.FloatingLyricsTitle(), Type: mygo.MenuItemCheckbox, Checked: s.FloatingLyrics, Click: show},
		{Label: locales.FloatingLyricsLock(), Type: mygo.MenuItemCheckbox, Checked: s.FloatingLyricsLocked, Click: lock},
	}
}

// MainWindowBounds returns where the main window is on the screen, as
// the floating lyrics first open on its display, and false while it's
// closed. Main thread.
func (s *System) MainWindowBounds() (mygo.Rectangle, bool) {
	s.a.mu.Lock()
	win := s.a.main
	s.a.mu.Unlock()
	if win == nil {
		return mygo.Rectangle{}, false
	}
	return win.Bounds(), true
}
