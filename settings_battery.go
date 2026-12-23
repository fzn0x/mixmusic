package main

import (
	"runtime"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 71, (*shell).batteryRow) }

// batteryRow eases the effects off while the computer runs on battery
// (battery.go), in Settings › Appearance › Colour and type, after Wavy
// progress bar. Its description says so while the computer does.
func (s *shell) batteryRow() {
	state := ""
	if s.svc.System.OnBattery() {
		state = "battery"
	}
	s.row(locales.LighterBatteryTitle(), batteryWords(state), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LighterOnBattery).Label(locales.LighterBatteryTitle()).Changed() {
			s.save()
		}
	}, "battery", "power", "saver", "motion", "blur", "visualizer")
}

// batteryWords describes what the row eases off: on a phone or a tablet it
// says this device, on a Mac it names the notch's bars, which no other
// system has, and elsewhere it says this computer (#1300).
func batteryWords(state string) string {
	switch {
	case onPhone:
		return locales.LighterBatteryDescriptionDevice(state)
	case onAMac():
		return locales.LighterBatteryDescriptionNotch(state)
	}
	return locales.LighterBatteryDescription(state)
}

// onAMac tells whether MixMusic runs on a Mac, the one system with a notch.
func onAMac() bool { return runtime.GOOS == "darwin" }
