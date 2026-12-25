package main

import (
	"math"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 20, (*shell).crossfadeRow) }

// crossfadeRow overlaps the tracks, in Settings › Playback › Sound, with
// the switch of Automix under the seconds (#551), and its longest blend
// and Match keys (#653) while it's on.
func (s *shell) crossfadeRow() {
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
	s.row(locales.CrossfadeTitle(), desc, func() {
		ui.Column().Style(style.Gap(10), style.Align(style.End)).Children(func() {
			v := ui.NewSignal(secs)
			s.stepSlider(v, 0, settings.MaxCrossfade, settings.CrossfadeStep).Key("crossfade").Style(style.Width(200)).Label(locales.CrossfadeTitle()).OnPress(s.slideHold()).OnChange(func() {
				s.set.SetCrossfade(v.Peek())
				s.saveSoon("crossfade")
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				s.rowAbout = "" // the slider's, not the switches'
				ui.Text(locales.CrossfadeAutomix()).Style(style.FontSize(k.smallSize()))
				s.toggle(func(st *settings.Settings) *bool { return &st.Automix }, locales.CrossfadeAutomix()).Key("automix")
			})
			if s.set.Automix {
				ui.Text(locales.CrossfadeLongestBlend()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				s.longestBlend()
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(locales.CrossfadeMatchKeys()).Style(style.FontSize(k.smallSize()))
					s.toggle(func(st *settings.Settings) *bool { return &st.AutomixKeys }, locales.CrossfadeMatchKeys()).Key("automix-keys")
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
func (s *shell) longestBlend() {
	choices := settings.AutomixBarChoices
	labels := make([]string, len(choices))
	for i, bars := range choices {
		labels[i] = locales.CrossfadeBars(bars)
	}
	at := ui.NewSignal(slices.Index(choices, s.set.AutomixBars))
	s.segmented("automix-bars", locales.CrossfadeLongestBlend(), at, func() {
		if i := at.Peek(); i >= 0 {
			s.set.AutomixBars = choices[i]
			s.save()
		}
	}, labels...)
}
