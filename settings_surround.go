package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 50, (*shell).surroundRow) }

// surroundRow plays the 5.1 surround mix of the tracks that have one, in
// Settings › Playback › Sound. Phones have no such row: the mix takes
// yt-dlp and a JavaScript runtime, which they don't run (#887). While it is
// on, it tells that data saver, chosen, sets it aside.
func (s *shell) surroundRow() {
	if onPhone {
		return
	}
	s.row(locales.SurroundTitle(), surroundDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Surround }, locales.SurroundTitle()).Key("surround")
	})
	if s.set.Surround && (s.set.Quality == settings.QualitySaver || s.set.OnMetered() == settings.QualitySaver) {
		s.hint(locales.SurroundDataSaver())
	}
}

// surroundDescription tells what 5.1 surround does, in Settings › Playback.
func surroundDescription() string { return locales.SurroundDescription() }
