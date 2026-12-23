package main

// Settings › On the desktop › Floating lyrics (#607): the switch of the
// see-through strip of the lyrics sung, and while it's on, its lock, its
// next line, the size and the opacity of its words, the opacity of its
// backdrop, and the colour of the words sung. floatinglyrics.go draws it.

import (
	"math"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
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
func (s *shell) floatingLyricsRows() {
	if onPhone {
		return
	}
	toggle := func(key, title, about string, v *bool) {
		s.row(title, about, func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(v).Label(title).Changed() {
				s.save()
			}
		}, floatingWords)
	}
	toggle("floating-lyrics", locales.FloatingLyricsTitle(), floatingLyricsAbout(trayOS, os.Getenv), &s.set.FloatingLyrics)
	if !s.set.FloatingLyrics {
		return
	}
	toggle("floating-lyrics-lock", locales.FloatingLyricsLockTitle(), locales.FloatingLyricsLockAbout(), &s.set.FloatingLyricsLocked)
	toggle("floating-lyrics-next", locales.FloatingLyricsNextTitle(), locales.FloatingLyricsNextAbout(), &s.set.FloatingLyricsNext)
	slider := func(key, title, value string, v *int, lo, hi, step int) {
		s.row(title, value, func() {
			f := float64(*v)
			// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep f in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if ui.StepSlider(&f, float64(lo), float64(hi), float64(step)).Key(key).Style(style.Width(200)).Label(title).Changed() {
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
	s.row(locales.LibraryTagsColour(), locales.FloatingLyricsColourAbout(), func() { s.floatingColorControl() }, floatingWords)
}

// floatingLyricsAbout describes the switch: on GNOME under Wayland it
// adds that other windows can cover the strip, and on macOS it says menu
// bar, where the icon is, not tray (#1291).
func floatingLyricsAbout(goos string, getenv func(string) string) string {
	if noLayerShell(goos, getenv) {
		return locales.FloatingLyricsAboutGnome()
	}
	if goos == "darwin" {
		return locales.FloatingLyricsAboutMenuBar()
	}
	return locales.FloatingLyricsAbout()
}

// noLayerShell tells whether the session is GNOME's under Wayland, whose
// compositor has no layer shell: the strip there is a window as any, which
// others cover. Other Wayland desktops (KDE Plasma, Sway, Hyprland,
// COSMIC) have it, and X11 keeps the strip on top without it.
func noLayerShell(goos string, getenv func(string) string) bool {
	if goos != "linux" {
		return false
	}
	wayland := strings.EqualFold(getenv("XDG_SESSION_TYPE"), "wayland") || getenv("WAYLAND_DISPLAY") != ""
	if !wayland {
		return false
	}
	for _, d := range strings.Split(getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(d, "GNOME") {
			return true
		}
	}
	return false
}

// floatingColorControl chooses the colour of the floating lyrics' words
// sung: the accent, white, or one of the listener's, from a colour well
// beside the choice, which starts at the accent.
func (s *shell) floatingColorControl() {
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
	// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if s.selectOf(&chosen, labels).Style(style.Width(200)).Label(locales.LibraryTagsColour()).Changed() {
		switch slices.Index(labels, chosen) {
		case 0:
			s.set.FloatingLyricsColor = ""
		case 1:
			s.set.FloatingLyricsColor = settings.FloatingLyricsWhite
		case 2:
			s.set.FloatingLyricsColor = hexColor(s.lk.accentRaw)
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
	s.colorControl("floating-lyrics-color-well", locales.FloatingLyricsOwnColour(), current, func(hex string) { s.set.FloatingLyricsColor = hex })
}
