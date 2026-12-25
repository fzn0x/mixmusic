package main

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Balance, mono, crossfeed and stereo width, in Settings › Playback › Sound
// (#615): the stages of the sound after the equalizer.

func init() { addSettings(soundRows, 52, (*shell).balanceRow) }

// balanceDetent is how near the centre the balance comes to rest there,
// as a slider moves into it: in from either side, it stops at the centre,
// and from there it moves on freely.
const balanceDetent = 4

// balanceAt is the balance a slider moved from was to v, which rests at
// the centre as it comes within balanceDetent of it.
func balanceAt(was int, v float64) int {
	n := int(math.Round(v))
	if max(n, -n) <= balanceDetent && max(was, -was) > balanceDetent {
		return 0
	}
	return n
}

// balanceWords says which side of the sound a balance of n leans to.
func balanceWords(n int) string {
	switch {
	case n < 0:
		return locales.EqualizerBalanceLeft(-n)
	case n > 0:
		return locales.EqualizerBalanceRight(n)
	}
	return locales.EqualizerBalanceCentre()
}

// balanceRow weighs the left side of the sound against the right.
func (s *shell) balanceRow() {
	eq := &s.set.Equalizer
	s.row(locales.EqualizerBalance(), balanceWords(eq.Balance), func() {
		// Its left is the left side, in every language.
		ui.Row().Direction(ui.LeftToRight).Children(func() {
			v := ui.NewSignal(float64(eq.Balance))
			s.stepSlider(v, -100, 100, 1).Key("balance").Style(style.Width(200)).Label(locales.EqualizerBalance()).
				Value(func() string { return balanceWords(int(math.Round(v.Get()))) }).OnPress(s.slideHold()).OnChange(func() {
				eq.Balance = balanceAt(eq.Balance, v.Peek())
				// It rests at the centre, whatever the slider was moved to.
				v.Set(float64(eq.Balance))
				s.saveSoon("balance")
			})
		})
	}, "left right")
}

func init() { addSettings(soundRows, 53, (*shell).monoRow) }

// monoRow plays both sides of the sound mixed on each.
func (s *shell) monoRow() {
	s.row(locales.EqualizerMono(), locales.EqualizerMonoDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Equalizer.Mono }, locales.EqualizerMono()).Key("mono")
	})
}

func init() { addSettings(soundRows, 56, (*shell).crossfeedRow) }

// crossfeedRow mixes a softened copy of each side into the other, for
// headphones.
func (s *shell) crossfeedRow() {
	eq := &s.set.Equalizer
	desc := locales.EqualizerCrossfeedOff()
	if eq.Crossfeed > 0 {
		desc = locales.EqualizerCrossfeedAt(eq.Crossfeed)
	}
	s.row(locales.EqualizerCrossfeed(), desc, func() {
		v := ui.NewSignal(float64(eq.Crossfeed))
		s.stepSlider(v, 0, 100, 5).Key("crossfeed").Style(style.Width(200)).Label(locales.EqualizerCrossfeed()).
			Value(func() string {
				if v.Get() == 0 {
					return locales.EqualizerCrossfeedOff()
				}
				return percentOf(v.Get() / 100)
			}).OnPress(s.slideHold()).OnChange(func() {
			eq.Crossfeed = int(math.Round(v.Peek()))
			s.saveSoon("crossfeed")
		})
	}, "headphones")
}

func init() { addSettings(soundRows, 57, (*shell).widthRow) }

// widthRow sets how far apart the sides sound, and tells when it and the
// crossfeed wait: while Sound effects is off, and on 5.1.
func (s *shell) widthRow() {
	eq := &s.set.Equalizer
	s.row(locales.EqualizerWidth(), locales.EqualizerWidthAt(eq.Width), func() {
		v := ui.NewSignal(float64(eq.Width))
		s.stepSlider(v, 0, 200, 5).Key("width").Style(style.Width(200)).Label(locales.EqualizerWidth()).
			Value(func() string { return percentOf(v.Get() / 100) }).OnPress(s.slideHold()).OnChange(func() {
			eq.Width = int(math.Round(v.Peek()))
			s.saveSoon("width")
		})
	}, "stereo wide narrow")
	if !eq.Effects {
		s.hint(locales.EqualizerEffectsOff())
	}
	if s.set.Surround {
		s.hint(locales.EqualizerSurroundNote())
	}
}
