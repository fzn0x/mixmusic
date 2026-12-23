package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

// The row of Settings › Playback › Skip parts of videos that leaves the
// parts skipped out of exports too (#735): of copies of Opus, which the
// remux cuts, while M4A copies keep them.

func init() { addSettings(partRows, 35, (*shell).partExportsRow) }

// partExportsRow leaves the parts skipped out of exports, while parts are
// skipped.
func (s *shell) partExportsRow() {
	if !s.set.SkipParts.On {
		return
	}
	s.row(locales.SkipPartsExportsTitle(), locales.SkipPartsExportsAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SkipParts.Exports).Label(locales.SkipPartsExportsTitle()).Changed() {
			s.save()
		}
	}, "sponsorblock export copy cut")
}
