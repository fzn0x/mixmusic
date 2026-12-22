package output

import (
	"encoding/binary"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// MixMusic's own driver of USB DACs (#1209) on DACs of USB Audio Class 1:
// the fake's (usbdac_fake_test.go), and two real devices' descriptors.

// TestV1Fakes reads the fake DACs of Class 1 as the driver does: a function
// of Class 1 whose stream plays, each alt setting with the rates it lists
// and its endpoint's rate control, and its feedback endpoint where
// asynchronous; and the fake as the USB host lists it.
func TestV1Fakes(t *testing.T) {
	async := v1alt24
	async.async = true
	fixed := v1alt16
	fixed.rates, fixed.noRateControl = []uint32{48000}, true
	for _, c := range []struct {
		name  string
		desc  []byte
		iface int
		speed usbfs.Speed
		alts  int
		// feedback is the alt setting, from 0, that has a feedback
		// endpoint, -1 for none; control and rates its first's rate
		// control and rates.
		feedback int
		control  bool
		rates    int
	}{
		{"the fake", v1Descriptors(0x0110, v1alt24, async, fixed), 1, usbfs.FullSpeed, 3, 1, true, len(dacRates)},
		{"ProDigy CUBE", prodigyCube, 3, usbfs.FullSpeed, 3, -1, true, 6},
		{"Xone:23C", xone23c, 1, usbfs.HighSpeed, 1, 0, true, 1},
	} {
		d := newFakeDAC(c.desc)
		if d.dev == nil || d.info.version != 1 || d.iface != c.iface || d.speed != c.speed {
			t.Fatalf("%s: read %v, of Class %d, interface %d, at %v; want Class 1, interface %d, at %v", c.name, d.dev != nil,
				d.info.version, d.iface, d.speed, c.iface, c.speed)
		}
		var st usbaudio.Stream
		for _, s := range d.dev.Configs[0].Functions[0].Playback() {
			if s.Interface == c.iface {
				st = s
			}
		}
		if len(st.Alts) != c.alts {
			t.Fatalf("%s: %d alt settings, want %d", c.name, len(st.Alts), c.alts)
		}
		a := st.Alts[0]
		if a.Sample() == usbaudio.NoSample || len(a.Rates) != c.rates || a.RateControl != c.control || a.Endpoint.In() {
			t.Errorf("%s: alt setting %d of %v, rates %v, rate control %v", c.name, a.Setting, a.Sample(), a.Rates, a.RateControl)
		}
		for i, a := range st.Alts {
			fb := a.Feedback
			if (fb != nil) != (i == c.feedback) || fb != nil && (fb.Bytes(usbaudio.Speed(c.speed)) != 3 || !fb.In()) {
				t.Errorf("%s: alt setting %d's feedback %+v, want one of 3 bytes %v", c.name, a.Setting, fb, i == c.feedback)
			}
		}
	}
	d := newFakeDAC(v1Descriptors(0x0110, fixed))
	a := d.dev.Configs[0].Functions[0].Playback()[0].Alts[0]
	if a.RateControl || len(a.Rates) != 1 || a.Rates[0].Min != 48000 {
		t.Errorf("an alt setting of 48 kHz alone, no rate control: rates %v, control %v", a.Rates, a.RateControl)
	}
}

// TestDACFullSpeedPackets plays no format whose packets are larger than
// the 1,023 bytes a packet holds at full speed, though the DAC's
// descriptor says more, as Linux takes none larger: 24 bits in 4 bytes at
// 176.4 kHz need 1,416 bytes a millisecond, so a track of 24 bits at
// 176.4 kHz plays in 16 bits, 708; at 96 kHz, in 24 bits, 768. Each plays,
// its packets taken.
func TestDACFullSpeedPackets(t *testing.T) {
	fastClock(t)
	big := altSpec{subslot: 4, bits: 24, maxPacket: 1536}
	small := altSpec{subslot: 2, bits: 16, maxPacket: 1023}
	for _, c := range []struct {
		rate   int
		format sampleFormat
	}{{176400, int16Samples}, {96000, int24Samples}} {
		d := newFakeDAC(dacDescriptors(0x0200, big, small))
		d.speed, d.qualifier = usbfs.FullSpeed, false
		_, x := held(t, d)
		ds, m, err := playDAC(x, c.rate, 24, false)
		if err != nil {
			t.Fatal(err)
		}
		if ds.c.format != c.format || m.Rate != c.rate {
			t.Errorf("%d Hz: played %+v at %d Hz, want %+v", c.rate, ds.c.format, m.Rate, c.format)
		}
		go ds.Write(make([]byte, c.rate*ds.frame))
		playURBs(t, d, dataURBs+8)
		ds.mu.Lock()
		if ds.err != nil {
			t.Errorf("%d Hz: %v", c.rate, ds.err)
		}
		ds.mu.Unlock()
		ds.close()
	}
}

// TestDACFullSpeedFeedback sends an asynchronous DAC at full speed, whose
// descriptor says its packets hold more than 1,023 bytes, no more frames
// in a packet than 1,023 bytes hold, however many its feedback asks for:
// 127 of 8 bytes, of the 140 a millisecond asked at 96 kHz.
func TestDACFullSpeedFeedback(t *testing.T) {
	fastClock(t)
	big := altSpec{subslot: 4, bits: 24, maxPacket: 1536, async: true}
	d := newFakeDAC(dacDescriptors(0x0200, big))
	d.speed, d.qualifier = usbfs.FullSpeed, false
	_, x := held(t, d)
	ds, _, err := playDAC(x, 96000, 24, false)
	if err != nil {
		t.Fatal(err)
	}
	defer ds.close()
	go ds.Write(make([]byte, 96000*ds.frame))
	waitDAC(t, d, "the URBs of feedback", func() bool { flight, _ := d.feedbackIn(); return flight == feedbackURBs })
	if !d.feed(binary.LittleEndian.AppendUint32(nil, 140<<16)) {
		t.Fatal("no URB of feedback in flight")
	}
	waitDAC(t, d, "the feedback read", func() bool {
		flight, done := d.feedbackIn()
		return flight == feedbackURBs && done == 0
	})
	d.mu.Lock()
	first := len(d.sent)
	d.mu.Unlock()
	playURBs(t, d, first+4)
	n, _ := sentFrames(d, first, first+4, 8)
	for _, f := range n {
		if f != 127 {
			t.Fatalf("packets of %v frames, want 127 each", n)
		}
	}
}
