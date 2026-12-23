package main

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Autoplay plays, under Autoplay in Settings › Playback › Sound (#593):
// how many of the songs autoplay adds are by artists new to the user. What
// MixMusic learns of what the user plays stays on this computer
// (internal/affinity).

func init() { addSettings(soundRows, 61, (*shell).autoplayPlaysRow) }

// autoplayPlaysRow chooses Familiar, Balanced or Discover.
func (s *shell) autoplayPlaysRow() {
	s.row(locales.AutoplayPlaysTitle(), deviceWords(locales.AutoplayPlaysDesc, locales.AutoplayPlaysDescDevice), func() {
		choices := settings.AutoplayPlaysChoices
		chosen := max(slices.Index(choices, s.set.AutoplayPlays), 0)
		if s.segmented("autoplay-plays", locales.AutoplayPlaysTitle(), &chosen,
			locales.AutoplayPlaysFamiliar(), locales.AutoplayPlaysBalanced(), locales.AutoplayPlaysDiscover()) {
			s.set.AutoplayPlays = choices[chosen]
			s.save()
		}
	}, "familiar balanced discover new artists taste recommendations suggestions")
}

func init() { addSettings(soundRows, 62, (*shell).hiddenSongsRow) }

// hiddenSongsRow brings back the songs hidden from suggestions.
func (s *shell) hiddenSongsRow() {
	hidden := s.svc.Collection.HiddenSuggestions()
	s.row(locales.AutoplayHiddenTitle(), locales.AutoplayHiddenDesc(hidden), func() {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("autoplay-bring-back", locales.AutoplayHiddenBring(), false).Label(locales.AutoplayHiddenTitle()).Disabled(hidden == 0).OnClick(func() {
			n := s.svc.Collection.BringBackHidden()
			s.notes = append(s.notes, player.Notice{Message: locales.AutoplayHiddenBack(n)})
		})
	}, "hide suggestions hidden songs undo")
}
