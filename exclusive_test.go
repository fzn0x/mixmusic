package main

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestExclusiveChanges says "bit-perfect" only while nothing changes the
// samples of what plays on a device MixMusic has to itself, and names
// what does: the rate converted, MixMusic's volume below full where the
// device plays none, a 5.1 track mixed down, and samples the device's
// don't hold. Through MixMusic's own driver of USB DACs (#1209), it names
// the USB Audio Class, and says bit-perfect at full volume: MixMusic's
// times Android's media volume; or at any, on a DAC that plays it itself.
func TestExclusiveChanges(t *testing.T) {
	dac := settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	sixteen := output.Mode{Exclusive: true, Bits: 16, Rate: output.Rate, Channels: 2, DeviceVolume: true}
	twentyFour := sixteen
	twentyFour.Bits = 24
	float := output.Mode{Exclusive: true, Bits: 32, Float: true, Rate: output.Rate, Channels: 2}
	flac := audio.Format{Codec: "FLAC", SampleRate: 48000, BitDepth: 16, Channels: 2}
	cd := audio.Format{Codec: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}
	hires := audio.Format{Codec: "FLAC", SampleRate: 48000, BitDepth: 24, Channels: 2}
	opus := audio.Format{Codec: "Opus", SampleRate: 48000, Channels: 2}
	surround := audio.Format{Codec: "E-AC-3", SampleRate: 48000, Channels: 6}
	cdRate := sixteen
	cdRate.Rate = 44100
	doubled := twentyFour
	doubled.Rate = 88200
	phoneDAC := output.Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, DeviceVolume: true}
	hiresPhone := audio.Format{Codec: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}
	driverDAC := output.Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, USB: 2, Media: 1}
	cdDriver := output.Mode{Exclusive: true, Bits: 16, Rate: 44100, Channels: 2, USB: 2, Media: 1}
	halfMedia := driverDAC
	halfMedia.Media = 0.5
	// A DAC with a volume of its own, which the driver sets, and one that
	// doesn't go as low as the volume.
	ownVolume := halfMedia
	ownVolume.DeviceVolume = true
	tooLow := ownVolume
	tooLow.SamplesDown = true
	// A dongle of USB Audio Class 1, at full speed, in 24 bits in 3 bytes.
	classOne := output.Mode{Exclusive: true, Bits: 24, Rate: 48000, Channels: 2, USB: 1, Media: 1}
	for _, c := range []struct {
		name string
		mode output.Mode
		l    audio.Loaded
		want string
	}{
		{"16 bits on 16", sixteen, audio.Loaded{Format: flac, Gain: 1, Volume: 0.5}, "USB DAC alone, at 48 kHz, 16-bit: bit-perfect"},
		{"16 bits on 24", twentyFour, audio.Loaded{Format: flac, Gain: 1}, "USB DAC alone, at 48 kHz, 24-bit: bit-perfect"},
		{"24 bits on 16", sixteen, audio.Loaded{Format: hires, Gain: 1}, "USB DAC alone, at 48 kHz, 16-bit: rounded to 16 bits"},
		{"a CD's rate", sixteen, audio.Loaded{Format: cd, Gain: 1}, "USB DAC alone, at 48 kHz, 16-bit: converted to 48 kHz"},
		{"Opus on floats", float, audio.Loaded{Format: opus, Gain: 1, Volume: 1}, "USB DAC alone, at 48 kHz, 32-bit floating point: bit-perfect"},
		{"MixMusic's volume", float, audio.Loaded{Format: hires, Gain: 0.25, Volume: 0.8}, "USB DAC alone, at 48 kHz, 32-bit floating point: volume at 80%"},
		{"5.1 on two", twentyFour, audio.Loaded{Format: surround, Gain: 1}, "USB DAC alone, at 48 kHz, 24-bit: mixed down to stereo, rounded to 24 bits"},
		// At the track's own rate, a CD's reaches the device as it is; where
		// the device takes a higher one in its place, it is converted.
		{"a CD at its rate", cdRate, audio.Loaded{Format: cd, Gain: 1}, "USB DAC alone, at 44.1 kHz, 16-bit: bit-perfect"},
		{"a CD at 88.2 kHz", doubled, audio.Loaded{Format: cd, Gain: 1}, "USB DAC alone, at 88.2 kHz, 24-bit: converted to 88.2 kHz"},
		// A phone's DAC, bit-perfect on Android 14 (#1198), whose volume
		// Android sets, as the phone's buttons move it.
		{"hi-res on a phone's DAC", phoneDAC, audio.Loaded{Format: hiresPhone, Gain: 1, Volume: 0.3}, "USB DAC alone, at 96 kHz, 24-bit: bit-perfect"},
		// MixMusic's own driver, at MixMusic's volume times Android's
		// media volume, here at its top (#1209).
		{"the driver at full volume", driverDAC, audio.Loaded{Format: hiresPhone, Gain: 1, Volume: 1},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: bit-perfect at full volume"},
		{"the driver below it", driverDAC, audio.Loaded{Format: hiresPhone, Gain: 0.25, Volume: 0.8},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: volume at 80%"},
		// Android's media volume plays too, times MixMusic's.
		{"the driver at half the media volume", halfMedia, audio.Loaded{Format: hiresPhone, Gain: 1, Volume: 1},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: volume at 50%"},
		{"the driver below both", halfMedia, audio.Loaded{Format: hiresPhone, Gain: 0.25, Volume: 0.8},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: volume at 40%"},
		{"the driver below both, on the DAC's own volume", ownVolume, audio.Loaded{Format: hiresPhone, Gain: 0.25, Volume: 0.8},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: bit-perfect"},
		{"the driver below what the DAC goes to", tooLow, audio.Loaded{Format: hiresPhone, Gain: 0.25, Volume: 0.8},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: volume at 40%"},
		{"a CD at 96 kHz through the driver", driverDAC, audio.Loaded{Format: cd, Gain: 1, Volume: 1},
			"USB DAC alone through USB Audio Class 2, at 96 kHz, 24-bit: converted to 96 kHz"},
		{"a CD through the driver", cdDriver, audio.Loaded{Format: cd, Gain: 1, Volume: 1},
			"USB DAC alone through USB Audio Class 2, at 44.1 kHz, 16-bit: bit-perfect at full volume"},
		{"a DAC of Class 1 through the driver", classOne, audio.Loaded{Format: hires, Gain: 1, Volume: 1},
			"USB DAC alone through USB Audio Class 1, at 48 kHz, 24-bit: bit-perfect at full volume"},
	} {
		info := app.TrackInfo{Engine: &c.l, Exclusive: &app.Exclusive{On: true, Device: dac, Told: true, Mode: c.mode}}
		if got := exclusiveLine(info); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	busy := app.TrackInfo{Engine: &audio.Loaded{}, Exclusive: &app.Exclusive{On: true, Device: dac, Told: true,
		Mode: output.Mode{Shared: errors.Join(output.ErrExclusiveBusy)}}}
	if got := exclusiveLine(busy); got != locales.ExclusiveBusy("USB DAC") {
		t.Errorf("a busy device: %q", got)
	}
	if got := exclusiveLine(app.TrackInfo{Engine: &audio.Loaded{}}); got != "" {
		t.Errorf("exclusive mode off: %q", got)
	}
}

// TestExclusiveWhy says why MixMusic can't have the device to itself, in
// the windows' words, with the rate it asked for where the device takes no
// format at it, and nothing while it plays on the default device in the
// place of one that isn't there.
func TestExclusiveWhy(t *testing.T) {
	for _, c := range []struct {
		err   error
		asked int
		want  string
	}{
		{nil, 0, ""},
		{output.ErrExclusiveBusy, 44100, locales.ExclusiveBusy("DAC")},
		{output.ErrExclusiveRefused, 44100, locales.ExclusiveRefused("DAC")},
		{output.ErrExclusiveFormat, 0, locales.ExclusiveFormatRefused("DAC", "48 kHz")},
		{output.ErrExclusiveFormat, 44100, locales.ExclusiveFormatRefused("DAC", "44.1 kHz")},
		{output.ErrExclusiveFormat, 192000, locales.ExclusiveFormatRefused("DAC", "192 kHz")},
		{errors.New("output: WASAPI: error 0x88890020"), 0, locales.ExclusiveFailed("DAC", "output: WASAPI: error 0x88890020")},
		// On Linux, the sound server holds the card, or shares the device
		// at the card's rate (#659).
		{&output.SoundServer{Name: "PipeWire", Holds: true}, 44100, locales.ExclusiveServerHolds("PipeWire", "DAC")},
		{&output.SoundServer{Name: "PulseAudio"}, 44100, locales.ExclusiveServerShares("PulseAudio", "DAC")},
		{&output.SoundServer{Name: "PipeWire", Rate: 44100}, 44100, locales.ExclusiveServerTrackRate("PipeWire", "DAC", "44.1 kHz")},
		{&output.SoundServer{Name: "PipeWire", Rate: 48000}, 0, locales.ExclusiveServerTrackRate("PipeWire", "DAC", "48 kHz")},
		{&output.SoundServer{Name: "PipeWire", Rate: 48000}, 96000, locales.ExclusiveServerOtherRate("PipeWire", "DAC", "48 kHz", "96 kHz")},
		// On Android, its mixer plays to a USB DAC: the phone has no
		// bit-perfect format for it, or Android declined it (#1198).
		{&output.AndroidMixer{Rate: 96000}, 96000, locales.ExclusiveMixer("DAC", "96 kHz")},
		{&output.AndroidMixer{Declined: true, Rate: 44100}, 44100, locales.ExclusiveDeclined("DAC")},
		// MixMusic's own driver waits for the user to allow it the DAC,
		// or the user didn't (#1209).
		{output.ErrUSBAsking, 44100, locales.ExclusiveUsbAsking("DAC")},
		{fmt.Errorf("%w: USB_REFUSED", output.ErrUSBRefused), 44100, locales.ExclusiveUsbRefused("DAC")},
		{output.ErrUSBImplicit, 44100, locales.ExclusiveUsbImplicit("DAC")},
	} {
		if got := exclusiveWhy("DAC", c.err, c.asked); got != c.want {
			t.Errorf("%v at %d Hz: %q, want %q", c.err, c.asked, got, c.want)
		}
	}
}

// TestPlayingLineRate says the engine converts a track only to another
// rate than its own: 48 kHz, or the rate the output plays it at while
// exclusive mode is on (#657).
func TestPlayingLineRate(t *testing.T) {
	cd := audio.Format{Codec: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}
	plain := locales.TrackInfoEngineLine(locales.TrackInfoEngineStreamed())
	for _, c := range []struct {
		rate int
		want string
	}{
		{0, locales.TrackInfoEngineConverted(plain, "48 kHz")},
		{48000, locales.TrackInfoEngineConverted(plain, "48 kHz")},
		{44100, plain},
		{88200, locales.TrackInfoEngineConverted(plain, "88.2 kHz")},
	} {
		info := app.TrackInfo{Engine: &audio.Loaded{Ready: true, Format: cd, Rate: c.rate}}
		if got := playingLine(info); got != c.want {
			t.Errorf("at %d Hz: %q, want %q", c.rate, got, c.want)
		}
	}
}

// TestExclusiveAsideParts sets aside parts of the settings that are
// there: each place and order listed registered.
func TestExclusiveAsideParts(t *testing.T) {
	for place, orders := range exclusiveAside {
		for _, order := range orders {
			if !slices.ContainsFunc(settingsParts[place], func(p settingsPart) bool { return p.order == order }) {
				t.Errorf("%s has no part at %d to set aside", place, order)
			}
		}
	}
}

// TestExclusiveSetting greys exclusive mode out while the system's
// default plays, and says why; on a device chosen, its switch asks first,
// and on, the effects it sets aside show faded, with why.
func TestExclusiveSetting(t *testing.T) {
	if !settings.ExclusiveModes {
		t.Skip("this system takes no device to itself")
	}
	s := outputShell(t, func() []app.OutputDevice {
		return []app.OutputDevice{{ID: "dac", Name: "USB DAC"}, {ID: "sp", Name: "Speakers", Default: true}}
	})
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	settleOutput(t, s, tt)
	if !tt.HasText(locales.ExclusiveTitle()) || !tt.HasText(locales.ExclusiveNeedsDevice()) {
		t.Fatalf("no greyed exclusive mode: %q", tt.Texts())
	}
	st := s.svc.Preferences.Get()
	st.OutputDevice = settings.OutputDevice{ID: "dac", Name: "USB DAC"}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.drain()
	tt.Frame()
	description := exclusiveDescription(runtime.GOOS, onPhone)
	if !tt.HasText(description) {
		t.Fatalf("no exclusive mode on the DAC: %q", tt.Texts())
	}
	const label = "Exclusive mode"
	focused := func() bool { return tt.Focused(label) && !tt.Focused(description) }
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach the switch: %q", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	s.drain()
	tt.Frame()
	if s.svc.Preferences.Get().ExclusiveMode || !tt.HasText(locales.ExclusiveAskTitle("USB DAC")) {
		t.Fatalf("turned on without asking: %q", tt.Texts())
	}
	click(t, s, tt, locales.ExclusiveAskOk())
	if !s.svc.Preferences.Get().ExclusiveMode {
		t.Fatal("not on once asked")
	}
	show(s, tt, "/settings/playback")
	if !tt.HasText(locales.ExclusiveAside()) {
		t.Errorf("the effects aren't set aside: %q", tt.Texts())
	}
}
