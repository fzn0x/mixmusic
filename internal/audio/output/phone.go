package output

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"
)

// The Stream of phones and tablets (output_phone.go), apart from the
// phone's output itself, so that tests run it on any system with a fake.
//
// On Android 14 and later an Exclusive stream plays to a USB DAC
// bit-perfect (#1198): Android's mixer plays to the device in one of the
// formats it lists, as it is where the format is bit-perfect, and the
// stream packs its samples into that format, as on computers
// (exclusive.go). It goes back to the phone as the device is unplugged,
// and to the device as it's plugged in again.

// phoneHost is the audio output of a phone or a tablet, as
// internal/phoneaudio's Output is on iOS and Android: frames of float32
// stereo, written as bytes, which Write waits to take while the output
// holds what Open asked it to; or frames of a USB device's format, once
// OpenDevice opened it.
type phoneHost interface {
	Open(rate int, ahead int) error
	Write(samples []byte) error
	Delay() int
	Close() error
	// Devices lists the USB audio devices plugged in that the output
	// plays to, as Android 14 and later do: none elsewhere.
	Devices() []usbDevice
	// OpenDevice opens the output on the USB device of id, in f, one of
	// the formats Devices lists for it, as Open does, and tells how
	// Android plays it. Write fails with an error that wraps
	// errDeviceGone once the device is unplugged.
	OpenDevice(id string, f usbFormat, ahead int) (usbRoute, error)
}

// errDeviceGone is why a write to a USB device failed: the device is
// gone, as when it's unplugged.
var errDeviceGone = errors.New("output: the USB device is gone")

// PhoneDevice is the ID of the phone's own output, as Devices lists it on
// phones and tablets, which the system routes to the speaker, headphones,
// Bluetooth or AirPlay.
const PhoneDevice = "phone"

// usbDevice is a USB audio device plugged into a phone, as a DAC, as
// internal/phoneaudio's Device tells it, and its DAC's USB device too
// (mergeDACs).
type usbDevice struct {
	id, name string
	formats  []usbFormat
	// android is the ID Android lists the device by, which OpenDevice
	// opens it by, "" where it doesn't list it; dac is the DAC MixMusic's
	// own driver plays to (#1209), nil for none.
	android string
	dac     *dacInfo
}

// usbFormat is a format Android's mixer plays to a USB device in: samples
// of samples, at rate, of channels, as they are where bitPerfect.
type usbFormat struct {
	samples        sampleFormat
	rate, channels int
	bitPerfect     bool
}

// usbRoute is how Android plays an output opened on a USB device: whether
// it took the format asked for as the device's mixer's, whether the mixer
// reads back bit-perfect, and whether the output plays on the device.
type usbRoute struct{ preferred, bitPerfect, routed bool }

// usbSamples returns the samples of a format Android lists, of bits,
// floats where float: Android's of 24 bits are packed in 3 bytes. It
// reports false for any other.
func usbSamples(bits int, float bool) (sampleFormat, bool) {
	switch {
	case float && bits == 32:
		return float32Samples, true
	case float:
		return sampleFormat{}, false
	case bits == 16:
		return int16Samples, true
	case bits == 24:
		return packed24Samples, true
	case bits == 32:
		return int32Samples, true
	}
	return sampleFormat{}, false
}

// phoneDevices returns the devices of a phone: the phone itself, which
// the system plays on by default, then the USB devices plugged in, by
// name.
func phoneDevices(usb []usbDevice) []Device {
	var plugged []Device
	for _, d := range usb {
		name := d.name
		if name == "" {
			name = d.id
		}
		plugged = append(plugged, Device{ID: d.id, Name: name})
	}
	return append([]Device{{ID: PhoneDevice, Name: "This device", Default: true}}, sortDevices(plugged)...)
}

// chooseUSB returns the format of formats a stream plays to a USB device
// in, for samples of bits at rate, as choose takes them: one that's
// bit-perfect, of two channels; else, where the device lists none, one
// that Android's mixer mixes at, so that it plays at the track's rate
// where it can. It reports false where the device lists neither.
func chooseUSB(formats []usbFormat, rate, bits int) (usbFormat, bool) {
	for _, perfect := range []bool{true, false} {
		var got usbFormat
		_, _, ok := choose(rate, formatsFor(bits), func(f sampleFormat, r int) bool {
			i := slices.IndexFunc(formats, func(u usbFormat) bool {
				return u.samples == f && u.rate == r && u.channels == 2 && u.bitPerfect == perfect
			})
			if i >= 0 {
				got = formats[i]
			}
			return i >= 0
		})
		if ok {
			return got, true
		}
	}
	return usbFormat{}, false
}

// AndroidMixer is why an Exclusive stream on Android 14 and later plays to
// a USB device through Android's mixer (#1198): the phone lists no
// bit-perfect format for the device, and the mixer mixes at Rate; or,
// Declined, Android didn't take the format asked for as the device's
// mixer's, or play to the device in it as it is, as during a call.
type AndroidMixer struct {
	Declined bool
	// Rate is the rate the mixer plays to the device at, in Hz.
	Rate int
}

func (e *AndroidMixer) Error() string {
	if e.Declined {
		return "output: Android plays to the device through its mixer"
	}
	return fmt.Sprintf("output: the phone has no bit-perfect format for the device, and mixes at %d Hz", e.Rate)
}

// Is reports whether e is ErrExclusiveRefused, Declined, or else
// ErrExclusiveFormat.
func (e *AndroidMixer) Is(target error) bool {
	return e.Declined && target == ErrExclusiveRefused || !e.Declined && target == ErrExclusiveFormat
}

// usbRetry is how long an Exclusive stream that Android declined a USB
// device to waits before it asks for it again, as once a call ends, and
// retryMost the longest: it waits twice as long each time, so that a
// phone that always declines rarely has the stream open again. Tests
// shorten usbRetry.
var usbRetry = avoidFor

const retryMost = 5 * time.Minute

// phoneStream plays on a phoneHost: its goroutine renders periods of 10 ms,
// in stereo, and writes each to the host, which holds bufferDuration ahead
// of what is heard, as a desktop's device does. Without Exclusive it plays
// where the phone's system routes it, as on headphones or AirPlay,
// whatever Options.Device, and tells Moved whether a USB device they ask
// for is plugged in.
type phoneStream struct {
	render func([]float32, int)
	host   phoneHost
	// interrupted is the host's error for a write the system interrupted,
	// which the stream's failure wraps as ErrInterrupted, or nil.
	interrupted error
	// usb is the USB device the Options ask for, "" for none; exclusive
	// whether they ask for it to itself, for samples of bits at asked.
	usb       string
	exclusive bool
	asked     int
	bits      int
	mode      func(Mode)
	mover     *mover
	// The stream's goroutine's, but for openPhone's first open: onDevice
	// is set while it plays on the USB device, in format; away while the
	// device isn't there; declined while Android declined it, which the
	// stream asks for again at retry, waiting wait then; next is when it
	// looks for the device again; told is the Mode to tell before render
	// plays next, or nil.
	onDevice    bool
	format      usbFormat
	away        bool
	declined    bool
	retry, next time.Time
	wait        time.Duration
	told        *Mode
	dither      dither
	// rate is the rate it plays at, which Delay reads.
	rate     atomic.Int64
	stopping atomic.Bool
	done     chan struct{}
	delay    atomic.Int64 // frames
}

// openPhone starts a stream on host, as Open does, and returns once host is
// open: on the USB device Options ask for to itself where it can, else on
// the phone. A write that fails with interrupted, the host's error when the
// system took the audio, fails the stream with ErrInterrupted.
func openPhone(host phoneHost, o Options, interrupted error) (*phoneStream, error) {
	s := &phoneStream{render: o.Render, host: host, interrupted: interrupted, asked: rateOf(o.Rate), bits: o.Bits,
		exclusive: o.Exclusive, mode: o.Mode, mover: newMover(o), wait: usbRetry, done: make(chan struct{})}
	if o.Device != PhoneDevice {
		s.usb = o.Device
	}
	if err := s.open(); err != nil {
		host.Close()
		return nil, err
	}
	go func() {
		err := s.run()
		s.host.Close()
		close(s.done)
		// A write that fails once Stop asked for the end ends the stream
		// as Stop does: nothing failed.
		if err != nil && !s.stopping.Load() && o.Failed != nil {
			o.Failed(err)
		}
	}()
	return s, nil
}

// aheadOf is how many frames the host holds at rate: bufferDuration.
func aheadOf(rate int) int { return int(int64(rate) * int64(bufferDuration) / int64(time.Second)) }

// find returns the USB device the stream asks for, as the host lists it,
// and whether it's there, which the stream tells Moved before render
// plays next.
func (s *phoneStream) find() (usbDevice, bool) {
	devices := s.host.Devices()
	i := slices.IndexFunc(devices, func(d usbDevice) bool { return d.id == s.usb })
	s.away = s.usb != "" && i < 0
	if i < 0 {
		return usbDevice{}, false
	}
	return devices[i], true
}

// open opens the host: on the USB device asked for to itself while it's
// there, else on the phone at the rate asked.
func (s *phoneStream) open() error {
	if s.usb != "" {
		if d, there := s.find(); there && s.exclusive {
			return s.openDevice(d)
		}
	}
	return s.openPhone(s.asked, nil)
}

// openPhone opens the host on the phone at rate, as it plays shared, why
// as Mode's Shared tells it.
func (s *phoneStream) openPhone(rate int, why error) error {
	s.onDevice, s.format, s.declined = false, usbFormat{}, false
	s.rate.Store(int64(rate))
	s.tell(Mode{Rate: rate, Channels: 2, Shared: why})
	return s.host.Open(rate, aheadOf(rate))
}

// openDevice opens the host on the USB device d, in the format it plays the
// track best in (chooseUSB), and tells how it plays: as it is where the
// format is bit-perfect and Android took it, else through Android's
// mixer, and why. Where the device lists no format, or the host can't
// open it, it plays on the phone, and tells why.
func (s *phoneStream) openDevice(d usbDevice) error {
	f, ok := chooseUSB(d.formats, s.asked, s.bits)
	if !ok {
		return s.openPhone(s.asked, ErrExclusiveFormat)
	}
	route, err := s.host.OpenDevice(d.id, f, aheadOf(f.rate))
	if err != nil {
		if errors.Is(err, errDeviceGone) {
			s.away = true
			return s.openPhone(s.asked, nil)
		}
		return s.openPhone(s.asked, fmt.Errorf("output: the phone couldn't open the device: %w", err))
	}
	s.onDevice, s.format, s.declined = true, f, false
	s.rate.Store(int64(f.rate))
	m := Mode{Rate: f.rate, Channels: f.channels}
	switch {
	case !f.bitPerfect:
		m.Shared = &AndroidMixer{Rate: f.rate}
	case !route.preferred || !route.bitPerfect || !route.routed:
		m.Shared = &AndroidMixer{Declined: true, Rate: f.rate}
		// Android takes it again once a call or an alarm ends.
		s.declined = !route.preferred
	default:
		m.Exclusive, m.Bits, m.Float, m.DeviceVolume = true, f.samples.bits, f.samples.float, true
	}
	if s.declined {
		s.retry = time.Now().Add(s.wait)
		s.wait = min(2*s.wait, retryMost)
	} else {
		s.wait = usbRetry
	}
	s.tell(m)
	return nil
}

// tell has the stream tell m before render plays next, where it asks for
// a device to itself.
func (s *phoneStream) tell(m Mode) {
	if s.exclusive && s.mode != nil {
		s.told = &m
	}
}

// Stop stops the stream and closes the output. It waits for the stream's
// goroutine to end; render is not called after.
func (s *phoneStream) Stop() {
	s.stopping.Store(true)
	<-s.done
}

// Delay returns how long what render makes now waits before it plays.
func (s *phoneStream) Delay() time.Duration {
	return time.Duration(s.delay.Load()) * time.Second / time.Duration(s.rate.Load())
}

func (s *phoneStream) run() error {
	var (
		buf  []float32
		data []byte
	)
	s.next = time.Now().Add(checkInterval)
	for !s.stopping.Load() {
		// Where it plays is told before render plays there.
		s.mover.tell(s.away)
		if m := s.told; m != nil {
			s.told = nil
			s.mode(*m)
		}
		rate := int(s.rate.Load())
		if n := 2 * periodOf(rate); len(buf) != n {
			buf = make([]float32, n)
		}
		if err := s.fill(buf); err != nil {
			return err
		}
		if s.onDevice {
			n := len(buf) * s.format.samples.bytes()
			if len(data) < n {
				data = make([]byte, n)
			}
			pack(data[:n], buf, s.format.samples, &s.dither)
			if err := s.write(data[:n]); err != nil {
				return err
			}
		} else if err := s.write(unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*4)); err != nil {
			return err
		}
		s.delay.Store(int64(s.host.Delay()))
		if err := s.check(); err != nil {
			return err
		}
	}
	return nil
}

// write writes b to the host. Once the USB device it plays on is gone, it
// plays on the phone, at the rate it played at, and tells so.
func (s *phoneStream) write(b []byte) error {
	err := s.host.Write(b)
	switch {
	case err == nil:
		return nil
	case s.onDevice && errors.Is(err, errDeviceGone):
		s.host.Close()
		s.away = true
		s.next = time.Now().Add(checkInterval)
		if err := s.openPhone(int(s.rate.Load()), nil); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
		return nil
	case s.interrupted != nil && errors.Is(err, s.interrupted):
		return fmt.Errorf("%w: %w", ErrInterrupted, err)
	}
	return fmt.Errorf("output: the phone's audio output stopped: %w", err)
}

// check looks for the USB device the stream asks for, each checkInterval:
// it tells Moved whether it's there, and, to itself, plays there again once
// it's back, or asks for it again where Android declined it, at retry.
func (s *phoneStream) check() error {
	now := time.Now()
	if s.usb == "" || now.Before(s.next) {
		return nil
	}
	s.next = now.Add(checkInterval)
	back := s.away
	d, there := s.find()
	switch {
	case !there || !s.exclusive:
		return nil
	case !s.onDevice && back, s.onDevice && s.declined && !now.Before(s.retry):
		s.host.Close()
		if err := s.openDevice(d); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
	}
	return nil
}

// fill renders into buf, of 2 channels, turning a panic of render into an
// error.
func (s *phoneStream) fill(buf []float32) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("output: rendering the audio failed: %v", v)
		}
	}()
	s.render(buf, 2)
	return nil
}
