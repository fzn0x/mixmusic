package usbaudio

import "testing"

func TestNominal(t *testing.T) {
	for _, c := range []struct {
		rate  int
		speed Speed
		want  uint32
	}{
		{44100, FullSpeed, 2890138}, // 44.1 frames, 2,890,137.6 rounded
		{48000, FullSpeed, 48 << 16},
		{44100, HighSpeed, 361267}, // 5.5125 frames, 361,267.2
		{48000, HighSpeed, 6 << 16},
		{768000, HighSpeed, 96 << 16},
		{0, HighSpeed, 0},
		{-1, FullSpeed, 0},
	} {
		if got := Nominal(c.rate, c.speed); got != c.want {
			t.Errorf("Nominal(%d, %d) = %d; want %d", c.rate, c.speed, got, c.want)
		}
	}
}

// alt returns an alt setting of 2 channels of 4 bytes whose endpoint
// takes bytes each 2^(interval-1) (micro)frames.
func alt(bytes, interval int) Alt {
	return Alt{Channels: 2, Subslot: 4, Endpoint: Endpoint{MaxPacket: uint16(bytes), Interval: interval}}
}

// sum returns the frames of n packets of p, and the fewest and most of
// a packet.
func sum(p *Packets, n int) (total, least, most int) {
	least = 1 << 30
	for range n {
		f := p.Next()
		total += f
		least, most = min(least, f), max(most, f)
	}
	return total, least, most
}

func TestPacketsNominal(t *testing.T) {
	// 44.1 kHz at full speed: nine packets of 44 frames, then one of 45.
	p := NewPackets(44100, alt(1023, 1), FullSpeed)
	for i := range 20 {
		want := 44
		if i%10 == 9 {
			want = 45
		}
		if got := p.Next(); got != want {
			t.Fatalf("packet %d: %d frames; want %d", i, got, want)
		}
	}
	for _, c := range []struct {
		name               string
		p                  *Packets
		packets            int
		total, least, most int
	}{
		// A second's packets carry a second's frames, exactly.
		{"44.1 kHz, full speed", NewPackets(44100, alt(1023, 1), FullSpeed), 1000, 44100, 44, 45},
		{"44.1 kHz, high speed", NewPackets(44100, alt(1024, 1), HighSpeed), 8000, 44100, 5, 6},
		{"48 kHz, high speed, each 1 ms", NewPackets(48000, alt(1024, 4), HighSpeed), 1000, 48000, 48, 48},
		{"352.8 kHz, high speed, each 250 µs", NewPackets(352800, alt(1024, 2), HighSpeed), 4000, 352800, 88, 89},
		{"768 kHz, high speed", NewPackets(768000, alt(776, 1), HighSpeed), 8000, 768000, 96, 96},
		// An hour of packets loses no frame either.
		{"44.1 kHz for an hour", NewPackets(44100, alt(1023, 1), FullSpeed), 3600 * 1000, 3600 * 44100, 44, 45},
	} {
		if total, least, most := sum(c.p, c.packets); total != c.total || least != c.least || most != c.most {
			t.Errorf("%s: %d frames, %d to %d a packet; want %d, %d to %d", c.name, total, least, most, c.total, c.least, c.most)
		}
	}
}

func TestPacketsFollow(t *testing.T) {
	// A DAC whose clock is a little fast at 48 kHz, 48.01 kHz: 6.00125
	// frames a microframe.
	p := NewPackets(48000, alt(1024, 1), HighSpeed)
	p.Follow(Nominal(48010, HighSpeed))
	if total, least, most := sum(p, 8000); total < 48009 || total > 48011 || least != 6 || most != 7 {
		t.Errorf("48.01 kHz: %d frames, %d to %d a packet", total, least, most)
	}
	// Packets each 8 microframes take 8 microframes of the rate.
	p = NewPackets(44100, alt(1024, 4), HighSpeed)
	p.Follow(Nominal(44100, HighSpeed))
	if total, least, most := sum(p, 1000); total < 44099 || total > 44101 || least != 44 || most != 45 {
		t.Errorf("44.1 kHz each 1 ms: %d frames, %d to %d a packet", total, least, most)
	}
	// The fraction carried at the nominal rate goes on at the DAC's: half
	// a frame after one packet of 5.5 frames at 44 kHz, so the next of
	// 5.5 makes 6.
	p = NewPackets(44000, alt(1024, 1), HighSpeed)
	if got := p.Next(); got != 5 {
		t.Fatalf("first packet: %d frames; want 5", got)
	}
	p.Follow(Nominal(44000, HighSpeed))
	if got := p.Next(); got != 6 {
		t.Errorf("after Follow: %d frames; want the half carried, 6", got)
	}
	// 0 is no rate, and changes nothing.
	p = NewPackets(48000, alt(1024, 1), HighSpeed)
	p.Follow(0)
	if total, _, _ := sum(p, 8000); total != 48000 {
		t.Errorf("after Follow(0): %d frames; want 48000", total)
	}
}

func TestPacketsHold(t *testing.T) {
	// A DAC that asks for more than its packets hold gets as many as they
	// hold: 776 bytes of 8 are 97 frames.
	p := NewPackets(768000, alt(776, 1), HighSpeed)
	p.Follow(200 << 16)
	if _, _, most := sum(p, 100); most != 97 {
		t.Errorf("most frames = %d; want 97", most)
	}
	// An alt setting of no frames sends none.
	p = NewPackets(48000, Alt{}, HighSpeed)
	if total, _, _ := sum(p, 100); total != 0 {
		t.Errorf("no frames: %d", total)
	}
}
