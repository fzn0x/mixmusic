package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(explicitRows, 20, (*shell).hideExplicitRow) }

// hideExplicitDescription says what Hide explicit content does.
func hideExplicitDescription() string { return locales.ExplicitHideDesc() }

// hideExplicitRow hides explicit content, in Settings › Playback ›
// Explicit content (explicit.go).
func (s *shell) hideExplicitRow() {
	s.row(locales.ExplicitHideTitle(), hideExplicitDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.HideExplicit }, locales.ExplicitHideTitle()).Key("hide-explicit")
	}, "parental", "children", "kids", "family", "clean", "mature", "advisory")
}
