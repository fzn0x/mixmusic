package usbaudio

import (
	"fmt"
	"slices"
	"testing"
)

// discrete returns rates as the subranges of a clock's RANGE, one for
// each.
func discrete(rates ...int) []Range {
	var out []Range
	for _, r := range rates {
		out = append(out, Range{Min: uint32(r), Max: uint32(r)})
	}
	return out
}

// standard are the rates an Exclusive stream asks a device for.
var standard = discrete(44100, 48000, 88200, 96000, 176400, 192000, 352800, 384000, 705600, 768000)

// altFor checks the alt setting AltFor finds: want, or none for 0.
func altFor(t *testing.T, name string, s Stream, f Sample, channels, rate int, clock []Range, speed Speed, want int) {
	t.Helper()
	a, ok := s.AltFor(f, channels, rate, clock, speed)
	if ok != (want != 0) || ok && a.Setting != want {
		t.Errorf("%s: AltFor(%v, %d channels, %d Hz) = alt %d, %v; want alt %d", name, f, channels, rate, a.Setting, ok, want)
	}
}

func TestAltForKhadas(t *testing.T) {
	_, s := playback(t, parsed(t, "khadas-tone2-pro.txt"))
	altFor(t, "24 bits in 4 bytes", s, Int24, 2, 44100, standard, HighSpeed, 2)
	altFor(t, "32 bits", s, Int32, 2, 96000, standard, HighSpeed, 1)
	altFor(t, "768 kHz", s, Int32, 2, 768000, standard, HighSpeed, 1)
	// It has no 16 bits, nor floats.
	altFor(t, "16 bits", s, Int16, 2, 44100, standard, HighSpeed, 0)
	altFor(t, "floats", s, Float32, 2, 48000, standard, HighSpeed, 0)
	// A clock of the 48 kHz family only.
	altFor(t, "44.1 kHz of a 48 kHz clock", s, Int24, 2, 44100, discrete(48000, 96000, 192000), HighSpeed, 0)
	altFor(t, "48 kHz of a 48 kHz clock", s, Int24, 2, 48000, discrete(48000, 96000, 192000), HighSpeed, 2)
	// A clock that steps by 1 Hz takes a rate that isn't standard.
	altFor(t, "a range", s, Int24, 2, 22050, []Range{{8000, 192000, 1}}, HighSpeed, 2)
	altFor(t, "6 channels", s, Int24, 6, 44100, standard, HighSpeed, 0)
	altFor(t, "no clock rates", s, Int24, 2, 44100, nil, HighSpeed, 0)
	// Without their feedback endpoints, its asynchronous alt settings
	// still play.
	alts := slices.Clone(s.Alts)
	for i := range alts {
		alts[i].Feedback = nil
	}
	altFor(t, "no feedback", Stream{Version: V2, Alts: alts}, Int24, 2, 44100, standard, HighSpeed, 2)
}

func TestAltForMSI(t *testing.T) {
	// Interface 4, of its three that play.
	s := parsed(t, "msi-usb-audio.txt").Configs[0].Functions[0].Playback()[0]
	clock := discrete(44100, 48000, 96000, 192000)
	altFor(t, "16 bits", s, Int16, 2, 48000, clock, HighSpeed, 1)
	altFor(t, "24 bits in 3 bytes on 6 channels", s, Packed24, 6, 48000, clock, HighSpeed, 8)
	altFor(t, "24 bits in 4 bytes", s, Int24, 6, 48000, clock, HighSpeed, 0)
	altFor(t, "8 channels at 192 kHz", s, Int16, 8, 192000, clock, HighSpeed, 10)
	altFor(t, "88.2 kHz", s, Packed24, 2, 88200, clock, HighSpeed, 0)
	altFor(t, "96 kHz", s, Packed24, 2, 96000, clock, HighSpeed, 2)
}

func TestAltForProDigy(t *testing.T) {
	_, s := playback(t, parsed(t, "prodigy-cube.txt"))
	// Its own rates, not the clock's, as on V1.
	altFor(t, "44.1 kHz", s, Int16, 2, 44100, nil, FullSpeed, 1)
	altFor(t, "192 kHz", s, Packed24, 2, 192000, discrete(192000), FullSpeed, 0)
	altFor(t, "96 kHz", s, Packed24, 2, 96000, nil, FullSpeed, 2)
	altFor(t, "22.05 kHz", s, Int16, 2, 22050, nil, FullSpeed, 0)
}

func TestAltForXone(t *testing.T) {
	// UAC1 at high speed, a packet each millisecond: 48 frames of 49.
	_, s := playback(t, parsed(t, "xone-23c.txt"))
	altFor(t, "48 kHz", s, Packed24, 2, 48000, nil, HighSpeed, 1)
	altFor(t, "44.1 kHz", s, Packed24, 2, 44100, nil, HighSpeed, 0)
}

func TestAltForPackets(t *testing.T) {
	// Two alt settings of 16 bits at full speed, alike but for their
	// packets: alt 1's hold 49 frames, alt 2's 97. 96 kHz needs 96 a
	// packet, so it plays on alt 2 only.
	alt := func(setting int, maxPacket uint16) Alt {
		return Alt{Setting: setting, FormatType: 1, Formats: PCM, Channels: 2, Subslot: 2, Bits: 16, Rates: discrete(48000, 96000),
			Endpoint: Endpoint{Address: 1, Attributes: 0x09, MaxPacket: maxPacket, Interval: 1}}
	}
	s := Stream{Version: V1, Alts: []Alt{alt(1, 196), alt(2, 388)}}
	altFor(t, "48 kHz", s, Int16, 2, 48000, nil, FullSpeed, 1)
	altFor(t, "96 kHz", s, Int16, 2, 96000, nil, FullSpeed, 2)
	// No speed known, low speed, or one past high speed (Linux's
	// numbers: wireless, super), paces nothing.
	for _, speed := range []Speed{0, FullSpeed - 1, HighSpeed + 1, HighSpeed + 2} {
		altFor(t, fmt.Sprintf("speed %d", speed), s, Int16, 2, 48000, nil, speed, 0)
	}
	// A bInterval outside 1 to 16 paces at a period of the host's own.
	for _, interval := range []int{0, 17} {
		s.Alts[0].Endpoint.Interval = interval
		altFor(t, fmt.Sprintf("bInterval %d", interval), s, Int16, 2, 48000, nil, FullSpeed, 2)
	}
}

func TestAltForEndpoint(t *testing.T) {
	// An alt setting of 16 bits at 48 kHz, at full speed, on endpoint e.
	on := func(e Endpoint) Stream {
		return Stream{Version: V1, Alts: []Alt{{Setting: 1, FormatType: 1, Formats: PCM, Channels: 2, Subslot: 2, Bits: 16,
			Rates: discrete(48000), Endpoint: e}}}
	}
	altFor(t, "adaptive OUT", on(Endpoint{Address: 0x01, Attributes: 0x09, MaxPacket: 192, Interval: 1}), Int16, 2, 48000, nil, FullSpeed, 1)
	for name, e := range map[string]Endpoint{
		"IN":                   {Address: 0x81, Attributes: 0x09, MaxPacket: 192, Interval: 1},
		"bulk":                 {Address: 0x01, Attributes: 0x0a, MaxPacket: 192, Interval: 1},
		"of implicit feedback": {Address: 0x01, Attributes: 0x29, MaxPacket: 192, Interval: 1},
		"of feedback":          {Address: 0x01, Attributes: 0x19, MaxPacket: 192, Interval: 1},
	} {
		altFor(t, name, on(e), Int16, 2, 48000, nil, FullSpeed, 0)
	}
}

func TestAltForNoFeedback(t *testing.T) {
	// Alt settings of 16 bits at 48 kHz, at full speed, numbered from 1.
	const (
		adaptive     = 0x09
		asynchronous = 0x05
	)
	alt := func(attributes uint8, feedback bool, rates ...int) Alt {
		a := Alt{FormatType: 1, Formats: PCM, Channels: 2, Subslot: 2, Bits: 16, Rates: discrete(rates...),
			Endpoint: Endpoint{Address: 1, Attributes: attributes, MaxPacket: 196, Interval: 1}}
		if feedback {
			a.Feedback = &Endpoint{Address: 0x81, Attributes: 0x11, MaxPacket: 3, Interval: 1}
		}
		return a
	}
	for _, c := range []struct {
		name string
		alts []Alt
		want int
	}{
		{"alone", []Alt{alt(asynchronous, false, 48000)}, 1},
		{"two alike", []Alt{alt(asynchronous, false, 48000), alt(asynchronous, false, 48000)}, 1},
		{"before one with feedback", []Alt{alt(asynchronous, false, 48000), alt(asynchronous, true, 48000)}, 2},
		{"before an adaptive one", []Alt{alt(asynchronous, false, 48000), alt(adaptive, false, 48000)}, 2},
		{"after one with feedback", []Alt{alt(asynchronous, true, 48000), alt(asynchronous, false, 48000)}, 1},
		{"where the other lacks the rate", []Alt{alt(asynchronous, true, 44100), alt(asynchronous, false, 48000)}, 2},
		{"of another rate", []Alt{alt(asynchronous, false, 44100)}, 0},
	} {
		for i := range c.alts {
			c.alts[i].Setting = i + 1
		}
		altFor(t, c.name, Stream{Version: V1, Alts: c.alts}, Int16, 2, 48000, nil, FullSpeed, c.want)
	}

	// It is paced at the nominal rate, and stays as the device has it.
	a, _ := Stream{Version: V1, Alts: []Alt{alt(asynchronous, false, 44100)}}.AltFor(Int16, 2, 44100, nil, FullSpeed)
	if a.Endpoint.Sync() != Async || a.Feedback != nil {
		t.Errorf("alt = %+v; want it asynchronous, without feedback", a)
	}
	p, frames := NewPackets(44100, a, FullSpeed), 0
	for range FullSpeed.Frames() {
		frames += p.Next()
	}
	if frames != 44100 {
		t.Errorf("%d frames in a second; want 44100", frames)
	}
}

func TestHolds(t *testing.T) {
	// 44.1 kHz at full speed: 45 frames in some packets.
	a := Alt{Channels: 2, Subslot: 2, Endpoint: Endpoint{MaxPacket: 45 * 4, Interval: 1}}
	if !a.holds(44100, FullSpeed) || !a.holds(45000, FullSpeed) || a.holds(45001, FullSpeed) {
		t.Errorf("180 bytes hold 44.1 and 45 kHz, not 45.001")
	}
	// At high speed, a packet each 2 microframes: 11.025 frames.
	a.Endpoint = Endpoint{MaxPacket: 12 * 4, Interval: 2}
	if !a.holds(44100, HighSpeed) || a.holds(48001, HighSpeed) {
		t.Errorf("48 bytes each 250 µs hold 44.1 kHz, not 48.001")
	}
	if a.holds(0, HighSpeed) || (Alt{Endpoint: a.Endpoint}).holds(44100, HighSpeed) {
		t.Errorf("no rate, or no frame, holds")
	}
}
