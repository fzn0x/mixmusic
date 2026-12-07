package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(speedRows, 30, (*shell).skipBackRow) }

// skipBackRow sets how far an episode skips back (#647), below the
// podcasts' speed.
func (s *shell) skipBackRow(c *ui.Context) {
	s.skipRow(c, "skip-back", locales.SpeedSkipBack(), locales.SpeedSkipBackAbout(), &s.set.PodcastSkip.Back)
}

func init() { addSettings(speedRows, 40, (*shell).skipForwardRow) }

// skipForwardRow sets how far an episode skips ahead.
func (s *shell) skipForwardRow(c *ui.Context) {
	s.skipRow(c, "skip-forward", locales.SpeedSkipForward(), locales.SpeedSkipForwardAbout(), &s.set.PodcastSkip.Forward)
}

// skipRow chooses the seconds of a skip among settings.SkipChoices.
func (s *shell) skipRow(c *ui.Context, key, title, description string, v *int) {
	s.row(c, title, description, func() {
		choices := settings.SkipChoices
		labels := make([]string, len(choices))
		for i, seconds := range choices {
			labels[i] = locales.ComputerSkipShorterSeconds(seconds)
		}
		at := slices.Index(choices, *v)
		if s.segmented(c, key, title, &at, labels...) && at >= 0 {
			*v = choices[at]
			s.save()
		}
	}, "seconds jump rewind episodes podcasts arrow keys")
}
