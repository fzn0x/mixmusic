package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestThemeHoursWear wears the dark theme in its hours and the light one the
// rest of the day, whatever the computer's mode, offers the hours in Settings
// once the themes follow, and has a timer for the next change (#1852).
func TestThemeHoursWear(t *testing.T) {
	was := themeClock
	var source []mygo.ThemeSource
	setAppearance = func(s mygo.ThemeSource) { source = append(source, s) }
	t.Cleanup(func() { themeClock, setAppearance = was, func(mygo.ThemeSource) {} })
	s := newTestShell(t)
	tt := tester(t, s)
	st := s.svc.Preferences.Get()
	st.FollowSystem, st.LightTheme, st.DarkTheme = true, "daylight", "midnight"
	st.ThemeHours = settings.ThemeHours{On: true, Dark: "18:00", Light: "06:00"}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		hour  int
		theme string
		bar   mygo.ThemeSource
	}{{21, "midnight", mygo.ThemeDark}, {9, "daylight", mygo.ThemeLight}} {
		themeClock = func() time.Time { return time.Date(2027, 1, 1, c.hour, 0, 0, 0, time.Local) }
		source = nil
		s.refresh()
		drain(s)
		if got := s.set.ActiveTheme(s.lk.systemDark); got != c.theme {
			t.Errorf("at %d:00 the theme is %q, not %q", c.hour, got, c.theme)
		}
		if len(source) == 0 || source[len(source)-1] != c.bar || slices.Contains(source, mygo.ThemeSystem) {
			t.Errorf("at %d:00 the title bar went %v, not %v", c.hour, source, c.bar)
		}
	}
	// The timer, as it fires past the hour, has the other theme worn; before
	// it, as after a computer's sleep, it looks again later.
	themeClock = func() time.Time { return time.Date(2027, 1, 1, 17, 59, 0, 0, time.Local) }
	s.themeHourTick()
	if got := s.set.ActiveTheme(s.lk.systemDark); got != "daylight" || s.themeHour == nil {
		t.Errorf("before the hour, the theme is %q", got)
	}
	themeClock = func() time.Time { return time.Date(2027, 1, 1, 18, 0, 1, 0, time.Local) }
	s.themeHourTick()
	if got := s.set.ActiveTheme(s.lk.systemDark); got != "midnight" {
		t.Errorf("past the hour, the theme is %q", got)
	}
	if s.themeHour == nil {
		t.Error("no timer for the next hour")
	}
	st.ThemeHours.On = false
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	if s.themeHour != nil {
		t.Error("a timer without the hours")
	}
	st.ThemeHours.On = true
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	show(s, tt, "/settings/appearance")
	if !tt.HasText(locales.AppearanceThemeHours()) || !tt.HasText(locales.AppearanceThemeHoursDark()) {
		t.Errorf("Settings doesn't offer the hours: %q", tt.Texts())
	}
	// A window that closed arms no timer as a refresh comes after.
	s.closeThemeHours()
	s.refresh()
	drain(s)
	if s.themeHour != nil {
		t.Error("a closed window keeps a timer")
	}
}
