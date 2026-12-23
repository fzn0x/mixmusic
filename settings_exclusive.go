package main

import (
	"runtime"
	"slices"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Exclusive mode in Settings › Playback › Sound, under Output device
// (#658, #659): its switch, which asks first, greyed out while the
// system's default plays, and how it plays; and the parts of the settings
// it sets aside, shown faded, with why. On Linux, the devices listed while
// it's on are each card's raw devices too, which it plays on alone. On
// Android 14 and later it plays to a USB DAC bit-perfect (#1198), and
// says first that a DAC with no volume of its own plays at full volume;
// elsewhere through MixMusic's own driver (#1209), at MixMusic's volume
// times Android's media volume, which it says first too.

func init() { addSettings(soundRows, 7, (*shell).exclusiveRow) }

// exclusiveRow takes the output device chosen to itself, or not. It shows
// where the system can: on computers, and on an Android phone while it
// shows Output device, as a USB DAC is plugged in or chosen; not while an
// ASIO driver is chosen, which plays so whatever it says, as Output
// device's row tells (asio.go).
func (s *shell) exclusiveRow() {
	if !settings.ExclusiveModes || onPhone && !s.deviceChoice() || s.set.OutputDevice.PlaysASIO() {
		return
	}
	device := s.set.OutputDevice
	none := device.ID == ""
	description := exclusiveRowWords(s.svc.Player.Exclusive(), none, s.set.ExclusiveMode, runtime.GOOS, onPhone)
	ask := exclusiveAskBody(runtime.GOOS, onPhone)
	s.row(locales.ExclusiveTitle(), description, func() {
		on := s.set.ExclusiveMode
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if !s.switchOf(&on).Label(locales.ExclusiveTitle()).Disabled(none).Changed() || none {
			return
		}
		if !on {
			s.set.ExclusiveMode = false
			s.save()
			s.refetch(outputDevicesKey)
			return
		}
		name := deviceName(device)
		s.ask(locales.ExclusiveAskTitle(name), ask(name), locales.ExclusiveAskOk(), func() {
			s.set.ExclusiveMode = true
			s.save()
			s.refetch(outputDevicesKey)
		})
	}, "bit-perfect", "bitperfect", "wasapi", "hog", "alsa", "dac", "usb", "exclusive")
}

// exclusiveRowWords is the row's words under its title: on Android, that
// Android didn't take a USB DAC back from MixMusic's own driver, whatever
// else, as other apps don't play to it until it's plugged in again
// (#1209); that a device is to be chosen, where none is; how the player
// plays on the device while the switch is on, once an output told it;
// else what the switch does, for the system.
func exclusiveRowWords(x app.Exclusive, none, on bool, goos string, phone bool) string {
	switch status := exclusiveStatus(x); {
	case x.NotBack != "":
		return locales.ExclusiveUsbNotBack(x.NotBack)
	case none:
		return locales.ExclusiveNeedsDevice()
	case on && status != "":
		return status
	}
	return exclusiveDescription(goos, phone)
}

// exclusiveDescription is the row's words under its title, for the system,
// as exclusiveAskBody picks the dialog's: Android's, Linux's, and the other
// computers'.
func exclusiveDescription(goos string, phone bool) string {
	switch {
	case phone:
		return locales.ExclusiveDescriptionPhone()
	case goos == "linux":
		return locales.ExclusiveDescriptionLinux()
	}
	return locales.ExclusiveDescription()
}

// exclusiveAskBody is the words of the dialog that asks before exclusive
// mode turns on, for the system: Android's, which sends the sound to a USB
// DAC as it is; Linux's, where only a card's raw device is had alone and
// the sound server's devices are shared; and the other computers', where
// the device is taken from every other app, Spotify played in MixMusic
// among them.
func exclusiveAskBody(goos string, phone bool) func(device string) string {
	switch {
	case phone:
		return locales.ExclusiveAskBodyPhone
	case goos == "linux":
		return locales.ExclusiveAskBodyLinux
	}
	return locales.ExclusiveAskBody
}

// asideOpacity is how faded a part of the settings set aside shows.
const asideOpacity = 0.5

// exclusiveAside are the parts of the settings exclusive mode sets aside,
// by place and order, as addSettings registered them: the speed, with
// the pitch of songs and Keep the pitch, which are rows of its group, the
// sound mood, the equalizer, the reverb and the echo, the crossfade and
// its albums kept gapless, Even loudness, Volume levelling, and balance,
// mono, crossfeed and width. A part added later that changes the samples
// is listed here too, as settings.SetAside sets it aside.
var exclusiveAside = map[string][]int{
	"playback": {30, 32, 50, 51, 52},
	soundRows:  {20, 25, 30, 40, 52, 53, 56, 57},
}

// asideIf builds the part of place at order, faded, with why, while
// exclusive mode, or an ASIO driver, sets it aside.
func (s *shell) asideIf(place string, order int, build func()) {
	if s.asideWhy != "" || !s.set.PlaysExclusive() || !slices.Contains(exclusiveAside[place], order) {
		build()
		return
	}
	s.asideWhy = locales.ExclusiveAside()
	if s.set.OutputDevice.PlaysASIO() {
		s.asideWhy = locales.AsioAside()
	}
	defer func() { s.asideWhy = "" }()
	build()
}
