package main

import (
	"math"
	"slices"
	"strconv"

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
	secs := s.set.CrossfadeSecs()
	whole := secs == math.Trunc(secs)
	switch {
	case s.set.Automix && secs == 0:
		desc = locales.CrossfadeAutomixOn(settings.AutomixFade)
	case s.set.Automix && whole:
		desc = locales.CrossfadeAutomixOn(int(secs))
	case s.set.Automix:
		desc = locales.CrossfadeAutomixOnFraction(halves(secs))
	case secs > 0 && whole:
		desc = locales.CrossfadeOverlap(int(secs))
	case secs > 0:
		desc = locales.CrossfadeOverlapFraction(halves(secs))
	}
	s.row(c, locales.CrossfadeTitle(), desc, func() {
		ui.Column(c).Gap(10).AlignItems(ui.End).Children(func() {
			v := secs
			if ui.StepSlider(c.Key("crossfade"), &v, 0, settings.MaxCrossfade, settings.CrossfadeStep).Width(200).Label(locales.CrossfadeTitle()).Changed() {
				s.set.SetCrossfade(v)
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

// halves writes secs, a number of seconds in steps of half a second, as
// 2.5: the fraction crossfadeOverlapFraction and crossfadeAutomixOnFraction
// take, which their translations write as their language does.
func halves(secs float64) string { return strconv.FormatFloat(secs, 'f', 1, 64) }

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
