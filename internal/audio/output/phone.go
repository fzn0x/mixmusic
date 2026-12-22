package output

import (
	"cmp"
	"errors"
	"fmt"
	"math"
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
//
// Where Android has no bit-perfect format for a DAC, as before Android
// 14, MixMusic's own driver plays to it (#1209, usbdac.go): the stream
// writes the frames it packs to the driver's stream in the place of the
// phone's output, once the user allowed MixMusic to use the DAC, and plays
// through Android until then, and where the driver can't play to it.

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

// dacHost is a phoneHost beside which MixMusic's own driver of USB DACs
// plays (#1209): Android's.
type dacHost interface {
	dacHolder() *dacHolder
}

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
	// last is the Mode told last.
	last Mode
	// dacs are the DACs MixMusic's own driver plays to, nil where there's
	// none (#1209). The stream's goroutine's, but for openPhone's first
	// open: dac is the driver's stream while the stream plays through it,
	// to the DAC of hold; waiting is set while the stream plays through
	// Android until the user allows MixMusic to use the DAC, or until the
	// driver tries it again after it failed; settling while it waits for
	// Android to list a DAC just plugged in.
	dacs     *dacHolder
	dac      *dacStream
	hold     *dacHold
	waiting  bool
	settling bool
	// gain is the gain the driver's stream turned the samples of the last
	// period down by: of Android's media volume, or, on a DAC that plays
	// the volume itself, of what it doesn't.
	gain float32
	// volume is the gain of the volume, as SetDeviceVolume set it last,
	// which a DAC that plays the volume itself plays at, times Android's
	// media volume.
	volume atomic.Uint64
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
	s.volume.Store(math.Float64bits(o.Volume))
	if o.Device != PhoneDevice {
		s.usb = o.Device
	}
	if h, ok := host.(dacHost); ok {
		s.dacs = h.dacHolder()
	}
	if s.usb == "" || !s.exclusive {
		// The DAC the driver held is Android's again.
		s.dacs.letGo()
	}
	if err := s.open(); err != nil {
		s.closeDAC(false, nil)
		host.Close()
		return nil, err
	}
	go func() {
		err := s.run()
		s.closeDAC(false, nil)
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
	devices := mergeDACs(s.host.Devices(), s.dacs.list())
	s.dacs.remember(devices)
	i := slices.IndexFunc(devices, func(d usbDevice) bool { return d.is(s.usb) })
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
// mixer, and why. Where Android lists no bit-perfect format for it,
// MixMusic's own driver plays to it, where it can (#1209), and else the
// stream plays through Android, and tells why the driver doesn't: Android
// asks the user to allow MixMusic to use it, the user didn't, or the
// driver failed. Where the device lists no format, or the host can't open
// it, it plays on the phone, and tells why.
func (s *phoneStream) openDevice(d usbDevice) error {
	f, ok := chooseUSB(d.formats, s.asked, s.bits)
	var why error
	s.settling = (!ok || !f.bitPerfect) && d.dac != nil && d.android == "" && s.dacs.settling(*d.dac)
	if (!ok || !f.bitPerfect) && d.dac != nil && s.dacs != nil && !s.settling {
		err := s.openDAC(*d.dac)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, errDeviceGone):
			s.away = true
			return s.openPhone(s.asked, nil)
		}
		why, s.waiting = err, waits(err)
		if r := (*dacRetry)(nil); errors.As(err, &r) {
			s.soon(r.at)
		}
	}
	switch {
	case s.settling:
		// No reason yet: Android may list the DAC in a moment.
		return s.openPhone(s.asked, nil)
	case !ok || d.android == "":
		return s.openPhone(s.asked, cmp.Or(why, ErrExclusiveFormat))
	}
	route, err := s.host.OpenDevice(d.android, f, aheadOf(f.rate))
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
	if why != nil {
		// The driver's reason comes first: Android's mixer plays in its
		// place.
		m.Exclusive, m.Bits, m.Float, m.DeviceVolume, m.Shared = false, 0, false, false, why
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

// openDAC has MixMusic's own driver play to the DAC d, held for the
// stream, as it plays the track best (playDAC), and tells how: to itself,
// at MixMusic's volume times Android's media volume, on the DAC's own
// volume where it has one that works, else in the samples. It returns why
// it can't: ErrUSBAsking while
// Android asks the user to allow MixMusic to use d, ErrUSBRefused once the
// user didn't, an error that wraps errDeviceGone once it's unplugged, a
// *dacRetry while the driver waits to try it again after a failure, or
// why it failed for good, until d is plugged in again, or, where the
// driver can't play its model at all, until a stream asks for something
// else, as with Exclusive mode turned off.
func (s *phoneStream) openDAC(d dacInfo) error {
	h, err := s.dacs.take(d)
	if err != nil {
		return err
	}
	// As MixMusic quits, swiped away, the stream stops at once, which
	// lets the DAC go, before the process ends: from the take, so that a
	// swipe while the stream opens stops it too.
	s.dacs.stops(h, func() { s.stopping.Store(true) })
	// Read again: Android may hold back its broadcast of a change from
	// a paused app.
	l := s.dacs.readMedia()
	ds, m, err := playDAC(h, s.asked, s.bits, s.dacs.lastTry(d))
	if err == nil && ds.volume != nil {
		if err = ds.volume.open(s.deviceVolume() * l.gain); err != nil {
			ds.volume = nil
			if failed := ds.close(); failed == nil && !errors.Is(err, errDeviceGone) && !errors.Is(err, errDACStalled) {
				// Without the volume that failed, whose level goes back
				// first: nothing plays now.
				if ds, m, err = playDAC(h, s.asked, s.bits, s.dacs.lastTry(d)); err == nil {
					ds.volume = nil
				}
			}
		}
	}
	switch {
	case errors.Is(err, errDeviceGone):
		s.dacs.drop(h)
		return err
	case err != nil:
		return s.dacs.fail(h, err)
	}
	m.Media, s.gain = l.share, float32(l.gain)
	if v := ds.volume; v != nil {
		s.gain = float32(v.samples())
		m.DeviceVolume, m.SamplesDown = true, s.gain < 1
	}
	s.dac, s.hold = ds, h
	s.onDevice, s.declined, s.waiting = true, false, false
	s.format = usbFormat{samples: ds.c.format, rate: m.Rate, channels: 2, bitPerfect: true}
	s.rate.Store(int64(m.Rate))
	s.tell(m)
	return nil
}

// closeDAC stops the driver's stream, if it plays, and gives its DAC back
// to the driver, which holds it a while for the next stream. Where it
// failed for failed, or failed to stop, the driver lets the DAC go at
// once, and tries it again a while after (dacHolder's fail), and closeDAC
// returns why it doesn't play to it now; where it's gone, at once too.
func (s *phoneStream) closeDAC(gone bool, failed error) error {
	if s.dac == nil {
		return nil
	}
	ds, h := s.dac, s.hold
	s.dac, s.hold, s.onDevice = nil, nil, false
	err := ds.close()
	switch {
	case gone:
		s.dacs.drop(h)
	case failed != nil:
		return s.dacs.fail(h, failed)
	case err != nil:
		return s.dacs.fail(h, err)
	default:
		s.dacs.give(h)
	}
	return nil
}

// soon has the stream check where it should play at at, where that is
// sooner than it would.
func (s *phoneStream) soon(at time.Time) {
	if s.next.IsZero() || at.Before(s.next) {
		s.next = at
	}
}

// bitPerfect reports whether Android lists a bit-perfect format for d
// that the stream plays the track in.
func (s *phoneStream) bitPerfect(d usbDevice) bool {
	f, ok := chooseUSB(d.formats, s.asked, s.bits)
	return ok && f.bitPerfect
}

// waits reports whether a stream whose DAC the driver doesn't play to,
// for err, plays to it later: once the user answers Android, or once the
// driver tries it again.
func waits(err error) bool {
	var r *dacRetry
	return errors.Is(err, ErrUSBAsking) || errors.As(err, &r)
}

// tell has the stream tell m before render plays next, where it asks for
// a device to itself.
func (s *phoneStream) tell(m Mode) {
	s.last = m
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
	// A try again of the driver's, after a failure as the stream opened,
	// may come sooner.
	s.soon(time.Now().Add(checkInterval))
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
		if s.dac != nil {
			s.media(buf)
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
		if s.dac != nil {
			s.delay.Store(int64(s.dac.Delay()))
		} else {
			s.delay.Store(int64(s.host.Delay()))
		}
		if err := s.check(); err != nil {
			return err
		}
	}
	return nil
}

// write writes b to the host, or to MixMusic's own driver while it plays
// to a DAC. Once the USB device it plays on is gone, it plays on the
// phone, at the rate it played at, and tells so; where the driver
// failed, it plays on the phone too, and tells why. A DAC the driver
// played to that is unplugged ends the stream, interrupted, which pauses
// the music, as Android's "becoming noisy" does for headphones, which it
// doesn't send for a DAC the driver holds: the music doesn't go on from
// the phone's speaker.
func (s *phoneStream) write(b []byte) error {
	if s.dac != nil {
		err := s.dac.Write(b)
		if err == nil {
			return nil
		}
		if errors.Is(err, errDeviceGone) {
			s.closeDAC(true, nil)
			s.away = true
			s.mover.tell(true)
			return fmt.Errorf("%w: the USB device was unplugged: %w", ErrInterrupted, err)
		}
		why := s.closeDAC(false, fmt.Errorf("output: MixMusic's driver stopped playing to the device: %w", err))
		s.waiting, s.next = waits(why), time.Now().Add(checkInterval)
		if r := (*dacRetry)(nil); errors.As(why, &r) && r.at.Before(s.next) {
			s.next = r.at
		}
		if err := s.openPhone(int(s.rate.Load()), why); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
		return nil
	}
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
// While Android asks the user to allow MixMusic to use a DAC, it plays to
// the DAC through MixMusic's own driver once the user did, or tells that
// the user didn't.
//
// A DAC whose own volume failed as it plays, and that doesn't take its level
// back while it does, it opens again at once, for its samples to play the
// volume: both would play it, twice as low.
func (s *phoneStream) check() error {
	now := time.Now()
	stuck := s.dac != nil && s.dac.volume != nil && s.dac.volume.stuck.Load()
	if s.usb == "" || now.Before(s.next) && !stuck {
		return nil
	}
	s.next = now.Add(checkInterval)
	back := s.away
	d, there := s.find()
	switch {
	case !there || !s.exclusive:
		return nil
	case stuck && d.dac != nil:
		if err := s.closeDAC(false, nil); err != nil {
			dacLog("%s: %v", d.dac.id, err)
		}
		if err := s.openDevice(d); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
	case !s.onDevice && back, s.onDevice && s.declined && !now.Before(s.retry):
		s.host.Close()
		if err := s.openDevice(d); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
	case s.settling && (d.android != "" || d.dac == nil || !s.dacs.settling(*d.dac)):
		s.host.Close()
		if err := s.openDevice(d); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
	case s.dac != nil:
		// Android tells a change of its media volume: this reads it
		// where it didn't.
		s.dacs.readMedia()
		if s.dac.playsWell() >= provenTime {
			s.dacs.proven(s.hold)
		}
	case s.waiting && d.android != "" && s.bitPerfect(d):
		// Android lists the DAC now, bit-perfect, whose path wins over
		// the driver's, as the user hasn't answered yet, or it waits to
		// try again.
		s.waiting = false
		s.host.Close()
		if err := s.openDevice(d); err != nil {
			return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
		}
	case s.waiting && d.dac == nil:
		s.waiting = false
	case s.waiting:
		switch err := s.dacs.state(*d.dac); {
		case err == nil:
			s.waiting = false
			s.host.Close()
			if err := s.openDevice(d); err != nil {
				return fmt.Errorf("output: the phone's audio output didn't open: %w", err)
			}
		case !waits(err):
			s.waiting = false
			m := s.last
			m.Shared = err
			s.tell(m)
		}
		if at := s.dacs.retryAt(*d.dac); !at.IsZero() && at.Before(s.next) {
			// The try again comes before the next check.
			s.next = at
		}
	}
	return nil
}

// SetDeviceVolume sets the gain of the volume, from 0 to 1, that a USB DAC
// MixMusic's own driver plays to plays at itself, while the stream's Mode
// tells DeviceVolume: the stream's goroutine asks the DAC for it at its
// next period. A DAC Android plays to bit-perfect stays at Android's.
func (s *phoneStream) SetDeviceVolume(gain float64) { s.volume.Store(math.Float64bits(gain)) }

// deviceVolume returns the gain SetDeviceVolume set last.
func (s *phoneStream) deviceVolume() float64 { return math.Float64frombits(s.volume.Load()) }

// media plays buf, of two channels, at Android's media volume, through
// MixMusic's own driver of USB DACs (#1209): times the volume of
// MixMusic's own engine, which render played, so that the phone's volume
// buttons work on the DAC, and it plays as loud as Android played it. A
// DAC with a volume of its own plays both volumes itself, and buf plays
// as it is, but for what the DAC doesn't do. A change of the samples' gain
// glides over the period, from the gain it played the last at, as a step
// of it would click. It tells the Mode again as the volume changes, as
// Track info says it.
func (s *phoneStream) media(buf []float32) {
	l := s.dacs.mediaNow()
	from, to := s.gain, float32(l.gain)
	m := s.last
	m.Media = l.share
	if v := s.dac.volume; v != nil {
		v.ask(s.deviceVolume() * l.gain)
		to = float32(v.samples())
		m.SamplesDown = to < 1
	}
	if m.Media != s.last.Media || m.SamplesDown != s.last.SamplesDown {
		s.tell(m)
	}
	s.gain = to
	switch {
	case from == to && to == 1:
	case from == to:
		for i := range buf {
			buf[i] *= to
		}
	default:
		frames := len(buf) / 2
		for i := range frames {
			g := from + (to-from)*float32(i+1)/float32(frames)
			buf[2*i] *= g
			buf[2*i+1] *= g
		}
	}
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
