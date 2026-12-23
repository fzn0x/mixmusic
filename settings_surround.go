package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 50, (*shell).surroundRow) }

// surroundRow plays the 5.1 surround mix of the tracks that have one, in
// Settings › Playback › Sound. Phones have no such row: the mix takes
// yt-dlp and a JavaScript runtime, which they don't run (#887).
func (s *shell) surroundRow() {
	if onPhone {
		return
	}
	s.row(locales.SurroundTitle(), surroundDescription(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.Surround).Label(locales.SurroundTitle()).Changed() {
			s.save()
		}
	})
}

// surroundDescription tells what 5.1 surround does, in Settings › Playback.
func surroundDescription() string { return locales.SurroundDescription() }
