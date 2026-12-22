package usbaudio

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func TestRequests(t *testing.T) {
	for _, c := range []struct {
		name  string
		r     req
		data  []byte
		bytes [8]byte
	}{
		// 96 kHz to the Khadas Tone2 Pro's clock source 41, of interface 0.
		{"SetClockRate", newReq(SetClockRate(0, 41, 96000)), []byte{0x00, 0x77, 0x01, 0x00},
			[8]byte{0x21, 0x01, 0x00, 0x01, 0x00, 41, 4, 0}},
		{"ClockRate", newReq(ClockRate(0, 41), nil), nil, [8]byte{0xa1, 0x01, 0x00, 0x01, 0x00, 41, 4, 0}},
		{"ClockRanges", newReq(ClockRanges(0, 41, 2), nil), nil, [8]byte{0xa1, 0x02, 0x00, 0x01, 0x00, 41, 2, 0}},
		{"ClockRanges long", newReq(ClockRanges(1, 4, 0x10000), nil), nil, [8]byte{0xa1, 0x02, 0x00, 0x01, 0x01, 4, 0x00, 0x10}},
		{"ClockValid", newReq(ClockValid(0, 41), nil), nil, [8]byte{0xa1, 0x01, 0x00, 0x02, 0x00, 41, 1, 0}},
		{"SelectorPin", newReq(SelectorPin(0, 40), nil), nil, [8]byte{0xa1, 0x01, 0x00, 0x01, 0x00, 40, 1, 0}},
		{"SetSelectorPin", newReq(SetSelectorPin(0, 40, 1)), []byte{1}, [8]byte{0x21, 0x01, 0x00, 0x01, 0x00, 40, 1, 0}},
		// 44.1 kHz to the ProDigy CUBE's endpoint 0x03, of UAC1.
		{"SetEndpointRate", newReq(SetEndpointRate(0x03, 44100)), []byte{0x44, 0xac, 0x00},
			[8]byte{0x22, 0x01, 0x00, 0x01, 0x03, 0x00, 3, 0}},
		{"EndpointRate", newReq(EndpointRate(0x03), nil), nil, [8]byte{0xa2, 0x81, 0x00, 0x01, 0x03, 0x00, 3, 0}},
	} {
		if got := c.r.setup.Bytes(); got != c.bytes {
			t.Errorf("%s: % x; want % x", c.name, got, c.bytes)
		}
		if !bytes.Equal(c.r.data, c.data) {
			t.Errorf("%s: data % x; want % x", c.name, c.r.data, c.data)
		}
	}
	for _, c := range []struct {
		name       string
		data, want []byte
	}{
		{"SetClockRate", second(SetClockRate(0, 41, 96000)), []byte{0x00, 0x77, 0x01, 0x00}},
		{"SetClockRate 768 kHz", second(SetClockRate(0, 41, 768000)), []byte{0x00, 0xb8, 0x0b, 0x00}},
		{"SetSelectorPin", second(SetSelectorPin(0, 40, 2)), []byte{2}},
		{"SetEndpointRate", second(SetEndpointRate(0x03, 96000)), []byte{0x00, 0x77, 0x01}},
	} {
		if !bytes.Equal(c.data, c.want) {
			t.Errorf("%s: data % x; want % x", c.name, c.data, c.want)
		}
	}
}

// req is a request's setup packet, and the data it sends.
type req struct {
	setup Setup
	data  []byte
}

func newReq(s Setup, b []byte) req    { return req{s, b} }
func second(_ Setup, b []byte) []byte { return b }

func TestParseRate(t *testing.T) {
	for _, c := range []struct {
		b    []byte
		want int
	}{
		{[]byte{0x44, 0xac, 0x00}, 44100},
		{[]byte{0x00, 0xb8, 0x0b, 0x00}, 768000},
	} {
		if got, err := ParseRate(c.b); got != c.want || err != nil {
			t.Errorf("ParseRate(% x) = %d, %v; want %d", c.b, got, err, c.want)
		}
	}
	for _, b := range [][]byte{nil, {1, 2}, {1, 2, 3, 4, 5}, {0, 0, 0, 0x80}} {
		if _, err := ParseRate(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("ParseRate(% x) = %v; want ErrMalformed", b, err)
		}
	}
	if v, err := ParseValid([]byte{1}); !v || err != nil {
		t.Errorf("ParseValid(1) = %v, %v", v, err)
	}
	if v, err := ParseValid([]byte{0}); v || err != nil {
		t.Errorf("ParseValid(0) = %v, %v", v, err)
	}
	if _, err := ParseValid(nil); !errors.Is(err, ErrMalformed) {
		t.Errorf("ParseValid(nil) = %v", err)
	}
}

// ranges returns an answer to RANGE of rs.
func ranges(rs ...Range) []byte {
	b := []byte{byte(len(rs)), byte(len(rs) >> 8)}
	for _, r := range rs {
		b = append(b, le32Bytes(r.Min)...)
		b = append(b, le32Bytes(r.Max)...)
		b = append(b, le32Bytes(r.Res)...)
	}
	return b
}

func TestParseRanges(t *testing.T) {
	// Discrete rates, and a range of 1 Hz steps, as DACs answer.
	want := []Range{{44100, 44100, 0}, {48000, 48000, 0}, {8000, 192000, 1}}
	b := ranges(want...)
	if n, err := RangesLength(b[:2]); n != 2+12*3 || err != nil {
		t.Errorf("RangesLength = %d, %v; want 38", n, err)
	}
	got, err := ParseRanges(b)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseRanges = %v, %v; want %v", got, err, want)
	}
	// Bytes after its subranges are left.
	if got, err := ParseRanges(append(b, 0, 0, 0)); err != nil || len(got) != 3 {
		t.Errorf("ParseRanges of 3 bytes more = %v, %v", got, err)
	}
	if got, err := ParseRanges([]byte{0, 0}); err != nil || len(got) != 0 {
		t.Errorf("ParseRanges of none = %v, %v", got, err)
	}
	// The first answer, of 2 bytes, and one shorter than the subranges
	// it counts, as a wLength too short cuts it.
	for _, b := range [][]byte{nil, {3}, b[:2], b[:len(b)-1], {0xff, 0xff, 1, 2, 3}} {
		if got, err := ParseRanges(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("ParseRanges(% x) = %v, %v; want ErrMalformed", b, got, err)
		}
	}
	// 65,535 subranges don't fit a control transfer of maxControl bytes: the most that do.
	if n, err := RangesLength([]byte{0xff, 0xff}); n > maxControl || n != 2+12*maxRanges || err != nil {
		t.Errorf("RangesLength of 65,535 = %d, %v", n, err)
	}
}

func TestRangeTakes(t *testing.T) {
	for _, c := range []struct {
		r    Range
		rate int
		want bool
	}{
		{Range{44100, 44100, 0}, 44100, true},
		{Range{44100, 44100, 0}, 48000, false},
		{Range{8000, 192000, 1}, 44100, true},
		{Range{8000, 192000, 1}, 192000, true},
		{Range{8000, 192000, 1}, 192001, false},
		{Range{8000, 192000, 1}, 7999, false},
		{Range{48000, 192000, 48000}, 96000, true},
		{Range{48000, 192000, 48000}, 88200, false},
		// A step of 0 has Min alone.
		{Range{44100, 48000, 0}, 48000, false},
		{Range{0, 0, 0}, 0, false},
		{Range{0, 0xffffffff, 1}, -1, false},
	} {
		if got := c.r.Takes(c.rate); got != c.want {
			t.Errorf("%v.Takes(%d) = %v; want %v", c.r, c.rate, got, c.want)
		}
	}
}
