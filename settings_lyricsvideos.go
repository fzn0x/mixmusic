package main

// Time lyrics to music videos, in Settings › Playback › Lyrics (#565): the
// lyrics of a music video that are its song's move to where the song
// starts in the video, which the app measures (internal/app's
// lyricsvideo.go), and show in place as they're timed.

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(lyricsRows, 25, (*shell).timeVideosRow) }

// timeVideosRow switches the timing of music videos' lyrics to them.
func (s *shell) timeVideosRow() {
	s.row(locales.LyricsTimeVideosTitle(), deviceWords(locales.LyricsTimeVideosDescription, locales.LyricsTimeVideosDescriptionDevice), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LyricsTimeVideos).Label(locales.LyricsTimeVideosTitle()).Changed() {
			s.save()
			s.lyricsAgain()
		}
	}, "music video", "sync", "offset", "intro")
}

// followLyricsTiming has the lyrics of a music video looked up again as
// the app timed them to it, or gave up, until the window closes: the
// lyrics shown switch in place.
func (s *shell) followLyricsTiming() func() {
	return s.a.OnLyricsTimed(func(trackID string) { s.update(func() { s.lyricsTimed(trackID) }) })
}

// lyricsTimed looks the lyrics of the track trackID up again, keeping
// those shown until the new ones come, and the music video of a song.
func (s *shell) lyricsTimed(trackID string) {
	s.refetch("lyrics:" + trackID)
	// A song's picture waits for the timing too, which tells by the song's
	// ID (#686).
	s.refetch(songVideoKey(trackID))
}
