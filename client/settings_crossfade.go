package main

import (
	"math"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 20, (*shell).crossfadeRow) }

// crossfadeRow overlaps the tracks, in Settings › Playback › Sound, with
// the switch of Automix under the seconds (#551), and its longest blend
// and Match keys (#653) while it's on.
func (s *shell) crossfadeRow() {
	k := &s.lk
	secs, automix := s.set.CrossfadeSecs(), s.set.Automix
	s.row(locales.CrossfadeTitle(), crossfadeWords(secs, automix), func() {
		ui.Column().Style(style.Gap(10), style.Align(style.End)).Children(func() {
			v := ui.NewSignal(secs)
			s.stepSlider(v, 0, settings.MaxCrossfade, settings.CrossfadeStep).Key("crossfade").Style(style.Width(200)).Label(locales.CrossfadeTitle()).
				Value(func() string { return crossfadeWords(v.Get(), automix) }).OnPress(s.slideHold()).OnChange(func() {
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
			if s.spotifyApart() {
				ui.Text(locales.CrossfadeSpotify()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(280))
			}
		})
	}, locales.CrossfadeAutomix(), locales.CrossfadeLongestBlend(), locales.CrossfadeMatchKeys())
}

// spotifyApart tells whether Spotify tracks play on a player of Spotify's
// own, one at a time (#1635): on Spotify Connect, or in MixMusic on
// Spotify's page or on Spotify Soloist.
func (s *shell) spotifyApart() bool {
	mode := s.spotifyPlays()
	return mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere && spotifyPlaysHere ||
		mode == settings.SpotifyPlaybackSoloist && app.SoloistRunsHere()
}

// crossfadeWords says how the tracks follow each other with a crossfade of
// secs seconds, Automix on or not.
func crossfadeWords(secs float64, automix bool) string {
	switch {
	case automix && secs == 0:
		return locales.CrossfadeAutomixOn(settings.AutomixFade)
	case automix && secs == math.Trunc(secs):
		return locales.CrossfadeAutomixOn(int(secs))
	case automix:
		return locales.CrossfadeAutomixOnFraction(halves(secs))
	case secs > 0:
		return overlapWords(secs)
	}
	return locales.CrossfadeOff()
}

// overlapWords says for how many seconds the tracks overlap, 0 or more, in
// halves of one.
func overlapWords(secs float64) string {
	if secs == math.Trunc(secs) {
		return locales.CrossfadeOverlap(int(secs))
	}
	return locales.CrossfadeOverlapFraction(halves(secs))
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
