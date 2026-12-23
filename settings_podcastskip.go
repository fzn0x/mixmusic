package main

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(speedRows, 30, (*shell).skipBackRow) }

// skipBackRow sets how far an episode skips back (#647), below the
// podcasts' speed.
func (s *shell) skipBackRow() {
	s.skipRow("skip-back", locales.SpeedSkipBack(), s.keysOr(locales.SpeedSkipBackAbout, locales.SpeedSkipBackAboutTouch), &s.set.PodcastSkip.Back)
}

func init() { addSettings(speedRows, 40, (*shell).skipForwardRow) }

// skipForwardRow sets how far an episode skips ahead.
func (s *shell) skipForwardRow() {
	s.skipRow("skip-forward", locales.SpeedSkipForward(), s.keysOr(locales.SpeedSkipForwardAbout, locales.SpeedSkipForwardAboutTouch), &s.set.PodcastSkip.Forward)
}

// skipRow chooses the seconds of a skip among settings.SkipChoices, in a
// menu: the rows below, as the sleep timer's fade, offer seconds too.
func (s *shell) skipRow(key, title, description string, v *int) {
	s.row(title, description, func() {
		choices := settings.SkipChoices
		labels := make([]string, len(choices))
		for i, seconds := range choices {
			labels[i] = locales.ComputerSkipShorterSeconds(seconds)
		}
		chosen := labels[max(slices.Index(choices, *v), 0)]
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(120)).Label(title).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				*v = choices[i]
				s.save()
			}
		}
	}, "seconds jump rewind episodes podcasts arrow keys")
}
