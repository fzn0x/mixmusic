package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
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
		s.toggle(func(st *settings.Settings) *bool { return &st.ExportLRC }, locales.ExportLrcTitle()).Key("export-lrc")
	}, "lyrics lrc export copy files")
}
