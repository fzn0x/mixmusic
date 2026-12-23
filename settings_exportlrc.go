package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

// The switch of Settings › Playback › Downloads, below Export layout, that
// writes a .lrc file of the lyrics beside each copy an export makes of a
// download (#679), for apps and devices that read only such files. The
// lyrics go in the copy's tags either way.

func init() { addSettings(downloadRows, 31, (*shell).exportLRCRow) }

// exportLRCRow writes .lrc files beside the copies of exports.
func (s *shell) exportLRCRow() {
	s.row(locales.ExportLrcTitle(), locales.ExportLrcAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.ExportLRC).Label(locales.ExportLrcTitle()).Changed() {
			s.save()
		}
	}, "lyrics lrc export copy files")
}
