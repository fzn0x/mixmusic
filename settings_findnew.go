package main

// Find new music through ListenBrainz (#669): the switch, under Autoplay in
// Settings › Playback › Sound, that has autoplay and radios carry songs of
// artists like the two played most, found through MusicBrainz and
// ListenBrainz. Its row says what leaves the computer.

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 63, (*shell).findNewRow) }

// findNewRow turns on the songs found through ListenBrainz, which sends
// the names and genres of the two artists played most to MusicBrainz and
// ListenBrainz.
func (s *shell) findNewRow() {
	s.row(locales.PlaybackFindNew(), locales.PlaybackFindNewDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.FindNewMusic).Label(locales.PlaybackFindNew()).Changed() {
			s.save()
		}
	}, "musicbrainz", "discover", "recommendations", "similar artists", "privacy")
}
