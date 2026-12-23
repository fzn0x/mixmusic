//go:build (ios || android) && (amd64 || arm64 || arm)

package output

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// On phones and tablets a Stream plays through MixMusic's own native
// module, internal/phoneaudio: an AVAudioEngine on iOS and iPadOS, an
// AudioTrack on Android (phone.go), which plays to a USB DAC bit-perfect
// on Android 14 and later (#1198), and MixMusic's own driver elsewhere
// (#1209, usbdac.go), which reaches Android's USB host through the
// module's USB. The simulators and emulators of computers are amd64 too.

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
// and on Android the USB DACs plugged in, which a stream plays to
// bit-perfect: through Android 14 and later, or MixMusic's own driver.
func Devices() ([]Device, error) {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return phoneDevices(nil), nil
	}
	defer out.Close()
	devices := mergeDACs(phoneOutput{out}.Devices(), dacs().list())
	dacs().remember(devices)
	return phoneDevices(devices), nil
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

func (p phoneOutput) dacHolder() *dacHolder { return dacs() }

// usbHostNow is Android's USB host, as MixMusic's own driver of USB DACs
// reaches it (#1209): nil where the module has no USB, as on iOS.
var usbHostNow = sync.OnceValue(func() usbHost {
	u, err := phoneaudio.NewUSB()
	if err != nil {
		return nil
	}
	return phoneUSB{u}
})

// dacs are the DACs MixMusic's own driver plays to, through Android's USB
// host: nil where there's none.
var dacs = sync.OnceValue(func() *dacHolder {
	host := usbHostNow()
	if host == nil {
		return nil
	}
	return newDACHolder(host)
})

// A MixMusic killed as its driver held a USB DAC left the DAC without
// Android's driver, at its volume: the next start gives it back.
func init() {
	renewDevice = func(r deviceRecord) (deviceRecord, bool) { return recoverDAC(usbHostNow(), r) }
}

// phoneUSB is internal/phoneaudio's USB, as a usbHost.
type phoneUSB struct{ u phoneaudio.USB }

func (p phoneUSB) DACs() []dacInfo {
	var out []dacInfo
	for _, d := range p.u.Devices() {
		out = append(out, dacInfo{id: d.ID, name: d.Name, path: d.Path, version: d.Version, allowed: d.Allowed, vendor: d.Vendor,
			product: d.Product})
	}
	return out
}

func (p phoneUSB) Allow(ctx context.Context, id string) error { return usbErrOf(p.u.Allow(ctx, id)) }

func (p phoneUSB) Level() int { return p.u.Level() }

func (p phoneUSB) Boot() int { return p.u.Boot() }

func (p phoneUSB) ScreenOn() bool { return p.u.ScreenOn() }

func (p phoneUSB) MediaVolume() mediaVolume {
	v := p.u.MediaVolume()
	return mediaVolume{index: v.Index, max: v.Max, db: v.DB, hasDB: v.HasDB}
}

func (p phoneUSB) WatchMediaVolume(changed func()) (stop func()) {
	sub := p.u.WatchMediaVolume(changed)
	return func() { sub.Close() }
}

func (p phoneUSB) WatchFocus(lost func()) (stop func()) {
	sub := p.u.WatchFocus(lost)
	return func() { sub.Close() }
}

func (p phoneUSB) WatchIdle(idle func(playing, quit bool) bool) (stop func()) {
	sub := p.u.WatchIdle(idle)
	return func() { sub.Close() }
}

func (p phoneUSB) Open(id string) (dacLink, error) {
	c, err := p.u.Open(id)
	if err != nil {
		return nil, usbErrOf(err)
	}
	return phoneDAC{c}, nil
}

// usbErrOf wraps ErrUSBRefused in phoneaudio's ErrUSBRefused, and
// errDeviceGone in its ErrGone.
func usbErrOf(err error) error {
	switch {
	case errors.Is(err, phoneaudio.ErrUSBRefused):
		return fmt.Errorf("%w: %w", ErrUSBRefused, err)
	case errors.Is(err, phoneaudio.ErrGone):
		return fmt.Errorf("%w: %w", errDeviceGone, err)
	}
	return err
}

// phoneDAC is a DAC internal/phoneaudio's USB opened, whose file
// descriptor usbfs sends its packets through, and asks which driver has
// each of its interfaces.
type phoneDAC struct{ c phoneaudio.USBConnection }

func (d phoneDAC) Descriptors() ([]byte, error) { return readDescriptors(d.c.FD()) }

func (d phoneDAC) Bus(c usbfs.Config) (usbBus, error) {
	dev, err := usbfs.Open(d.c.FD(), c)
	if err != nil {
		return nil, err
	}
	return dev, nil
}

func (d phoneDAC) Claim() error { return usbErrOf(d.c.Claim()) }

func (d phoneDAC) Release() error { return d.c.Release() }

func (d phoneDAC) Driver(iface int) (string, error) { return driverOf(d.c.FD(), iface) }

func (d phoneDAC) Close() error { return d.c.Close() }

// readDescriptors reads the descriptors of the usbfs device of fd, as
// Linux keeps them for it: its device descriptor, then each
// configuration's, wTotalLength bytes each, into zeroed memory, from the
// start, whatever the file's offset.
func readDescriptors(fd int) ([]byte, error) {
	buf := make([]byte, 64<<10)
	n, err := syscall.Pread(fd, buf, 0)
	if err != nil {
		return nil, fmt.Errorf("usbfs: read: %w", err)
	}
	return buf[:n], nil
}
