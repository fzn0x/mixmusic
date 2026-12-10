package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// The switch of Settings › Playback › Downloads, below Export layout, that
// writes a .lrc file of the lyrics beside each copy an export makes of a
// download (#679), for apps and devices that read only such files. The
// lyrics go in the copy's tags either way.

func init() { addSettings(downloadRows, 31, (*shell).exportLRCRow) }

// exportLRCRow writes .lrc files beside the copies of exports.
func (s *shell) exportLRCRow(c *ui.Context) {
	s.row(c, locales.ExportLrcTitle(), locales.ExportLrcAbout(), func() {
		if s.switchOf(c.Key("export-lrc"), &s.set.ExportLRC).Label(locales.ExportLrcTitle()).Changed() {
			s.save()
		}
	}, "lyrics lrc export copy files")
}
