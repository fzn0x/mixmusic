package main

// MixMusic's mark on what Share lines saves, in Settings › Playback ›
// Lyrics (#1378): its logo and name in a corner of the cards and the
// videos of lyrics, which the user can leave off.

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(lyricsRows, 40, (*shell).lyricsCardMarkRow) }

// lyricsCardMarkRow switches MixMusic's mark on the cards and videos of
// lyrics.
func (s *shell) lyricsCardMarkRow() {
	s.row(locales.LyricsCardMark(), locales.LyricsCardMarkHelp(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LyricsCardMark }, locales.LyricsCardMark()).Key("lyrics-card-mark")

	}, "share", "logo", "watermark", "card", "video")
}
