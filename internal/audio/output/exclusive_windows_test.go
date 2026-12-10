//go:build windows && (amd64 || arm64)

package output

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// TestPCMFormat checks the WAVEFORMATEXTENSIBLE of each format an
// exclusive stream asks for: its container, its valid bits, its blocks and
// its subtype.
func TestPCMFormat(t *testing.T) {
	if n := unsafe.Sizeof(waveFormat{}); n != 40 {
		t.Fatalf("WAVEFORMATEXTENSIBLE of %d bytes", n)
	}
	for _, c := range []struct {
		f           sampleFormat
		size, valid int
		sub         guid
	}{
		{int16Samples, 16, 16, subtypePCM},
		{int24Samples, 32, 24, subtypePCM},
		{packed24Samples, 24, 24, subtypePCM},
		{int32Samples, 32, 32, subtypePCM},
		{float32Samples, 32, 32, subtypeIEEEFloat},
	} {
		for _, ch := range []int{2, Surround} {
			for _, rate := range []int{44100, Rate, 192000} {
				w := pcmFormat(ch, speakerStereo, c.f, rate)
				block := ch * c.size / 8
				if w.formatTag != waveFormatExtensible || int(w.channels) != ch || int(w.bitsPerSample) != c.size ||
					int(w.validBits) != c.valid || int(w.blockAlign) != block || w.avgBytesPerSec != uint32(rate*block) ||
					int(w.samplesPerSec) != rate || w.subFormat != c.sub || w.size != 22 {
					t.Errorf("%+v of %d channels at %d Hz: %+v", c.f, ch, rate, w)
				}
			}
		}
	}
}

// otherDevices returns the devices that aren't the system's default, for
// an exclusive stream to take without silencing what the user hears.
func otherDevices(t *testing.T) []Device {
	t.Helper()
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	devices, err := Devices()
	if err != nil {
		t.Skip(err)
	}
	var others []Device
	for _, d := range devices {
		if !d.Default {
			others = append(others, d)
		}
	}
	if len(others) == 0 {
		t.Skip("no output device but the default one, which an exclusive stream would take from the other apps")
	}
	return others
}

// modes keeps what Mode told.
type modes struct {
	mu   sync.Mutex
	told []Mode
}

func (m *modes) tell(md Mode) {
	m.mu.Lock()
	m.told = append(m.told, md)
	m.mu.Unlock()
}

func (m *modes) first(t *testing.T) Mode {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.told) == 0 {
		t.Fatal("Mode told nothing")
	}
	return m.told[0]
}

// TestExclusiveStream plays half a second of silence on a device that
// isn't the default one, to itself: Mode tells, before render plays, that
// it has it, of which format, or, where the device can't be had, why it
// plays shared. Render is called for about as many frames as play, in
// periods of the device's buffer. A second stream that asks for the device
// while the first has it plays shared, as another app has it. It opens the
// device, so it runs only with MIXMUSIC_AUDIO=1.
func TestExclusiveStream(t *testing.T) {
	dev := otherDevices(t)[0]
	t.Logf("on %q", dev.Name)
	var frames atomic.Int64
	var m modes
	s, err := Open(Options{
		Channels:  2,
		Render:    func(out []float32, ch int) { clear(out); frames.Add(int64(len(out) / ch)) },
		Failed:    func(err error) { t.Errorf("the stream failed: %v", err) },
		Device:    dev.ID,
		Exclusive: true,
		Bits:      16,
		Volume:    1,
		Mode: func(md Mode) {
			if frames.Load() != 0 {
				t.Errorf("Mode told %+v after render played", md)
			}
			m.tell(md)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	time.Sleep(500 * time.Millisecond)
	md := m.first(t)
	t.Logf("mode %+v, delay %v", md, s.Delay())
	if !md.Exclusive {
		s.Stop()
		if md.Shared == nil {
			t.Fatalf("plays shared, and Mode says not why: %+v", md)
		}
		t.Skipf("the device plays shared: %v", md.Shared)
	}
	if md.Rate != Rate || md.Channels != 2 || md.Bits == 0 || md.Shared != nil {
		t.Errorf("mode %+v", md)
	}

	t.Run("another stream while it has the device", func(t *testing.T) {
		var other modes
		o, err := Open(Options{
			Channels:  2,
			Render:    func(out []float32, _ int) { clear(out) },
			Device:    dev.ID,
			Exclusive: true,
			Mode:      other.tell,
		})
		if err == nil {
			defer o.Stop()
		}
		if md := other.first(t); md.Exclusive || !errors.Is(md.Shared, ErrExclusiveBusy) {
			t.Errorf("the second stream: %+v, %v", md, err)
		}
	})

	s.Stop()
	elapsed := time.Since(start)
	want := elapsed.Seconds() * Rate
	if got := float64(frames.Load()); got < want*0.8 || got > want*1.2+Rate/10 {
		t.Errorf("rendered %.0f frames in %v, want about %.0f", got, elapsed, want)
	}

	// The device is free again: another stream has it to itself.
	var again modes
	s, err = Open(Options{Channels: 2, Render: func(out []float32, _ int) { clear(out) }, Device: dev.ID, Exclusive: true, Mode: again.tell})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	s.Stop()
	if md := again.first(t); !md.Exclusive {
		t.Errorf("after the first let it go: %+v", md)
	}
}

// TestExclusiveRate plays a second of silence on a device that isn't the
// default one, to itself, at 44.1 kHz and at 96 kHz (#657): the stream
// plays at the rate asked where the device takes it, else at the first of
// exclusiveRates it takes, as Mode tells, and render makes frames at the
// pace of that rate. It opens the device, so it runs only with
// MIXMUSIC_AUDIO=1.
func TestExclusiveRate(t *testing.T) {
	dev := otherDevices(t)[0]
	t.Logf("on %q", dev.Name)
	for _, rate := range []int{44100, 96000} {
		var frames atomic.Int64
		var m modes
		s, err := Open(Options{
			Channels:  2,
			Render:    func(out []float32, ch int) { clear(out); frames.Add(int64(len(out) / ch)) },
			Failed:    func(err error) { t.Errorf("the stream failed: %v", err) },
			Device:    dev.ID,
			Exclusive: true,
			Bits:      24,
			Rate:      rate,
			Mode:      m.tell,
		})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		time.Sleep(time.Second)
		delay := s.Delay()
		s.Stop()
		elapsed := time.Since(start)
		md := m.first(t)
		t.Logf("%d Hz: mode %+v, delay %v", rate, md, delay)
		if !md.Exclusive {
			t.Skipf("the device plays shared: %v", md.Shared)
		}
		if !slices.Contains(exclusiveRates(rate), md.Rate) {
			t.Errorf("%d Hz: plays at %d Hz", rate, md.Rate)
		}
		if takes(t, dev.ID, rate) && md.Rate != rate {
			t.Errorf("%d Hz: the device takes it, and the stream plays at %d Hz", rate, md.Rate)
		}
		want := elapsed.Seconds() * float64(md.Rate)
		if got := float64(frames.Load()); got < want*0.8 || got > want*1.2+float64(md.Rate)/10 {
			t.Errorf("%d Hz: rendered %.0f frames in %v, want about %.0f", rate, got, elapsed, want)
		}
		if delay <= 0 || delay > 200*time.Millisecond {
			t.Errorf("%d Hz: delay %v", rate, delay)
		}
	}
}

// takes reports whether the device of the ID takes stereo at rate to
// itself, in any format an exclusive stream asks for.
func takes(t *testing.T, id string, rate int) bool {
	t.Helper()
	var ok bool
	err := withCOM(func(e *iMMDeviceEnumerator) error {
		d, err := e.device(id)
		if err != nil {
			return err
		}
		defer d.release()
		c, err := d.activateClient()
		if err != nil {
			return err
		}
		defer c.release()
		for _, f := range formatsFor(24) {
			wf := pcmFormat(2, speakerStereo, f, rate)
			if c.supportsExclusive(&wf) {
				ok = true
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// TestExclusiveVolume checks that a stream that has a device with a volume
// of its own to itself plays at it: opening never raises it, the stream
// sets it, and stopping gives the device the level it had. It runs on a
// device that isn't the default one, with MIXMUSIC_AUDIO=1.
func TestExclusiveVolume(t *testing.T) {
	var dev Device
	level := func() (float64, bool) {
		var db float64
		var ok bool
		withCOM(func(e *iMMDeviceEnumerator) error {
			d, err := e.device(dev.ID)
			if err != nil {
				return err
			}
			defer d.release()
			if ev, _, level, _ := activateEndpointVolume(d); ev != nil {
				db, ok = level, true
				ev.v.release()
			}
			return nil
		})
		return db, ok
	}
	var had float64
	found := false
	for _, d := range otherDevices(t) {
		dev = d
		if had, found = level(); found {
			break
		}
	}
	if !found {
		t.Skip("no device but the default one has a volume in its hardware")
	}
	t.Logf("on %q", dev.Name)
	var m modes
	s, err := Open(Options{Channels: 2, Render: func(out []float32, _ int) { clear(out) }, Device: dev.ID, Exclusive: true, Volume: 1, Mode: m.tell})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if md := m.first(t); !md.Exclusive || !md.DeviceVolume {
		s.Stop()
		t.Skipf("plays %+v", md)
	}
	if now, _ := level(); now > had+0.01 {
		t.Errorf("opening raised the volume from %v to %v dB", had, now)
	}
	s.SetDeviceVolume(0.5)
	time.Sleep(100 * time.Millisecond)
	now, _ := level()
	s.Stop()
	t.Logf("had %v dB, at the gain 0.5 %v dB", had, now)
	if after, _ := level(); after != had {
		t.Errorf("after the stream, the volume is %v dB, not %v", after, had)
	}
	if had > -5 && now > -5 {
		t.Errorf("the gain 0.5 left the volume at %v dB", now)
	}
}

// volumeRecords returns the record of the volume of each active device
// that has one in its hardware, as a stream that opened it would keep it.
func volumeRecords(t *testing.T) []deviceRecord {
	t.Helper()
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	devices, err := Devices()
	if err != nil {
		t.Skip(err)
	}
	var out []deviceRecord
	for _, d := range devices {
		withCOM(func(e *iMMDeviceEnumerator) error {
			dev, err := e.device(d.ID)
			if err != nil {
				return err
			}
			defer dev.release()
			if ev, _, level, mute := activateEndpointVolume(dev); ev != nil {
				out = append(out, endpointRecord(d.ID, level, mute))
				ev.v.release()
			}
			return nil
		})
	}
	if len(out) == 0 {
		t.Skip("no device has a volume in its hardware")
	}
	return out
}

// TestGiveBackEndpoint gives each device with a volume in its hardware the
// level and the mute it has, as the next start after a crash gives a
// device its record's, from a thread of its own: nothing changes. A
// device that isn't there keeps its record (#1152).
func TestGiveBackEndpoint(t *testing.T) {
	before := volumeRecords(t)
	for _, r := range before {
		if !giveBackEndpoint(r) {
			t.Errorf("%q wasn't given back %+v", r.Device, r)
		}
	}
	if after := volumeRecords(t); !slices.EqualFunc(before, after, func(a, b deviceRecord) bool {
		return a.Device == b.Device && a.Mute == b.Mute && slices.Equal(a.Levels, b.Levels)
	}) {
		t.Errorf("the devices had %+v, and have %+v", before, after)
	}
	if giveBackEndpoint(endpointRecord("{0.0.0.00000000}.{00000000-0000-0000-0000-000000000000}", -10, false)) {
		t.Error("a device that isn't there was given back its volume")
	}
}

// TestEndpointVolumeQuit opens the volume of a device with one in its
// hardware as a stream does: its record is kept before anything changes,
// Release gives it back from another thread, as MixMusic quits, and
// forgets the record, and the stream's own restore after leaves it. It
// changes no device's volume, as the stream sets none (#1152).
func TestEndpointVolumeQuit(t *testing.T) {
	r := volumeRecords(t)[0]
	path := filepath.Join(t.TempDir(), "devices.json")
	records.mu.Lock()
	records.path, records.loaded, records.held = path, true, nil
	records.mu.Unlock()
	defer func() {
		records.mu.Lock()
		records.path, records.loaded, records.held = "", false, nil
		records.mu.Unlock()
	}()
	err := withCOM(func(e *iMMDeviceEnumerator) error {
		dev, err := e.device(r.Device)
		if err != nil {
			return err
		}
		defer dev.release()
		v := openEndpointVolume(dev, r.Device)
		if v == nil {
			t.Fatal("no volume")
		}
		kept := &keeper{path: path}
		kept.load()
		if got := kept.held[r.Device]; got.Mute != r.Mute || !slices.Equal(got.Levels, r.Levels) {
			t.Errorf("kept %+v before any change, want %+v", got, r)
		}
		Release()
		ev := v.c.(*endpointVolume)
		if !ev.gone {
			t.Error("Release didn't give the device back its volume")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("the record stayed after Release: %v", err)
		}
		v.restore()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if after := volumeRecords(t); !slices.ContainsFunc(after, func(a deviceRecord) bool {
		return a.Device == r.Device && a.Mute == r.Mute && slices.Equal(a.Levels, r.Levels)
	}) {
		t.Errorf("the device had %+v, and has %+v", r, after)
	}
}
