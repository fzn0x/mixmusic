package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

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
		chosen := ui.NewSignal(max(slices.Index(choices, s.set.AutoplayPlays), 0))
		s.segmented("autoplay-plays", locales.AutoplayPlaysTitle(), chosen, func() {
			s.set.AutoplayPlays = choices[chosen.Peek()]
			s.save()
		}, locales.AutoplayPlaysFamiliar(), locales.AutoplayPlaysBalanced(), locales.AutoplayPlaysDiscover())
	}, "familiar balanced discover new artists taste recommendations suggestions")
}

func init() { addSettings(soundRows, 62, (*shell).hiddenSongsRow) }

// hiddenSongsRow brings back the songs hidden from suggestions.
func (s *shell) hiddenSongsRow() {
	hidden := s.svc.Collection.HiddenSuggestions()
	s.row(locales.AutoplayHiddenTitle(), locales.AutoplayHiddenDesc(hidden), func() {
		s.button("autoplay-bring-back", locales.AutoplayHiddenBring(), false).Label(locales.AutoplayHiddenTitle()).Disabled(hidden == 0).OnClick(func() {
			n := s.svc.Collection.BringBackHidden()
			s.tell(player.Notice{Message: locales.AutoplayHiddenBack(n)})
		})
	}, "hide suggestions hidden songs undo")
}
