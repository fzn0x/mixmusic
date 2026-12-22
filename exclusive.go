package main

// How MixMusic's own player plays on the output device while exclusive
// mode is on (#658, #659), in words: to it alone, of which format, or why it
// can't, as the settings' row, the speaker button's menu and Track info
// say it; and whether what plays reaches the device bit-perfect. On
// Android, MixMusic's own driver plays to a USB DAC where Android has no
// bit-perfect format for it (#1209): Track info names the USB Audio Class,
// and says the sound is bit-perfect at full volume, MixMusic's and
// Android's media volume both.

import (
	"errors"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// followExclusive draws the window again as how the player plays on the
// device changes, for the settings' row and the speaker button's menu.
func (s *shell) followExclusive() func() {
	return s.a.OnExclusive(func() { s.update(func() {}) })
}

// deviceName is the name of the device d, or what stands for it when it
// has none.
func deviceName(d settings.OutputDevice) string {
	if d.Name == "" {
		return locales.OutputChoiceChosen()
	}
	return d.Name
}

// exclusiveStatus tells how the player plays on the device while exclusive
// mode is on, once an output told it: to it alone, at its format, or why
// it can't. It is "" before, and while the system's default device plays
// in the place of one that isn't there, which the output device's own
// words tell.
func exclusiveStatus(x app.Exclusive) string {
	if !x.On || !x.Told {
		return ""
	}
	if x.Mode.Exclusive {
		return locales.ExclusivePlaying(deviceName(x.Device), exclusiveFormat(x.Mode))
	}
	return exclusiveWhy(deviceName(x.Device), x.Mode.Shared, x.Asked)
}

// exclusiveWhy tells why the player can't have the device of the name to
// itself, err as the output said it, which was asked for the rate asked,
// the track's (#657): "" for none. On Linux, the sound server holds the
// card, or shares the device, at a rate that may be the track's (#659).
// On Android, its mixer plays to a USB DAC, as the device has no
// bit-perfect format for it, or Android declined it (#1198), or while
// Android asks the user to allow MixMusic's own driver to use it, or once
// the user didn't (#1209). On Windows,
// an ASIO driver can't play, and the system's default device does in its
// place (#928); "" for a driver's ID in a build that plays through none.
func exclusiveWhy(name string, err error, asked int) string {
	if asked <= 0 {
		asked = output.Rate
	}
	switch why := asioWhy(name, err); {
	case why != "":
		return why
	case errors.Is(err, output.ErrASIOUnavailable):
		// A build that plays through no ASIO driver takes a driver's ID
		// chosen, as from a computer that does, for a device that isn't
		// there: the output device's own words tell it.
		return ""
	}
	var (
		server *output.SoundServer
		mixer  *output.AndroidMixer
	)
	switch {
	case err == nil:
		return ""
	case errors.As(err, &server):
		return serverWhy(name, server, asked)
	case errors.Is(err, output.ErrUSBAsking):
		return locales.ExclusiveUsbAsking(name)
	case errors.Is(err, output.ErrUSBRefused):
		return locales.ExclusiveUsbRefused(name)
	case errors.Is(err, output.ErrUSBImplicit):
		return locales.ExclusiveUsbImplicit(name)
	case errors.As(err, &mixer) && mixer.Declined:
		return locales.ExclusiveDeclined(name)
	case errors.As(err, &mixer):
		return locales.ExclusiveMixer(name, kilohertz(mixer.Rate))
	case errors.Is(err, output.ErrExclusiveBusy):
		return locales.ExclusiveBusy(name)
	case errors.Is(err, output.ErrExclusiveRefused):
		return locales.ExclusiveRefused(name)
	case errors.Is(err, output.ErrExclusiveFormat):
		return locales.ExclusiveFormatRefused(name, kilohertz(asked))
	}
	return locales.ExclusiveFailed(name, err.Error())
}

// serverWhy tells why the player plays through Linux's sound server on the
// device of the name, asked for the track's rate: the server holds its
// card, or the device is the server's, whose card plays at the track's
// rate, or at another, or at one the system doesn't tell.
func serverWhy(name string, server *output.SoundServer, asked int) string {
	switch {
	case server.Holds:
		return locales.ExclusiveServerHolds(server.Name, name)
	case server.Rate <= 0:
		return locales.ExclusiveServerShares(server.Name, name)
	case server.Rate == asked:
		return locales.ExclusiveServerTrackRate(server.Name, name, kilohertz(server.Rate))
	}
	return locales.ExclusiveServerOtherRate(server.Name, name, kilohertz(server.Rate), kilohertz(asked))
}

// exclusiveFormat names the format a device plays to itself: its rate and
// its bit depth, as "48 kHz, 24-bit".
func exclusiveFormat(m output.Mode) string {
	depth := locales.TrackInfoBitDepth(m.Bits)
	if m.Float {
		depth = locales.TrackInfoBitDepthFloat(m.Bits)
	}
	return locales.TrackInfoListAnd(kilohertz(m.Rate), depth)
}

// exclusiveMenu says in the speaker button's menu how the player plays on
// the device while exclusive mode is on, once an output told it.
func (s *shell) exclusiveMenu(m *ui.Menu) {
	if status := exclusiveStatus(s.svc.Player.Exclusive()); status != "" {
		m.Item(status).Disabled(true)
		m.Separator()
	}
}

// exclusiveLine is Track info's Output device row while the player has the
// device to itself: the device, through ASIO for an ASIO driver (#928), or
// by its USB Audio Class for a DAC MixMusic's own driver plays to (#1209),
// the format, and "bit-perfect" while the track reaches it unchanged, else
// what changes it; or why it can't have the device. Through the driver, at
// MixMusic's volume times Android's media volume, it is "bit-perfect at
// full volume", as either below full changes the samples, unless the DAC
// plays the volume itself. It is "" while exclusive mode is off, or before
// an output told how it plays.
func exclusiveLine(info app.TrackInfo) string {
	x, l := info.Exclusive, info.Engine
	if x == nil || l == nil || !x.Told {
		return ""
	}
	name := deviceName(x.Device)
	if !x.Mode.Exclusive {
		return exclusiveWhy(name, x.Mode.Shared, x.Asked)
	}
	how := locales.TrackInfoBitPerfect()
	if x.Mode.USB > 0 && !x.Mode.DeviceVolume {
		how = locales.TrackInfoBitPerfectFullVolume()
	}
	if changes := exclusiveChanges(*l, x.Mode); len(changes) > 0 {
		how = changes[0]
		for _, c := range changes[1:] {
			how = locales.TrackInfoListAnd(how, c)
		}
	}
	if x.Mode.USB > 0 {
		return locales.UsbTrackInfo(name, strconv.Itoa(x.Mode.USB), exclusiveFormat(x.Mode), how)
	}
	if asioLine(info) {
		return locales.AsioTrackInfo(name, exclusiveFormat(x.Mode), how)
	}
	return locales.TrackInfoOutputAlone(name, exclusiveFormat(x.Mode), how)
}

// asioLine reports whether Track info's Output device row names ASIO, as
// the track plays through an ASIO driver, which Steinberg's logo shows
// beside (asio.go).
func asioLine(info app.TrackInfo) bool {
	x := info.Exclusive
	return info.Engine != nil && x != nil && x.Told && x.Mode.Exclusive && x.Device.PlaysASIO()
}

// exclusiveChanges lists what changes the samples of the track l plays on
// a device the player has to itself, as m: the engine converting its rate,
// MixMusic's volume below full where the device doesn't play it, or not
// all of it, or, through MixMusic's own driver of USB DACs (#1209),
// MixMusic's volume times Android's media volume, either below full, a mix
// down of its channels,
// and samples the device's can't hold. None, and it reaches the device
// bit-perfect: the effects are set aside, and one track sounds at a time.
func exclusiveChanges(l audio.Loaded, m output.Mode) []string {
	var out []string
	f := l.Format
	if f.SampleRate > 0 && f.SampleRate != m.Rate {
		out = append(out, locales.TrackInfoConvertedTo(kilohertz(m.Rate)))
	}
	volume, below := l.Volume, l.Gain != 1
	if m.USB > 0 {
		volume, below = volume*m.Media, below || m.Media < 1
	}
	if (!m.DeviceVolume || m.SamplesDown) && below {
		out = append(out, locales.TrackInfoVolumeAt(strconv.Itoa(int(math.Round(volume*100)))))
	}
	if f.Channels > m.Channels {
		out = append(out, locales.TrackInfoMixedDown())
	}
	if bits, held := holds(m, f); !held {
		out = append(out, locales.TrackInfoRoundedTo(strconv.Itoa(bits)))
	}
	return out
}

// holds reports whether the device's samples, of m, hold those of a file
// of f as the engine plays them, and to how many bits they are rounded
// when they don't: integers hold a file's integers of as many bits or
// fewer, floats hold a file's integers of 24 bits or fewer, and floats.
func holds(m output.Mode, f audio.Format) (bits int, held bool) {
	b := f.BitDepth
	if f.Float {
		b = 0
	}
	if m.Float {
		return 24, b <= 24
	}
	return m.Bits, b > 0 && b <= m.Bits
}
