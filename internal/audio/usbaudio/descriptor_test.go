package usbaudio

import "testing"

func TestSplit(t *testing.T) {
	ds := split([]byte{3, 0x24, 1, 2, 5, 4, 0x24, 9, 9})
	if len(ds) != 3 || len(ds[0]) != 3 || len(ds[1]) != 2 || len(ds[2]) != 4 {
		t.Fatalf("split = %v; want 3, 2 and 4 bytes", ds)
	}
	if ds := split(nil); len(ds) != 0 {
		t.Errorf("split(nil) = %v", ds)
	}
	// A descriptor shorter than its length and type, or past the end,
	// ends them: those before it are kept.
	for _, c := range []struct {
		b    []byte
		want int
	}{
		{[]byte{0, 0x24}, 0},             // bLength 0, which would loop
		{[]byte{1, 0x24}, 0},             // shorter than its length and type
		{[]byte{1}, 0},                   // the same, alone, which a reader of its type would read past
		{[]byte{3, 0x24, 1, 0}, 1},       // a descriptor of 0 after one of 3
		{[]byte{3, 0x24, 1, 0, 9, 9}, 1}, // and what follows it
		{[]byte{9, 0x04, 0}, 0},          // past the end
		{[]byte{2, 0x24, 5}, 1},          // the last one past the end
	} {
		if ds := split(c.b); len(ds) != c.want {
			t.Errorf("split(% x) = %v; want %d descriptors", c.b, ds, c.want)
		}
	}
}

func TestEndpoint(t *testing.T) {
	// The Khadas Tone2 Pro's data endpoint, and the Xone:23C's feedback
	// endpoint, of 9 bytes.
	data := endpoint([]byte{7, 5, 0x01, 0x05, 0x08, 0x03, 1})
	if data.Address != 1 || data.In() || !data.Isochronous() || data.Sync() != Async || data.Usage() != Data ||
		data.Bytes(HighSpeed) != 776 || data.Period() != 1 {
		t.Errorf("data endpoint = %+v", data)
	}
	fb := endpoint([]byte{9, 5, 0x85, 0x01, 3, 0, 4, 5, 0})
	if !fb.In() || fb.Sync() != NoSync || fb.Usage() != Data || fb.Refresh != 5 || fb.Period() != 8 {
		t.Errorf("feedback endpoint = %+v", fb)
	}
	if e := endpoint([]byte{7, 5, 0x81, 0x11, 4, 0, 4}); e.Usage() != FeedbackUsage {
		t.Errorf("Usage of %+v = %d; want FeedbackUsage", e, e.Usage())
	}
	adaptive := Endpoint{Attributes: 0x09}
	if adaptive.Sync() != Adaptive {
		t.Errorf("Sync of 0x09 = %d", adaptive.Sync())
	}
	// Two packets more each microframe, at high speed only.
	wide := Endpoint{MaxPacket: 0x1400}
	if wide.Bytes(HighSpeed) != 3072 || wide.Bytes(FullSpeed) != 1024 {
		t.Errorf("Bytes of 0x1400 = %d at high speed, %d at full", wide.Bytes(HighSpeed), wide.Bytes(FullSpeed))
	}
	for interval, want := range map[int]int{0: 1, 1: 1, 2: 2, 4: 8, 16: 1 << 15, 255: 1 << 15} {
		if got := (Endpoint{Interval: interval}).Period(); got != want {
			t.Errorf("Period of bInterval %d = %d; want %d", interval, got, want)
		}
	}
}
