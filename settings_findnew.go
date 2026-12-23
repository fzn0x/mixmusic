package main

// Find new music through ListenBrainz (#669): the switch, under Autoplay in
// Settings › Playback › Sound, that has autoplay and radios carry songs of
// artists like the two played most, found through MusicBrainz and
// ListenBrainz. Its row says what leaves the computer.

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 63, (*shell).findNewRow) }

// findNewRow turns on the songs found through ListenBrainz, which sends
// the names and genres of the two artists played most to MusicBrainz and
// ListenBrainz.
func (s *shell) findNewRow() {
	s.row(locales.PlaybackFindNew(), locales.PlaybackFindNewDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.FindNewMusic }, locales.PlaybackFindNew()).Key("find-new-music")
	}, "musicbrainz", "discover", "recommendations", "similar artists", "privacy")
}
