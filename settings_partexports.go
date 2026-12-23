package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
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
		s.toggle(func(st *settings.Settings) *bool { return &st.SkipParts.Exports }, locales.SkipPartsExportsTitle()).Key("part-exports")

	}, "sponsorblock export copy cut")
}
