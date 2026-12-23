package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 25, (*shell).gaplessAlbumsRow) }

// gaplessAlbumsRow plays the songs of one album straight on, without a
// crossfade, in Settings › Playback › Sound, right under Crossfade, while
// Crossfade is on (#601), or Automix (#551).
func (s *shell) gaplessAlbumsRow() {
	if s.set.Fade() == 0 {
		return
	}
	s.row(locales.CrossfadeGapless(), locales.CrossfadeGaplessDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.GaplessAlbums }, locales.CrossfadeGapless()).Key("gapless-albums")
	})
}
