package output

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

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
		{"the fake with a capture interface", v1WithCapture(0x0110, 0x09, v1alt24, async, fixed), 1, usbfs.FullSpeed, 3, 1, true, len(dacRates)},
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

// TestDACChooseV1 plays each track to a DAC of USB Audio Class 1 at full
// speed at its own rate where an alt setting lists it, and its packets
// hold its frames, else at the first of exclusiveRates one does, in the
// narrowest samples that hold it: it chooses the alt setting, then sets
// its endpoint's rate, and tells Class 1.
func TestDACChooseV1(t *testing.T) {
	fastClock(t)
	for _, c := range []struct {
		name       string
		rate, bits int
		alt        int
		format     sampleFormat
		playRate   int
	}{
		{"a CD", 44100, 16, 2, int16Samples, 44100},
		{"24 bits at 96 kHz", 96000, 24, 1, int24Samples, 96000},
		{"192 kHz at 96, as its packets don't hold more", 192000, 24, 1, int24Samples, 96000},
		{"22.05 kHz at its double", 22050, 16, 2, int16Samples, 44100},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(v1Descriptors(0x0110, v1alt24, v1alt16))
			_, x := held(t, d)
			ds, m, err := playDAC(x, c.rate, c.bits, false)
			if err != nil {
				t.Fatal(err)
			}
			defer ds.close()
			if ds.c.alt.Setting != c.alt || ds.c.format != c.format {
				t.Errorf("alt setting %d in %+v, want %d in %+v", ds.c.alt.Setting, ds.c.format, c.alt, c.format)
			}
			if want := (Mode{Exclusive: true, Bits: c.format.bits, Rate: c.playRate, Channels: 2, USB: 1}); !m.Equal(want) {
				t.Errorf("told %+v, want %+v", m, want)
			}
			d.mu.Lock()
			defer d.mu.Unlock()
			if got, want := fmt.Sprint(d.events), fmt.Sprintf("[alt 0 alt %d rate %d]", c.alt, c.playRate); got != want {
				t.Errorf("set %s, want %s: the rate after the alt setting", got, want)
			}
		})
	}
}

// TestDACRealV1 plays to two real devices of Class 1, as their descriptors
// tell them: the ProDigy CUBE at full speed, adaptive, on its interface 3,
// in 16 bits or 24 in 3 bytes, at 96 kHz for 192, with no URB of feedback;
// and the Xone:23C at high speed, asynchronous, at 48 kHz alone, the rate
// set on its endpoint 0x02, with URBs of feedback on its endpoint 0x85.
func TestDACRealV1(t *testing.T) {
	fastClock(t)
	for _, c := range []struct {
		name       string
		desc       []byte
		rate, bits int
		alt        int
		format     sampleFormat
		playRate   int
		feedback   bool
		set        string
	}{
		{"ProDigy CUBE, a CD", prodigyCube, 44100, 16, 1, int16Samples, 44100, false, "[alt 0 alt 1 rate 44100]"},
		{"ProDigy CUBE, 24 bits at 192 kHz", prodigyCube, 192000, 24, 2, packed24Samples, 96000, false, "[alt 0 alt 2 rate 96000]"},
		{"Xone:23C, a CD", xone23c, 44100, 16, 1, packed24Samples, 48000, true, "[alt 0 alt 1 rate 48000]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(c.desc)
			_, x := held(t, d)
			ds, m, err := playDAC(x, c.rate, c.bits, false)
			if err != nil {
				t.Fatal(err)
			}
			defer ds.close()
			if ds.c.alt.Setting != c.alt || ds.c.format != c.format || m.Rate != c.playRate || m.USB != 1 || (len(ds.fb) > 0) != c.feedback {
				t.Errorf("alt setting %d in %+v at %d Hz, Class %d, %d URBs of feedback; want %d in %+v at %d, Class 1, feedback %v",
					ds.c.alt.Setting, ds.c.format, m.Rate, m.USB, len(ds.fb), c.alt, c.format, c.playRate, c.feedback)
			}
			go ds.Write(make([]byte, c.playRate*ds.frame))
			playURBs(t, d, dataURBs+4)
			d.mu.Lock()
			defer d.mu.Unlock()
			if got := fmt.Sprint(d.events); got != c.set {
				t.Errorf("set %s, want %s", got, c.set)
			}
			if c.feedback {
				if flight, _ := d.feedbackIn(); flight != feedbackURBs || ds.fb[0].Endpoint != 0x85 {
					t.Errorf("%d URBs of feedback in flight, on %#x; want %d on 0x85", flight, ds.fb[0].Endpoint, feedbackURBs)
				}
			}
		})
	}
}

// TestDACV1Rate sets the rate on the endpoint of a DAC of Class 1 with its
// alt setting chosen, altSettle after, and reads it back, waiting
// rateReadTimeout at most;
// plays where the DAC can't tell it back; sets none where the endpoint
// takes none; and, where the DAC refuses the rate, fails, with its
// interface in alt setting 0 again.
func TestDACV1Rate(t *testing.T) {
	fastClock(t)
	altSettle = 20 * time.Millisecond
	fixed := v1alt16
	fixed.rates, fixed.noRateControl = []uint32{48000}, true
	for _, c := range []struct {
		name                   string
		alt                    altSpec
		noReadBack, refuseRate bool
		set                    string
		requests               int
	}{
		{"read back", v1alt16, false, false, "[alt 0 alt 1 rate 48000]", 2},
		{"no read back", v1alt16, true, false, "[alt 0 alt 1 rate 48000]", 2},
		{"no rate control", fixed, false, false, "[alt 0 alt 1]", 0},
		{"the rate refused", v1alt16, false, true, "[alt 0 alt 1 alt 0]", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(v1Descriptors(0x0110, c.alt))
			d.noReadBack, d.refuseRate = c.noReadBack, c.refuseRate
			_, x := held(t, d)
			ds, m, err := playDAC(x, 48000, 16, false)
			if ds != nil {
				defer ds.close()
			}
			if c.refuseRate != (err != nil) || err != nil && (errors.Is(err, ErrExclusiveFormat) || !errors.Is(err, usbfs.EPIPE)) {
				t.Errorf("played: %v", err)
			}
			if err == nil && m.Rate != 48000 {
				t.Errorf("told %+v, want 48 kHz", m)
			}
			d.mu.Lock()
			defer d.mu.Unlock()
			if got := fmt.Sprint(d.events); got != c.set {
				t.Errorf("set %s, want %s", got, c.set)
			}
			if len(d.events) > 2 && d.events[2] != "alt 0" && d.times[2].Sub(d.times[1]) < altSettle {
				t.Errorf("set the rate %v after the alt setting, want %v at least", d.times[2].Sub(d.times[1]), altSettle)
			}
			var requests []string
			for i, s := range d.controls {
				switch {
				case s.RequestType == 0x22 && s.Request == 0x01:
					requests = append(requests, fmt.Sprintf("SET_CUR %#x of %d", s.Index, s.Length))
				case s.RequestType == 0xA2 && s.Request == 0x81:
					requests = append(requests, fmt.Sprintf("GET_CUR %#x of %d", s.Index, s.Length))
					if d.waits[i] > rateReadTimeout {
						t.Errorf("read the rate back waiting %v, want %v at most", d.waits[i], rateReadTimeout)
					}
				case s.RequestType == 0xa1 && s.Request == 0x81 && s.Index == 0x200:
					// The level of its feature unit, for its own volume.
				case s.RequestType&0x7f == 0x21:
					// Class 1 has no clock: nothing else goes to AudioControl.
					requests = append(requests, fmt.Sprintf("%#x %#x to %#x", s.RequestType, s.Request, s.Index))
				}
			}
			want := []string{"SET_CUR 0x1 of 3", "GET_CUR 0x1 of 3"}[:c.requests]
			if !slices.Equal(requests, want) {
				t.Errorf("asked %v, want %v", requests, want)
			}
		})
	}
}

// TestDACPacketsFullSpeed sends an adaptive DAC of Class 1 at full speed 4
// packets in each URB, one each millisecond, at the nominal rate with its
// fraction carried: 44.1 kHz in nine packets of 44 frames, then one of 45,
// 3,528 in 80 ms, after URBs of silence first.
func TestDACPacketsFullSpeed(t *testing.T) {
	fastClock(t)
	d := newFakeDAC(v1Descriptors(0x0110, v1alt16))
	_, x := held(t, d)
	ds, _, err := playDAC(x, 44100, 16, false)
	if err != nil {
		t.Fatal(err)
	}
	defer ds.close()
	want := frames(1, 8000)
	go ds.Write(want)
	playURBs(t, d, dataURBs+20)
	if n, silence := sentFrames(d, 0, dataURBs, 4); len(n) != 4*dataURBs || !bytes.Equal(silence, make([]byte, len(silence))) {
		t.Errorf("%d packets first, want %d of silence", len(n), 4*dataURBs)
	}
	n, got := sentFrames(d, dataURBs, dataURBs+20, 4)
	total := 0
	for i, f := range n {
		total += f
		// The packets of silence first counted too.
		if f != 44 && f != 45 || (f == 45) != ((4*dataURBs+i)%10 == 9) {
			t.Fatalf("packets of %v frames, want nine of 44, then one of 45, from the first of silence", n)
		}
	}
	if len(n) != 80 || total != 3528 || !bytes.Equal(got, want[:len(got)]) {
		t.Errorf("%d packets of %d frames, want 80 of 3,528, as written", len(n), total)
	}
}

// TestDACFeedbackV1 sends an asynchronous DAC of Class 1 the frames its
// feedback endpoint, which bSynchAddress names, asks for in 10.14 frames a
// millisecond, three bytes: 48.1 kHz at a stream of 48, 3,848 frames in 80
// ms, at full speed, a packet each millisecond, whether bSynchAddress
// names its feedback endpoint or not, and on the Xone:23C at high speed, a
// packet each 8 microframes.
func TestDACFeedbackV1(t *testing.T) {
	fastClock(t)
	async := v1alt16
	async.async = true
	unnamed := async
	unnamed.unnamed = true
	// 48.1 frames a millisecond, in 10.14.
	value := binary.LittleEndian.AppendUint32(nil, 788070)[:3]
	for _, c := range []struct {
		name  string
		desc  []byte
		bits  int
		frame int
	}{
		{"full speed", v1Descriptors(0x0110, async), 16, 4},
		// Its feedback endpoint, of no usage and no sync, beside the data
		// endpoint, though bSynchAddress names none.
		{"bSynchAddress 0", v1Descriptors(0x0110, unnamed), 16, 4},
		{"Xone:23C", xone23c, 24, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(c.desc)
			_, x := held(t, d)
			ds, _, err := playDAC(x, 48000, c.bits, false)
			if err != nil {
				t.Fatal(err)
			}
			defer ds.close()
			go ds.Write(make([]byte, 48000*c.frame))
			waitDAC(t, d, "the URBs of feedback", func() bool { flight, _ := d.feedbackIn(); return flight == feedbackURBs })
			if !d.feed(value) {
				t.Fatal("no URB of feedback in flight")
			}
			waitDAC(t, d, "the feedback read", func() bool {
				flight, done := d.feedbackIn()
				return flight == feedbackURBs && done == 0
			})
			d.mu.Lock()
			first := len(d.sent)
			d.mu.Unlock()
			playURBs(t, d, first+20)
			n, _ := sentFrames(d, first, first+20, c.frame)
			total := 0
			for _, f := range n {
				total += f
			}
			if len(n) != 80 || total < 3847 || total > 3849 {
				t.Errorf("%d packets of %d frames, want 80 of 3,848: %v", len(n), total, n)
			}
		})
	}
}

// TestDACFeedbackFirst plays a track of 24 bits, on a DAC whose alt setting
// of 24 bits in 4 bytes is asynchronous with no feedback endpoint, in its
// alt setting of 24 bits in 3 bytes that has one, which keeps its rate,
// rather than at the nominal rate in the narrower format first; but not in
// 16 bits with feedback, which round the track's samples: there, and on a
// DAC with no other, at the nominal rate, as its log says. An alt setting
// of 16 bits in 4 bytes, though its format is of 24, doesn't hold the
// track's: 16 bits with feedback win over it.
func TestDACFeedbackFirst(t *testing.T) {
	fastClock(t)
	eachKind(t, func(t *testing.T, k dacKind) {
		wide := k.alt24
		wide.async, wide.noFeedback = true, true
		packed := k.alt24
		packed.subslot, packed.async = 3, true
		sixteen := k.alt16
		sixteen.async = true
		// 16 bits in 4 bytes, played as 24 bits in 4, asynchronous with no
		// feedback endpoint.
		wide16 := k.alt24
		wide16.bits, wide16.async, wide16.noFeedback = 16, true, true
		for _, c := range []struct {
			name     string
			alts     []altSpec
			alt      int
			format   sampleFormat
			feedback bool
		}{
			{"feedback first", []altSpec{wide, packed}, 2, packed24Samples, true},
			{"at the nominal rate alone", []altSpec{wide}, 1, int24Samples, false},
			{"the track's bits before feedback", []altSpec{wide, sixteen}, 1, int24Samples, false},
			{"feedback where the alt setting's bits don't hold the track's", []altSpec{wide16, sixteen}, 2, int16Samples, true},
		} {
			d := k.newDAC(c.alts...)
			_, x := held(t, d)
			ds, _, err := playDAC(x, 96000, 24, false)
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if nominal := strings.Contains(syncName(ds.c.alt), "nominal"); nominal == c.feedback {
				t.Errorf("%s: logged %q", c.name, syncName(ds.c.alt))
			}
			if ds.c.alt.Setting != c.alt || ds.c.format != c.format || (len(ds.fb) > 0) != c.feedback {
				t.Errorf("%s: alt setting %d in %+v, %d URBs of feedback; want %d in %+v, feedback %v", c.name,
					ds.c.alt.Setting, ds.c.format, len(ds.fb), c.alt, c.format, c.feedback)
			}
			ds.close()
		}
	})
}

// TestHoldsBits tells which samples hold a track's, as Track info does:
// integers of as many bits or more, floats a track of 24 bits or fewer, or
// of floats.
func TestHoldsBits(t *testing.T) {
	for _, c := range []struct {
		f     sampleFormat
		bits  int
		holds bool
	}{
		{int16Samples, 16, true}, {int16Samples, 24, false}, {int24Samples, 24, true}, {packed24Samples, 16, true},
		{int24Samples, 32, false}, {int32Samples, 32, true}, {int32Samples, 0, false},
		{float32Samples, 24, true}, {float32Samples, 32, false}, {float32Samples, 0, true},
	} {
		if got := holdsBits(c.f, c.bits); got != c.holds {
			t.Errorf("%+v holds %d bits: %v, want %v", c.f, c.bits, got, c.holds)
		}
	}
}

// TestHoldsTrack holds a track of 24 bits in an alt setting of 24 bits, or
// of bits it doesn't tell, or of floats, not in one of 16 bits in 4 bytes.
func TestHoldsTrack(t *testing.T) {
	for _, c := range []struct {
		f     sampleFormat
		bits  int
		holds bool
	}{
		{int24Samples, 24, true}, {int24Samples, 0, true}, {int24Samples, 16, false}, {int32Samples, 32, true},
		{float32Samples, 16, true}, {int16Samples, 16, false},
	} {
		if got := holdsTrack(c.f, usbaudio.Alt{Bits: c.bits}, 24); got != c.holds {
			t.Errorf("%+v of %d bits holds 24: %v, want %v", c.f, c.bits, got, c.holds)
		}
	}
}
