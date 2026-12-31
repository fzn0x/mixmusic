package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/app"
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
	type armed struct {
		wait time.Duration
		fire func()
	}
	var timers []armed
	themeAfter = func(d time.Duration, f func()) *time.Timer {
		timers = append(timers, armed{d, f})
		return time.NewTimer(time.Hour)
	}
	t.Cleanup(func() {
		themeClock, setAppearance, themeAfter = was, func(mygo.ThemeSource) {}, time.AfterFunc
	})
	s := newTestShell(t)
	t.Cleanup(s.closeThemeHours)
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
	// The timer looks again within a quarter hour, though the hour is 9 hours
	// away: as it fires before the hour, as after a computer's sleep, the
	// window stays as it is and looks again; past the hour, it wears the
	// other theme.
	if len(timers) == 0 || timers[len(timers)-1].wait > themeCheck {
		t.Fatalf("the timers wait %v", timers)
	}
	fire := func(h, m int) {
		themeClock = func() time.Time { return time.Date(2027, 1, 1, h, m, 1, 0, time.Local) }
		timers[len(timers)-1].fire()
		drain(s)
	}
	source = nil
	armedBefore := len(timers)
	fire(17, 59)
	if got := s.set.ActiveTheme(s.lk.systemDark); got != "daylight" || len(source) != 0 || len(timers) != armedBefore+1 {
		t.Errorf("before the hour, the theme is %q, the title bar went %v, and %d timers were armed", got, source, len(timers)-armedBefore)
	}
	fire(18, 0)
	if got := s.set.ActiveTheme(s.lk.systemDark); got != "midnight" || len(source) == 0 || source[len(source)-1] != mygo.ThemeDark {
		t.Errorf("past the hour, the theme is %q, the title bar went %v", got, source)
	}
	// Two equal hours leave the title bar to the computer.
	st = s.svc.Preferences.Get()
	st.ThemeHours.Light = st.ThemeHours.Dark
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	source = nil
	s.refresh()
	drain(s)
	if len(source) == 0 || source[len(source)-1] != mygo.ThemeSystem {
		t.Errorf("with equal hours, the title bar went %v", source)
	}
	st.ThemeHours.Light = "06:00"
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	// A colour file of one mode decides the mode: no timer, even from a tick
	// that comes late, and no hours in Settings.
	s.setPref(func(st *settings.Settings) { st.ColorSource = settings.ColorsFile })
	s.colorFile = app.ColorFileStatus{Colors: testColors(t, "pywal-light.json")}
	s.restyle()
	s.themeHourTick()
	if s.themeHour != nil {
		t.Error("a colour file of one mode keeps a timer")
	}
	show(s, tt, "/settings/appearance")
	if tt.HasText(locales.AppearanceThemeHours()) {
		t.Error("Settings offers the hours under a colour file of one mode")
	}
	s.colorFile = app.ColorFileStatus{}
	s.setPref(func(st *settings.Settings) { st.ColorSource = settings.ColorsTheme })
	s.restyle()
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
