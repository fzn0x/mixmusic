package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// TestBatteryRow turns Lighter effects on battery on and off from Settings
// › Appearance › Colour and type, after Wavy progress bar: on at first,
// saved as lighterOnBattery, found by a search for "battery", and its
// description adds that the computer runs on battery while it does, as the
// app finds, with no restart (#675).
func TestBatteryRow(t *testing.T) {
	s, plug := batteryShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	if !s.svc.Preferences.Get().LighterOnBattery {
		t.Fatal("off at first")
	}
	focused := func() bool {
		return tt.Focused("Lighter effects on battery") && !tt.Focused(locales.LighterBatteryDescription(""))
	}
	for i := 0; i < 300 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach the switch: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	var above float32
	for _, text := range []string{"Wavy progress bar", "Lighter effects on battery", locales.LighterBatteryDescription("")} {
		r, ok := tt.Find(text)
		if !ok || r.H <= 0 || r.Y <= above {
			t.Fatalf("Settings › Appearance shows %q out of place, at %v: %q", text, r, tt.Texts())
		}
		above = r.Y
	}
	if tt.HasText(locales.LighterBatteryDescription("battery")) {
		t.Error("the description says the computer runs on battery while it is plugged in")
	}
	plug(true)
	s.drain()
	tt.Frame()
	if !tt.HasText(locales.LighterBatteryDescription("battery")) || !s.saving() {
		t.Errorf("on battery, the description doesn't say so: %q", tt.Texts())
	}
	for _, want := range []bool{false, true} {
		tt.Key(0, ui.KeySpace)
		s.drain()
		tt.Frame()
		if got := s.svc.Preferences.Get().LighterOnBattery; got != want {
			t.Errorf("the switch saved lighterOnBattery %v, not %v", got, want)
		}
		s.refresh()
		if got := s.saving(); got != want {
			t.Errorf("with the switch %v on battery, the effects ease off %v", want, got)
		}
	}
	for _, q := range []string{"battery", "saver", "motion"} {
		show(s, tt, settingsPath("", q))
		if !tt.HasText("Lighter effects on battery") {
			t.Errorf("searching %q doesn't find the row: %q", q, tt.Texts())
		}
	}
}
