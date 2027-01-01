package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// statesInWords has the controls that turn on and off, and the parts of a
// page that open and close, tell their state as their value, in words. On
// iPhones and iPads MyGo gave VoiceOver, up to its beta.17, a switch and a check
// box as plain buttons, of which it said nothing while they are off, and not
// whether what a header opens shows (egoist/mygo#4576), which it tells from iOS
// 18 on since. Android and computers read the states themselves, and would say
// them twice. This file can go once VoiceOver is tried without it. Tests set it.
var statesInWords = runtime.GOOS == "ios"

// tellsOn has VoiceOver say whether e, a switch or a check box, is on.
func tellsOn(e ui.Element, on *ui.Signal[bool]) ui.Element {
	return tells(e, on, locales.VoiceOverOn, locales.VoiceOverOff)
}

// checkboxBase is a check box, on when on, that the app draws itself.
func checkboxBase(on *ui.Signal[bool]) ui.Element { return tellsOn(ui.CheckboxBase(on), on) }

// tellsOpen has VoiceOver say whether the part of a page that e, its
// header, opens and closes shows, and that e is a button, which MyGo doesn't
// tell it of a collapsible's trigger. What opens over the page, as a menu,
// doesn't need it: VoiceOver reads that itself, and not e, while it shows.
func tellsOpen(e ui.Element, open *ui.Signal[bool]) ui.Element {
	if statesInWords {
		e.Role(ui.RoleButton)
	}
	return tells(e, open, locales.VoiceOverOpen, locales.VoiceOverClosed)
}

func tells(e ui.Element, state *ui.Signal[bool], yes, no func() string) ui.Element {
	if !statesInWords {
		return e
	}
	return e.Value(func() string {
		if state.Get() {
			return yes()
		}
		return no()
	})
}
