package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(explicitRows, 20, (*shell).hideExplicitRow) }

// hideExplicitDescription says what Hide explicit content does.
func hideExplicitDescription() string { return locales.ExplicitHideDesc() }

// hideExplicitRow hides explicit content, in Settings › Playback ›
// Explicit content (explicit.go).
func (s *shell) hideExplicitRow() {
	s.row(locales.ExplicitHideTitle(), hideExplicitDescription(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.HideExplicit).Label(locales.ExplicitHideTitle()).Changed() {
			s.save()
		}
	}, "parental", "children", "kids", "family", "clean", "mature", "advisory")
}
