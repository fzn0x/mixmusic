//go:build (ios || android) && (amd64 || arm64 || arm)

package output

import (
	"errors"
	"fmt"
	"sync"

	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// On phones and tablets a Stream plays through MixMusic's own native
// module, internal/phoneaudio: an AVAudioEngine on iOS and iPadOS, an
// AudioTrack on Android (phone.go), which plays to a USB DAC bit-perfect
// on Android 14 and later (#1198). The simulators and emulators of
// computers are amd64 too.

// Stream plays audio on the phone.
type Stream = phoneStream

// available is why the phone has no output, or nil: the module's
// constructor fails where it has no implementation.
var available = sync.OnceValue(func() error {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return err
	}
	return out.Close()
})

// Available reports why the phone can't play, or nil.
func Available() error { return available() }

// Open starts a stream as o tells, in stereo, on the phone's output, or
// on the USB device o asks for to itself. It returns once the output is
// open.
func Open(o Options) (*Stream, error) {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return nil, err
	}
	return openPhone(phoneOutput{out}, o, phoneaudio.ErrInterrupted)
}

// Devices returns the phone itself, which the system routes to the
// speaker, headphones, Bluetooth or AirPlay, as its user chooses there,
// and on Android 14 and later the USB audio devices plugged in, which a
// stream plays to bit-perfect.
func Devices() ([]Device, error) {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return phoneDevices(nil), nil
	}
	defer out.Close()
	return phoneDevices(phoneOutput{out}.Devices()), nil
}

// WatchDevices calls changed, on the main thread, each time an audio
// output device is plugged in or out, as a USB DAC, until stop is called.
func WatchDevices(changed func()) (stop func()) {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return func() {}
	}
	sub := out.WatchDevices(changed)
	return func() {
		sub.Close()
		out.Close()
	}
}

// phoneOutput is internal/phoneaudio's Output, as a phoneHost.
type phoneOutput struct{ phoneaudio.Output }

func (p phoneOutput) Write(samples []byte) error { return gone(p.Output.Write(samples)) }

func (p phoneOutput) Devices() []usbDevice {
	var out []usbDevice
	for _, d := range p.Output.Devices() {
		u := usbDevice{id: d.ID, name: d.Name}
		for _, f := range d.Formats {
			if samples, ok := usbSamples(f.Bits, f.Float); ok {
				u.formats = append(u.formats, usbFormat{samples: samples, rate: f.Rate, channels: f.Channels, bitPerfect: f.BitPerfect})
			}
		}
		out = append(out, u)
	}
	return out
}

func (p phoneOutput) OpenDevice(id string, f usbFormat, ahead int) (usbRoute, error) {
	r, err := p.Output.OpenDevice(id, phoneaudio.Format{Bits: f.samples.bits, Float: f.samples.float, Rate: f.rate,
		Channels: f.channels, BitPerfect: f.bitPerfect}, ahead)
	return usbRoute{preferred: r.Preferred, bitPerfect: r.BitPerfect, routed: r.Routed}, gone(err)
}

// gone wraps errDeviceGone in phoneaudio's ErrGone.
func gone(err error) error {
	if errors.Is(err, phoneaudio.ErrGone) {
		return fmt.Errorf("%w: %w", errDeviceGone, err)
	}
	return err
}
