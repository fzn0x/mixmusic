package output

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// The streams of Android 14 and later on a USB DAC (#1198), with a fake of
// the phone's output that lists the DAC.

// dac is a USB DAC as Android lists it: bit-perfect in 24 bits, packed, at
// 44.1 and 96 kHz, and in 16 bits at 48 kHz; its mixer mixes at 44.1 and
// 48 kHz too, and it lists a format of 8 channels.
var dac = usbDevice{id: "usb:FiiO KA3", name: "FiiO KA3", formats: []usbFormat{
	{samples: packed24Samples, rate: 44100, channels: 2, bitPerfect: true},
	{samples: packed24Samples, rate: 96000, channels: 2, bitPerfect: true},
	{samples: int16Samples, rate: 48000, channels: 2, bitPerfect: true},
	{samples: packed24Samples, rate: 192000, channels: 8, bitPerfect: true},
	{samples: int16Samples, rate: 44100, channels: 2},
	{samples: int16Samples, rate: 48000, channels: 2},
}}

// TestChooseUSB plays a track bit-perfect at its own rate where the DAC
// takes it, in the narrowest samples that hold it, else at the nearest of
// its rates; where the DAC has no bit-perfect format, at the rate of its
// mixer's nearest the track's; and nowhere for a DAC that lists nothing.
func TestChooseUSB(t *testing.T) {
	mixerOnly := []usbFormat{{samples: int16Samples, rate: 44100, channels: 2}, {samples: float32Samples, rate: 96000, channels: 2}}
	for _, tt := range []struct {
		name       string
		formats    []usbFormat
		rate, bits int
		want       usbFormat
		ok         bool
	}{
		{"24-bit at 96 kHz", dac.formats, 96000, 24, dac.formats[1], true},
		{"16-bit at 44.1 kHz, in 24 bits", dac.formats, 44100, 16, dac.formats[0], true},
		{"16-bit at 48 kHz", dac.formats, 48000, 16, dac.formats[2], true},
		{"88.2 kHz at its nearest, 96 kHz", dac.formats, 88200, 24, dac.formats[1], true},
		{"192 kHz on 2 channels only", dac.formats, 192000, 24, dac.formats[1], true},
		{"floats at 44.1 kHz", dac.formats, 44100, 0, dac.formats[0], true},
		{"the mixer's at the track's rate", mixerOnly, 96000, 24, mixerOnly[1], true},
		{"the mixer's at the double of the track's rate", mixerOnly, 48000, 16, mixerOnly[1], true},
		{"the mixer's nearest", mixerOnly, 32000, 16, mixerOnly[0], true},
		{"none listed", nil, 44100, 16, usbFormat{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := chooseUSB(tt.formats, tt.rate, tt.bits)
			if got != tt.want || ok != tt.ok {
				t.Errorf("chooseUSB(%d Hz, %d bits) = %+v, %v; want %+v, %v", tt.rate, tt.bits, got, ok, tt.want, tt.ok)
			}
		})
	}
}

// TestUSBSamples takes Android's encodings of PCM, of 24 bits packed in 3
// bytes, and no other.
func TestUSBSamples(t *testing.T) {
	for _, tt := range []struct {
		bits  int
		float bool
		want  sampleFormat
		ok    bool
	}{
		{16, false, int16Samples, true},
		{24, false, packed24Samples, true},
		{32, false, int32Samples, true},
		{32, true, float32Samples, true},
		{8, false, sampleFormat{}, false},
		{64, true, sampleFormat{}, false},
	} {
		if got, ok := usbSamples(tt.bits, tt.float); got != tt.want || ok != tt.ok {
			t.Errorf("usbSamples(%d, %v) = %+v, %v; want %+v, %v", tt.bits, tt.float, got, ok, tt.want, tt.ok)
		}
	}
}

// TestPhoneDevices lists the phone itself first, the default, then the USB
// devices by name, which are named by their IDs where Android names them
// nothing.
func TestPhoneDevices(t *testing.T) {
	got := phoneDevices([]usbDevice{{id: "usb:Zorloo", name: "Zorloo"}, {id: "usb:"}, dac})
	want := []Device{{ID: PhoneDevice, Name: "This device", Default: true}, {ID: "usb:FiiO KA3", Name: "FiiO KA3"},
		{ID: "usb:", Name: "usb:"}, {ID: "usb:Zorloo", Name: "Zorloo"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("phoneDevices = %v, want %v", got, want)
	}
	if got := phoneDevices(nil); len(got) != 1 || got[0].ID != PhoneDevice {
		t.Errorf("phoneDevices(nil) = %v, want the phone alone", got)
	}
}

// TestAndroidMixer tells which of exclusive mode's reasons Android's mixer
// is: Android declined the device, or the device has no bit-perfect format.
func TestAndroidMixer(t *testing.T) {
	declined := error(&AndroidMixer{Declined: true, Rate: 96000})
	if !errors.Is(declined, ErrExclusiveRefused) || errors.Is(declined, ErrExclusiveFormat) {
		t.Errorf("%v: refused %v, format %v; want refused alone", declined,
			errors.Is(declined, ErrExclusiveRefused), errors.Is(declined, ErrExclusiveFormat))
	}
	mixes := error(&AndroidMixer{Rate: 44100})
	if !errors.Is(mixes, ErrExclusiveFormat) || errors.Is(mixes, ErrExclusiveRefused) {
		t.Errorf("%v: refused %v, format %v; want format alone", mixes,
			errors.Is(mixes, ErrExclusiveRefused), errors.Is(mixes, ErrExclusiveFormat))
	}
}

// heard is what a stream told, in order, and whether render was called
// before it told anything.
type heard struct {
	mu        sync.Mutex
	modes     []Mode
	moves     []bool
	early     bool
	periods   int
	lastRates []int
}

func (h *heard) mode(m Mode) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.modes = append(h.modes, m)
}

func (h *heard) moved(fallback bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.moves = append(h.moves, fallback)
}

// render renders a full-scale sine of a quarter, -0.5, 0.25 and 0
// in turn, on both channels.
func (h *heard) render(out []float32, _ int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.modes) == 0 {
		h.early = true
	}
	h.periods++
	for i := range out {
		out[i] = []float32{0.5, -0.5, 0.25, 0}[i/2%4]
	}
}

// last returns the last Mode told, and how many were.
func (h *heard) last() (Mode, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.modes) == 0 {
		return Mode{}, 0
	}
	return h.modes[len(h.modes)-1], len(h.modes)
}

// options are those of an Exclusive stream on the DAC, of a track of bits
// at rate.
func (h *heard) options(rate, bits int) Options {
	return Options{Render: h.render, Device: dac.id, Exclusive: true, Rate: rate, Bits: bits, Mode: h.mode, Moved: h.moved}
}

// playOn has f play until stop closes, as a phone's output does.
func playOn(f *fakePhone, stop chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(time.Millisecond):
			f.play(480)
		}
	}
}

// stopStream stops s while f plays on.
func stopStream(f *fakePhone, s *phoneStream) {
	stop := make(chan struct{})
	go playOn(f, stop)
	s.Stop()
	close(stop)
}

// waitUntil waits until ok, for 5 s at most.
func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("waited for %s", what)
		}
	}
}

// TestPhoneStreamBitPerfect plays a track of 24 bits at 96 kHz to the DAC
// bit-perfect: the output opens on it in 24 bits packed, 40 ms ahead, and
// takes periods of 10 ms of those, the samples as render made them; the
// stream tells it has the DAC to itself, with its volume on the DAC,
// before render plays, and that the DAC is there.
func TestPhoneStreamBitPerfect(t *testing.T) {
	f := newFakePhone()
	f.usb = []usbDevice{dac}
	f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
	var h heard
	s, err := openPhone(f, h.options(96000, 24), errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	defer stopStream(f, s)
	f.waitFull(t)
	f.mu.Lock()
	if f.device != dac.id || f.format != dac.formats[1] || f.ahead != 3840 || f.opens != 0 {
		t.Errorf("opened %q in %+v, %d frames ahead, on the phone %d times; want the DAC in %+v, 3840, never",
			f.device, f.format, f.ahead, f.opens, dac.formats[1])
	}
	if len(f.writes) == 0 || f.writes[0] != 960*2*3 {
		t.Errorf("writes of %v bytes, want %d: 10 ms of 24 bits packed, in stereo", f.writes, 960*2*3)
	}
	for i, want := range []byte{0, 0, 0x40, 0, 0, 0x40, 0, 0, 0xc0, 0, 0, 0xc0, 0, 0, 0x20, 0, 0, 0x20} {
		if f.raw[i] != want {
			t.Fatalf("byte %d is %#x, want %#x: the samples packed as they are, in %x", i, f.raw[i], want, f.raw[:18])
		}
	}
	f.mu.Unlock()
	m, _ := h.last()
	want := Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, DeviceVolume: true}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !m.Equal(want) || h.early {
		t.Errorf("told %+v, render before it %v; want %+v, before render", m, h.early, want)
	}
	if fmt.Sprint(h.moves) != "[false]" {
		t.Errorf("Moved told %v, want [false]: the DAC is there", h.moves)
	}
	if got, want := s.Delay(), time.Duration(f.held+f.latency)*time.Second/96000; got != want {
		t.Errorf("Delay() = %v, want %v", got, want)
	}
}

// TestPhoneStreamMixer plays to the DAC through Android's mixer, and tells
// why: the DAC has no bit-perfect format, and its mixer mixes at the
// track's rate; or Android declined the format, didn't read back
// bit-perfect, or played elsewhere. The volume stays the engine's.
func TestPhoneStreamMixer(t *testing.T) {
	mixerOnly := usbDevice{id: dac.id, name: dac.name, formats: dac.formats[4:]}
	for _, tt := range []struct {
		name   string
		device usbDevice
		route  usbRoute
		want   error
	}{
		{"no bit-perfect format", mixerOnly, usbRoute{preferred: true, routed: true}, &AndroidMixer{Rate: 44100}},
		{"declined", dac, usbRoute{}, &AndroidMixer{Declined: true, Rate: 44100}},
		{"not bit-perfect", dac, usbRoute{preferred: true, routed: true}, &AndroidMixer{Declined: true, Rate: 44100}},
		{"elsewhere", dac, usbRoute{preferred: true, bitPerfect: true}, &AndroidMixer{Declined: true, Rate: 44100}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePhone()
			f.usb, f.route = []usbDevice{tt.device}, tt.route
			var h heard
			s, err := openPhone(f, h.options(44100, 16), errPhoneInterrupted)
			if err != nil {
				t.Fatal(err)
			}
			defer stopStream(f, s)
			f.waitFull(t)
			m, _ := h.last()
			if want := (Mode{Rate: 44100, Channels: 2, Shared: tt.want}); !m.Equal(want) {
				t.Errorf("told %+v, want %+v", m, want)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.device != dac.id || f.format.rate != 44100 {
				t.Errorf("opened %q at %d Hz, want the DAC at 44100", f.device, f.format.rate)
			}
		})
	}
}

// TestPhoneStreamNoFormat plays on the phone, at the track's rate, where
// the DAC lists no format, or the phone can't open it, and tells why.
func TestPhoneStreamNoFormat(t *testing.T) {
	for _, tt := range []struct {
		name      string
		device    usbDevice
		deviceErr error
		want      string
	}{
		{"no format", usbDevice{id: dac.id, name: dac.name}, nil, ErrExclusiveFormat.Error()},
		{"can't open", dac, errors.New("BAD_VALUE"), "output: the phone couldn't open the device: BAD_VALUE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePhone()
			f.usb, f.deviceErr = []usbDevice{tt.device}, tt.deviceErr
			var h heard
			s, err := openPhone(f, h.options(88200, 24), errPhoneInterrupted)
			if err != nil {
				t.Fatal(err)
			}
			defer stopStream(f, s)
			f.waitFull(t)
			m, _ := h.last()
			if m.Exclusive || m.Rate != 88200 || m.Shared == nil || m.Shared.Error() != tt.want {
				t.Errorf("told %+v, want shared at 88200 Hz, as %q", m, tt.want)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.device != "" || f.opens != 1 || f.rate != 88200 {
				t.Errorf("plays on %q, opened on the phone %d times at %d Hz; want the phone, once, at 88200", f.device, f.opens, f.rate)
			}
		})
	}
}

// TestPhoneStreamUnplugged plays on the phone, at the rate it played at,
// once the DAC is unplugged, and tells so, with no failure; and on the DAC
// again, to itself, once it's plugged in again.
func TestPhoneStreamUnplugged(t *testing.T) {
	f := newFakePhone()
	f.usb = []usbDevice{dac}
	f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
	var h heard
	o := h.options(96000, 24)
	o.Failed = func(err error) { t.Errorf("the stream failed: %v", err) }
	s, err := openPhone(f, o, errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	defer stopStream(f, s)
	f.waitFull(t)

	f.mu.Lock()
	f.usb = nil
	f.writeErr = fmt.Errorf("%w: unplugged", errDeviceGone)
	f.changed.Broadcast()
	f.mu.Unlock()
	waitUntil(t, "the phone", func() bool { _, n := h.last(); return n == 2 })
	f.waitFull(t)
	m, _ := h.last()
	if want := (Mode{Rate: 96000, Channels: 2}); !m.Equal(want) {
		t.Errorf("told %+v once unplugged, want %+v", m, want)
	}
	f.mu.Lock()
	if f.device != "" || f.rate != 96000 || f.opens != 1 {
		t.Errorf("plays on %q at %d Hz, opened on the phone %d times; want the phone at 96000, once", f.device, f.rate, f.opens)
	}
	f.usb = []usbDevice{dac}
	f.mu.Unlock()
	// The stream looks for the DAC as it writes.
	playing := make(chan struct{})
	go playOn(f, playing)
	waitUntil(t, "the DAC again", func() bool { _, n := h.last(); return n == 3 })
	close(playing)
	if m, _ := h.last(); !m.Exclusive || m.Rate != 96000 {
		t.Errorf("told %+v once plugged in again, want the DAC to itself", m)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if fmt.Sprint(h.moves) != "[false true false]" {
		t.Errorf("Moved told %v, want [false true false]", h.moves)
	}
}

// TestPhoneStreamAway plays on the phone, at the track's rate, while the
// DAC asked for isn't plugged in, and tells so; without exclusive mode it
// plays on the phone on the DAC too, as the system routes it, and never
// opens it.
func TestPhoneStreamAway(t *testing.T) {
	f := newFakePhone()
	var h heard
	s, err := openPhone(f, h.options(44100, 16), errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	f.waitFull(t)
	if m, _ := h.last(); !m.Equal(Mode{Rate: 44100, Channels: 2}) {
		t.Errorf("told %+v, want shared at 44100 Hz, for no reason", m)
	}
	h.mu.Lock()
	if fmt.Sprint(h.moves) != "[true]" {
		t.Errorf("Moved told %v, want [true]", h.moves)
	}
	h.mu.Unlock()
	stopStream(f, s)

	f = newFakePhone()
	f.usb = []usbDevice{dac}
	h = heard{}
	o := h.options(44100, 16)
	o.Exclusive = false
	if s, err = openPhone(f, o, errPhoneInterrupted); err != nil {
		t.Fatal(err)
	}
	defer stopStream(f, s)
	f.waitFull(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deviceOpens != 0 || f.opens != 1 || f.rate != 44100 {
		t.Errorf("opened the DAC %d times, the phone %d at %d Hz; want the phone alone, at 44100", f.deviceOpens, f.opens, f.rate)
	}
	if _, n := h.last(); n != 0 {
		t.Errorf("told %d modes without exclusive mode, want none", n)
	}
}

// TestPhoneStreamDeclinedAgain asks Android for the DAC again a while after
// it declined it, as during a call, and plays to it bit-perfect once it
// takes it.
func TestPhoneStreamDeclinedAgain(t *testing.T) {
	defer func(was time.Duration) { usbRetry = was }(usbRetry)
	usbRetry = time.Millisecond
	f := newFakePhone()
	f.usb = []usbDevice{dac}
	var h heard
	s, err := openPhone(f, h.options(44100, 16), errPhoneInterrupted)
	if err != nil {
		t.Fatal(err)
	}
	defer stopStream(f, s)
	f.waitFull(t)
	if m, _ := h.last(); m.Exclusive || !errors.Is(m.Shared, ErrExclusiveRefused) {
		t.Errorf("told %+v, want declined", m)
	}
	f.mu.Lock()
	f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
	f.mu.Unlock()
	playing := make(chan struct{})
	go playOn(f, playing)
	waitUntil(t, "the DAC to itself", func() bool { m, _ := h.last(); return m.Exclusive })
	close(playing)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deviceOpens != 2 || f.opens != 0 {
		t.Errorf("opened the DAC %d times, the phone %d; want the DAC twice", f.deviceOpens, f.opens)
	}
}
