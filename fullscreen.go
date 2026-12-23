package main

// Full screen (#605): the main window fills its display, without its title
// bar on Windows and Linux. View's command "Full screen, or leave it" puts it
// there and takes it out, by its key, F11 on Windows and Linux and
// Control-Command-F on macOS, where F11 shows the desktop, by the palette,
// and on macOS by the View menu's item, which has no key of its own, so that
// a key changed in Settings › Shortcuts applies. Nothing of a window in full
// screen shows the way out on Windows and Linux, so Escape leaves there too,
// unless a dialog, a menu or the bar of the tracks selected takes it first.
// The full-screen player (fullplayer.go) follows: it closes as the window
// leaves full screen, however it does.

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// screenWindow is what full screen asks of the main window: *mygo.Window
// has it, and tests fake it.
type screenWindow interface {
	IsFullScreen() bool
	SetFullScreen(bool)
}

// fullScreen is what the shell knows of its window's full screen.
type fullScreen struct {
	// on is set while the window is in full screen, as its events told.
	on bool
	// win is the window, the shell's own when nil: tests set a fake.
	win screenWindow
	// item is macOS's View › Enter Full Screen, which names what it does.
	item *mygo.MenuItem
}

// fullScreenKeys are the keys of Full screen, or leave it: F11, but
// Control-Command-F on macOS, where F11 shows the desktop, and on an iPad.
var fullScreenKeys = fullScreenKeysOn(runtime.GOOS)

// fullScreenKeysOn are fullScreenKeys on goos.
func fullScreenKeysOn(goos string) string {
	if macKeys(goos) {
		return "Ctrl+Mod+F"
	}
	return "F11"
}

// escapeLeaves tells whether Escape leaves full screen on goos: on Windows
// and Linux, whose full screen takes the title bar and its buttons away.
// macOS shows its own way out, on the menu bar the pointer brings down.
func escapeLeaves(goos string) bool { return goos == "windows" || goos == "linux" }

// screenWindow is the main window, as full screen asks of it, or nil
// without one.
func (s *shell) screenWindow() screenWindow {
	switch {
	case s.screen.win != nil:
		return s.screen.win
	case s.win != nil:
		return s.win
	}
	return nil
}

// toggleFullScreen puts the window in full screen, or takes it out, once
// the frame is built.
func (s *shell) toggleFullScreen() {
	if w := s.screenWindow(); w != nil {
		s.update(func() { w.SetFullScreen(!w.IsFullScreen()) })
	}
}

// setFullScreen puts the window in full screen, or takes it out, once the
// frame is built.
func (s *shell) setFullScreen(on bool) {
	if w := s.screenWindow(); w != nil {
		s.update(func() { w.SetFullScreen(on) })
	}
}

// followFullScreen keeps up with the window's full screen, from its
// events, until it closes, as it starts in full screen when the last run
// quit in it (WindowOptions.StateKey). Closed, it lets the display sleep
// again; the full-screen player it showed still keeps the window's state
// out of full screen (windowstates.go).
func (s *shell) followFullScreen() (stop func()) {
	s.screen.on = s.win.IsFullScreen()
	s.update(func() { s.screenSig().Set(s.screen.on) })
	enter := s.win.OnEnterFullScreen(func() { s.update(func() { s.fullScreenChanged(true) }) })
	leave := s.win.OnLeaveFullScreen(func() { s.update(func() { s.fullScreenChanged(false) }) })
	return func() {
		enter()
		leave()
		s.letSleep()
	}
}

// fullScreenChanged takes in that the window went into full screen, or
// left it: View › Enter Full Screen names what it does now, and the
// full-screen player closes as the window leaves. A leave the shell asked
// for, as the player closed, closes no player opened since.
func (s *shell) fullScreenChanged(on bool) {
	was := s.screen.on
	s.screen.on = on
	s.screenSig().Set(on)
	if s.screen.item != nil {
		s.screen.item.SetLabel(fullScreenLabel(on))
	}
	if !on && was {
		s.fullPlayerLeft()
	}
}

// fullScreenLabel is the label of View › Enter Full Screen, as the window
// is in full screen or not.
func fullScreenLabel(on bool) string {
	if on {
		return locales.MenuExitFullScreen()
	}
	return locales.MenuEnterFullScreen()
}

// fullScreenItems are the items of macOS's View menu of full screen: Enter
// Full Screen, which runs Full screen, or leave it, and Full-Screen
// Player. They have no keys of their own, so that the keys reach the
// window, where the user may change them.
func (s *shell) fullScreenItems() []*mygo.MenuItem {
	s.screen.item = &mygo.MenuItem{Label: fullScreenLabel(s.screen.on), Click: func(*mygo.MenuItem, *mygo.Window) { s.update(s.toggleFullScreen) }}
	player := &mygo.MenuItem{Label: locales.MenuFullPlayer(), Click: func(*mygo.MenuItem, *mygo.Window) { s.update(s.toggleFullPlayer) }}
	return []*mygo.MenuItem{s.screen.item, player}
}

// fullScreenCommands are Full screen, or leave it, and the full-screen
// player's, of View: Ctrl+Shift+F, or Shift-Command-F on macOS.
func (s *shell) fullScreenCommands() []command {
	return []command{
		{"view.fullScreen", locales.CmdViewFullScreen(), fullScreenKeys, locales.CmdGroupView(), s.toggleFullScreen},
		{"view.fullPlayer", locales.CmdViewFullPlayer(), "Mod+Shift+F", locales.CmdGroupView(), s.toggleFullPlayer},
	}
}

// fullScreenEscape has Escape close the full-screen player, or, where it
// shows, leave full screen on Windows and Linux. It runs after the bar of
// the tracks selected, whose Escape lets them go first; a dialog or a menu
// takes it before any.
func (s *shell) fullScreenEscape() {
	s.keepFullPlayer()
	ui.Show(s.fullSig().Get, func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			s.closeFullPlayer()
		})
	}, func() {
		ui.Show(func() bool { return s.screenSig().Get() && escapeLeaves(runtime.GOOS) }, func() {
			ui.Shortcut(0, ui.KeyEscape, func() {
				s.setFullScreen(false)
			})
		})
	})
}
