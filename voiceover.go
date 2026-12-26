package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// statesInWords has the controls that turn on and off, and the parts of a
// page that open and close, tell their state as their value, in words. On
// iPhones and iPads MyGo gives VoiceOver a switch, a check box and a header
// as plain buttons: it says nothing of one that is off, nor whether what a
// header opens shows (egoist/mygo#4576). Android and computers read the
// states themselves, and would say them twice. Once a MyGo release tells
// VoiceOver, this file can go, and its callers with it. Tests set it.
var statesInWords = runtime.GOOS == "ios"

// tellsOn has VoiceOver say whether e, a switch or a check box, is on.
func tellsOn(e ui.Element, on *ui.Signal[bool]) ui.Element {
	return tells(e, on, locales.VoiceOverOn, locales.VoiceOverOff)
}

// tellsOpen has VoiceOver say whether the part of a page that e, its
// header, opens and closes shows. What opens over the page, as a menu,
// doesn't need it: VoiceOver reads that itself, and not e, while it shows.
func tellsOpen(e ui.Element, open *ui.Signal[bool]) ui.Element {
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
