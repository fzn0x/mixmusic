package usbfs

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

// TestControlOut sets a UAC2 clock to 96 kHz: CUR of its sampling
// frequency control, to the clock 0x29 of interface 0.
func TestControlOut(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	rate := []byte{0x00, 0x77, 0x01, 0x00}
	n, err := d.Control(0x21, 0x01, 0x0100, 0x2900, rate, 1500*time.Microsecond)
	if err != nil || n != 4 {
		t.Fatalf("Control() = %d, %v; want 4 bytes sent", n, err)
	}
	fc := f.controls[0]
	want := ctrlTransfer{requestType: 0x21, request: 0x01, value: 0x0100, index: 0x2900, length: 4, timeout: 2, data: fc.c.data}
	if fc.c != want || !bytes.Equal(fc.sent, rate) {
		t.Errorf("control %+v sent % x; want %+v, % x, its timeout rounded up to 2 ms", fc.c, fc.sent, want, rate)
	}
	// The data went in memory of its own, unmapped after: only the
	// URBs' is left.
	if n := f.mapped(); n != len(d.mem) {
		t.Errorf("%d bytes mapped after Control; want the URBs' %d", n, len(d.mem))
	}
}

// TestControlIn reads a clock's rate: the device answers 3 bytes of the
// 4 asked, which Control copies back, leaving the fourth.
func TestControlIn(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	f.answer = []byte{0x44, 0xac, 0x00}
	got := []byte{9, 9, 9, 9}
	n, err := d.Control(0xa1, 0x01, 0x0100, 0x2900, got, time.Second)
	if err != nil || n != 3 || !bytes.Equal(got, []byte{0x44, 0xac, 0x00, 9}) {
		t.Errorf("Control() = %d, % x, %v; want 3 bytes, 44 ac 00", n, got, err)
	}
	if f.controls[0].c.length != 4 || f.controls[0].c.timeout != 1000 {
		t.Errorf("control %+v; want 4 bytes asked, in 1000 ms", f.controls[0].c)
	}
	// A timeout longer than 32 bits of milliseconds waits as long as
	// they hold, not for ever.
	if _, err := d.Control(0xa1, 0x01, 0x0100, 0x2900, got, math.MaxInt64); err != nil || f.controls[1].c.timeout != math.MaxUint32 {
		t.Errorf("Control() with the longest timeout: %v, %d ms; want %d", err, f.controls[1].c.timeout, uint32(math.MaxUint32))
	}
}

func TestControlRefuses(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	if _, err := d.Control(0x21, 1, 0, 0, nil, 0); err == nil {
		t.Error("Control with no timeout went: usbfs would wait for ever")
	}
	if _, err := d.Control(0x21, 1, 0, 0, make([]byte, 1<<16), time.Second); err == nil {
		t.Error("Control of 64 KiB went: wLength holds less")
	}
	f.callErr = EPIPE
	if _, err := d.Control(0xa1, 1, 0, 0, make([]byte, 1), time.Second); !errors.Is(err, EPIPE) {
		t.Errorf("Control the device stalled: %v; want EPIPE", err)
	}
	f.callErr = ENODEV
	if _, err := d.Control(0xa1, 1, 0, 0, make([]byte, 1), time.Second); !errors.Is(err, ErrGone) {
		t.Errorf("Control of an unplugged device: %v; want ErrGone", err)
	}
}

func TestInterfaces(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	for _, err := range []error{d.Claim(1), d.SetInterface(1, 2), d.SetInterface(1, 0), d.Release(1)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"claim 1", "set interface 1 alt 2", "set interface 1 alt 0", "release 1"}; !slices.Equal(f.calls, want) {
		t.Errorf("calls %q; want %q", f.calls, want)
	}
	for _, err := range []error{d.Claim(-1), d.Release(256), d.SetInterface(1, 256), d.SetInterface(-1, 0)} {
		if err == nil {
			t.Error("an interface or alt setting outside 0 to 255 went")
		}
	}
	f.callErr = EBUSY
	if err := d.Claim(0); !errors.Is(err, EBUSY) {
		t.Errorf("Claim of an interface a driver holds: %v; want EBUSY", err)
	}
}

func TestSpeed(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	f.speedOf = 3
	if s, err := d.Speed(); s != HighSpeed || err != nil || s.String() != "high speed" {
		t.Errorf("Speed() = %v, %v; want high speed", s, err)
	}
	f.callErr = ENOTTY
	if _, err := d.Speed(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Speed() before Linux 4.13: %v; want ErrUnsupported", err)
	}
}

func TestControlAfterClose(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	_, cerr := d.Control(0xa1, 1, 0, 0, make([]byte, 1), time.Second)
	_, serr := d.Speed()
	for _, err := range []error{cerr, serr, d.Claim(0), d.Release(0), d.SetInterface(0, 0)} {
		if !errors.Is(err, ErrClosed) {
			t.Errorf("after Close: %v; want ErrClosed", err)
		}
	}
	if len(f.controls)+len(f.calls) != 0 {
		t.Errorf("ioctls after Close: %d controls, %q", len(f.controls), f.calls)
	}
}
