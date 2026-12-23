package main

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 5, (*shell).outputDeviceRow) }

// outputDeviceRow chooses the device MixMusic's own player plays on, in
// Settings › Playback › Sound: the system's default, or a device by name,
// or, on Windows, an ASIO driver, which the section then sets up
// under it, with Steinberg's logo (asio.go): while it offers them, a
// search that finds the row finds them too. A phone shows it while a USB
// DAC is plugged in, or chosen, which Android 14 and later play to
// bit-perfect (#1198): its system routes its audio otherwise, to
// headphones, Bluetooth or AirPlay.
func (s *shell) outputDeviceRow() {
	if onPhone && !s.deviceChoice() {
		return
	}
	chosen := s.set.OutputDevice
	description := outputDescription()
	switch {
	case chosen.PlaysASIO():
		// An ASIO driver plays to its device alone, or says why not.
		if status := exclusiveStatus(asioPlaying(s)); status != "" {
			description = status
		}
	case chosen.ID != "" && s.svc.Player.OutputFallback():
		description = locales.OutputDescriptionGone(chosen.Name)
	}
	drivers, driversListed := s.asioListed()
	words := []string{"speakers", "headphones", "sound card", "dac", "audio device"}
	asio := asioShown(drivers, chosen)
	if asio {
		words = append(append(words, asioWords...), locales.AsioNote(), locales.AsioOutputs(), locales.AsioPanel())
	}
	if !s.findable(locales.OutputDevice(), description, words...) {
		return
	}
	s.show(func() {
		s.outputDeviceControl(description, drivers, driversListed)
		if asio {
			s.asioSettings(drivers)
		}
	})
}

// outputDeviceControl is the row of Output device, with description: the
// list of the devices, and the ASIO drivers after them, and the button
// that looks for them again.
func (s *shell) outputDeviceControl(description string, drivers []output.ASIODriver, driversListed bool) {
	s.rowOf(locales.OutputDevice(), description, func() {
		devices := s.outputDevices()
		choices := append(outputChoices(devices.value, devices.done && devices.err == nil, s.set.OutputDevice),
			asioChoices(drivers, driversListed, s.set.OutputDevice, true)...)
		titles := make([]string, len(choices))
		chosen := ""
		for i, o := range choices {
			titles[i] = o.title()
			if o.Chosen {
				chosen = titles[i]
			}
		}
		// In a window as narrow as a phone's, the menu gives up width to
		// the button beside it, which would run past the row's end (#1117).
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, titles).Style(style.Width(260), style.MinWidth(120), style.Shrink(1)).Label(locales.OutputDevice()).Changed() {
			if i := slices.Index(titles, chosen); i >= 0 {
				s.chooseOutput(choices[i].Device)
			}
		}
		s.iconButton("output-again", "refresh", locales.OutputLookAgain(), false, 16).OnClick(func() {
			s.refetch(outputDevicesKey)
			s.refetch(asioDriversKey)
		})
	})
}

// outputDescription tells what the output device does, in Settings ›
// Playback.
func outputDescription() string { return locales.OutputDescription() }
