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

// MixMusic's own driver of USB DACs (#1209), with a fake DAC of USB Audio
// Class 2 (usbdac_fake_test.go): which alt setting, rate and samples it
// plays a track in, how it sets the DAC's clock, the frames of its
// packets, at the nominal rate and as an asynchronous DAC's feedback asks,
// underruns, and holding the DAC. What doesn't depend on the class runs
// for a fake DAC of Class 1 too (eachKind); what does, in usbdac_v1_test.go.

// held returns d's USB host's holder, with d held.
func held(t *testing.T, d *fakeDAC) (*dacHolder, *dacHold) {
	t.Helper()
	h := d.holder()
	x, err := h.take(d.info)
	if err != nil {
		t.Fatal(err)
	}
	return h, x
}

// TestDACChoose plays each track at its own rate where the DAC's clock
// takes it, else at the first of exclusiveRates it does, in the
// narrowest samples that hold it, in the lowest alt setting that has
// them: it sets the clock's rate in alt setting 0, then the alt setting.
func TestDACChoose(t *testing.T) {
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
		{"32 bits at 192 kHz", 192000, 32, 3, int32Samples, 192000},
		{"floats, which it hasn't", 48000, 0, 3, int32Samples, 48000},
		{"352.8 kHz at its nearest, 192", 352800, 24, 1, int24Samples, 192000},
		{"22.05 kHz at its double", 22050, 16, 2, int16Samples, 44100},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(dacDescriptors(0x0200, alt24, alt16, alt32))
			_, x := held(t, d)
			ds, m, err := playDAC(x, c.rate, c.bits, false)
			if err != nil {
				t.Fatal(err)
			}
			defer ds.close()
			if ds.c.alt.Setting != c.alt || ds.c.format != c.format {
				t.Errorf("alt setting %d in %+v, want %d in %+v", ds.c.alt.Setting, ds.c.format, c.alt, c.format)
			}
			want := Mode{Exclusive: true, Bits: c.format.bits, Rate: c.playRate, Channels: 2, USB: 2}
			if !m.Equal(want) {
				t.Errorf("told %+v, want %+v: MixMusic's volume, not the DAC's", m, want)
			}
			d.mu.Lock()
			defer d.mu.Unlock()
			if got, want := fmt.Sprint(d.events), fmt.Sprintf("[alt 0 rate %d alt %d]", c.playRate, c.alt); got != want {
				t.Errorf("set %s, want %s", got, want)
			}
		})
	}
}

// TestDACRangeOnce reads a clock's RANGE once for a DAC held, however many
// streams play to it: its length, then the whole of it.
func TestDACRangeOnce(t *testing.T) {
	fastClock(t)
	d := newFakeDAC(dacDescriptors(0x0200, alt24, alt16))
	_, x := held(t, d)
	for _, rate := range []int{44100, 96000} {
		ds, _, err := playDAC(x, rate, 24, false)
		if err != nil {
			t.Fatal(err)
		}
		ds.close()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var lengths []uint16
	for _, s := range d.controls {
		if s.RequestType == 0xA1 && s.Request == 0x02 {
			lengths = append(lengths, s.Length)
		}
	}
	if want := []uint16{2, 2 + 12*6}; !slices.Equal(lengths, want) {
		t.Errorf("RANGE asked for %v bytes, want %v", lengths, want)
	}
}

// TestDACNoFormat plays nothing to a DAC whose clock takes none of the
// rates, nor to one of USB Audio Class 1 whose alt settings list none of
// them, and says so; and says that a DAC in its configuration of Class 3
// isn't played yet.
func TestDACNoFormat(t *testing.T) {
	fastClock(t)
	d := newFakeDAC(dacDescriptors(0x0200, alt24))
	d.ranges = ratesOf(8000)
	_, x := held(t, d)
	if _, _, err := playDAC(x, 44100, 16, false); !errors.Is(err, ErrExclusiveFormat) {
		t.Errorf("a clock of 8 kHz alone: %v, want ErrExclusiveFormat", err)
	}
	only8k := v1alt16
	only8k.rates = []uint32{8000}
	d = newFakeDAC(v1Descriptors(0x0110, only8k))
	_, x = held(t, d)
	if _, _, err := playDAC(x, 44100, 16, false); !errors.Is(err, ErrExclusiveFormat) {
		t.Errorf("USB Audio Class 1 of 8 kHz alone: %v, want ErrExclusiveFormat", err)
	}
	// Class 3: the same interfaces of its protocol, which usbaudio doesn't
	// read, as a DAC in its configuration of Class 3.
	v3 := bytes.ReplaceAll(dacDescriptors(0x0200, alt24), []byte{1, 1, 0x20}, []byte{1, 1, 0x30})
	v3 = bytes.ReplaceAll(v3, []byte{1, 2, 0x20}, []byte{1, 2, 0x30})
	d = newFakeDAC(v3)
	_, x = held(t, d)
	if _, _, err := playDAC(x, 44100, 16, false); err == nil || errors.Is(err, ErrExclusiveFormat) || !bytes.Contains([]byte(err.Error()), []byte("Class 3")) {
		t.Errorf("USB Audio Class 3: %v, want why the driver doesn't play it", err)
	}
}

// TestDACSpeed reads the DAC's speed from usbfs, and, before Linux 4.13,
// from its descriptors: USB 1.1 at full speed, and USB 2.0 or 3 at high
// speed where it answers GET_DESCRIPTOR of its device qualifier, else at
// full speed. A DAC usbfs tells at super speed isn't played, and the
// driver tells why, for good.
func TestDACSpeed(t *testing.T) {
	fastClock(t)
	unsupported := fmt.Errorf("usbfs: speed: %w by Linux before 4.13", errors.ErrUnsupported)
	for _, c := range []struct {
		name      string
		bcd       uint16
		speed     usbfs.Speed
		speedErr  error
		qualifier bool
		want      usbaudio.Speed
	}{
		{"usbfs", 0x0200, usbfs.HighSpeed, nil, false, usbaudio.HighSpeed},
		{"a device qualifier", 0x0200, 0, unsupported, true, usbaudio.HighSpeed},
		{"a stall", 0x0200, 0, unsupported, false, usbaudio.FullSpeed},
		{"USB 1.1", 0x0110, 0, unsupported, true, usbaudio.FullSpeed},
		{"USB 3, before 4.13", 0x0320, 0, unsupported, true, usbaudio.HighSpeed},
		{"super speed", 0x0320, usbfs.SuperSpeed, nil, true, usbaudio.Speed(usbfs.SuperSpeed)},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(dacDescriptors(c.bcd, alt16))
			d.speed, d.speedErr, d.qualifier = c.speed, c.speedErr, c.qualifier
			h, x := held(t, d)
			if x.speed != c.want {
				t.Errorf("speed %v, want %v", x.speed, c.want)
			}
			ds, _, err := playDAC(x, 48000, 16, false)
			if ds != nil {
				defer ds.close()
			}
			super := c.want == usbaudio.Speed(usbfs.SuperSpeed)
			if errors.Is(err, errDACSpeed) != super || errors.Is(err, ErrExclusiveFormat) || super && !strings.Contains(err.Error(), "super speed") {
				t.Errorf("played: %v", err)
			}
			if super {
				var r *dacRetry
				if why := h.fail(x, err); errors.As(why, &r) {
					t.Errorf("the driver tries it again, for %v", why)
				}
			}
		})
	}
	d := newFakeDAC(dacDescriptors(0x0200, alt16))
	d.speedErr = fmt.Errorf("usbfs: speed: %w", usbfs.EIO)
	h := d.holder()
	if _, err := h.take(d.info); !errors.Is(err, usbfs.EIO) {
		t.Errorf("a speed that fails: %v", err)
	}
	if _, err := h.take(d.info); !errors.Is(err, usbfs.EIO) {
		t.Errorf("taken again: %v, want the same error", err)
	}
	if _, opens, _ := d.counts(); opens != 1 {
		t.Errorf("opened %d times, want once", opens)
	}
}

// frames returns n frames of 16-bit stereo, each of its index, both
// channels, from first.
func frames(first, n int) []byte {
	b := make([]byte, 0, 4*n)
	for i := first; i < first+n; i++ {
		b = binary.LittleEndian.AppendUint16(b, uint16(i))
		b = binary.LittleEndian.AppendUint16(b, uint16(i))
	}
	return b
}

// sentFrames returns the frames of each packet of the URBs of samples
// from first to last, of frame bytes each, and their bytes together.
func sentFrames(d *fakeDAC, first, last, frame int) ([]int, []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var n []int
	var all []byte
	for _, u := range d.sent[first:last] {
		for _, p := range u.packets {
			n = append(n, len(p)/frame)
			all = append(all, p...)
		}
	}
	return n, all
}

// playURBs plays URBs of samples until the DAC has been sent n of them.
func playURBs(t *testing.T, d *fakeDAC, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(100 * time.Microsecond) {
		d.mu.Lock()
		sent := len(d.sent)
		d.mu.Unlock()
		if sent >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the DAC was sent %d URBs, want %d", sent, n)
		}
		d.play(1)
	}
}

// TestDACPacketsAdaptive sends an adaptive DAC at high speed 4 ms of
// packets in each URB, one each microframe, 7 URBs in flight, 224
// packets, under the 256 a phone stalled at: at the nominal rate with its
// fraction carried, 44.1 kHz in packets of 5 and 6 frames, 3,528 in 80
// ms. The URBs go at once as the ring is full, of silence, then with the
// frames as they were written, in turn.
func TestDACPacketsAdaptive(t *testing.T) {
	fastClock(t)
	d := newFakeDAC(dacDescriptors(0x0200, alt16))
	h, x := held(t, d)
	ds, _, err := playDAC(x, 44100, 16, false)
	if err != nil {
		t.Fatal(err)
	}
	want := frames(1, 8000)
	wrote := make(chan error, 1)
	go func() { wrote <- ds.Write(want) }()
	waitDAC(t, d, "the first URBs", func() bool { return len(d.sent) == dataURBs })
	waitDAC(t, d, "every URB in flight", func() bool { return len(d.flight) == dataURBs })
	if n, silence := sentFrames(d, 0, dataURBs, 4); len(n) != dataURBs*32 || !bytes.Equal(silence, make([]byte, len(silence))) {
		t.Errorf("%d packets first, silent %v; want %d of silence", len(n), bytes.Equal(silence, make([]byte, len(silence))), dataURBs*32)
	}
	playURBs(t, d, dataURBs+20)
	n, got := sentFrames(d, dataURBs, dataURBs+20, 4)
	total := 0
	for _, f := range n {
		total += f
		if f != 5 && f != 6 {
			t.Fatalf("a packet of %d frames: %v", f, n)
		}
	}
	if len(n) != 640 || total != 3528 {
		t.Errorf("%d packets of %d frames, want 640 of 3528", len(n), total)
	}
	if !bytes.Equal(got, want[:len(got)]) {
		t.Errorf("sent other frames than written")
	}
	playURBs(t, d, dataURBs+60)
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
	if err := ds.close(); err != nil {
		t.Fatal(err)
	}
	h.give(x)
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.flight) != 0 || d.events[len(d.events)-1] != "alt 0" || !d.buses[1].closed {
		t.Errorf("%d URBs in flight, set %v, its bus closed %v; want none, alt setting 0 last, closed", len(d.flight),
			d.events, d.buses[1].closed)
	}
}

// TestDACFeedback sends an asynchronous DAC the frames its feedback asks
// for, after it asked: 48.1 kHz at a stream of 48, whether it tells it in
// 16.16 frames a microframe, as USB 2.0 has it, or in 10.14 frames a
// millisecond, as some DACs do at high speed.
func TestDACFeedback(t *testing.T) {
	fastClock(t)
	for _, c := range []struct {
		name  string
		value []byte
	}{
		// 48.1 kHz: 6.0125 frames a microframe, 394,035 in 16.16, or 48.1 a
		// millisecond, 788,070 in 10.14.
		{"16.16", binary.LittleEndian.AppendUint32(nil, 394035)},
		{"10.14 a millisecond", binary.LittleEndian.AppendUint32(nil, 788070)[:3]},
	} {
		t.Run(c.name, func(t *testing.T) {
			async := alt24
			async.async = true
			d := newFakeDAC(dacDescriptors(0x0200, async))
			_, x := held(t, d)
			ds, _, err := playDAC(x, 48000, 24, false)
			if err != nil {
				t.Fatal(err)
			}
			defer ds.close()
			go ds.Write(make([]byte, 8*48000))
			// Those of samples go first, then those of feedback.
			waitDAC(t, d, "the URBs of feedback", func() bool { flight, _ := d.feedbackIn(); return flight == feedbackURBs })
			if !d.feed(c.value) {
				t.Fatal("no URB of feedback in flight")
			}
			// The pump read it once it sent its URB again.
			waitDAC(t, d, "the feedback read", func() bool {
				flight, done := d.feedbackIn()
				return flight == feedbackURBs && done == 0
			})
			d.mu.Lock()
			first := len(d.sent)
			d.mu.Unlock()
			playURBs(t, d, first+20)
			n, _ := sentFrames(d, first, first+20, 8)
			total := 0
			for _, f := range n {
				total += f
			}
			// 48.1 kHz for 80 ms is 3,848 frames, where the nominal rate
			// sends 3,840.
			if total < 3847 || total > 3849 {
				t.Errorf("%d frames in 80 ms, want 3,848: %v", total, n)
			}
		})
	}
}

// TestDACPlaysWell tells how long a stream's URBs have got through, and
// nothing once one gets nothing through: the driver forgets a DAC's
// failures only after a run of good URBs.
func TestDACPlaysWell(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(was time.Duration) { lossTime = was }(lossTime)
		lossTime = time.Hour
		d := k.newDAC(k.alt16)
		d.lossy = func(n int) bool { return n >= 10 }
		_, x := held(t, d)
		ds, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		defer ds.close()
		go ds.Write(make([]byte, 4*48000))
		playURBs(t, d, dataURBs+3)
		waitUntil(t, "a run of good URBs", func() bool { return ds.playsWell() > 0 })
		playURBs(t, d, dataURBs+15)
		waitUntil(t, "the run ended by a loss", func() bool {
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.played > 12
		})
		waitUntil(t, "the loss reaped", func() bool { return ds.playsWell() == 0 })
	})
}

// TestDACNoFeedback plays an asynchronous DAC with no feedback endpoint at
// the nominal rate, as Linux does, with no URB of feedback: 3,840 frames
// in 80 ms at 48 kHz.
func TestDACNoFeedback(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		async := k.alt16
		async.async, async.noFeedback = true, true
		d := k.newDAC(async)
		_, x := held(t, d)
		ds, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		defer ds.close()
		go ds.Write(make([]byte, 4*48000))
		playURBs(t, d, dataURBs+20)
		n, _ := sentFrames(d, dataURBs, dataURBs+20, 4)
		total := 0
		for _, f := range n {
			total += f
		}
		if total != 3840 || len(ds.fb) != 0 {
			t.Errorf("%d frames in 80 ms, %d URBs of feedback; want 3,840, none", total, len(ds.fb))
		}
	})
}

// TestDACImplicitFeedback refuses an asynchronous DAC with no feedback
// endpoint whose function has a capture interface whose endpoint may tell
// its rate, of implicit feedback or asynchronous, which the driver doesn't
// read yet, with ErrUSBImplicit, and tries it no more: Android's mixer
// plays it. With an adaptive one, the driver plays it at the nominal rate
// (TestDACNoFeedback). For a DAC of each class.
func TestDACImplicitFeedback(t *testing.T) {
	fastClock(t)
	eachKind(t, func(t *testing.T, k dacKind) {
		async := k.alt16
		async.async, async.noFeedback = true, true
		// Samples of 8 bits, which the driver doesn't pack, with feedback.
		eight := k.alt16
		eight.subslot, eight.bits, eight.async = 1, 8, true
		for _, c := range []struct {
			name    string
			capture byte
			alts    []altSpec
			plays   bool
		}{
			{"implicit feedback", 0x25, []altSpec{async}, false},
			{"asynchronous", 0x05, []altSpec{async}, false},
			{"adaptive", 0x09, []altSpec{async}, true},
			{"implicit feedback, beside samples it doesn't pack", 0x25, []altSpec{async, eight}, false},
		} {
			t.Run(c.name, func(t *testing.T) {
				d := newFakeDAC(k.withCapture(c.capture, c.alts...))
				h, x := held(t, d)
				ds, _, err := playDAC(x, 48000, 16, false)
				if ds != nil {
					ds.close()
				}
				if (err == nil) != c.plays || err != nil && (!errors.Is(err, ErrUSBImplicit) || errors.Is(err, ErrExclusiveFormat)) {
					t.Errorf("played: %v, want played %v, else ErrUSBImplicit", err, c.plays)
				}
				if r := (*dacRetry)(nil); err != nil && errors.As(h.fail(x, err), &r) {
					t.Errorf("tried again for %v, want given up", err)
				}
			})
		}
	})
}

// TestDACUnderrun sends silence where the ring holds too few frames, and
// tells the delay of what was written and not played.
func TestDACUnderrun(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		d := k.newDAC(k.alt16)
		_, x := held(t, d)
		ds, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		defer ds.close()
		// The ring's 80 ms, and a URB's 4 ms more.
		written := 3840 + 192
		wrote := make(chan error, 1)
		go func() { wrote <- ds.Write(frames(1, written)) }()
		for deadline := time.Now().Add(5 * time.Second); len(wrote) == 0; time.Sleep(100 * time.Microsecond) {
			if time.Now().After(deadline) {
				t.Fatal("the write didn't end")
			}
			d.play(1)
		}
		if err := <-wrote; err != nil {
			t.Fatal(err)
		}
		if got := ds.Delay(); got <= 0 || got > written {
			t.Errorf("Delay() = %d frames, want what of the %d written isn't played", got, written)
		}
		n := dataURBs + written/192 + 3
		playURBs(t, d, n)
		_, got := sentFrames(d, dataURBs, n, 4)
		if !bytes.Equal(got[:4*written], frames(1, written)) || !bytes.Equal(got[4*written:], make([]byte, len(got)-4*written)) {
			t.Errorf("sent other than the frames written, then silence")
		}
		ds.mu.Lock()
		silence := ds.silence
		ds.mu.Unlock()
		if want := (len(got) - 4*written) / 4; silence < want {
			t.Errorf("counted %d frames of silence, want %d at least", silence, want)
		}
		playURBs(t, d, n+dataURBs)
		waitUntil(t, "the frames written played", func() bool { return ds.Delay() == 0 })
	})
}

// TestDACStall fails a write the DAC takes no samples for, as one whose
// URBs never come back.
func TestDACStall(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(was time.Duration) { stallTime = was }(stallTime)
		stallTime = 20 * time.Millisecond
		d := k.newDAC(k.alt16)
		_, x := held(t, d)
		ds, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		defer ds.close()
		if err := ds.Write(make([]byte, 4*48000)); err == nil || errors.Is(err, errDeviceGone) {
			t.Errorf("a DAC that takes nothing: %v, want a failure", err)
		}
	})
}

// TestDACNothingThrough fails the stream once URBs of samples come back
// for lossTime with none of their packets through, though the URBs
// themselves are fine, as Linux tells them; and never on scattered losses,
// one URB in two lost.
func TestDACNothingThrough(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(was time.Duration) { lossTime = was }(lossTime)
		lossTime = 30 * time.Millisecond
		for _, c := range []struct {
			name  string
			lossy func(int) bool
			fails bool
		}{
			{"all lost", func(int) bool { return true }, true},
			{"one in two", func(n int) bool { return n%2 == 0 }, false},
		} {
			t.Run(c.name, func(t *testing.T) {
				d := k.newDAC(k.alt16)
				d.lossy = c.lossy
				_, x := held(t, d)
				ds, _, err := playDAC(x, 48000, 16, false)
				if err != nil {
					t.Fatal(err)
				}
				wrote := make(chan error, 1)
				go func() { wrote <- ds.Write(make([]byte, 4*48000)) }()
				stop := make(chan struct{})
				go d.playing(stop, nil)
				select {
				case err := <-wrote:
					// Scattered losses may have it all played meanwhile.
					if c.fails && !errors.Is(err, usbfs.EXDEV) || !c.fails && err != nil {
						t.Errorf("the write: %v", err)
					}
				case <-time.After(300 * time.Millisecond):
					if c.fails {
						t.Error("the stream played on with nothing through")
					}
				}
				ds.close()
				close(stop)
			})
		}
	})
}

// TestDACUnplugged fails the stream with errDeviceGone as the DAC is
// unplugged.
func TestDACUnplugged(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		d := k.newDAC(k.alt16)
		_, x := held(t, d)
		ds, _, err := playDAC(x, 48000, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		defer ds.close()
		wrote := make(chan error, 1)
		go func() { wrote <- ds.Write(make([]byte, 4*48000)) }()
		waitDAC(t, d, "the first URB", func() bool { return len(d.sent) > 0 })
		d.unplug()
		if err := <-wrote; !errors.Is(err, errDeviceGone) {
			t.Errorf("unplugged: %v, want errDeviceGone", err)
		}
	})
}

// TestDACListed lists the DACs of the USB Audio Classes the driver plays,
// 1 and 2, and none of Class 3 alone, which Android's mixer plays.
func TestDACListed(t *testing.T) {
	for _, c := range []struct {
		version int
		listed  bool
	}{{1, true}, {2, true}, {3, false}} {
		d := newFakeDAC(dacDescriptors(0x0200, alt16))
		d.info.version = c.version
		if got := len(d.holder().list()) == 1; got != c.listed {
			t.Errorf("a DAC of USB Audio Class %d listed %v, want %v", c.version, got, c.listed)
		}
	}
}

// TestDACNever keeps why the driver can't play to a model of DAC at all,
// whenever it's plugged in: one of implicit feedback, or in its
// configuration of Class 3. Plugged in again, it isn't asked for, nor
// opened, until a stream asks for something else, as with Exclusive mode
// turned off and on; a DAC of the same name but of another model, by its
// product or vendor, or of another class, is. A failure a plug-in may change, as no format at the rates of
// its clock, or a clock that tells none beside an alt setting with
// feedback, is forgotten as it's unplugged, as before.
func TestDACNever(t *testing.T) {
	fastClock(t)
	async := alt16
	async.async, async.noFeedback = true, true
	v3 := bytes.ReplaceAll(dacDescriptors(0x0200, alt24), []byte{1, 1, 0x20}, []byte{1, 1, 0x30})
	v3 = bytes.ReplaceAll(v3, []byte{1, 2, 0x20}, []byte{1, 2, 0x30})
	fed := alt24
	fed.async = true
	for _, c := range []struct {
		name       string
		desc       []byte
		ranges     []usbaudio.Range
		stallClock bool
		want       error
		kept       bool
	}{
		{"implicit feedback", dacWithCapture(0x0200, 0x25, async), dacRates, false, ErrUSBImplicit, true},
		{"Class 3", v3, dacRates, false, errDACClass, true},
		{"no format", dacDescriptors(0x0200, alt16), ratesOf(8000), false, ErrExclusiveFormat, false},
		// Its clock tells no rate, this once, beside an alt setting that
		// keeps its rate by feedback: not one of implicit feedback.
		{"a clock that fails, beside implicit feedback", dacWithCapture(0x0200, 0x25, async, fed), dacRates, true,
			ErrExclusiveFormat, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newFakeDAC(c.desc)
			d.ranges, d.stallClock = c.ranges, c.stallClock
			h, x := held(t, d)
			_, _, err := playDAC(x, 44100, 16, false)
			if !errors.Is(h.fail(x, err), c.want) {
				t.Fatalf("played: %v, want %v", err, c.want)
			}
			d.unplug()
			h.list()
			d.plugIn("/dev/bus/usb/001/006", false)
			// Android's questions from here on wait for no answer.
			d.mu.Lock()
			d.allowWait = make(chan struct{})
			d.mu.Unlock()
			t.Cleanup(func() { close(d.allowWait) })
			_, err = h.take(d.now())
			if kept := errors.Is(err, c.want) && errors.Is(h.state(d.now()), c.want); kept != c.kept {
				t.Errorf("plugged in again: %v, kept %v; want kept %v", err, kept, c.kept)
			}
			waitDAC(t, d, "the question, if any", func() bool { return c.kept || d.asks == 1 })
			if asks, opens, _ := d.counts(); c.kept && (asks != 0 || opens != 1) {
				t.Errorf("asked %d times, opened %d; want no question, opened once", asks, opens)
			}
			// Another model of the same name: of another product or vendor,
			// or of another USB Audio Class, as a DAC switched to the other.
			for _, change := range []struct {
				what string
				to   func(*dacInfo)
			}{
				{"product", func(o *dacInfo) { o.product++ }},
				{"vendor", func(o *dacInfo) { o.vendor++ }},
				{"class", func(o *dacInfo) { o.version = 3 - o.version }},
			} {
				o := d.now()
				change.to(&o)
				if _, err := h.take(o); !errors.Is(err, ErrUSBAsking) {
					t.Errorf("another %s of the same name: %v, want asked for", change.what, err)
				}
			}
			// Exclusive mode turned off and on: the driver tries it again.
			h.letGo()
			if _, err := h.take(d.now()); !errors.Is(err, ErrUSBAsking) {
				t.Errorf("after letGo: %v, want asked for again", err)
			}
		})
	}
}

// TestDACHolder holds a DAC a while after a stream stopped, for the next,
// lets it go after, and at once for a stream that asks for something
// else.
func TestDACHolder(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(was time.Duration) { dacGrace = was }(dacGrace)
		dacGrace = time.Hour
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		if _, err := h.take(d.info); !errors.Is(err, ErrExclusiveBusy) {
			t.Errorf("taken while a stream plays to it: %v, want busy", err)
		}
		h.give(x)
		if y, err := h.take(d.info); err != nil || y != x {
			t.Errorf("taken again: %p, %v; want the same", y, err)
		}
		h.give(x)
		h.letGo()
		d.mu.Lock()
		if d.opens != 1 || d.closes != 1 || !d.buses[0].closed {
			t.Errorf("opened %d times, closed %d, its bus closed %v; want once each, closed", d.opens, d.closes, d.buses[0].closed)
		}
		d.mu.Unlock()
		dacGrace = time.Millisecond
		h, x = held(t, d)
		h.give(x)
		waitDAC(t, d, "the DAC let go after a while", func() bool { return d.closes == 2 })
	})
}

// TestDACFocusLost lets the DAC go at once as MixMusic's media session
// loses the audio focus, as to a call: held for the next stream, at once;
// with a stream on it, as soon as it stops.
func TestDACFocusLost(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		defer func(was time.Duration) { dacGrace = was }(dacGrace)
		dacGrace = time.Hour
		d := k.newDAC(k.alt16)
		h, x := held(t, d)
		h.give(x)
		d.loseFocus()
		waitDAC(t, d, "the DAC held let go", func() bool { return d.closes == 1 })
		x, err := h.take(d.info)
		if err != nil {
			t.Fatal(err)
		}
		// As the session's callback does, in its goroutine: here at once.
		h.focusLost()
		if _, _, closes := d.counts(); closes != 1 {
			t.Errorf("let go %d times while a stream played, want once, before", closes)
		}
		h.give(x)
		if _, _, closes := d.counts(); closes != 2 {
			t.Errorf("let go %d times as the stream stopped, want twice", closes)
		}
	})
}

// TestDACAsks has Android ask the user to allow MixMusic to use a DAC
// once, until the user answers, and keeps a refusal until the DAC is
// plugged in again.
func TestDACAsks(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.info.allowed = false
		d.allowWait = make(chan struct{})
		h := d.holder()
		for range 2 {
			if _, err := h.take(d.info); !errors.Is(err, ErrUSBAsking) {
				t.Fatalf("not allowed: %v, want ErrUSBAsking", err)
			}
		}
		waitDAC(t, d, "the question", func() bool { return d.asks == 1 })
		close(d.allowWait)
		waitDAC(t, d, "the answer", func() bool { return d.info.allowed })
		if err := waitState(h, d); err != nil {
			t.Fatal(err)
		}
		if _, err := h.take(d.now()); err != nil {
			t.Errorf("allowed: %v, want taken", err)
		}
		if asks, _, _ := d.counts(); asks != 1 {
			t.Errorf("asked %d times, want once", asks)
		}

		d = k.newDAC(k.alt16)
		d.info.allowed, d.allow = false, errNotAllowed
		h = d.holder()
		if _, err := h.take(d.info); !errors.Is(err, ErrUSBAsking) {
			t.Fatalf("not allowed: %v, want ErrUSBAsking", err)
		}
		if err := waitState(h, d); !errors.Is(err, ErrUSBRefused) {
			t.Fatalf("refused: %v", err)
		}
		if _, err := h.take(d.info); !errors.Is(err, ErrUSBRefused) {
			t.Errorf("refused: %v, want ErrUSBRefused", err)
		}
		if asks, _, _ := d.counts(); asks != 1 {
			t.Errorf("asked %d times, want once", asks)
		}
		d.plugIn("/dev/bus/usb/001/003", false)
		h.list()
		if _, err := h.take(d.now()); !errors.Is(err, ErrUSBAsking) {
			t.Errorf("plugged in again: %v, want asked again", err)
		}
		waitDAC(t, d, "the question again", func() bool { return d.asks == 2 })
	})
}

// TestDACAskFails tells why the driver can't play to a DAC where Android
// couldn't ask the user, until it's plugged in again, as it tells a
// refusal; and a question stopped meanwhile, by a stream that asks for
// something else, records no answer.
func TestDACAskFails(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		d := k.newDAC(k.alt16)
		d.info.allowed, d.allow = false, errors.New("SecurityException")
		h := d.holder()
		if _, err := h.take(d.info); !errors.Is(err, ErrUSBAsking) {
			t.Fatalf("not allowed: %v, want ErrUSBAsking", err)
		}
		if err := waitState(h, d); err == nil || errors.Is(err, ErrUSBRefused) {
			t.Errorf("Android couldn't ask: %v, want why", err)
		}
		if _, err := h.take(d.info); err == nil || errors.Is(err, ErrUSBAsking) {
			t.Errorf("taken again: %v, want why, not asked again", err)
		}

		// A first question, stopped as a stream asks for something else,
		// whose dialog the user refuses after a second question is asked; the
		// second's answer is the user's.
		d = k.newDAC(k.alt16)
		d.info.allowed = false
		d.answers = []error{errNotAllowed, nil}
		d.gates = []chan struct{}{make(chan struct{}), make(chan struct{})}
		h = d.holder()
		h.take(d.info)
		waitDAC(t, d, "the question", func() bool { return d.asks == 1 })
		h.letGo()
		h.take(d.info)
		waitDAC(t, d, "the question again", func() bool { return d.asks == 2 })
		took := make(chan struct{}, 2)
		tell := func() { took <- struct{}{} }
		answered.Store(&tell)
		defer answered.Store(nil)
		close(d.gates[0])
		<-took // the first answer, which counts for nothing
		if err := h.state(d.info); !errors.Is(err, ErrUSBAsking) {
			t.Errorf("the first question's refusal: %v, want the second still asked", err)
		}
		close(d.gates[1])
		if err := waitState(h, d); err != nil {
			t.Errorf("the second question allowed: %v", err)
		}
	})
}

// waitState waits until the holder's state of d is no longer
// ErrUSBAsking, and returns it.
func waitState(h *dacHolder, d *fakeDAC) error {
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if err := h.state(d.now()); !errors.Is(err, ErrUSBAsking) || time.Now().After(deadline) {
			return err
		}
	}
}

// TestMergeDACs lists a DAC Android lists too once, by Android's ID, as
// a choice made on Android 14 saved it: Android lists it by the same ID,
// by its sound card's name, maybe cut to 31 bytes, or by the ID it listed
// it by before; one Android doesn't list keeps that ID, or the driver's.
// A headset beside the DAC, of another name, is another device.
func TestMergeDACs(t *testing.T) {
	tiny := dacInfo{id: "usb:Tiny DAC", name: "Tiny DAC", version: 2}
	held := tiny
	held.alias = "usb:USB-Audio - Tiny DAC"
	jack := dacInfo{id: "usb:USB-C to 3.5mm Headphone Jack Adapter", name: "USB-C to 3.5mm Headphone Jack Adapter", version: 2}
	android := usbDevice{id: "usb:Tiny DAC", name: "Tiny DAC", formats: dac.formats[:1]}
	card := usbDevice{id: "usb:USB-Audio - Tiny DAC", name: "USB-Audio - Tiny DAC", formats: dac.formats[:1]}
	cut := usbDevice{id: "usb:USB-C to 3.5mm Headphone Jack A", name: "USB-C to 3.5mm Headphone Jack A", formats: dac.formats[:1]}
	headset := usbDevice{id: "usb:Headset", name: "Headset", formats: dac.formats[:1]}
	// A DAC named "USB Audio", beside a headset whose name holds it.
	plain := dacInfo{id: "usb:USB Audio", name: "USB Audio", version: 2}
	usbHeadset := usbDevice{id: "usb:USB-Audio - USB Audio Headset", name: "USB-Audio - USB Audio Headset", formats: dac.formats[:1]}
	usbAudio := usbDevice{id: "usb:USB-Audio - USB Audio", name: "USB-Audio - USB Audio", formats: dac.formats[:1]}
	show := func(ds []usbDevice) string {
		var out []string
		for _, d := range ds {
			out = append(out, fmt.Sprintf("%s/%s/%d/%v", d.id, d.android, len(d.formats), d.dac != nil))
		}
		return fmt.Sprint(out)
	}
	for _, c := range []struct {
		name    string
		android []usbDevice
		dacs    []dacInfo
		want    string
	}{
		{"the same ID", []usbDevice{android}, []dacInfo{tiny}, "[usb:Tiny DAC/usb:Tiny DAC/1/true]"},
		{"its card's name", []usbDevice{card}, []dacInfo{tiny}, "[usb:USB-Audio - Tiny DAC/usb:USB-Audio - Tiny DAC/1/true]"},
		{"cut to 31 bytes", []usbDevice{cut}, []dacInfo{jack}, "[usb:USB-C to 3.5mm Headphone Jack A/usb:USB-C to 3.5mm Headphone Jack A/1/true]"},
		{"held, by its alias", nil, []dacInfo{held}, "[usb:USB-Audio - Tiny DAC//0/true]"},
		{"the driver's alone", nil, []dacInfo{tiny}, "[usb:Tiny DAC//0/true]"},
		{"Android's alone", []usbDevice{card}, nil, "[usb:USB-Audio - Tiny DAC/usb:USB-Audio - Tiny DAC/1/false]"},
		{"a headset beside", []usbDevice{headset}, []dacInfo{tiny}, "[usb:Headset/usb:Headset/1/false usb:Tiny DAC//0/true]"},
		{"a headset of a name that holds the DAC's, first", []usbDevice{usbHeadset, usbAudio}, []dacInfo{plain},
			"[usb:USB-Audio - USB Audio Headset/usb:USB-Audio - USB Audio Headset/1/false usb:USB-Audio - USB Audio/usb:USB-Audio - USB Audio/1/true]"},
		{"a name that holds the DAC's alone", []usbDevice{usbHeadset}, []dacInfo{plain},
			"[usb:USB-Audio - USB Audio Headset/usb:USB-Audio - USB Audio Headset/1/true]"},
	} {
		if got := show(mergeDACs(c.android, c.dacs)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	d := mergeDACs(nil, []dacInfo{held})[0]
	for _, id := range []string{"usb:Tiny DAC", "usb:USB-Audio - Tiny DAC"} {
		if !d.is(id) {
			t.Errorf("the DAC held isn't found by %q", id)
		}
	}
	if d.is("usb:Headset") || d.is("") {
		t.Error("the DAC held is found by another ID")
	}
}
