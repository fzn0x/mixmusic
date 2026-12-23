package output

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// The streams of a phone that plays to a USB DAC through MixMusic's own
// driver (#1209): a fake phone (phone_test.go) beside a fake DAC
// (usbdac_fake_test.go), of USB Audio Class 2 at high speed and of Class 1
// at full speed, each test for both (eachKind).

// dacPhone is a phone whose USB host has the fake DAC plugged in.
type dacPhone struct {
	*fakePhone
	dacs *dacHolder
}

func (p dacPhone) dacHolder() *dacHolder { return p.dacs }

// tinyOptions are those of an Exclusive stream on the fake DAC, of a track
// of bits at rate.
func (h *heard) tinyOptions(rate, bits int) Options {
	o := h.options(rate, bits)
	o.Device = "usb:Tiny DAC"
	return o
}

// playBoth has the phone and the DAC play until stop closes.
func playBoth(f *fakePhone, d *fakeDAC, stop chan struct{}) {
	go playOn(f, stop)
	go d.playing(stop, nil)
}

// stopBoth stops s while the phone and the DAC play on.
func stopBoth(f *fakePhone, d *fakeDAC, s *phoneStream) {
	stop := make(chan struct{})
	playBoth(f, d, stop)
	s.Stop()
	close(stop)
}

// firstMode waits until the stream told its first Mode, as render plays
// first, and returns it.
func firstMode(t *testing.T, h *heard) Mode {
	t.Helper()
	var m Mode
	waitUntil(t, "the first mode", func() bool {
		var n int
		m, n = h.last()
		return n > 0
	})
	return m
}

// waitMode waits until the stream told a Mode for which ok holds.
func waitMode(t *testing.T, h *heard, what string, ok func(Mode) bool) Mode {
	t.Helper()
	var m Mode
	waitUntil(t, what, func() bool { m, _ = h.last(); return ok(m) })
	return m
}

// TestPhoneStreamDAC plays a track of 24 bits at 96 kHz to a DAC Android
// lists no format for, as before Android 14, through MixMusic's own
// driver: it tells it has the DAC to itself, at MixMusic's volume times
// Android's media volume, at its top, by the DAC's USB Audio Class, before
// render plays, packs render's samples into the DAC's 24 bits in 4 bytes,
// and never opens the phone's output.
func TestPhoneStreamDAC(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24, k.alt16)
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(96000, 24), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		playBoth(f, d, stop)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) >= dataURBs+2 })
		close(stop)
		want := Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, USB: k.version, Media: 1}
		if m, _ := h.last(); !m.Equal(want) {
			t.Errorf("told %+v, want %+v", m, want)
		}
		h.mu.Lock()
		if h.early || fmt.Sprint(h.moves) != "[false]" {
			t.Errorf("render before the mode %v, Moved %v; want after, [false]", h.early, h.moves)
		}
		h.mu.Unlock()
		d.mu.Lock()
		// The URBs start with silence.
		first := d.sent[dataURBs].packets[0]
		for i, b := range []byte{0, 0, 0, 0x40, 0, 0, 0, 0x40, 0, 0, 0, 0xc0, 0, 0, 0, 0xc0, 0, 0, 0, 0x20, 0, 0, 0, 0x20} {
			if first[i] != b {
				t.Fatalf("byte %d is %#x, want %#x: render's samples in 24 bits, in the top of 4 bytes: % x", i, first[i], b, first[:24])
			}
		}
		d.mu.Unlock()
		if delay := s.Delay(); delay <= 0 {
			t.Errorf("Delay() = %v, want what the ring and the URBs hold", delay)
		}
		stopBoth(f, d, s)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.opens != 0 || f.deviceOpens != 0 {
			t.Errorf("opened the phone %d times, Android's path %d; want neither", f.opens, f.deviceOpens)
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.events[len(d.events)-1] != "alt 0" || d.closes != 0 {
			t.Errorf("set %v, closed %d times; want alt setting 0 last, the DAC held for the next stream", d.events, d.closes)
		}
	})
}

// TestPhoneStreamDACMedia plays through the driver at Android's media
// volume, times MixMusic's own, which render played: at its half, by
// Android's level of -6 dB, the samples are halved, and Mode tells it; as
// the volume buttons set it to its top, the samples are render's again.
func TestPhoneStreamDACMedia(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.media = mediaVolume{index: 5, max: 10, db: 20 * math.Log10(0.5), hasDB: true}
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(96000, 24), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		firstMode(t, &h)
		h.mu.Lock()
		if m := h.modes[0]; m.Media != 0.5 || !m.Exclusive {
			t.Errorf("told %+v first, want the driver at half the media volume", m)
		}
		h.mu.Unlock()
		stop := make(chan struct{})
		playBoth(f, d, stop)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs })
		d.mu.Lock()
		halved := d.sent[dataURBs].packets[0]
		d.mu.Unlock()
		for i, b := range []byte{0, 0, 0, 0x20, 0, 0, 0, 0x20, 0, 0, 0, 0xe0, 0, 0, 0, 0xe0, 0, 0, 0, 0x10} {
			if halved[i] != b {
				t.Fatalf("byte %d is %#x, want %#x: render's samples halved, % x", i, halved[i], b, halved[:20])
			}
		}
		d.setMedia(mediaVolume{index: 10, max: 10, db: 0, hasDB: true})
		// Android tells it: the stream needn't wait for its next check, a
		// second.
		for deadline := time.Now().Add(200 * time.Millisecond); ; time.Sleep(time.Millisecond) {
			if m, _ := h.last(); m.Media == 1 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the media volume's change not told at once")
			}
		}
		d.mu.Lock()
		from := len(d.sent)
		d.mu.Unlock()
		// The ring and the URBs in flight hold what was halved: what comes
		// after is render's.
		waitDAC(t, d, "URBs after the ring", func() bool { return len(d.sent) > from+40 })
		close(stop)
		d.mu.Lock()
		defer d.mu.Unlock()
		// Render's samples' top bytes are 0x40, 0xc0, 0x20 and 0; halved,
		// 0x20, 0xe0, 0x10 and 0.
		var tops []byte
		for i := 3; i < len(d.sent[len(d.sent)-1].packets[0]); i += 4 {
			tops = append(tops, d.sent[len(d.sent)-1].packets[0][i])
		}
		if !slices.Contains(tops, 0x40) || slices.Contains(tops, 0x10) {
			t.Errorf("samples' top bytes % x after the volume's top, want render's", tops)
		}
	})
}

// TestPhoneStreamDACMediaFresh reads Android's media volume again as a
// stream opens the driver, which Android may not have told while MixMusic
// was paused.
func TestPhoneStreamDACMediaFresh(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		host := dacPhone{f, d.holder()}
		var h heard
		s, err := openPhone(host, h.tinyOptions(96000, 24), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); m.Media != 1 {
			t.Fatalf("told %+v, want the media volume at its top", m)
		}
		stopBoth(f, d, s)
		// Set with no broadcast.
		d.mu.Lock()
		d.media = mediaVolume{index: 5, max: 10, db: 20 * math.Log10(0.5), hasDB: true}
		d.mu.Unlock()
		h = heard{}
		if s, err = openPhone(host, h.tinyOptions(96000, 24), errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		firstMode(t, &h)
		h.mu.Lock()
		defer h.mu.Unlock()
		if m := h.modes[0]; m.Media != 0.5 {
			t.Errorf("told %+v first, want the media volume at its half, as it is now", m)
		}
	})
}

// TestPhoneStreamDACMediaGlides glides a change of Android's media volume
// over a period, as the volume buttons set it from half to the top: the
// samples of a steady render never jump by more than the glide's step.
func TestPhoneStreamDACMediaGlides(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.media = mediaVolume{index: 5, max: 10, db: 20 * math.Log10(0.5), hasDB: true}
		var h heard
		o := h.tinyOptions(96000, 24)
		o.Render = func(out []float32, _ int) {
			h.mu.Lock()
			h.periods++
			h.mu.Unlock()
			for i := range out {
				out[i] = 0.5
			}
		}
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		stop := make(chan struct{})
		playBoth(f, d, stop)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+4 })
		d.setMedia(mediaVolume{index: 10, max: 10, db: 0, hasDB: true})
		waitMode(t, &h, "the media volume at its top", func(m Mode) bool { return m.Media == 1 })
		d.mu.Lock()
		from := len(d.sent)
		d.mu.Unlock()
		waitDAC(t, d, "URBs after the ring", func() bool { return len(d.sent) > from+40 })
		close(stop)
		d.mu.Lock()
		defer d.mu.Unlock()
		// 24 bits in the top of 4 bytes, each channel: 0.25 at half, 0.5 at
		// the top. A period of 960 frames glides 0.25 in steps of 0.00026.
		var last, most int32
		started, top := false, false
		for _, u := range d.sent {
			for _, p := range u.packets {
				for i := 0; i+4 <= len(p); i += 4 {
					v := int32(binary.LittleEndian.Uint32(p[i:])) >> 8
					if v == 0 {
						continue
					}
					if started {
						most = max(most, v-last, last-v)
					}
					started, last = true, v
					top = top || v == 1<<22
				}
			}
		}
		if !top || most > 1<<12 {
			t.Errorf("the samples reached the top %v, jumped by %d at most; want the top, by about 2,200 at most", top, most)
		}
	})
}

// TestPhoneStreamDACAsks plays through Android's mixer, and tells why,
// while Android asks the user to allow MixMusic to use the DAC, on a phone
// of Android 14 with no bit-perfect format for it; and to the DAC through
// the driver once the user did.
func TestPhoneStreamDACAsks(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		f.usb = []usbDevice{{id: "usb:Tiny DAC", name: "Tiny DAC", formats: dac.formats[4:]}}
		f.route = usbRoute{preferred: true, routed: true}
		d := k.newDAC(k.alt24, k.alt16)
		d.info.allowed, d.allowWait = false, make(chan struct{})
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(44100, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); !m.Equal(Mode{Rate: 44100, Channels: 2, Shared: ErrUSBAsking}) {
			t.Errorf("told %+v, want shared at 44100 Hz while Android asks", m)
		}
		f.mu.Lock()
		if f.device != "usb:Tiny DAC" || f.format.rate != 44100 {
			t.Errorf("plays on %q at %d Hz, want through Android's mixer to the DAC at 44100", f.device, f.format.rate)
		}
		f.mu.Unlock()
		stop := make(chan struct{})
		defer close(stop)
		playBoth(f, d, stop)
		close(d.allowWait)
		m := waitMode(t, &h, "the DAC to itself", func(m Mode) bool { return m.Exclusive })
		if want := (Mode{Exclusive: true, Bits: 16, Rate: 44100, Channels: 2, USB: k.version, Media: 1}); !m.Equal(want) {
			t.Errorf("told %+v once allowed, want %+v", m, want)
		}
		if asks, _, _ := d.counts(); !d.now().allowed || asks != 1 {
			t.Errorf("asked %d times, allowed %v; want once, allowed", asks, d.now().allowed)
		}
	})
}

// TestPhoneStreamDACRefused plays on the phone, and tells that the user
// didn't allow MixMusic to use the DAC, and asks no more, the next stream
// neither, until the DAC is plugged in again.
func TestPhoneStreamDACRefused(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt16)
		d.info.allowed, d.allow = false, errNotAllowed
		host := dacPhone{f, d.holder()}
		var h heard
		s, err := openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		playBoth(f, d, stop)
		m := waitMode(t, &h, "the refusal", func(m Mode) bool { return errors.Is(m.Shared, ErrUSBRefused) })
		close(stop)
		if m.Exclusive || m.Rate != 48000 {
			t.Errorf("told %+v, want shared at 48000 Hz", m)
		}
		stopBoth(f, d, s)
		h = heard{}
		if s, err = openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		asks, opens, _ := d.counts()
		if m := firstMode(t, &h); !errors.Is(m.Shared, ErrUSBRefused) || asks != 1 {
			t.Errorf("the next stream told %+v, asked %d times; want refused, asked once", m, asks)
		}
		stopBoth(f, d, s)
		if opens != 0 {
			t.Errorf("opened the DAC %d times, want never", opens)
		}
	})
}

// TestPhoneStreamDACUnplugged ends the stream, interrupted, which pauses
// the music, as the DAC it plays to through the driver is unplugged, and
// tells Moved so, and lets the DAC go: the music doesn't go on from the
// phone's speaker. Plugged in again, and allowed, the next stream plays to
// it through the driver.
func TestPhoneStreamDACUnplugged(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		host := dacPhone{f, d.holder()}
		var h heard
		failed := make(chan error, 1)
		o := h.tinyOptions(96000, 24)
		o.Failed = func(err error) { failed <- err }
		s, err := openPhone(host, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		playBoth(f, d, stop)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) >= 4 })
		d.unplug()
		select {
		case err := <-failed:
			if !errors.Is(err, ErrInterrupted) || !errors.Is(err, errDeviceGone) {
				t.Errorf("failed with %v, want interrupted, as the DAC is gone", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the stream played on")
		}
		close(stop)
		s.Stop()
		h.mu.Lock()
		if fmt.Sprint(h.moves) != "[false true]" {
			t.Errorf("Moved told %v, want [false true]", h.moves)
		}
		h.mu.Unlock()
		f.mu.Lock()
		if f.opens != 0 {
			t.Errorf("opened the phone %d times, want never", f.opens)
		}
		f.mu.Unlock()
		if _, _, closes := d.counts(); closes != 1 {
			t.Errorf("closed the DAC %d times, want once", closes)
		}

		d.plugIn("/dev/bus/usb/001/007", true)
		h = heard{}
		if s, err = openPhone(host, h.tinyOptions(96000, 24), errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); !m.Exclusive || m.USB != k.version {
			t.Errorf("told %+v plugged in again, want the DAC through the driver", m)
		}
	})
}

// TestPhoneStreamDACRetries lets a DAC whose URBs never come back go at
// once, plays through Android, and tries it again after a while, three
// times, the last with URBs of 1 ms; then plays through Android, and tells
// why, until the DAC is plugged in again.
func TestPhoneStreamDACRetries(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(was time.Duration, waits []time.Duration) { stallTime, retryWaits = was, waits }(stallTime, retryWaits)
		stallTime, retryWaits = 20*time.Millisecond, []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
		f := newFakePhone()
		d := k.newDAC(k.alt16)
		var h heard
		o := h.tinyOptions(48000, 16)
		o.Failed = func(err error) { t.Errorf("the stream failed: %v", err) }
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		go playOn(f, stop)
		// The DAC never plays: each try stalls.
		waitDAC(t, d, "the first let go", func() bool { return d.closes == 1 })
		m := waitMode(t, &h, "the driver given up", func(m Mode) bool {
			var r *dacRetry
			return !m.Exclusive && m.Shared != nil && !errors.As(m.Shared, &r) && m.Rate == 48000
		})
		if !strings.Contains(m.Shared.Error(), "took no samples") {
			t.Errorf("told %v, want why the driver stopped", m.Shared)
		}
		close(stop)
		defer stopBoth(f, d, s)
		d.mu.Lock()
		defer d.mu.Unlock()
		var data []usbfs.Config
		for _, b := range d.buses {
			if b.cfg.URBs > 1 {
				data = append(data, b.cfg)
			}
		}
		if d.opens != 4 || d.closes != 4 || len(data) != 4 || data[2].Packets != 4*k.per || data[3].Packets != k.per {
			t.Errorf("opened %d times, closed %d, URBs %+v; want 4 tries, each let go, the last of 1 ms", d.opens, d.closes, data)
		}
	})
}

// TestPhoneStreamDACProven forgets a DAC's failures once a stream played
// to it well for provenTime: its next failure waits the first of
// retryWaits again, and its next try has URBs of full size, though a
// stream on it never stopped in between, as with gapless tracks.
func TestPhoneStreamDACProven(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(stall, proven time.Duration, waits []time.Duration) {
			stallTime, provenTime, retryWaits = stall, proven, waits
		}(stallTime, provenTime, retryWaits)
		// A stall of 250 ms: a second try that a loaded scheduler starts late
		// still takes samples before it counts as stalled, which would leave
		// the third try an hour away.
		stallTime, provenTime = 250*time.Millisecond, 50*time.Millisecond
		retryWaits = []time.Duration{20 * time.Millisecond, time.Hour, time.Hour}
		f := newFakePhone()
		d := k.newDAC(k.alt16)
		host := dacPhone{f, d.holder()}
		var h heard
		s, err := openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		phone := make(chan struct{})
		go playOn(f, phone)
		defer close(phone)
		// The DAC plays nothing: the first stream stalls, and the driver tries
		// it again, which then plays.
		waitDAC(t, d, "the first failure", func() bool { return d.closes == 1 })
		playing := make(chan struct{})
		go d.playing(playing, nil)
		waitDAC(t, d, "the second try", func() bool { return d.opens == 2 })
		waitUntil(t, "the failure forgotten", func() bool {
			host.dacs.mu.Lock()
			defer host.dacs.mu.Unlock()
			return len(host.dacs.tries) == 0
		})
		// It stalls again: a first failure, tried again soon, at full size.
		close(playing)
		var data []usbfs.Config
		waitDAC(t, d, "the third try's URBs", func() bool {
			data = data[:0]
			for _, b := range d.buses {
				if b.cfg.URBs > 1 {
					data = append(data, b.cfg)
				}
			}
			return len(data) == 3
		})
		if data[2].Packets != 4*k.per {
			t.Errorf("the third try's URBs %+v, want 4 ms each", data[2])
		}
	})
}

// TestPhoneStreamDACRetrySoon tries a DAC again after the first of
// retryWaits where it failed to open as the stream opened, not at the
// stream's next check, a second later.
func TestPhoneStreamDACRetrySoon(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		defer func(waits []time.Duration) { retryWaits = waits }(retryWaits)
		retryWaits = []time.Duration{50 * time.Millisecond, time.Hour, time.Hour}
		f := newFakePhone()
		d := k.newDAC(k.alt16)
		d.openFails = 1
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(48000, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		stop := make(chan struct{})
		playBoth(f, d, stop)
		defer close(stop)
		start := time.Now()
		m := waitMode(t, &h, "the DAC tried again", func(m Mode) bool { return m.Exclusive })
		if took := time.Since(start); took >= checkInterval || m.USB != k.version {
			t.Errorf("told %+v after %v, want the driver before the stream's next check", m, took)
		}
	})
}

// TestPhoneStreamBitPerfectWins plays to a DAC that Android has a
// bit-perfect format for through Android (#1198), not the driver, which
// opens nothing and asks nothing.
func TestPhoneStreamBitPerfectWins(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		f := newFakePhone()
		f.usb = []usbDevice{{id: "usb:Tiny DAC", name: "Tiny DAC", formats: dac.formats}}
		f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
		d := k.newDAC(k.alt24)
		d.info.allowed = false
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(96000, 24), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		want := Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, DeviceVolume: true}
		if m := firstMode(t, &h); !m.Equal(want) {
			t.Errorf("told %+v, want %+v", m, want)
		}
		if asks, opens, _ := d.counts(); opens != 0 || asks != 0 {
			t.Errorf("the driver opened the DAC %d times, asked %d; want neither", opens, asks)
		}
	})
}

// TestPhoneStreamSavedID finds a DAC by the ID a choice made on Android
// 14 saved, "usb:" and Android's name, its sound card's, where the driver
// lists it by its product name: Android's bit-perfect path plays it, and
// it's there. Where Android has no bit-perfect format, the driver plays
// to it, and it's still there as Android lists it no more, as the driver
// holds it.
func TestPhoneStreamSavedID(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		saved := "usb:USB-Audio - Tiny DAC"
		card := usbDevice{id: saved, name: "USB-Audio - Tiny DAC", formats: dac.formats}
		f := newFakePhone()
		f.usb = []usbDevice{card}
		f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
		d := k.newDAC(k.alt24)
		host := dacPhone{f, d.holder()}
		var h heard
		o := h.tinyOptions(96000, 24)
		o.Device = saved
		s, err := openPhone(host, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); !m.Exclusive || !m.DeviceVolume || m.USB != 0 {
			t.Errorf("told %+v, want Android's bit-perfect path", m)
		}
		stopBoth(f, d, s)

		card.formats = dac.formats[4:]
		f.mu.Lock()
		f.usb = []usbDevice{card}
		f.mu.Unlock()
		h = heard{}
		if s, err = openPhone(host, o, errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); !m.Exclusive || m.USB != k.version {
			t.Errorf("told %+v, want the driver", m)
		}
		// Android lists it no more, as the driver holds it.
		f.mu.Lock()
		f.usb = nil
		f.mu.Unlock()
		stop := make(chan struct{})
		playBoth(f, d, stop)
		f.checked(t)
		close(stop)
		h.mu.Lock()
		defer h.mu.Unlock()
		if fmt.Sprint(h.moves) != "[false]" || len(h.modes) != 1 {
			t.Errorf("Moved told %v, modes %v; want the DAC there all along", h.moves, h.modes)
		}
	})
}

// TestPhoneStreamDriverID finds a DAC chosen by the driver's ID, as on
// Android 13, where Android 14 lists it by its sound card's name: there,
// Android's bit-perfect path plays it.
func TestPhoneStreamDriverID(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		f := newFakePhone()
		f.usb = []usbDevice{{id: "usb:USB-Audio - Tiny DAC", name: "USB-Audio - Tiny DAC", formats: dac.formats}}
		f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
		d := k.newDAC(k.alt24)
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(96000, 24), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); !m.Exclusive || !m.DeviceVolume || m.USB != 0 {
			t.Errorf("told %+v, want Android's bit-perfect path", m)
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if fmt.Sprint(h.moves) != "[false]" {
			t.Errorf("Moved told %v, want [false]", h.moves)
		}
	})
}

// TestPhoneStreamDACSettles waits, on Android 14, for Android to list a
// DAC just plugged in, which its USB host lists first: where Android then
// has a bit-perfect format for it, its path plays it, and the driver asks
// nothing. Before Android 14, the driver asks at once.
func TestPhoneStreamDACSettles(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		for _, c := range []struct {
			level int
			asks  int
		}{{34, 0}, {33, 1}} {
			t.Run(fmt.Sprint(c.level), func(t *testing.T) {
				f := newFakePhone()
				f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
				d := k.newDAC(k.alt24)
				d.info.allowed, d.allowWait, d.level = false, make(chan struct{}), c.level
				var h heard
				s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(96000, 24), errPhoneInterrupted)
				if err != nil {
					t.Fatal(err)
				}
				defer stopBoth(f, d, s)
				if m := firstMode(t, &h); c.level >= 34 && m.Shared != nil {
					t.Errorf("told %v as Android may list it in a moment, want no reason yet", m.Shared)
				}
				// Android lists it a moment after its USB host.
				f.mu.Lock()
				f.usb = []usbDevice{{id: "usb:Tiny DAC", name: "Tiny DAC", formats: dac.formats}}
				f.mu.Unlock()
				if c.level >= 34 {
					stop := make(chan struct{})
					go playOn(f, stop)
					m := waitMode(t, &h, "Android's path", func(m Mode) bool { return m.Exclusive })
					close(stop)
					if !m.DeviceVolume || m.USB != 0 {
						t.Errorf("told %+v, want Android's bit-perfect path", m)
					}
				}
				waitUntil(t, "the questions", func() bool { asks, _, _ := d.counts(); return asks == c.asks })
			})
		}
	})
}

// TestPhoneStreamReplugSettles waits for Android 14 to list a DAC it
// plays bit-perfect again as it's plugged in again, as at first: its USB
// host lists it first, and the driver asks the user nothing, and tells no
// reason meanwhile, though it knows the ID Android listed it by.
func TestPhoneStreamReplugSettles(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		saved := "usb:USB-Audio - Tiny DAC"
		f := newFakePhone()
		f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
		f.usb = []usbDevice{{id: saved, name: "USB-Audio - Tiny DAC", formats: dac.formats}}
		d := k.newDAC(k.alt24)
		d.info.allowed, d.allowWait, d.level = false, make(chan struct{}), 34
		host := dacPhone{f, d.holder()}
		var h heard
		o := h.tinyOptions(96000, 24)
		o.Device = saved
		s, err := openPhone(host, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); !m.Exclusive || !m.DeviceVolume {
			t.Fatalf("first plug-in: %+v, want Android's bit-perfect path", m)
		}
		stopBoth(f, d, s)

		d.unplug()
		f.mu.Lock()
		f.usb = nil
		f.mu.Unlock()
		host.dacs.list()
		d.plugIn("/dev/bus/usb/001/009", false)

		h = heard{}
		s, err = openPhone(host, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		m := firstMode(t, &h)
		if asks, _, _ := d.counts(); m.Shared != nil || asks != 0 {
			t.Errorf("plugged in again: told %v, asked %d times; want no reason yet and no question, as Android may list it in a moment", m.Shared, asks)
		}
	})
}

// TestPhoneStreamHeldNoSettle plays the next stream through the driver at
// once, as a track of another rate, within 2 seconds of the DAC plugged
// in: Android 14 lists no DAC the driver holds, which isn't one to wait
// for.
func TestPhoneStreamHeldNoSettle(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		f.usb = []usbDevice{{id: "usb:Tiny DAC", name: "Tiny DAC", formats: dac.formats[4:]}}
		f.route = usbRoute{preferred: true, routed: true}
		d := k.newDAC(k.alt24, k.alt16)
		d.level = 34
		host := dacPhone{f, d.holder()}
		var h heard
		s, err := openPhone(host, h.tinyOptions(44100, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); !m.Exclusive || m.USB != k.version {
			t.Fatalf("told %+v, want the driver", m)
		}
		// Android lists it no more, as the driver holds it.
		f.mu.Lock()
		f.usb = nil
		f.mu.Unlock()
		stopBoth(f, d, s)
		h = heard{}
		if s, err = openPhone(host, h.tinyOptions(96000, 24), errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); !m.Exclusive || m.USB != k.version || m.Rate != 96000 {
			t.Errorf("the next stream told %+v, want the driver at once", m)
		}
	})
}

// TestPhoneStreamAskingThenAndroid plays through Android's bit-perfect
// path once Android lists the DAC with a bit-perfect format, while it
// asks the user to allow MixMusic's driver to use it, and the stream
// waits for the answer.
func TestPhoneStreamAskingThenAndroid(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		f.route = usbRoute{preferred: true, bitPerfect: true, routed: true}
		d := k.newDAC(k.alt24)
		d.info.allowed, d.allowWait, d.level = false, make(chan struct{}), 33
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(96000, 24), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); m.Shared != ErrUSBAsking {
			t.Fatalf("told %+v first, want Android asking", m)
		}
		f.mu.Lock()
		f.usb = []usbDevice{{id: "usb:Tiny DAC", name: "Tiny DAC", formats: dac.formats}}
		f.mu.Unlock()
		stop := make(chan struct{})
		go playOn(f, stop)
		defer close(stop)
		if m := waitMode(t, &h, "Android's path", func(m Mode) bool { return m.Exclusive }); !m.DeviceVolume || m.USB != 0 {
			t.Errorf("told %+v, want Android's bit-perfect path", m)
		}
	})
}

// TestPhoneStreamDACFails plays on the phone where the driver can't play
// to the DAC, as for a clock, or on Class 1 an alt setting, that takes none
// of the rates, tells why, lets the DAC go at once, and tries no more.
func TestPhoneStreamDACFails(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		only8k := k.alt16
		only8k.rates = []uint32{8000}
		d := k.newDAC(only8k)
		d.ranges = ratesOf(8000)
		var h heard
		s, err := openPhone(dacPhone{f, d.holder()}, h.tinyOptions(44100, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); m.Exclusive || !errors.Is(m.Shared, ErrExclusiveFormat) || m.Rate != 44100 {
			t.Errorf("told %+v, want shared at 44100 Hz, as no format", m)
		}
		stop := make(chan struct{})
		playBoth(f, d, stop)
		f.checked(t)
		close(stop)
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.closes != 1 || d.opens != 1 {
			t.Errorf("opened the DAC %d times, closed %d; want once each", d.opens, d.closes)
		}
	})
}

// TestPhoneStreamLetsDACGo has the driver let the DAC it holds go at once
// as a stream that asks for something else opens: here one with exclusive
// mode off.
func TestPhoneStreamLetsDACGo(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt16)
		host := dacPhone{f, d.holder()}
		var h heard
		s, err := openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		stopBoth(f, d, s)
		if _, _, closes := d.counts(); closes != 0 {
			t.Fatalf("closed the DAC %d times as the stream stopped, want it held", closes)
		}
		o := h.tinyOptions(48000, 16)
		o.Exclusive = false
		if s, err = openPhone(host, o, errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if _, _, closes := d.counts(); closes != 1 {
			t.Errorf("closed the DAC %d times, want once, as the shared stream opened", closes)
		}
	})
}

// TestPhoneStreamDACImplicit plays through Android, and tells why, to a DAC
// that tells its rate by implicit feedback, which the driver doesn't read
// yet: of Class 2, by its capture interface's endpoint of that usage; of
// Class 1, by an IN endpoint of its alt setting. The driver lets the DAC
// go at once, and tries no more; plugged in again, Android doesn't ask for
// it again, and the driver doesn't claim it, until Exclusive mode is turned
// off and on.
func TestPhoneStreamDACImplicit(t *testing.T) {
	fastClock(t)
	async := alt16
	async.async, async.noFeedback = true, true
	recording := v1alt16
	recording.async, recording.noFeedback, recording.recording = true, true, true
	for _, c := range []struct {
		name string
		desc []byte
	}{
		{"Class 2", dacWithCapture(0x0200, 0x25, async)},
		{"Class 1", v1Descriptors(0x0110, recording)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakePhone()
			d := newFakeDAC(c.desc)
			d.info.allowed = false
			host := dacPhone{f, d.holder()}
			var h heard
			s, err := openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted)
			if err != nil {
				t.Fatal(err)
			}
			stop := make(chan struct{})
			playBoth(f, d, stop)
			m := waitMode(t, &h, "the driver's reason", func(m Mode) bool { return errors.Is(m.Shared, ErrUSBImplicit) })
			if m.Exclusive || m.Rate != 48000 {
				t.Errorf("told %+v, want shared at 48000 Hz, as the DAC tells its rate by implicit feedback", m)
			}
			f.checked(t)
			close(stop)
			stopBoth(f, d, s)
			if asks, opens, closes := d.counts(); asks != 1 || opens != 1 || closes != 1 {
				t.Errorf("asked %d times, opened the DAC %d, closed %d; want once each", asks, opens, closes)
			}

			d.unplug()
			host.dacs.list()
			d.plugIn("/dev/bus/usb/001/005", false)
			h = heard{}
			if s, err = openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted); err != nil {
				t.Fatal(err)
			}
			if m := firstMode(t, &h); !errors.Is(m.Shared, ErrUSBImplicit) {
				t.Errorf("plugged in again: told %+v, want the same reason", m)
			}
			stop = make(chan struct{})
			playBoth(f, d, stop)
			f.checked(t)
			close(stop)
			stopBoth(f, d, s)
			if asks, opens, _ := d.counts(); asks != 1 || opens != 1 {
				t.Errorf("plugged in again: asked %d times, opened %d; want once each, as before", asks, opens)
			}

			// Exclusive mode turned off, then on: the driver tries it again,
			// as Android asks for it again.
			o := h.tinyOptions(48000, 16)
			o.Exclusive = false
			if s, err = openPhone(host, o, errPhoneInterrupted); err != nil {
				t.Fatal(err)
			}
			stopBoth(f, d, s)
			h = heard{}
			if s, err = openPhone(host, h.tinyOptions(48000, 16), errPhoneInterrupted); err != nil {
				t.Fatal(err)
			}
			defer stopBoth(f, d, s)
			waitDAC(t, d, "the question again", func() bool { return d.asks == 2 })
		})
	}
}

// TestPhoneStreamDACQuit has a stream that plays to a DAC through the
// driver, music paused, stop as MixMusic is swiped away, which lets the
// DAC go to Android before the process ends; its Stop after waits for
// nothing more, and it fails nothing.
func TestPhoneStreamDACQuit(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastClock(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		var h heard
		o := h.tinyOptions(96000, 24)
		failed := make(chan error, 1)
		o.Failed = func(err error) { failed <- err }
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		if m := firstMode(t, &h); !m.Exclusive || m.USB == 0 {
			t.Fatalf("plays %+v, want the driver's", m)
		}
		if !d.goIdle(false, true) {
			t.Error("idle didn't wait for the DAC to be let go")
		}
		if _, _, closes := d.counts(); closes != 1 || !allBound(d.driversNow()) {
			t.Errorf("quit: closed %d times, drivers %v; want once, Android's", closes, d.driversNow())
		}
		select {
		case err := <-failed:
			t.Errorf("the stream failed: %v", err)
		default:
		}
	})
}
