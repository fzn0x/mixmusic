package settings

import (
	"testing"
	"time"
)

// TestThemeHours shows the dark theme from its hour to the light one's,
// across midnight too, only where the themes follow and go by the hours, and
// tells when they change next (#1852).
func TestThemeHours(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2027, 1, 1, h, m, 0, 0, time.Local) }
	a := Default().Appearance
	a.FollowSystem, a.ThemeHours = true, ThemeHours{On: true, Dark: "18:00", Light: "06:00"}
	for _, c := range []struct {
		h, m int
		dark bool
	}{{17, 59, false}, {18, 0, true}, {23, 30, true}, {0, 0, true}, {5, 59, true}, {6, 0, false}, {12, 0, false}} {
		if got := a.DarkAt(at(c.h, c.m), !c.dark); got != c.dark {
			t.Errorf("at %02d:%02d the dark theme shows: %v", c.h, c.m, got)
		}
	}
	day := a
	day.ThemeHours.Dark, day.ThemeHours.Light = "09:00", "17:00"
	if !day.DarkAt(at(12, 0), false) || day.DarkAt(at(20, 0), true) {
		t.Error("hours within one day")
	}
	if next := a.NextThemeHour(at(20, 0)); !next.Equal(at(0, 0).AddDate(0, 0, 1).Add(6 * time.Hour)) {
		t.Errorf("at 20:00 the themes change next at %v", next)
	}
	if next := a.NextThemeHour(at(10, 0)); !next.Equal(at(18, 0)) {
		t.Errorf("at 10:00 the themes change next at %v", next)
	}
	// The computer's mode decides where the themes don't go by the hours.
	off := a
	off.ThemeHours.On = false
	if !off.DarkAt(at(12, 0), true) || !off.NextThemeHour(at(12, 0)).IsZero() {
		t.Error("without the hours, the computer's mode doesn't decide")
	}
	s := Default()
	s.ThemeHours = ThemeHours{On: true, Dark: "25:00", Light: "x"}
	if c := s.Clean().ThemeHours; !c.On || c.Dark != "18:00" || c.Light != "06:00" {
		t.Errorf("hours that aren't are %+v", c)
	}
}
