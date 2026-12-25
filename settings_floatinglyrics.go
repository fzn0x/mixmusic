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
	toggle := func(key, title, about string, field func(*settings.Settings) *bool) {
		s.row(title, about, func() {
			s.toggle(field, title).Key(key)
		}, floatingWords)
	}
	toggle("floating-lyrics", locales.FloatingLyricsTitle(), floatingLyricsAbout(trayOS, os.Getenv), func(st *settings.Settings) *bool { return &st.FloatingLyrics })
	if !s.set.FloatingLyrics {
		return
	}
	toggle("floating-lyrics-lock", locales.FloatingLyricsLockTitle(), locales.FloatingLyricsLockAbout(), func(st *settings.Settings) *bool { return &st.FloatingLyricsLocked })
	toggle("floating-lyrics-next", locales.FloatingLyricsNextTitle(), locales.FloatingLyricsNextAbout(), func(st *settings.Settings) *bool { return &st.FloatingLyricsNext })
	slider := func(key, title string, words func(int) string, field func(*settings.Settings) *int, lo, hi, step int) {
		s.row(title, words(*field(&s.set)), func() {
			f := ui.NewSignal(float64(*field(&s.set)))
			s.stepSlider(f, float64(lo), float64(hi), float64(step)).Key(key).Style(style.Width(200)).Label(title).
				Value(func() string { return words(int(math.Round(f.Get()))) }).OnPress(s.slideHold()).OnChange(func() {
				*field(&s.set) = int(math.Round(f.Peek()))
				s.saveSoon(key)
			})
		}, floatingWords)
	}
	slider("floating-lyrics-size", locales.AppearanceTextSize(), locales.FloatingLyricsSizeValue,
		func(st *settings.Settings) *int { return &st.FloatingLyricsSize }, settings.MinFloatingLyricsSize, settings.MaxFloatingLyricsSize, settings.FloatingLyricsSizeStep)
	slider("floating-lyrics-opacity", locales.FloatingLyricsOpacity(), locales.LyricStyleSettingsSizePercent,
		func(st *settings.Settings) *int { return &st.FloatingLyricsOpacity }, settings.MinFloatingLyricsOpacity, 100, settings.FloatingLyricsOpacityStep)
	slider("floating-lyrics-backdrop", locales.FloatingLyricsBackdrop(), locales.LyricStyleSettingsSizePercent,
		func(st *settings.Settings) *int { return &st.FloatingLyricsBackdrop }, 0, 100, settings.FloatingLyricsOpacityStep)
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
	chosen := ui.NewSignal(labels[at])
	s.selectOf(chosen, labels).Style(s.lk.wideField(200)).Key("floating-lyrics-color").Label(locales.LibraryTagsColour()).OnChange(func() {
		switch slices.Index(labels, chosen.Peek()) {
		case 0:
			s.set.FloatingLyricsColor = ""
		case 1:
			s.set.FloatingLyricsColor = settings.FloatingLyricsWhite
		case 2:
			s.set.FloatingLyricsColor = hexColor(s.lk.accentRaw)
		}
		delete(s.wells, "floating-lyrics-color-well")
		s.save()
	})
	if at != 2 {
		return
	}
	current := s.lk.accent
	if v, ok := parseColor(s.set.FloatingLyricsColor); ok {
		current = col(v)
	}
	s.colorControl("floating-lyrics-color-well", locales.FloatingLyricsOwnColour(), current, func(hex string) { s.set.FloatingLyricsColor = hex })
}
