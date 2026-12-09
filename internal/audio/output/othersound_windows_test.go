//go:build windows && (amd64 || arm64)

package output

import (
	"math"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func (v *iSimpleAudioVolume) setMute(mute bool) error {
	var m uintptr
	if mute {
		m = 1
	}
	r, _, _ := syscall.SyscallN(v.vtbl.setMute, uintptr(unsafe.Pointer(v)), m, 0)
	return check(r)
}

// setMasterVolume sets the session's volume, from 0 to 1. The float goes
// as its bits, in the slot of an integer: the runtime loads both
// registers of the first four arguments.
func (v *iSimpleAudioVolume) setMasterVolume(level float32) error {
	r, _, _ := syscall.SyscallN(v.vtbl.setMasterVolume, uintptr(unsafe.Pointer(v)), uintptr(math.Float32bits(level)), 0)
	return check(r)
}

// TestSessionLayouts checks the vtables of the session interfaces, which
// list their methods after those of IUnknown, as audiopolicy.h has them.
func TestSessionLayouts(t *testing.T) {
	const w = unsafe.Sizeof(uintptr(0))
	for _, c := range []struct {
		name    string
		size    uintptr
		methods int
	}{
		{"IAudioSessionManager2", unsafe.Sizeof(iAudioSessionManager2Vtbl{}), 3 + 7},
		{"IAudioSessionEnumerator", unsafe.Sizeof(iAudioSessionEnumeratorVtbl{}), 3 + 2},
		{"IAudioSessionControl2", unsafe.Sizeof(iAudioSessionControlVtbl{}), 3 + 9 + 5},
		{"IAudioMeterInformation", unsafe.Sizeof(iAudioMeterInformationVtbl{}), 3 + 4},
		{"ISimpleAudioVolume", unsafe.Sizeof(iSimpleAudioVolumeVtbl{}), 3 + 4},
		{"IAudioVolumeDuckNotification", unsafe.Sizeof(duckVtbl{}), 3 + 2},
	} {
		if c.size != uintptr(c.methods)*w {
			t.Errorf("%s: %d bytes, want %d methods", c.name, c.size, c.methods)
		}
	}
}

// TestDuckNotifier tells the notifier what the system tells it, through
// its vtable as COM calls it: a call counts communications sessions until
// it is told they are gone, and it wakes the reading each time. It
// answers for IUnknown and its own interface only.
func TestDuckNotifier(t *testing.T) {
	n := &duckNotifier{vtbl: duckMethods(), wake: make(chan struct{}, 1)}
	call := func(method uintptr, args ...uintptr) uintptr {
		r, _, _ := syscall.SyscallN(method, append([]uintptr{uintptr(unsafe.Pointer(n))}, args...)...)
		return r
	}
	var out uintptr
	if r := call(n.vtbl.queryInterface, uintptr(unsafe.Pointer(&iidIAudioVolumeDuckNotifier)), uintptr(unsafe.Pointer(&out))); r != sOK || out != uintptr(unsafe.Pointer(n)) {
		t.Errorf("asked for its interface: %#x, %#x", r, out)
	}
	if r := call(n.vtbl.queryInterface, uintptr(unsafe.Pointer(&iidIAudioMeterInformation)), uintptr(unsafe.Pointer(&out))); r != eNoInterface || out != 0 {
		t.Errorf("asked for another: %#x, %#x", r, out)
	}
	call(n.vtbl.onVolumeDuck, 0, 2)
	if n.calls.Load() != 2 || len(n.wake) != 1 {
		t.Errorf("after a call: %d sessions, woke %d", n.calls.Load(), len(n.wake))
	}
	<-n.wake
	call(n.vtbl.onVolumeUnduck, 0)
	if n.calls.Load() != 0 || len(n.wake) != 1 {
		t.Errorf("after the call: %d sessions, woke %d", n.calls.Load(), len(n.wake))
	}
}

// tonePlayer plays a tone of amplitude amp on dev, as another app would.
func tonePlayer(t *testing.T, dev Device, amp float64) *Stream {
	t.Helper()
	phase := 0
	s, err := Open(Options{Channels: 2, Device: dev.ID, Render: func(out []float32, _ int) {
		for i := 0; i+1 < len(out); i += 2 {
			v := float32(amp * math.Sin(2*math.Pi*440*float64(phase)/Rate))
			out[i], out[i+1] = v, v
			phase++
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testDevice returns the device the real tests play on: one that isn't the
// system's default, which MIXMUSIC_AUDIO_DEVICE names by part of its name,
// else the first of them.
func testDevice(t *testing.T) Device {
	t.Helper()
	others := otherDevices(t)
	if want := os.Getenv("MIXMUSIC_AUDIO_DEVICE"); want != "" {
		for _, d := range others {
			if strings.Contains(d.Name, want) {
				return d
			}
		}
		t.Skipf("no device but the default one has %q in its name", want)
	}
	return others[0]
}

// reading keeps what WatchOtherSound told.
type reading struct {
	mu   sync.Mutex
	last OtherSound
	seen []OtherSound
}

func (r *reading) changed(o OtherSound) {
	r.mu.Lock()
	r.last = o
	r.seen = append(r.seen, o)
	r.mu.Unlock()
}

func (r *reading) now() OtherSound {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("%s didn't happen", what)
}

// TestWatchOtherSound plays a tone on a device that isn't the default one,
// in a second stream, as another app would, and has the reading tell that
// sound plays while it does and that none does once it stops, with the
// process of the test excluded in between. It opens the audio device, so
// it runs only with MIXMUSIC_AUDIO=1, on a device that isn't the default.
func TestWatchOtherSound(t *testing.T) {
	dev := testDevice(t)
	t.Logf("on %q", dev.Name)
	var r reading
	excluded := false
	var mu sync.Mutex
	stop, err := WatchOtherSound(WatchOptions{
		Device: func() string { return dev.ID }, NoCommunications: true, Changed: r.changed,
		Exclude: func() map[uint32]bool {
			mu.Lock()
			defer mu.Unlock()
			if excluded {
				return map[uint32]bool{uint32(os.Getpid()): true}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	time.Sleep(1200 * time.Millisecond)
	if r.now().Sound {
		t.Fatal("sound on the device before anything plays")
	}
	s := tonePlayer(t, dev, 0.3)
	started := time.Now()
	waitFor(t, "the tone heard", func() bool { return r.now().Sound })
	t.Logf("the tone read after %v", time.Since(started).Round(10*time.Millisecond))
	// MixMusic's own process never counts: the next listing leaves it out.
	mu.Lock()
	excluded = true
	mu.Unlock()
	waitFor(t, "the tone of the excluded process left out", func() bool { return !r.now().Sound })
	mu.Lock()
	excluded = false
	mu.Unlock()
	waitFor(t, "the tone heard again", func() bool { return r.now().Sound })
	s.Stop()
	waitFor(t, "silence read once the stream stops", func() bool { return !r.now().Sound })
	// A tone quieter than the threshold is no sound.
	quiet := tonePlayer(t, dev, 0.005)
	time.Sleep(1500 * time.Millisecond)
	quiet.Stop()
	if r.now().Sound {
		t.Error("a tone under the threshold counted")
	}
	r.mu.Lock()
	t.Logf("readings told: %+v", r.seen)
	r.mu.Unlock()
}

// TestSessionMeter reads the meter of a session of another app, which
// Microsoft documents for devices only. On Windows 11 it reads the stream
// before the session's own volume and mute (its raw reading is logged), so
// a session reads as the meter's peak times its volume, and a muted one
// doesn't count. It plays on a device that isn't the default one, with
// MIXMUSIC_AUDIO=1.
func TestSessionMeter(t *testing.T) {
	dev := testDevice(t)
	s := tonePlayer(t, dev, 0.4)
	defer s.Stop()
	time.Sleep(300 * time.Millisecond)
	peak := func(p *sessionProbe) float32 {
		var high float32
		for range 30 {
			if _, v := p.read(); v > high {
				high = v
			}
			time.Sleep(10 * time.Millisecond)
		}
		return high
	}
	err := withCOM(func(e *iMMDeviceEnumerator) error {
		d, err := e.device(dev.ID)
		if err != nil {
			return err
		}
		defer d.release()
		m, err := d.sessionManager()
		if err != nil {
			return err
		}
		defer m.release()
		var own *sessionProbe
		for _, p := range listSessions(m, nil) {
			if p.pid == uint32(os.Getpid()) {
				own = p
			} else {
				p.release()
			}
		}
		if own == nil {
			t.Fatal("the test's own session isn't listed")
		}
		defer own.release()
		if active, _ := own.read(); !active {
			t.Fatal("the session of a stream that plays isn't active")
		}
		full := peak(own)
		own.volume.setMasterVolume(0.5)
		half := peak(own)
		own.volume.setMasterVolume(1)
		own.volume.setMute(true)
		active, _ := own.read()
		mutedPeak, _ := own.meter.peak()
		own.volume.setMute(false)
		own.volume.setMasterVolume(0)
		time.Sleep(50 * time.Millisecond)
		silent := peak(own)
		own.volume.setMasterVolume(1)
		t.Logf("read at volume 1: %.3f; at 0.5: %.3f; at 0: %.3f; muted: active %v, raw meter %.3f", full, half, silent, active, mutedPeak)
		if full < 0.3 || full > 0.5 {
			t.Errorf("a tone of 0.4 reads %.3f at full volume", full)
		}
		if half < 0.15 || half > 0.25 {
			t.Errorf("a tone of 0.4 reads %.3f at half the session's volume", half)
		}
		if silent > SoundThreshold {
			t.Errorf("a session at volume 0 reads %.3f", silent)
		}
		if active {
			t.Error("a muted session counts as active")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestDuckRegistration registers the notifier with the default
// communications device, which only listens to it, and takes it back.
// With MIXMUSIC_AUDIO=1.
func TestDuckRegistration(t *testing.T) {
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	n := &duckNotifier{vtbl: duckMethods(), wake: make(chan struct{}, 1)}
	err := withCOM(func(e *iMMDeviceEnumerator) error {
		d, err := e.renderRole(eCommunications)
		if err != nil {
			return err
		}
		defer d.release()
		m, err := d.sessionManager()
		if err != nil {
			return err
		}
		defer m.release()
		if err := m.registerDuck(n); err != nil {
			return err
		}
		m.unregisterDuck(n)
		return nil
	})
	if err != nil {
		t.Fatalf("registering with the communications device: %v", err)
	}
}
