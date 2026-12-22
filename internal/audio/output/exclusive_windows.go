//go:build windows && (amd64 || arm64)

package output

// WASAPI's exclusive mode (#658): an event-driven stream that has the
// device to itself, at the rate it asks for or another the device takes
// (#657), in samples the device takes as they are, and
// the device's own volume, IAudioEndpointVolume, which an exclusive stream
// plays at where the device has one in its hardware: Windows' volume
// doesn't reach the stream otherwise.

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	// subtypePCM is KSDATAFORMAT_SUBTYPE_PCM.
	subtypePCM              = guid{0x00000001, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71}}
	iidIAudioEndpointVolume = guid{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

const (
	sharemodeExclusive = 1

	// HRESULTs of an exclusive stream, and audclntEDeviceInUse, the
	// microphone's too.
	audclntEUnsupportedFormat       = 0x88890008
	audclntEExclusiveModeNotAllowed = 0x8889000E
	audclntEBufferSizeNotAligned    = 0x88890019

	// endpointHardwareSupportVolume is ENDPOINT_HARDWARE_SUPPORT_VOLUME:
	// the device's volume is in its hardware.
	endpointHardwareSupportVolume = 0x1

	// The period of an exclusive stream, in units of 100 ns: the device's
	// own, from 10 to 50 ms, which the thread's priority keeps fed.
	exclusivePeriodLeast = 100_000
	exclusivePeriodMost  = 500_000
	unitsPerSecond       = 10_000_000

	// floatArguments tells whether Go's syscalls pass floats as Windows
	// takes them: on amd64, where the first four go in both kinds of
	// registers.
	floatArguments = runtime.GOARCH == "amd64"
	// endpointVolumeStepsMost is the most steps of a volume set a step at
	// a time.
	endpointVolumeStepsMost = 1024
)

// pcmFormat is the WAVEFORMATEXTENSIBLE of a stream at rate of channels on
// the speakers of mask, in samples of f.
func pcmFormat(channels int, mask uint32, f sampleFormat, rate int) waveFormat {
	sub := subtypePCM
	if f.float {
		sub = subtypeIEEEFloat
	}
	block := f.bytes() * channels
	return waveFormat{
		formatTag:      waveFormatExtensible,
		channels:       uint16(channels),
		samplesPerSec:  uint32(rate),
		avgBytesPerSec: uint32(rate * block),
		blockAlign:     uint16(block),
		bitsPerSample:  uint16(f.size),
		size:           22,
		validBits:      uint16(f.bits),
		channelMask:    mask,
		subFormat:      sub,
	}
}

// supportsExclusive reports whether the device takes format exclusively.
func (c *iAudioClient) supportsExclusive(format *waveFormat) bool {
	r, _, _ := syscall.SyscallN(c.vtbl.isFormatSupported, uintptr(unsafe.Pointer(c)),
		sharemodeExclusive, uintptr(unsafe.Pointer(format)), 0)
	return r == sOK
}

// initializeExclusive initializes the client for an event-driven stream of
// format that has the device to itself, whose buffer is a period.
func (c *iAudioClient) initializeExclusive(period int64, format *waveFormat) error {
	r, _, _ := syscall.SyscallN(c.vtbl.initialize, uintptr(unsafe.Pointer(c)),
		sharemodeExclusive, streamflagsEventCallback, uintptr(period), uintptr(period), uintptr(unsafe.Pointer(format)), 0)
	return check(r)
}

// devicePeriod returns the device's default period, in units of 100 ns.
func (c *iAudioClient) devicePeriod() (int64, error) {
	var def, least int64
	r, _, _ := syscall.SyscallN(c.vtbl.getDevicePeriod, uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(&def)), uintptr(unsafe.Pointer(&least)))
	return def, check(r)
}

// exclusiveWhy is why the device can't be had to itself, from the HRESULT
// of its stream's initialization.
func exclusiveWhy(err error) error {
	var h hresult
	if !errors.As(err, &h) {
		return err
	}
	switch h {
	case audclntEDeviceInUse:
		return fmt.Errorf("%w (%w)", ErrExclusiveBusy, h)
	case audclntEExclusiveModeNotAllowed:
		return fmt.Errorf("%w (%w)", ErrExclusiveRefused, h)
	case audclntEUnsupportedFormat:
		return fmt.Errorf("%w (%w)", ErrExclusiveFormat, h)
	}
	return err
}

// exclusiveFormat returns the format of channels on the speakers of mask
// the device takes exclusively, and its rate: at the first of
// exclusiveRates(rate) the device takes, the first of formatsFor(bits) it
// takes at it.
func exclusiveFormat(c *iAudioClient, channels int, mask uint32, bits, rate int) (waveFormat, sampleFormat, int, bool) {
	for _, r := range exclusiveRates(rate) {
		for _, f := range formatsFor(bits) {
			wf := pcmFormat(channels, mask, f, r)
			if c.supportsExclusive(&wf) {
				return wf, f, r, true
			}
		}
	}
	return waveFormat{}, sampleFormat{}, 0, false
}

// openExclusive opens dev for a stream that has it to itself: of Surround
// channels when asked for them and the device mixes 5.1 or more and takes
// them so, else stereo, at rate or the rate exclusiveFormat finds, in the
// first format of formatsFor(bits) the device takes, driven by its events,
// a period of the device at a time. Its error says why the device can't be
// had so, wrapping ErrExclusiveBusy, ErrExclusiveRefused or
// ErrExclusiveFormat where it is one of those.
func openExclusive(dev *iMMDevice, channels, bits, rate int) (*device, error) {
	var err error
	d := &device{exclusive: true}
	if d.id, err = dev.id(); err != nil {
		return nil, err
	}
	if d.client, err = dev.activateClient(); err != nil {
		return nil, err
	}
	fail := func(err error) (*device, error) {
		d.close()
		return nil, err
	}
	type layout struct {
		channels int
		mask     uint32
	}
	layouts := []layout{{2, speakerStereo}}
	if channels == Surround {
		if n, m, err := d.client.mixFormat(); err == nil {
			if sm, ok := surroundMask(n, m); ok {
				layouts = append([]layout{{Surround, sm}}, layouts...)
			}
		}
	}
	var (
		format waveFormat
		found  bool
	)
	for _, l := range layouts {
		if format, d.format, d.rate, found = exclusiveFormat(d.client, l.channels, l.mask, bits, rate); found {
			d.channels = l.channels
			break
		}
	}
	if !found {
		return fail(fmt.Errorf("%w: %d Hz", ErrExclusiveFormat, rate))
	}
	period, err := d.client.devicePeriod()
	if err != nil {
		return fail(err)
	}
	period = min(max(period, exclusivePeriodLeast), exclusivePeriodMost)
	err = d.client.initializeExclusive(period, &format)
	if errors.Is(err, hresult(audclntEBufferSizeNotAligned)) {
		// The device's buffer, of the period asked for, isn't of whole
		// blocks it moves: a client of its own asks for the period of the
		// frames the buffer has.
		frames, ferr := d.client.bufferSize()
		if ferr != nil {
			return fail(ferr)
		}
		d.client.release()
		if d.client, err = dev.activateClient(); err != nil {
			d.client = nil
			return fail(err)
		}
		period = int64(math.Round(float64(frames) * unitsPerSecond / float64(d.rate)))
		err = d.client.initializeExclusive(period, &format)
	}
	if err != nil {
		return fail(exclusiveWhy(err))
	}
	if err := d.finish(); err != nil {
		return fail(err)
	}
	d.packed = make([]float32, d.channels*int(d.frames))
	d.volume = openEndpointVolume(dev, d.id)
	return d, nil
}

// mode is how the device plays, as an Exclusive stream tells it.
func (d *device) mode() Mode {
	m := Mode{Exclusive: d.exclusive, Rate: d.rate, Channels: d.channels, Shared: d.shared}
	if d.exclusive {
		m.Bits, m.Float = d.format.bits, d.format.float
		m.DeviceVolume = d.volume != nil
	}
	return m
}

// iAudioEndpointVolume is the volume of an endpoint.
type iAudioEndpointVolume struct{ vtbl *iAudioEndpointVolumeVtbl }

type iAudioEndpointVolumeVtbl struct {
	iUnknownVtbl
	registerControlChangeNotify, unregisterControlChangeNotify, getChannelCount,
	setMasterVolumeLevel, setMasterVolumeLevelScalar, getMasterVolumeLevel, getMasterVolumeLevelScalar,
	setChannelVolumeLevel, setChannelVolumeLevelScalar, getChannelVolumeLevel, getChannelVolumeLevelScalar,
	setMute, getMute, getVolumeStepInfo, volumeStepUp, volumeStepDown, queryHardwareSupport, getVolumeRange uintptr
}

func (v *iAudioEndpointVolume) release() { release(unsafe.Pointer(v), &v.vtbl.iUnknownVtbl) }

// endpointVolume is the volume of a device that has one in its hardware,
// which an exclusive stream plays at, as an ownVolume drives it: its
// range's bottom and steps, and the level and the mute it had as the
// stream opened, which it gets again as the stream closes, or, as
// MixMusic quits, from Release, which the device's record holds too, for
// the next start after a crash (#1152), and for when it's back where it
// was unplugged as it played.
type endpointVolume struct {
	v     *iAudioEndpointVolume
	min   float64 // the bottom of its range, in dB
	step  float64 // the dB of a step of its volume
	steps uint32  // how many it has
	had   float64
	// left is the level the stream set last, had before.
	left float64
	// id is the device's endpoint, its record's. mu guards the volume
	// against Release, from another thread: gone is set once the device
	// has back what it had, after which the stream sets it no more.
	id     string
	mu     sync.Mutex
	gone   bool
	forget func()
}

// giveBackWait is how long MixMusic waits, as it quits, for a device to
// get back its volume.
const giveBackWait = 2 * time.Second

func init() { giveBackDevice = giveBackEndpoint }

// activateEndpointVolume returns the volume of dev, its range, the level
// it has and whether it is muted, nil where its hardware has none, or
// Windows doesn't tell it.
func activateEndpointVolume(dev *iMMDevice) (*endpointVolume, volumeRange, float64, bool) {
	var v *iAudioEndpointVolume
	r, _, _ := syscall.SyscallN(dev.vtbl.activate, uintptr(unsafe.Pointer(dev)),
		uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&v)))
	if check(r) != nil || v == nil {
		return nil, volumeRange{}, 0, false
	}
	var support uint32
	r, _, _ = syscall.SyscallN(v.vtbl.queryHardwareSupport, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&support)))
	var lo, hi, inc float32
	r2, _, _ := syscall.SyscallN(v.vtbl.getVolumeRange, uintptr(unsafe.Pointer(v)),
		uintptr(unsafe.Pointer(&lo)), uintptr(unsafe.Pointer(&hi)), uintptr(unsafe.Pointer(&inc)))
	var level float32
	r3, _, _ := syscall.SyscallN(v.vtbl.getMasterVolumeLevel, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&level)))
	var mute int32
	r4, _, _ := syscall.SyscallN(v.vtbl.getMute, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&mute)))
	var at, count uint32
	r5, _, _ := syscall.SyscallN(v.vtbl.getVolumeStepInfo, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&count)))
	if check(r) != nil || support&endpointHardwareSupportVolume == 0 || check(r2) != nil || check(r3) != nil ||
		check(r4) != nil || check(r5) != nil || !(hi > lo) {
		v.release()
		return nil, volumeRange{}, 0, false
	}
	ev := &endpointVolume{v: v, min: float64(lo), steps: count, had: float64(level), left: float64(level)}
	if count > 1 {
		ev.step = float64(hi-lo) / float64(count-1)
	}
	return ev, volumeRange{min: float64(lo), max: float64(hi)}, float64(level), mute != 0
}

// openEndpointVolume returns the volume of dev, the device of the
// endpoint id, which an exclusive stream plays at, nil where its hardware
// has none, or Windows doesn't tell it. A device a run before left changed
// gets back what it had first; then its record holds the level and the
// mute it has, before the stream changes them, and Release gives them
// back, as MixMusic quits.
func openEndpointVolume(dev *iMMDevice, id string) *ownVolume {
	records.leftover(id)
	ev, vr, level, mute := activateEndpointVolume(dev)
	if ev == nil {
		return nil
	}
	ev.id = id
	r := endpointRecord(id, level, mute)
	records.keep(r)
	ev.forget = hold(func() { ev.quit(r) })
	return newOwnVolume(ev, vr, level, mute)
}

// endpointRecord is the record of a device of the endpoint id, whose
// volume is at level, in dB, muted for mute.
func endpointRecord(id string, level float64, mute bool) deviceRecord {
	return deviceRecord{Device: id, Levels: []channelLevel{{DB: level}}, Mute: mute}
}

// quit gives the device back the level and the mute of its record r, as
// MixMusic quits, on a thread of its own with COM set up, as the stream's
// thread has its volume: the stream sets it no more after.
func (ev *endpointVolume) quit(r deviceRecord) {
	ev.mu.Lock()
	defer ev.mu.Unlock()
	if ev.gone {
		return
	}
	ev.gone = true
	records.letGo(r.Device, giveBackEndpoint(r), ev.left)
}

// restore gives the device the level it had as the stream opened, unless
// Release did, and releases it, and reports whether the device took it.
// Its record goes once it did: a device unplugged as it played keeps its
// record, for when it's back.
func (ev *endpointVolume) restore() bool {
	ev.forget()
	ev.mu.Lock()
	back := true
	if !ev.gone {
		ev.gone = true
		back = ev.level(ev.had) == nil && endpointActive(ev.id)
		records.letGo(ev.id, back, ev.left)
	}
	ev.mu.Unlock()
	ev.v.release()
	return back
}

// setLevel sets the device's level, in dB, unless it got back what it
// had, and returns the level it took, as Windows reads it back.
func (ev *endpointVolume) setLevel(db float64) float64 {
	ev.mu.Lock()
	defer ev.mu.Unlock()
	if !ev.gone {
		if ev.level(db) != nil {
			return ev.left
		}
		ev.left = db
		var level float32
		if r, _, _ := syscall.SyscallN(ev.v.vtbl.getMasterVolumeLevel, uintptr(unsafe.Pointer(ev.v)),
			uintptr(unsafe.Pointer(&level))); check(r) == nil {
			ev.left = float64(level)
		}
	}
	return ev.left
}

// setMute mutes the device, or unmutes it, unless it got back what it
// had.
func (ev *endpointVolume) setMute(on bool) {
	ev.mu.Lock()
	defer ev.mu.Unlock()
	if !ev.gone {
		ev.mute(on)
	}
}

// level sets the device's level, in dB, and returns Windows' error, as
// AUDCLNT_E_DEVICE_INVALIDATED once the device is gone. Windows on Arm
// passes floats in registers Go's syscalls don't set: there the volume
// moves to the step of db, a step at a time, and stays where it can't.
func (ev *endpointVolume) level(db float64) error {
	v := ev.v
	if floatArguments {
		r, _, _ := syscall.SyscallN(v.vtbl.setMasterVolumeLevel, uintptr(unsafe.Pointer(v)), uintptr(math.Float32bits(float32(db))), 0)
		return check(r)
	}
	if ev.step <= 0 || ev.steps > endpointVolumeStepsMost {
		return nil
	}
	var at, count uint32
	if r, _, _ := syscall.SyscallN(v.vtbl.getVolumeStepInfo, uintptr(unsafe.Pointer(v)),
		uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&count))); check(r) != nil {
		return check(r)
	}
	want := uint32(min(max(math.Round((db-ev.min)/ev.step), 0), float64(count-1)))
	for ; at < want; at++ {
		if r, _, _ := syscall.SyscallN(v.vtbl.volumeStepUp, uintptr(unsafe.Pointer(v)), 0); check(r) != nil {
			return check(r)
		}
	}
	for ; at > want; at-- {
		if r, _, _ := syscall.SyscallN(v.vtbl.volumeStepDown, uintptr(unsafe.Pointer(v)), 0); check(r) != nil {
			return check(r)
		}
	}
	return nil
}

// mute mutes the device, or unmutes it.
func (ev *endpointVolume) mute(on bool) {
	b := uintptr(0)
	if on {
		b = 1
	}
	syscall.SyscallN(ev.v.vtbl.setMute, uintptr(unsafe.Pointer(ev.v)), b, 0)
}

// errGone is why a device's volume isn't given back: it isn't there.
var errGone = errors.New("output: the device isn't there")

// giveBackEndpoint gives the device of the endpoint its record r names
// the level and the mute the record holds, and reports whether it could:
// false while the device isn't there. It sets them on a thread of its own
// with COM set up, through an endpoint volume of its own, so that it may
// run from any thread, as MixMusic's start and its quit do, waiting
// giveBackWait at most.
func giveBackEndpoint(r deviceRecord) bool {
	if len(r.Levels) == 0 {
		return true
	}
	return atEndpoint(r.Device, func(dev *iMMDevice) error {
		ev, _, level, _ := activateEndpointVolume(dev)
		if ev == nil {
			return nil
		}
		defer ev.v.release()
		if r.turned(level) {
			return nil
		}
		if err := ev.level(r.Levels[0].DB); errors.Is(err, hresult(audclntEInvalidated)) {
			return errGone
		}
		ev.mute(r.Mute)
		return nil
	})
}

// endpointActive reports whether the device of the endpoint id is there,
// as Windows tells it, waiting giveBackWait at most.
func endpointActive(id string) bool {
	return atEndpoint(id, func(*iMMDevice) error { return nil })
}

// atEndpoint calls fn with the device of the endpoint id, while it's
// there, on a thread of its own with COM set up, so that it may run from
// any thread, and reports whether fn returned nil: false where the device
// isn't there, or after giveBackWait.
func atEndpoint(id string, fn func(dev *iMMDevice) error) bool {
	done := make(chan bool, 1)
	go func() {
		err := withCOM(func(e *iMMDeviceEnumerator) error {
			dev, err := e.device(id)
			if err != nil {
				return err
			}
			defer dev.release()
			if st, err := dev.state(); err != nil || st != deviceStateActive {
				return errGone
			}
			return fn(dev)
		})
		done <- err == nil
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(giveBackWait):
		return false
	}
}
