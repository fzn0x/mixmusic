package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 70, (*shell).skipAIRow) }

// skipAIRow skips the tracks YouTube labels as made with AI, in Settings ›
// Playback › Sound.
func (s *shell) skipAIRow() {
	s.row(locales.SkipAITitle(), locales.SkipAIDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SkipAI).Label(locales.SkipAITitle()).Changed() {
			s.save()
		}
	})
}
