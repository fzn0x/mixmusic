package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 70, (*shell).skipAIRow) }

// skipAIRow skips the tracks YouTube labels as made with AI, in Settings ›
// Playback › Sound.
func (s *shell) skipAIRow() {
	s.row(locales.SkipAITitle(), locales.SkipAIDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.SkipAI }, locales.SkipAITitle()).Key("skip-ai")
	})
}
