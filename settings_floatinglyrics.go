package main

// Settings › On the desktop › Floating lyrics (#607): the switch of the
// see-through strip of the lyrics sung, and while it's on, its lock, its
// next line, the size and the opacity of its words, the opacity of its
// backdrop, and the colour of the words sung. floatinglyrics.go draws it.

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(desktopRows, 13, (*shell).floatingLyricsRows) }

// floatingWords find the rows of the floating lyrics in the search of the
// settings.
const floatingWords = "floating lyrics desktop lyrics karaoke overlay on top see-through transparent click through lock strip"

// floatingLyricsRows turn the floating lyrics on and off, and choose how
// they look while they're on. A phone shows one window: it has none.
func (s *shell) floatingLyricsRows(c *ui.Context) {
	if onPhone {
		return
	}
	toggle := func(key, title, about string, v *bool) {
		s.row(c, title, about, func() {
			if s.switchOf(c.Key(key), v).Label(title).Changed() {
				s.save()
			}
		}, floatingWords)
	}
	toggle("floating-lyrics", locales.FloatingLyricsTitle(), locales.FloatingLyricsAbout(), &s.set.FloatingLyrics)
	if !s.set.FloatingLyrics {
		return
	}
	toggle("floating-lyrics-lock", locales.FloatingLyricsLockTitle(), locales.FloatingLyricsLockAbout(), &s.set.FloatingLyricsLocked)
	toggle("floating-lyrics-next", locales.FloatingLyricsNextTitle(), locales.FloatingLyricsNextAbout(), &s.set.FloatingLyricsNext)
	slider := func(key, title, value string, v *int, lo, hi, step int) {
		s.row(c, title, value, func() {
			f := float64(*v)
			if ui.StepSlider(c.Key(key), &f, float64(lo), float64(hi), float64(step)).Width(200).Label(title).Changed() {
				*v = int(math.Round(f))
				s.save()
			}
		}, floatingWords)
	}
	slider("floating-lyrics-size", locales.AppearanceTextSize(), locales.FloatingLyricsSizeValue(s.set.FloatingLyricsSize),
		&s.set.FloatingLyricsSize, settings.MinFloatingLyricsSize, settings.MaxFloatingLyricsSize, settings.FloatingLyricsSizeStep)
	slider("floating-lyrics-opacity", locales.FloatingLyricsOpacity(), locales.LyricStyleSettingsSizePercent(s.set.FloatingLyricsOpacity),
		&s.set.FloatingLyricsOpacity, settings.MinFloatingLyricsOpacity, 100, settings.FloatingLyricsOpacityStep)
	slider("floating-lyrics-backdrop", locales.FloatingLyricsBackdrop(), locales.LyricStyleSettingsSizePercent(s.set.FloatingLyricsBackdrop),
		&s.set.FloatingLyricsBackdrop, 0, 100, settings.FloatingLyricsOpacityStep)
	s.row(c, locales.LibraryTagsColour(), locales.FloatingLyricsColourAbout(), func() { s.floatingColorControl(c) }, floatingWords)
}

// floatingColorControl chooses the colour of the floating lyrics' words
// sung: the accent, white, or one of the listener's, from a colour well
// beside the choice, which starts at the accent.
func (s *shell) floatingColorControl(c *ui.Context) {
	labels := []string{locales.AppearanceAccentColour(), locales.FloatingLyricsWhite(), locales.FloatingLyricsOwnColour()}
	at := 0
	switch s.set.FloatingLyricsColor {
	case "":
	case settings.FloatingLyricsWhite:
		at = 1
	default:
		at = 2
	}
	chosen := labels[at]
	if s.selectOf(c.Key("floating-lyrics-color"), &chosen, labels).Width(200).Label(locales.LibraryTagsColour()).Changed() {
		switch slices.Index(labels, chosen) {
		case 0:
			s.set.FloatingLyricsColor = ""
		case 1:
			s.set.FloatingLyricsColor = settings.FloatingLyricsWhite
		case 2:
			s.set.FloatingLyricsColor = hexColor(s.lk.accent)
		}
		delete(s.wells, "floating-lyrics-color-well")
		s.save()
	}
	if at != 2 {
		return
	}
	current := s.lk.accent
	if v, ok := parseColor(s.set.FloatingLyricsColor); ok {
		current = col(v)
	}
	s.colorControl(c, "floating-lyrics-color-well", locales.FloatingLyricsOwnColour(), current, func(hex string) { s.set.FloatingLyricsColor = hex })
}
