package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 71, (*shell).batteryRow) }

// batteryRow eases the effects off while the computer runs on battery
// (battery.go), in Settings › Appearance › Colour and type, after Wavy
// progress bar. Its description says so while the computer does.
func (s *shell) batteryRow(c *ui.Context) {
	state := ""
	if s.svc.System.OnBattery() {
		state = "battery"
	}
	s.row(c, locales.LighterBatteryTitle(), locales.LighterBatteryDescription(state), func() {
		if s.switchOf(c.Key("lighter-battery"), &s.set.LighterOnBattery).Label(locales.LighterBatteryTitle()).Changed() {
			s.save()
		}
	}, "battery", "power", "saver", "motion", "blur", "visualizer")
}
