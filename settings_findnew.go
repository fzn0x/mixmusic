package main

// Find new music through ListenBrainz (#669): the switch, under Autoplay in
// Settings › Playback › Sound, that has autoplay and radios carry songs of
// artists like the two played most, found through MusicBrainz and
// ListenBrainz. Its row says what leaves the computer.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 63, (*shell).findNewRow) }

// findNewRow turns on the songs found through ListenBrainz, which sends
// the names and genres of the two artists played most to MusicBrainz and
// ListenBrainz.
func (s *shell) findNewRow(c *ui.Context) {
	s.row(c, locales.PlaybackFindNew(), locales.PlaybackFindNewDesc(), func() {
		if s.switchOf(c.Key("find-new-music"), &s.set.FindNewMusic).Label(locales.PlaybackFindNew()).Changed() {
			s.save()
		}
	}, "musicbrainz", "discover", "recommendations", "similar artists", "privacy")
}
