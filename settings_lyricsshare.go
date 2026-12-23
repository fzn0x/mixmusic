package main

// MixMusic's mark on what Share lines saves, in Settings › Playback ›
// Lyrics (#1378): its logo and name in a corner of the cards and the
// videos of lyrics, which the user can leave off.

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(lyricsRows, 40, (*shell).lyricsCardMarkRow) }

// lyricsCardMarkRow switches MixMusic's mark on the cards and videos of
// lyrics.
func (s *shell) lyricsCardMarkRow() {
	s.row(locales.LyricsCardMark(), locales.LyricsCardMarkHelp(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LyricsCardMark).Label(locales.LyricsCardMark()).Changed() {
			s.save()
		}
	}, "share", "logo", "watermark", "card", "video")
}
