package main

// The output device: which of this computer's audio devices MixMusic's own
// player plays on, as Settings › Playback chooses it, and the device
// button beside the volume in the player bar. outputChoices and
// outputMenu are what any place that offers the choice shows, as the mini
// player's panel can.

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// outputDevicesKey is the key the output devices load at.
const outputDevicesKey = "output-devices"

// outputChoice is one of the places MixMusic's own player can play: the
// system's default device, a device of this computer, or the device
// chosen, while it isn't there.
type outputChoice struct {
	// Device is what the settings keep of it: none for the system's
	// default.
	Device settings.OutputDevice
	// Label names it, Detail tells more: the device the system's default is
	// now, or that the device chosen isn't connected.
	Label, Detail string
	// Chosen is set on the choice of the settings.
	Chosen bool
}

// title is the choice's label with its detail, on one line, as a select
// shows it.
func (o outputChoice) title() string {
	if o.Detail == "" {
		return o.Label
	}
	return o.Label + " · " + o.Detail
}

// outputChoices lists where MixMusic's own player can play: the system's
// default, then each output device by name, those of one name told apart
// by a number, and the device chosen, while it isn't among them, but an
// ASIO driver, which asioChoices lists. Until the devices are listed, the
// device chosen stands for itself. A phone's own output is its system's
// default, which the first choice stands for.
func outputChoices(devices []app.OutputDevice, listed bool, chosen settings.OutputDevice) []outputChoice {
	def := outputChoice{Label: locales.OutputChoiceSystemDefault(), Chosen: chosen.ID == ""}
	names := map[string]int{}
	for _, d := range devices {
		names[d.Name]++
		if d.Default {
			def.Detail = d.Name
		}
	}
	out := []outputChoice{def}
	seen := map[string]int{}
	found := false
	for _, d := range devices {
		if d.ID == output.PhoneDevice {
			continue
		}
		label := d.Name
		if names[d.Name] > 1 {
			seen[d.Name]++
			label = fmt.Sprintf("%s · %d", d.Name, seen[d.Name])
		}
		on := chosen.ID != "" && d.ID == chosen.ID
		found = found || on
		out = append(out, outputChoice{Device: settings.OutputDevice{ID: d.ID, Name: d.Name}, Label: label, Chosen: on})
	}
	if chosen.ID != "" && !found && !chosen.PlaysASIO() {
		c := outputChoice{Device: chosen, Label: chosen.Name, Chosen: true}
		if c.Label == "" {
			c.Label = locales.OutputChoiceChosen()
		}
		if listed {
			c.Detail = locales.OutputChoiceNotConnected()
		}
		out = append(out, c)
	}
	return out
}

// outputDevices is the output devices, as they loaded last.
func (s *shell) outputDevices() *loaded[[]app.OutputDevice] {
	return fetch(s, outputDevicesKey, s.svc.Player.OutputDevices)
}

// chooseOutput has MixMusic's own player play on the device d, the system's
// default for none, from where the track is.
func (s *shell) chooseOutput(d settings.OutputDevice) {
	if d.ID == s.set.OutputDevice.ID {
		return
	}
	s.set.OutputDevice = d
	s.save()
}

// outputAside tells why what plays now doesn't play on the output device,
// "" when it does: a cast device, or Spotify's own player, plays it.
func (s *shell) outputAside() string {
	if d, on := s.svc.Player.CastingTo(); on {
		return locales.OutputChoiceAsideCast(d.Name)
	}
	if src := s.st.Source; src != nil && src.Mode != player.ModeStream {
		if src.Mode == player.ModeConnect {
			return locales.OutputChoiceAsideConnect()
		}
		return locales.OutputChoiceAsideSystem()
	}
	return ""
}

// outputMenu lists the choices of outputChoices in a menu, the one chosen
// checked, and the ASIO driver chosen, by its name, with its own settings,
// and why what plays now doesn't play there, if it doesn't.
func (s *shell) outputMenu(m *ui.Menu) {
	devices := s.outputDevices()
	if aside := s.outputAside(); aside != "" {
		m.Item(aside).Disabled(true)
		m.Separator()
	} else {
		s.exclusiveMenu(m)
	}
	for _, o := range s.placesToPlay(devices) {
		item := m.Item(o.Label).Radio(o.Chosen)
		s.menuWords(item, o.Label, o.Detail, "", false)
		item.OnClick(func() { s.chooseOutput(o.Device) })
	}
	s.asioPanelMenu(m)
	switch {
	case !devices.done:
		m.Item(locales.OutputChoiceLooking()).Disabled(true)
	case devices.err != nil:
		m.Item(errorText(devices.err)).Disabled(true)
	}
}

// placesToPlay are the choices of outputChoices of the devices, and the
// ASIO driver chosen, which a menu names alone (asioChoices).
func (s *shell) placesToPlay(devices *loaded[[]app.OutputDevice]) []outputChoice {
	drivers, listed := s.asioListed()
	return append(outputChoices(devices.value, devices.done && devices.err == nil, s.set.OutputDevice),
		asioChoices(drivers, listed, s.set.OutputDevice, false)...)
}

// outputLabel names the output device chosen, for the device button: the
// system's default, or the device, which plays the default in its place
// while it isn't there.
func (s *shell) outputLabel() string {
	return outputButtonLabel(s.set.OutputDevice, s.svc.Player.OutputFallback())
}

// outputButtonLabel names the device d for the device button, while the
// system's default plays in its place or not: an ASIO driver that can't
// play isn't "not connected", and its menu says why (asio.go).
func outputButtonLabel(d settings.OutputDevice, fallback bool) string {
	switch {
	case d.ID == "":
		return locales.OutputChoiceButton(locales.OutputChoiceSystemDefault())
	case fallback && !d.PlaysASIO():
		return locales.OutputChoiceButtonFallback(d.Name)
	}
	return locales.OutputChoiceButton(d.Name)
}

// roomOutput is the width the device button needs beside the others in
// the player bar, with its gap.
const roomOutput = 36

// outputRoom is the device button's room in the player bar: the room its
// side has to spare with every other button at its full size, which a box
// that grows into it measures, as the first of the side. The room follows
// the box as it lays out: ver counts the times it changed, for the buttons
// that give way to each other to follow (outputButton).
func (s *shell) outputRoom() *outputSlot {
	room := ui.Box().Key("output-room").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MarginEnd(-4))
	slot := &outputSlot{ver: ui.NewSignal(0)}
	size := room.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(w, _ float32) {
		slot.free = w
		slot.ver.Set(slot.ver.Peek() + 1)
	})
	return slot
}

// outputSlot is the device button's room, and whether it showed.
type outputSlot struct {
	// ver counts the changes of the room, and of the buttons that share it,
	// which read it in their bindings. The user chooses the order they are
	// made in (#588), so the device button may run after those that give way
	// to it.
	ver *ui.Signal[int]
	// free is the room beside the buttons that show: as measured, and until
	// it is measured again, less what a button took as it came, and with
	// what one gave back as it went (take).
	free  float32
	shown bool
	// moon tells that the sleep timer's button showed with no timer: it
	// gives way to the device button (sleeptimer.go).
	moon bool
	// comments tells that the comments' button showed, which gives way to
	// the device button too, and commentsWait that it waits for room: the
	// moon gives way to it (comments.go).
	comments, commentsWait bool
	// badge is the room of the quality's badge (qualitybadge.go), which isn't
	// this one: the badge has what the seek bar and what plays give up.
	badge *barBadge
	// off tells that the user hid the device button (#588), which then
	// keeps the moon from giving way to it.
	off bool
}

// take keeps free as a button of width w, which showed or not, now shows
// or not, in the frames before the room is measured with that.
func (o *outputSlot) take(was, now bool, w float32) {
	switch {
	case now && !was:
		o.free -= w
	case was && !now:
		o.free += w
	}
}

// tell has the buttons share the room again as the one that shown tells of
// comes or goes: those made before it ran without knowing, and when one
// takes the place of another as wide, the room measures the same.
func (o *outputSlot) tell(shown *ui.Memo[bool]) {
	ui.Watch(shown.Get, func(now, was bool) {
		if now != was {
			o.ver.Set(o.ver.Peek() + 1)
		}
	})
}

// fits reports whether the device button fits beside the others: once
// there is room for it and a little more, and while it showed, until none
// is left, so that it doesn't come and go as it takes the room.
func (o *outputSlot) fits() bool {
	if o.shown {
		return o.free >= 1
	}
	return o.free >= roomOutput+4
}

// outputChoice reports whether there is a choice of output device to make,
// which the device button offers: while MixMusic's own player is there,
// as deviceChoice tells. It lists the devices whatever the room, so that
// they're there once the room is. A phone's choice is in its settings
// alone.
func (s *shell) outputChoice() bool {
	if !settings.NativeAudio || onPhone {
		return false
	}
	return s.deviceChoice()
}

// deviceChoice reports whether there is a choice of output device to make:
// more than one device, or a device chosen. A phone has one while a USB
// DAC is plugged in, or chosen, which Android 14 and later play to
// bit-perfect (#1198), or MixMusic's own driver (#1209); an iPhone's
// system routes its audio, and it never asks for the devices.
func (s *shell) deviceChoice() bool {
	if onPhone && !settings.ExclusiveModes {
		return false
	}
	devices := s.outputDevices()
	return s.set.OutputDevice.ID != "" || len(devices.value) > 1
}

// outputButton is the device button beside the volume, where the player
// bar has room for it: its menu chooses the output device, and a click
// looks for the devices again, for the next time it opens. It's in the
// accent while a device is chosen. Its slot is there without it, so that
// the controls after it keep what they hold as it comes and goes.
func (s *shell) outputButton(room *outputSlot) {
	shown := ui.NewMemo(func() bool {
		room.ver.Get()
		s.prefs.Get()
		choice, was := s.outputChoice(), room.shown
		room.shown = choice && room.fits()
		room.take(was, room.shown, roomOutput)
		return room.shown
	})
	room.tell(shown)
	// Without the button, no gap before it.
	slot := ui.Row().Key("output-slot").Style(style.NoShrink(true), style.MarginEnd(func() float32 {
		if shown.Get() {
			return 0
		}
		return -4
	}))
	slot.Children(func() {
		ui.Show(shown, func() {
			b := s.iconButtonLive("output", is("speaker"), func() string { s.prefs.Get(); return s.outputLabel() },
				func() bool { return s.prefs.Get().OutputDevice.ID != "" }, 18)
			s.menuOn(b, s.outputMenu)
			asksAsMenuOpens(b, func() { s.refetch(outputDevicesKey) })
		})
	})
}

// followDevices looks for the output devices again as one is plugged in or
// out, on a phone, whose settings offer a USB DAC while it's plugged in.
func (s *shell) followDevices() func() {
	if !onPhone || !settings.ExclusiveModes {
		return func() {}
	}
	return s.a.OnOutputDevices(func() { s.update(func() { s.refetch(outputDevicesKey) }) })
}

// followOutput tells, in a notice, when the device chosen goes away and
// the system's default plays, and when it plays there again, and looks
// for the devices again then.
func (s *shell) followOutput() func() {
	return s.a.OnOutputDevice(func(note string) {
		s.update(func() {
			s.refetch(outputDevicesKey)
			s.tell(player.Notice{Message: note})
		})
	})
}
