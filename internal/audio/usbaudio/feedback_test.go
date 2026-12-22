package usbaudio

import "testing"

func TestFeedback(t *testing.T) {
	for _, c := range []struct {
		name  string
		rate  int
		speed Speed
		b     []byte
		want  uint32
	}{
		// As USB 2.0 has it: 10.14 frames a frame at full speed, 16.16
		// frames a microframe at high speed.
		{"10.14 at full speed", 44100, FullSpeed, []byte{0x66, 0x06, 0x0b}, 0x0b0666 << 2},
		{"16.16 at high speed", 48000, HighSpeed, []byte{0x00, 0x00, 0x06, 0x00}, 6 << 16},
		{"16.16 a little fast", 48000, HighSpeed, []byte{0x10, 0x00, 0x06, 0x00}, 6<<16 | 0x10},
		// As devices send it: 16.16 at full speed, 10.14 at high speed,
		// frames a millisecond at high speed, as UAC1 devices there do,
		// in 10.14 or 16.16.
		{"16.16 at full speed", 44100, FullSpeed, []byte{0x99, 0x19, 0x2c}, 0x2c1999},
		{"10.14 at high speed", 48000, HighSpeed, []byte{0x00, 0x80, 0x01, 0x00}, 6 << 16},
		{"10.14 a millisecond at high speed", 48000, HighSpeed, []byte{0x00, 0x00, 0x0c}, 6 << 16},
		{"16.16 a millisecond at high speed", 48000, HighSpeed, []byte{0x00, 0x00, 0x30, 0x00}, 6 << 16},
		// The top four bits of four bytes are no part of a 16.16 value.
		{"top bits set", 48000, HighSpeed, []byte{0x00, 0x00, 0x06, 0xf0}, 6 << 16},
		// An eighth below and a half above are the edges.
		{"an eighth slow", 48000, HighSpeed, []byte{0x00, 0x40, 0x05, 0x00}, 0x54000},
		{"a half fast", 48000, HighSpeed, []byte{0x00, 0x00, 0x09, 0x00}, 9 << 16},
	} {
		f := NewFeedback(c.rate, c.speed)
		if got, ok := f.Read(c.b); !ok || got != c.want {
			t.Errorf("%s: Read(% x) = %#x, %v; want %#x", c.name, c.b, got, ok, c.want)
		}
	}
	for _, c := range []struct {
		name string
		b    []byte
	}{
		{"none", nil},
		{"two bytes", []byte{0x00, 0x06}},
		{"zero", []byte{0, 0, 0, 0}},
		{"far too slow", []byte{0x00, 0x01, 0x00, 0x00}},
		{"between shifts", []byte{0x00, 0x00, 0x0a, 0x00}}, // 10 frames, too fast as 16.16, too slow as 15.17
		{"just under an eighth slow", []byte{0xff, 0x3f, 0x05, 0x00}},
	} {
		f := NewFeedback(48000, HighSpeed)
		if got, ok := f.Read(c.b); ok {
			t.Errorf("%s: Read(% x) = %#x; want nothing", c.name, c.b, got)
		}
	}
}

func TestFeedbackShiftKept(t *testing.T) {
	// 10.14 at high speed: once found, the shift stays, so a value that
	// 16.16 would also bring near isn't read so.
	f := NewFeedback(48000, HighSpeed)
	if got, ok := f.Read([]byte{0x00, 0x80, 0x01, 0x00}); !ok || got != 6<<16 {
		t.Fatalf("first: %#x, %v", got, ok)
	}
	if got, ok := f.Read([]byte{0x40, 0x80, 0x01, 0x00}); !ok || got != 6<<16|0x100 {
		t.Errorf("drift: %#x, %v; want 0x60100", got, ok)
	}
	// 6.0 as 16.16 is 24.0 shifted by 2: too fast, so it tells nothing,
	// and the shift is found again from the next value.
	if got, ok := f.Read([]byte{0x00, 0x00, 0x06, 0x00}); ok {
		t.Errorf("16.16 after 10.14: %#x; want nothing", got)
	}
	if got, ok := f.Read([]byte{0x00, 0x00, 0x06, 0x00}); !ok || got != 6<<16 {
		t.Errorf("16.16 again: %#x, %v; want it found", got, ok)
	}
}

func TestFeedbackNoRate(t *testing.T) {
	f := NewFeedback(0, HighSpeed)
	if got, ok := f.Read([]byte{0, 0, 6, 0}); ok {
		t.Errorf("a stream of no rate read %#x", got)
	}
}
