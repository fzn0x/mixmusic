package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 70, (*shell).wavyProgressRow) }

// wavyProgressRow draws the played part of the seek bar as a wave, in
// Settings › Appearance › Colour and type.
func (s *shell) wavyProgressRow() {
	s.row(locales.WavyProgressTitle(), locales.WavyProgressDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.WavyProgress }, locales.WavyProgressTitle()).Key("wavy-progress")
	}, "seek bar", "squiggly", "wave")
}
