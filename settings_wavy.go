package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 70, (*shell).wavyProgressRow) }

// wavyProgressRow draws the played part of the seek bar as a wave, in
// Settings › Appearance › Colour and type.
func (s *shell) wavyProgressRow() {
	s.row(locales.WavyProgressTitle(), locales.WavyProgressDescription(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.WavyProgress).Label(locales.WavyProgressTitle()).Changed() {
			s.save()
		}
	}, "seek bar", "squiggly", "wave")
}
