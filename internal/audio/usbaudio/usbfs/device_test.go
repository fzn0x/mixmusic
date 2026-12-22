package usbfs

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"unsafe"
)

// small is the Config of the tests: 3 URBs of up to 4 packets and 64
// bytes.
var small = Config{URBs: 3, Packets: 4, Bytes: 64}

// out returns a transfer to the OUT endpoint 1 of packets of lengths, its
// data counting up from first.
func out(first byte, lengths ...int) *Transfer {
	t := &Transfer{Endpoint: 0x01}
	for _, l := range lengths {
		t.Packets = append(t.Packets, Packet{Length: l})
		for range l {
			t.Data = append(t.Data, first)
			first++
		}
	}
	return t
}

// reaped reaps a transfer of d, failing t if it doesn't get want.
func reaped(t *testing.T, d *Device, want *Transfer) {
	t.Helper()
	got, err := d.Reap()
	if err != nil || got != want {
		t.Fatalf("Reap() = %p, %v; want %p", got, err, want)
	}
}

func TestSubmitWritesTheURB(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	tr := out(10, 3, 0, 5)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	var fu *fakeURB
	f.state(func() { fu = f.pending[0] })
	u := *fu.u
	if u.typ != urbTypeISO || u.endpoint != 0x01 || u.flags != urbISOASAP || u.numberOfPackets != 3 || u.bufferLength != 8 {
		t.Errorf("URB %+v; want an ISO_ASAP URB of 3 packets, 8 bytes, to endpoint 1", u)
	}
	if fu.addr%unsafe.Alignof(urb{}) != 0 {
		t.Errorf("URB at %#x, not aligned for its pointers", fu.addr)
	}
	// Its data is in the Device's memory, after its packets.
	if u.buffer < fu.addr+unsafe.Sizeof(urb{})+3*unsafe.Sizeof(isoPacket{}) || f.bytesAt(u.buffer, 8) == nil {
		t.Errorf("data at %#x, of a URB at %#x", u.buffer, fu.addr)
	}
	if want := []int{3, 0, 5}; !slices.Equal(fu.lengths, want) {
		t.Errorf("packets of %v; want %v", fu.lengths, want)
	}
	if !bytes.Equal(fu.sent, tr.Data) {
		t.Errorf("sent % x; want % x", fu.sent, tr.Data)
	}
}

func TestReapOut(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	tr := out(0, 4, 4)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	// The second packet missed its microframe.
	f.finish(func(fu *fakeURB) { fu.actual[1], fu.statuses[1] = 0, EXDEV })
	reaped(t, d, tr)
	if tr.Err != nil || tr.Packets[0] != (Packet{4, 4, 0}) || tr.Packets[1] != (Packet{4, 0, EXDEV}) {
		t.Errorf("reaped %v, %+v; want packets of 4 bytes, the second missed", tr.Err, tr.Packets)
	}
	// The URB is free again: the same transfer goes again.
	if err := d.Submit(tr); err != nil {
		t.Errorf("Submit again: %v", err)
	}
}

// TestReapIn reads two packets of feedback: the device sends 3 bytes of
// the first's 4, and the second's 4, which Reap puts at their places.
func TestReapIn(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	tr := &Transfer{Endpoint: 0x81, Packets: []Packet{{Length: 4}, {Length: 4}}, Data: bytes.Repeat([]byte{0xee}, 8)}
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	f.finish(func(fu *fakeURB) {
		fu.actual[0] = 3
		fu.data = []byte{1, 2, 3, 0, 5, 6, 7, 8}
	})
	reaped(t, d, tr)
	if want := []byte{1, 2, 3, 0xee, 5, 6, 7, 8}; !bytes.Equal(tr.Data, want) {
		t.Errorf("data % x; want % x", tr.Data, want)
	}
	if tr.Packets[0].Actual != 3 || tr.Packets[1].Actual != 4 {
		t.Errorf("packets %+v; want 3 bytes, then 4", tr.Packets)
	}
}

// TestReapAfterSignals has the wait interrupted three times, as Go's
// preemption signal does, before the transfer completes.
func TestReapAfterSignals(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	tr := out(0, 1)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	f.finish(nil)
	f.state(func() { f.eintr = 3 })
	reaped(t, d, tr)
	f.state(func() {
		if f.reaps != 4 {
			t.Errorf("%d reaps; want 4, three interrupted", f.reaps)
		}
	})
}

func TestTryReap(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	tr := out(0, 2)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	if got, err := d.TryReap(); got != nil || err != nil {
		t.Errorf("TryReap() before it completed = %p, %v; want nil, nil", got, err)
	}
	f.finish(nil)
	if got, err := d.TryReap(); got != tr || err != nil {
		t.Errorf("TryReap() = %p, %v; want %p", got, err, tr)
	}
}

func TestReapIdle(t *testing.T) {
	d := newFake().open(t, small)
	if _, err := d.Reap(); !errors.Is(err, ErrIdle) {
		t.Errorf("Reap() with nothing in flight: %v; want ErrIdle, at once", err)
	}
}

// TestReapBusy has a second goroutine reap while one waits: usbfs would
// hand the URB to one of them, and the other would wait for ever.
func TestReapBusy(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	tr := out(0, 1)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := d.Reap()
		done <- err
	}()
	until(t, "reaper waiting", func() (w bool) { f.state(func() { w = f.waiters == 1 }); return })
	if _, err := d.Reap(); !errors.Is(err, ErrBusy) {
		t.Errorf("second Reap(): %v; want ErrBusy", err)
	}
	f.finish(nil)
	if err := <-done; err != nil {
		t.Errorf("first Reap(): %v", err)
	}
}

func TestDiscard(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	a, b := out(0, 4), out(0, 4)
	for _, tr := range []*Transfer{a, b} {
		if err := d.Submit(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Discard(a); err != nil {
		t.Fatal(err)
	}
	reaped(t, d, a)
	if !errors.Is(a.Err, ErrDiscarded) || a.Packets[0].Actual != 0 {
		t.Errorf("discarded transfer: %v, %+v; want ErrDiscarded, nothing sent", a.Err, a.Packets)
	}
	// One that completed before its discard goes as it went: usbfs
	// answers EINVAL, as it isn't pending.
	f.finish(nil)
	if err := d.Discard(b); err != nil {
		t.Errorf("Discard of a completed transfer: %v", err)
	}
	reaped(t, d, b)
	if b.Err != nil {
		t.Errorf("completed transfer: %v; want it sent", b.Err)
	}
	// One not in flight is left as it is.
	if err := d.Discard(b); err != nil {
		t.Errorf("Discard of a transfer not in flight: %v", err)
	}
}

func TestGone(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	a, b := out(0, 4), out(0, 4)
	for _, tr := range []*Transfer{a, b} {
		if err := d.Submit(tr); err != nil {
			t.Fatal(err)
		}
	}
	f.unplug()
	for _, tr := range []*Transfer{a, b} {
		reaped(t, d, tr)
		if !errors.Is(tr.Err, ErrGone) {
			t.Errorf("transfer of an unplugged device: %v; want ErrGone", tr.Err)
		}
	}
	if err := d.Submit(a); !errors.Is(err, ErrGone) || !errors.Is(err, ENODEV) {
		t.Errorf("Submit to an unplugged device: %v; want ErrGone, ENODEV", err)
	}
}

// TestReapGone has the device unplugged while a URB is in flight that
// the kernel hasn't killed yet: Reap answers ENODEV, and doesn't wait.
func TestReapGone(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	if err := d.Submit(out(0, 4)); err != nil {
		t.Fatal(err)
	}
	f.state(func() { f.gone = true })
	if _, err := d.Reap(); !errors.Is(err, ErrGone) {
		t.Errorf("Reap() of an unplugged device: %v; want ErrGone", err)
	}
}

func TestSubmitRefuses(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	for name, tr := range map[string]*Transfer{
		"no packets":      {Endpoint: 1},
		"5 packets":       out(0, 1, 1, 1, 1, 1),
		"a negative one":  {Endpoint: 1, Packets: []Packet{{Length: -1}}},
		"too long":        {Endpoint: 1, Packets: []Packet{{Length: maxPacketBytes + 1}}, Data: make([]byte, maxPacketBytes+1)},
		"65 bytes":        out(0, 64, 1),
		"data too short":  {Endpoint: 1, Packets: []Packet{{Length: 4}}, Data: make([]byte, 3)},
		"IN without room": {Endpoint: 0x81, Packets: []Packet{{Length: 4}}},
	} {
		if err := d.Submit(tr); err == nil {
			t.Errorf("%s: Submit went", name)
		}
	}
	f.state(func() {
		if len(f.pending) != 0 {
			t.Errorf("%d URBs submitted; want none", len(f.pending))
		}
	})
}

func TestSubmitFull(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	trs := []*Transfer{out(0, 1), out(0, 1), out(0, 1)}
	for _, tr := range trs {
		if err := d.Submit(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Submit(out(0, 1)); !errors.Is(err, ErrFull) {
		t.Errorf("fourth Submit: %v; want ErrFull", err)
	}
	if err := d.Submit(trs[0]); err == nil {
		t.Error("Submit of a transfer in flight went")
	}
	// Each URB is its own: the kernel got three addresses.
	f.state(func() {
		seen := map[uintptr]bool{}
		for _, fu := range f.pending {
			seen[fu.addr] = true
		}
		if len(seen) != 3 {
			t.Errorf("%d URBs for 3 transfers", len(seen))
		}
	})
}

// TestSubmitFails has the kernel refuse a URB: the transfer isn't in
// flight, and its URB is free for the next.
func TestSubmitFails(t *testing.T) {
	f := newFake()
	d := f.open(t, Config{URBs: 1, Packets: 1, Bytes: 8})
	tr := out(0, 1)
	f.state(func() { f.submitErr = EINVAL })
	if err := d.Submit(tr); !errors.Is(err, EINVAL) || errors.Is(err, ErrGone) {
		t.Fatalf("Submit refused: %v; want EINVAL", err)
	}
	f.state(func() { f.submitErr = 0 })
	if err := d.Submit(tr); err != nil {
		t.Errorf("Submit after a refusal: %v", err)
	}
}

// TestReapStranger has the kernel hand back a URB the Device didn't
// submit, as one a Kotlin UsbRequest would be on the same descriptor.
func TestReapStranger(t *testing.T) {
	for _, c := range []struct {
		name string
		addr func(d *Device, fu *fakeURB) uintptr
	}{
		{"inside a URB", func(d *Device, fu *fakeURB) uintptr { return fu.addr + 8 }},
		{"of a URB not in flight", func(d *Device, _ *fakeURB) uintptr { return d.base + uintptr(2*d.stride) }},
		{"before the Device's", func(d *Device, _ *fakeURB) uintptr { return d.base - uintptr(d.stride) }},
		{"after the Device's URBs", func(d *Device, _ *fakeURB) uintptr { return d.base + uintptr(len(d.mem)) }},
	} {
		f := newFake()
		d := f.open(t, small)
		if err := d.Submit(out(0, 1)); err != nil {
			t.Fatal(err)
		}
		f.finish(func(fu *fakeURB) { fu.addr = c.addr(d, fu) })
		if _, err := d.Reap(); err == nil {
			t.Errorf("Reap of a URB %s went", c.name)
		}
	}
}

func TestConfig(t *testing.T) {
	for _, c := range []Config{
		{URBs: 0, Packets: 1, Bytes: 1},
		{URBs: 1, Packets: 0, Bytes: 1},
		{URBs: 1, Packets: 129, Bytes: 1},
		{URBs: 1, Packets: 1, Bytes: 0},
		{URBs: 1, Packets: 1, Bytes: maxPacketBytes + 1},
		{URBs: 257, Packets: 1, Bytes: 1},
		{URBs: 256, Packets: 128, Bytes: 1<<16 + 1},
		// 16 MiB of data, but usbfs charges each URB its packets and
		// structures too.
		{URBs: 256, Packets: 128, Bytes: 1 << 16},
		{URBs: 1, Packets: 128, Bytes: maxURBBytes + 1},
	} {
		if _, err := newDevice(newFake(), c); err == nil {
			t.Errorf("newDevice(%+v) went", c)
		}
	}
	// What a stream at 768 kHz, 32 bits, stereo, asks: 8 URBs of 64
	// microframes, 97 frames each at most, and 2 of feedback.
	f := newFake()
	if _, err := newDevice(f, Config{URBs: 10, Packets: 64, Bytes: 64 * 97 * 8}); err != nil {
		t.Errorf("newDevice of a 768 kHz stream: %v", err)
	}
}
