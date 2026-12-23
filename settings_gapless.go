package main

import (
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
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.GaplessAlbums).Label(locales.CrossfadeGapless()).Changed() {
			s.save()
		}
	})
}
