package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 50, (*shell).surroundRow) }

// surroundRow plays the 5.1 surround mix of the tracks that have one, in
// Settings › Playback › Sound. Phones have no such row: the mix takes
// yt-dlp and a JavaScript runtime, which they don't run (#887).
func (s *shell) surroundRow(c *ui.Context) {
	if onPhone {
		return
	}
	s.row(c, locales.SurroundTitle(), surroundDescription(), func() {
		if s.switchOf(c.Key("surround"), &s.set.Surround).Label(locales.SurroundTitle()).Changed() {
			s.save()
		}
	})
}

// surroundDescription tells what 5.1 surround does, in Settings › Playback.
func surroundDescription() string { return locales.SurroundDescription() }
