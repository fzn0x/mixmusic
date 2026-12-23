package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 50, (*shell).surroundRow) }

// surroundRow plays the 5.1 surround mix of the tracks that have one, in
// Settings › Playback › Sound. Phones have no such row: the mix takes
// yt-dlp and a JavaScript runtime, which they don't run (#887).
func (s *shell) surroundRow() {
	if onPhone {
		return
	}
	s.row(locales.SurroundTitle(), surroundDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Surround }, locales.SurroundTitle()).Key("surround")
	})
}

// surroundDescription tells what 5.1 surround does, in Settings › Playback.
func surroundDescription() string { return locales.SurroundDescription() }
