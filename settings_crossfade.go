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
			v := secs
			// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.StepSlider(&v, 0, settings.MaxCrossfade, settings.CrossfadeStep).Key("crossfade").Style(style.Width(200)).Label(locales.CrossfadeTitle()).Changed() {
				s.set.SetCrossfade(v)
				s.save()
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.CrossfadeAutomix()).Style(style.FontSize(k.smallSize()))
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&s.set.Automix).Label(locales.CrossfadeAutomix()).Changed() {
					s.save()
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.set.Automix {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.CrossfadeLongestBlend()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				s.longestBlend()
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.CrossfadeMatchKeys()).Style(style.FontSize(k.smallSize()))
					// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if s.switchOf(&s.set.AutomixKeys).Label(locales.CrossfadeMatchKeys()).Changed() {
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
func (s *shell) longestBlend() {
	choices := settings.AutomixBarChoices
	labels := make([]string, len(choices))
	for i, bars := range choices {
		labels[i] = locales.CrossfadeBars(bars)
	}
	at := slices.Index(choices, s.set.AutomixBars)
	if s.segmented("automix-bars", locales.CrossfadeLongestBlend(), &at, labels...) && at >= 0 {
		s.set.AutomixBars = choices[at]
		s.save()
	}
}
