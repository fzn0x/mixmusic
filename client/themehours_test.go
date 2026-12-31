package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestThemeHoursWear wears the dark theme in its hours and the light one the
// rest of the day, whatever the computer's mode, offers the hours in Settings
// once the themes follow, and has a timer for the next change (#1852).
func TestThemeHoursWear(t *testing.T) {
	was := themeClock
	t.Cleanup(func() { themeClock = was })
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
	}{{21, "midnight"}, {9, "daylight"}} {
		themeClock = func() time.Time { return time.Date(2027, 1, 1, c.hour, 0, 0, 0, time.Local) }
		s.refresh()
		drain(s)
		if got := s.set.ActiveTheme(s.lk.systemDark); got != c.theme {
			t.Errorf("at %d:00 the theme is %q, not %q", c.hour, got, c.theme)
		}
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
}
