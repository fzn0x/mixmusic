package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 20, (*shell).crossfadeRow) }

// crossfadeRow overlaps the tracks, in Settings › Playback › Sound, with
// the switch of Automix under the seconds (#551), and its longest blend
// and Match keys (#653) while it's on.
func (s *shell) crossfadeRow(c *ui.Context) {
	k := &s.lk
	desc := locales.CrossfadeOff()
	switch {
	case s.set.Automix:
		desc = locales.CrossfadeAutomixOn(int(s.set.Fade().Seconds()))
	case s.set.Crossfade > 0:
		desc = locales.CrossfadeOverlap(s.set.Crossfade)
	}
	s.row(c, locales.CrossfadeTitle(), desc, func() {
		ui.Column(c).Gap(10).AlignItems(ui.End).Children(func() {
			v := float64(s.set.Crossfade)
			if ui.StepSlider(c.Key("crossfade"), &v, 0, 12, 1).Width(200).Label(locales.CrossfadeTitle()).Changed() {
				s.set.Crossfade = int(v + 0.5)
				s.save()
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.CrossfadeAutomix()).FontSize(k.smallSize())
				if s.switchOf(c.Key("automix"), &s.set.Automix).Label(locales.CrossfadeAutomix()).Changed() {
					s.save()
				}
			})
			if s.set.Automix {
				ui.Text(c, locales.CrossfadeLongestBlend()).FontSize(k.smallSize()).TextColor(k.muted)
				s.longestBlend(c)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, locales.CrossfadeMatchKeys()).FontSize(k.smallSize())
					if s.switchOf(c.Key("automix-keys"), &s.set.AutomixKeys).Label(locales.CrossfadeMatchKeys()).Changed() {
						s.save()
					}
				})
			}
		})
	}, locales.CrossfadeAutomix(), locales.CrossfadeLongestBlend(), locales.CrossfadeMatchKeys())
}

// longestBlend chooses Automix's longest blend, in bars.
func (s *shell) longestBlend(c *ui.Context) {
	choices := settings.AutomixBarChoices
	labels := make([]string, len(choices))
	for i, bars := range choices {
		labels[i] = locales.CrossfadeBars(bars)
	}
	at := slices.Index(choices, s.set.AutomixBars)
	if s.segmented(c, "automix-bars", locales.CrossfadeLongestBlend(), &at, labels...) && at >= 0 {
		s.set.AutomixBars = choices[at]
		s.save()
	}
}
