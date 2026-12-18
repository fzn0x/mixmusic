package main

// MixMusic's mark on what Share lines saves, in Settings › Playback ›
// Lyrics (#1378): its logo and name in a corner of the cards and the
// videos of lyrics, which the user can leave off.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(lyricsRows, 40, (*shell).lyricsCardMarkRow) }

// lyricsCardMarkRow switches MixMusic's mark on the cards and videos of
// lyrics.
func (s *shell) lyricsCardMarkRow(c *ui.Context) {
	s.row(c, locales.LyricsCardMark(), locales.LyricsCardMarkHelp(), func() {
		if s.switchOf(c.Key("lyrics-card-mark"), &s.set.LyricsCardMark).Label(locales.LyricsCardMark()).Changed() {
			s.save()
		}
	}, "share", "logo", "watermark", "card", "video")
}
