package main

// The global shortcuts of Settings › Shortcuts: keys that run a few
// commands whichever window is in front (#80).

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// globalRecording starts recording, before a command's ID, while the user
// records the keys of the command's global shortcut: the window's
// shortcuts wait meanwhile, as while the user records one of theirs.
const globalRecording = "global:"

// globalHint is the first line of the group of global shortcuts on goos.
func globalHint(goos string) string { return globalHintOn(goos, app.OnWayland()) }

// globalHintOn is globalHint, told whether the session is Wayland's: there
// the shortcuts need the desktop's GlobalShortcuts portal, and the media
// keys come through MPRIS instead (#1294).
func globalHintOn(goos string, wayland bool) string {
	switch goos {
	case "linux":
		if wayland {
			return locales.GlobalKeysHintWayland()
		}
		return locales.GlobalKeysHintLinux()
	case "darwin":
		return locales.GlobalKeysHintMac()
	}
	return locales.GlobalKeysHint()
}

// globalCommandTitle names a command that global shortcuts run, as the
// settings and the command palette call it.
func globalCommandTitle(gc app.GlobalCommand) string {
	switch gc.ID {
	case "player.toggle":
		return locales.CmdPlayerToggle()
	case "player.next":
		return locales.CmdPlayerNext()
	case "player.previous":
		return locales.CmdPlayerPrevious()
	case "player.forward":
		// By the seconds of what plays (skip.go).
		return locales.SpeedSkipForward()
	case "player.back":
		return locales.SpeedSkipBack()
	case "player.volumeUp":
		return locales.CmdPlayerVolumeUp()
	case "player.volumeDown":
		return locales.CmdPlayerVolumeDown()
	case "player.mute":
		return locales.CmdPlayerMute()
	case "player.like":
		return locales.CmdPlayerLike()
	case "player.dislike":
		return locales.CmdPlayerDislike()
	case "player.sleepLast":
		return locales.CmdSleepLast()
	case "player.sleepCancel":
		return locales.CmdSleepCancel()
	case "identify.song":
		return locales.IdentifyTitle()
	case "app.show":
		return locales.GlobalKeysShowApp()
	case "view.floatingLyrics":
		return locales.CmdViewFloatingLyrics()
	case "view.floatingLyricsLock":
		return locales.CmdViewFloatingLyricsLock()
	}
	return gc.Title
}

// globalShortcutSettings list the commands that global shortcuts run, and
// their keys, which the user records as the window's shortcuts. A phone
// gives an app none (#885), so it lists none.
func (s *shell) globalShortcutSettings() {
	if onPhone {
		return
	}
	s.group(locales.GlobalKeysGroup(), func() {
		s.hint(globalHint(runtime.GOOS))
		for _, gc := range app.GlobalCommands {
			s.globalShortcutRow(gc)
		}
	})
}

// globalShortcutRow is a command's global shortcut: its keys, and why
// they didn't register, with try again.
func (s *shell) globalShortcutRow(gc app.GlobalCommand) {
	keys := s.set.GlobalShortcuts[gc.ID]
	recording := s.recording == globalRecording+gc.ID
	problem := ""
	if keys != "" && !recording {
		problem = s.svc.Preferences.GlobalShortcutProblem(gc.ID)
	}
	// The search of the settings finds the row by its command, its keys
	// and why they didn't register, as it finds the window's shortcuts.
	var words []string
	if s.find.sifting() {
		words = []string{"global", shortcutWords(keys)}
	}
	if !s.findable(globalCommandTitle(gc), problem, words...) {
		return
	}
	s.show(func() { s.globalShortcutRowOf(gc, keys, problem, recording) })
}

// globalShortcutRowOf builds the row of a command's global shortcut.
func (s *shell) globalShortcutRowOf(gc app.GlobalCommand, keys, problem string, recording bool) {
	c := ui.Current()
	k := &s.lk
	s.settingRow(func(text ui.Element) {
		text.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(globalCommandTitle(gc)).Style(style.FontSize(k.bodySize()))
			switch {
			case recording:
				// Keys in use elsewhere never reach the window.
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.GlobalKeysInUse()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			case problem != "":
				ui.Row().Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(problem).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.MinWidth(0))
					if s.link("global-retry-"+gc.ID, locales.EpisodeTryAgain()) {
						s.svc.Preferences.RetryGlobalShortcuts()
					}
				})
			}
		})
	}, func() {
		label, ink, action, edit := shortcutLabel(keys), k.muted, locales.ShortcutsChange(), "change"
		switch {
		case recording:
			label, ink, action, edit = locales.GlobalKeysRecording(), k.accent, locales.ShortcutsCancel(), "cancel"
		case label == "":
			label, action, edit = locales.ShortcutsNone(), locales.ShortcutsSet(), "set"
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.MinWidth(120), style.TextAlign(style.End), style.AlignSelf(style.Center))
		b := s.button("global-edit-"+gc.ID, action, false).Label(locales.GlobalKeysEditLabel(edit, globalCommandTitle(gc)))
		if recording {
			// The keys pressed name the shortcut, until the button
			// loses the focus, as the window does.
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			b.HandleInput(func(ev ui.InputEvent) bool { return s.recordGlobalKey(gc, ev) })
			if !b.Focused() && s.recordingFocused {
				s.recording = ""
			}
			s.recordingFocused = b.Focused()
		}
		// TODO(mygo 1.0): this handler changes s.recording, s.recordingFocused, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			s.recording, s.recordingFocused = "", false
			if !recording {
				s.recording = globalRecording + gc.ID
				c.Announce(locales.GlobalKeysAnnounce(globalCommandTitle(gc)))
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if keys != "" && !recording &&
			s.button("global-remove-"+gc.ID, locales.ComputerSettingsRemove(), false).Label(locales.GlobalKeysRemoveLabel(globalCommandTitle(gc))).Clicked() {
			s.setGlobalShortcut(gc, "")
		}
	})
}

// recordGlobalKey takes a key pressed as the user records the keys of a
// command's global shortcut; Tab goes on, as the focus leaves.
func (s *shell) recordGlobalKey(gc app.GlobalCommand, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown || ev.Key == ui.KeyTab {
		return false
	}
	switch {
	case ev.Repeat:
	case ev.Key == ui.KeyEscape:
		s.recording = ""
	case ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete:
		s.setGlobalShortcut(gc, "")
	default:
		// A modifier alone waits for its key.
		if keys := shortcutName(ev.Mods, ev.Key); keys != "" {
			s.takeGlobalKeys(gc, keys)
		}
	}
	return true
}

// takeGlobalKeys gives a command the keys pressed as its global shortcut,
// unless they can't be one: a toast tells why, and the recording goes on.
func (s *shell) takeGlobalKeys(gc app.GlobalCommand, keys string) {
	if problem := app.GlobalKeysProblem(keys, runtime.GOOS); problem != "" {
		s.notes = append(s.notes, player.Notice{Message: problem, Error: true})
		return
	}
	s.setGlobalShortcut(gc, keys)
}

// setGlobalShortcut gives a command the keys of a global shortcut, "" for
// none. Another command that had them gives them up, a command of the
// window too: the global shortcut takes them in MixMusic's window as well.
func (s *shell) setGlobalShortcut(gc app.GlobalCommand, keys string) {
	s.recording = ""
	if s.set.GlobalShortcuts == nil {
		s.set.GlobalShortcuts = map[string]string{}
	}
	if keys == "" {
		delete(s.set.GlobalShortcuts, gc.ID)
		s.save()
		return
	}
	s.giveUpGlobal(gc.ID, keys)
	if s.set.Shortcuts == nil {
		s.set.Shortcuts = map[string]string{}
	}
	for _, other := range s.commands() {
		if other.id != gc.ID && sameShortcut(s.shortcutOf(other), keys) {
			s.set.Shortcuts[other.id] = ""
			s.notes = append(s.notes, notice(locales.ShortcutsDisplaced(other.title)))
		}
	}
	s.set.GlobalShortcuts[gc.ID] = keys
	s.save()
	// The system may refuse them: the row says so too.
	if problem := s.svc.Preferences.GlobalShortcutProblem(gc.ID); problem != "" {
		s.notes = append(s.notes, player.Notice{Message: problem, Error: true})
	}
}

// giveUpGlobal takes keys, which the command id gets, from the global
// shortcut of any other command.
func (s *shell) giveUpGlobal(id, keys string) {
	for _, gc := range app.GlobalCommands {
		if gc.ID != id && sameShortcut(s.set.GlobalShortcuts[gc.ID], keys) {
			delete(s.set.GlobalShortcuts, gc.ID)
			s.notes = append(s.notes, notice(locales.GlobalKeysNoGlobal(globalCommandTitle(gc))))
		}
	}
}

// globalPress takes the press of one of MixMusic's own global shortcuts,
// whose keys never reach the window, as the user records the keys of a
// shortcut in Settings › Shortcuts, or in a search of the settings that
// found it: on the main thread, while the window has the focus. Then too,
// the window runs its own dislike, whose toast takes it back. The command
// of the keys runs otherwise.
func (s *shell) globalPress(id, keys string) bool {
	if s.win != nil && !s.win.IsFocused() {
		return false
	}
	if s.recording == "" {
		return s.globalHere(id)
	}
	if !s.showsShortcuts() {
		// The page went without a frame that ended the recording.
		s.recording = ""
		return false
	}
	took := false
	if id, ok := strings.CutPrefix(s.recording, globalRecording); ok {
		for _, gc := range app.GlobalCommands {
			if gc.ID == id {
				s.takeGlobalKeys(gc, keys)
				took = true
			}
		}
	} else {
		for _, cmd := range s.commands() {
			if cmd.id == s.recording {
				s.setShortcut(cmd, keys)
				took = true
				break
			}
		}
	}
	if !took {
		// A plugin's command that went meanwhile.
		s.recording = ""
	}
	if s.win != nil {
		s.win.Invalidate()
	}
	return took
}

// globalHere runs the window's own command of the global shortcut of id,
// pressed while the window has the focus, for the command that does more
// there: a dislike says so in a toast whose undo takes it back. It tells
// whether it ran.
func (s *shell) globalHere(id string) bool {
	if id != "player.dislike" {
		return false
	}
	for _, cmd := range s.commands() {
		if cmd.id == id {
			cmd.run()
			if s.win != nil {
				s.win.Invalidate()
			}
			return true
		}
	}
	return false
}

// showsShortcuts tells whether the page shows the rows of the shortcuts:
// Settings › Shortcuts, or a search of the settings. A search ends the
// recording as its words change, as the row may go.
func (s *shell) showsShortcuts() bool {
	p := s.router.Path()
	if p == "/settings/shortcuts" {
		return true
	}
	return (p == "/settings" || strings.HasPrefix(p, "/settings/")) && s.router.Query("q") != ""
}
