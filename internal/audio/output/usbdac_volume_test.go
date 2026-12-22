package output

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// fakeUnit is the volume of its own a fake DAC has, in its feature unit
// 2, for the channels its descriptors give a volume: on Class 2 the master
// channel, or both of its two (twoChannels), and on Class 1 both.
type fakeUnit struct {
	// levels are the levels of the channels 0 to 2, in 1/256 dB, and
	// muted the mute of the master channel.
	levels []int
	muted  bool
	// min, max and res are its range, 1/256 dB each.
	min, max, res int

	// noRange refuses to tell its range; stuck has it take levels and stay
	// as it was; lag is how many times it tells the level before a change
	// of it first. fails tells, where set, whether it refuses level, set
	// as the nth, from 0; gate, where set, is what each level set waits
	// for, outside the DAC's lock.
	noRange, stuck bool
	lag            int
	fails          func(n, level int) bool
	gate           chan struct{}

	// sets are the levels set, in turn, and atClose the levels as the DAC
	// was let go.
	sets    []levelSet
	atClose []int
	old     []int
	lags    int
	// loudest is the loudest sample the DAC played, at the level it was at
	// then, of full scale, since a test set it to 0.
	loudest float64
}

// levelSet is a level set, of a channel, refused or not, once so many URBs
// of samples were submitted.
type levelSet struct {
	channel, level, sent int
	refused              bool
}

// newVolume returns a volume at db, of a range from least to most dB in
// steps of step.
func newVolume(db, least, most, step float64) *fakeUnit {
	l := int(db * 256)
	return &fakeUnit{levels: []int{l, l, l}, min: int(least * 256), max: int(most * 256), res: int(step * 256)}
}

// control answers the request, as a feature unit does. Under d.mu.
func (v *fakeUnit) control(d *fakeDAC, requestType, request uint8, value uint16, data []byte) (int, error) {
	stall := usbfs.EPIPE
	selector, ch := value>>8, int(value&0xff)
	if ch > 2 {
		return 0, stall
	}
	in := requestType == 0xA1
	word := func(l int) (int, error) {
		return copy(data, binary.LittleEndian.AppendUint16(nil, uint16(int16(l)))), nil
	}
	switch {
	case selector == 1 && in:
		if v.muted {
			return copy(data, []byte{1}), nil
		}
		return copy(data, []byte{0}), nil
	case selector != 2:
		return 0, stall
	case in && (request == 0x01 || request == 0x81):
		if v.lags > 0 {
			v.lags--
			return word(v.old[ch])
		}
		return word(v.levels[ch])
	case in && v.noRange:
		return 0, stall
	case in && request == 0x82:
		return word(v.min)
	case in && request == 0x83:
		return word(v.max)
	case in && request == 0x84:
		return word(v.res)
	case in && request == 0x02:
		b := []byte{1, 0}
		for _, l := range []int{v.min, v.max, v.res} {
			b = binary.LittleEndian.AppendUint16(b, uint16(int16(l)))
		}
		return copy(data, b), nil
	case requestType == 0x21 && request == 0x01 && len(data) == 2:
		if g := v.gate; g != nil {
			d.mu.Unlock()
			<-g
			d.mu.Lock()
		}
		l := int(int16(binary.LittleEndian.Uint16(data)))
		s := levelSet{channel: ch, level: l, sent: len(d.sent), refused: v.fails != nil && v.fails(len(v.sets), l)}
		v.sets = append(v.sets, s)
		if s.refused {
			return 0, stall
		}
		if !v.stuck {
			v.old, v.lags = slices.Clone(v.levels), v.lag
			v.levels[ch] = min(max(l, v.min), v.max)
		}
		return 2, nil
	}
	return 0, stall
}

// hear keeps how loud the loudest sample of t plays, of 24 bits in 4 bytes,
// at the level of the channel ch. Under the DAC's lock.
func (v *fakeUnit) hear(t *usbfs.Transfer, ch int) {
	at := math.Pow(10, float64(v.levels[ch])/256/20)
	n := 0
	for _, p := range t.Packets {
		n += p.Length
	}
	for i := 0; i+4 <= n; i += 4 {
		s := math.Abs(float64(int32(binary.LittleEndian.Uint32(t.Data[i:])))) / (1 << 31)
		v.loudest = max(v.loudest, s*at)
	}
}

// twoChannels gives the DAC of Class 2 of desc a volume on each of its two
// channels, in the place of its master channel's.
func twoChannels(desc []byte) []byte {
	return bytes.Replace(desc, []byte{18, 0x24, 0x06, 0x02, 0x01, 0x0F, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		[]byte{18, 0x24, 0x06, 0x02, 0x01, 0x03, 0, 0, 0, 0x0C, 0, 0, 0, 0x0C, 0, 0, 0, 0}, 1)
}

// volumeAt returns the level the DAC is at, in dB, of the channel its volume
// is on, and what the driver set so far.
func (d *fakeDAC) volumeAt() (db float64, sets []levelSet) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return float64(d.volume.levels[d.volumeChannel()]) / 256, slices.Clone(d.volume.sets)
}

func (d *fakeDAC) volumeChannel() int {
	if d.info.version == 1 {
		return 1
	}
	return 0
}

// fastVolume has the driver wait less, for the test.
func fastVolume(t *testing.T) {
	t.Helper()
	fastClock(t)
	settle, grace := levelSettle, dacGrace
	levelSettle, dacGrace = time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { levelSettle, dacGrace = settle, grace })
}

// atHalf is Android's media volume at half its gain.
var atHalf = mediaVolume{index: 5, max: 10, db: 20 * math.Log10(0.5), hasDB: true}

var atTop = mediaVolume{index: 10, max: 10, hasDB: true}

// near reports whether a and b, in dB, are within a step of 0.5 dB.
func near(a, b float64) bool { return math.Abs(a-b) <= 0.5 }

// waitLevel waits until the DAC is at db, within a step.
func waitLevel(t *testing.T, d *fakeDAC, db float64) {
	t.Helper()
	waitDAC(t, d, "the DAC's level", func() bool { return near(float64(d.volume.levels[d.volumeChannel()])/256, db) })
}

// steady returns o with a render of steady samples at half of full scale.
func steady(h *heard, o Options) Options {
	o.Render = func(out []float32, _ int) {
		h.mu.Lock()
		h.periods++
		h.mu.Unlock()
		for i := range out {
			out[i] = 0.5
		}
	}
	return o
}

// halfScale is a sample of steady's as the DAC of 24 bits in 4 bytes gets
// it, turned down by nothing.
const halfScale = 1 << 30

// samplesOf returns the samples of the URBs submitted from from on, each
// once, but for silence.
func (d *fakeDAC) samplesOf(from int) []int32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []int32
	for _, u := range d.sent[from:] {
		for _, p := range u.packets {
			for i := 0; i+4 <= len(p); i += 4 {
				if v := int32(binary.LittleEndian.Uint32(p[i:])); v != 0 && !slices.Contains(out, v) {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

// TestDACUnitLevels turns a volume down from every level it may be found
// at, by every gain: never above the level it was found at, nor above 0 dB,
// at that level at full volume, and, with the samples' rest, no louder than
// asked but by the rounding the driver allows.
func TestDACUnitLevels(t *testing.T) {
	step := func(least, most, res int) usbaudio.LevelRange {
		return usbaudio.LevelRange{{Min: usbaudio.Level(least), Max: usbaudio.Level(most), Res: res}}
	}
	for name, r := range map[string]usbaudio.LevelRange{
		"fine":           step(-127*256, 0, 1),
		"half dB":        step(-60*256, 0, 128),
		"above 0 dB":     step(-128*256, 8*256, 136),
		"coarse":         step(-48*256, 0, 3*256),
		"short":          step(-20*256, 0, 256),
		"off the grid":   step(-51*256+77, 100, 192),
		"of two subsets": {{Min: -80 * 256, Max: -40 * 256, Res: 512}, {Min: -40 * 256, Max: 0, Res: 256}},
	} {
		for _, found := range [][]usbaudio.Level{{0}, {-5 * 256}, {-5*256 + 13, -11 * 256}, {8 * 256}, {-70 * 256}, {-1}} {
			u := &dacUnit{r: r, found: found}
			for g := 1.0; g > 1e-5; g *= 0.97 {
				db := min(20*math.Log10(g), 0)
				out := u.levels(db)
				u.now = out
				rest := 20 * math.Log10(u.rest(db))
				for i, l := range out {
					top := float64(min(found[i], 0)) / 256
					if l > found[i] || l > 0 {
						t.Fatalf("%s: found at %.2f dB, turned down by %.2f: at %.2f dB, louder than it was, or than 0", name, found[i].DB(), db, l.DB())
					}
					if g == 1 && found[i] <= 0 && l != found[i] {
						t.Fatalf("%s: at full volume, at %.2f dB, not %.2f as found", name, l.DB(), found[i].DB())
					}
					if got := l.DB() + rest; got > top+db+tooLoud.DB()+1e-9 {
						t.Fatalf("%s: found at %.2f dB, turned down by %.2f: plays at %.2f dB, louder than asked", name, found[i].DB(), db, got)
					}
				}
			}
		}
	}
}

// TestPhoneStreamOwnVolume plays both volumes on a DAC that has one of its
// own: the samples reach it as they are at every volume, it's at the level
// for it before the first of them, and never above the one it was found
// at, which it has again as the driver lets it go.
func TestPhoneStreamOwnVolume(t *testing.T) {
	kinds := append([]dacKind{}, dacKinds...)
	both := dacKinds[0]
	both.name = "Class 2, two channels"
	both.descriptors = func(alts ...altSpec) []byte { return twoChannels(dacDescriptors(0x0200, alts...)) }
	kinds = append(kinds, both)
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			fastVolume(t)
			f := newFakePhone()
			d := k.newDAC(k.alt24)
			d.volume = newVolume(-6, -60, 6, 0.5)
			d.volume.levels[2] = -10 * 256 // a balance, where the channels have their own
			found := slices.Clone(d.volume.levels)
			d.media = atHalf
			ch := d.volumeChannel()
			if k.name == both.name {
				ch = 1
			}
			var h heard
			o := steady(&h, h.tinyOptions(96000, 24))
			o.Volume = 0.5
			s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
			if err != nil {
				t.Fatal(err)
			}
			m := firstMode(t, &h)
			if !m.Exclusive || !m.DeviceVolume || m.SamplesDown || m.Media != 0.5 {
				t.Errorf("told %+v, want the volume on the DAC", m)
			}
			stop := make(chan struct{})
			playBoth(f, d, stop)
			waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+10 })
			at := func() float64 {
				d.mu.Lock()
				defer d.mu.Unlock()
				return float64(d.volume.levels[ch]) / 256
			}
			if db := at(); !near(db, -6-12.04) {
				t.Errorf("at %.2f dB, want 12 below the -6 it was found at", db)
			}
			d.mu.Lock()
			for _, x := range d.volume.sets {
				if x.sent > 0 {
					t.Errorf("a level set after %d URBs of samples: %+v", x.sent, x)
				}
			}
			d.mu.Unlock()
			// Both volumes move it as it plays.
			s.SetDeviceVolume(1)
			waitDAC(t, d, "MixMusic's volume", func() bool { return near(float64(d.volume.levels[ch])/256, -6-6.02) })
			d.setMedia(atTop)
			waitDAC(t, d, "the media volume", func() bool { return d.volume.levels[ch] == found[ch] })
			s.SetDeviceVolume(0.1)
			waitDAC(t, d, "MixMusic's volume", func() bool { return near(float64(d.volume.levels[ch])/256, -26) })
			if ch == 1 {
				d.mu.Lock()
				if db := float64(d.volume.levels[2]) / 256; !near(db, -30) {
					t.Errorf("the other channel at %.2f dB, want 20 below the -10 it was found at", db)
				}
				d.mu.Unlock()
			}
			d.mu.Lock()
			from := len(d.sent)
			d.mu.Unlock()
			waitDAC(t, d, "more URBs", func() bool { return len(d.sent) > from+40 })
			if got := d.samplesOf(0); !slices.Equal(got, []int32{halfScale}) {
				t.Errorf("samples %x, want render's alone at each volume", got)
			}
			close(stop)
			stopBoth(f, d, s)
			waitDAC(t, d, "the DAC let go", func() bool { return d.closes == 1 })
			d.mu.Lock()
			defer d.mu.Unlock()
			if !slices.Equal(d.volume.atClose, found) {
				t.Errorf("let go at %v, want %v as found", d.volume.atClose, found)
			}
			for _, x := range d.volume.sets {
				if x.level > found[x.channel] {
					t.Errorf("set %+v, louder than found, %d", x, found[x.channel])
				}
			}
			if _, ok := d.records.record(d.info.id); ok {
				t.Error("the record stayed once the DAC was given back")
			}
		})
	}
}

// TestPhoneStreamOwnVolumeUnused plays the volume in the samples, and leaves
// the DAC's level as it was, where its own volume doesn't work, or was
// muted.
func TestPhoneStreamOwnVolumeUnused(t *testing.T) {
	for name, change := range map[string]func(*fakeUnit){
		"no range":      func(v *fakeUnit) { v.noRange = true },
		"stuck":         func(v *fakeUnit) { v.stuck = true },
		"muted":         func(v *fakeUnit) { v.muted = true },
		"at silence":    func(v *fakeUnit) { v.levels = []int{-0x8000, -0x8000, -0x8000}; v.min = -0x8000 },
		"only above":    func(v *fakeUnit) { v.min = 0 },
		"refuses a set": func(v *fakeUnit) { v.fails = func(int, int) bool { return true } },
		"fails at first": func(v *fakeUnit) {
			// What trying it sets works, then neither the first level nor
			// its second try.
			n := -1
			v.fails = func(i, _ int) bool {
				if n < 0 && v.sets != nil && len(v.sets) >= 2 && v.sets[len(v.sets)-1].level == v.levels[1] {
					n = i
				}
				return n >= 0 && i < n+2
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				f := newFakePhone()
				d := k.newDAC(k.alt24)
				d.volume = newVolume(-6, -60, 0, 0.5)
				change(d.volume)
				found := slices.Clone(d.volume.levels)
				d.media = atHalf
				var h heard
				o := steady(&h, h.tinyOptions(96000, 24))
				o.Volume = 1
				s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
				if err != nil {
					t.Fatal(err)
				}
				defer stopBoth(f, d, s)
				if m := firstMode(t, &h); !m.Exclusive || m.DeviceVolume || m.SamplesDown {
					t.Errorf("told %+v, want the driver, the volume in the samples", m)
				}
				stop := make(chan struct{})
				playBoth(f, d, stop)
				waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+10 })
				close(stop)
				if got := d.samplesOf(0); !slices.Equal(got, []int32{halfScale / 2}) {
					t.Errorf("samples %x, want render's halved", got)
				}
				d.mu.Lock()
				defer d.mu.Unlock()
				if !slices.Equal(d.volume.levels, found) {
					t.Errorf("the DAC at %v, want %v as found", d.volume.levels, found)
				}
			})
		})
	}
}

// TestPhoneStreamOwnVolumeFails turns the samples down in the place of a
// DAC's volume that fails as it plays, and gives the DAC its level back
// once the louder samples written before have played: at no time does it
// play louder than it did. The next stream leaves the volume alone.
func TestPhoneStreamOwnVolumeFails(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		d.media = atTop
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 0.1
		holder := d.holder()
		s, err := openPhone(dacPhone{f, holder}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); !m.DeviceVolume || m.SamplesDown {
			t.Fatalf("told %+v, want the volume on the DAC", m)
		}
		stop := make(chan struct{})
		playBoth(f, d, stop)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+40 })
		d.mu.Lock()
		d.volume.fails = func(_, level int) bool { return level != 0 }
		d.volume.loudest = 0
		d.mu.Unlock()
		s.SetDeviceVolume(0.05)
		m := waitMode(t, &h, "the samples turned down", func(m Mode) bool { return m.SamplesDown })
		if !m.DeviceVolume || !m.Exclusive {
			t.Errorf("told %+v, want the engine's volume to stay the output's", m)
		}
		waitLevel(t, d, 0)
		d.mu.Lock()
		from := len(d.sent)
		d.mu.Unlock()
		waitDAC(t, d, "URBs after the ring", func() bool { return len(d.sent) > from+60 })
		d.mu.Lock()
		if got, most := d.volume.loudest, 0.5*0.1*1.01; got > most {
			t.Errorf("played at %.4f of full scale at most, want %.4f, as before the volume moved", got, most)
		}
		d.mu.Unlock()
		// The volume moves on, in the samples.
		s.SetDeviceVolume(0.5)
		waitDAC(t, d, "the volume in the samples", func() bool {
			p := d.sent[len(d.sent)-1].packets
			b := p[len(p)-1]
			return len(b) >= 4 && int32(binary.LittleEndian.Uint32(b[len(b)-4:])) == halfScale/2
		})
		close(stop)
		stopBoth(f, d, s)

		h = heard{}
		_, sets := d.volumeAt()
		o = steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 0.1
		if s, err = openPhone(dacPhone{f, holder}, o, errPhoneInterrupted); err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); m.DeviceVolume {
			t.Errorf("told %+v, want the volume in the samples until the DAC is plugged in again", m)
		}
		if _, now := d.volumeAt(); len(now) != len(sets) {
			t.Errorf("set %+v on a volume that failed", now[len(sets):])
		}
	})
}

// TestPhoneStreamOwnVolumeQuiet turns the samples down by what a DAC's
// volume doesn't, at its quietest, and to nothing at none, and tells it;
// up again, the DAC is down before the samples are up.
func TestPhoneStreamOwnVolumeQuiet(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -20, 0, 1)
		d.media = mediaVolume{index: 0, max: 10}
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 1
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		if m := firstMode(t, &h); !m.DeviceVolume || !m.SamplesDown {
			t.Errorf("told %+v at no volume, want the samples down", m)
		}
		stop := make(chan struct{})
		defer close(stop)
		playBoth(f, d, stop)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+10 })
		if got := d.samplesOf(0); len(got) > 0 {
			t.Errorf("samples %x at no volume", got)
		}
		// 40 dB down: 20 on the DAC, 20 in the samples.
		d.setMedia(mediaVolume{index: 1, max: 10, db: -40, hasDB: true})
		waitLevel(t, d, -20)
		waitDAC(t, d, "the samples of the rest", func() bool {
			p := d.sent[len(d.sent)-1].packets
			b := p[len(p)-1]
			v := int32(0)
			if len(b) >= 4 {
				v = int32(binary.LittleEndian.Uint32(b[len(b)-4:]))
			}
			return math.Abs(float64(v)/halfScale-0.1) < 0.001
		})
		d.mu.Lock()
		if got, most := d.volume.loudest, 0.5*0.01*1.01; got > most {
			t.Errorf("played at %.4f of full scale from none, want %.4f at most", got, most)
		}
		d.mu.Unlock()
		if m, _ := h.last(); !m.SamplesDown {
			t.Errorf("told %+v below the DAC's quietest, want the samples down", m)
		}
		d.setMedia(mediaVolume{index: 9, max: 10, db: -10, hasDB: true})
		waitLevel(t, d, -10)
		waitMode(t, &h, "the DAC alone", func(m Mode) bool { return !m.SamplesDown && m.Media == 0.9 })
	})
}

// held returns d held by a holder of its own, for a stream of 24 bits, and
// the volume of its own.
func heldVolume(t *testing.T, h *dacHolder, d *fakeDAC) (*dacHold, *dacVolume) {
	t.Helper()
	x, err := h.take(d.now())
	if err != nil {
		t.Fatal(err)
	}
	c, err := x.choose(96000, 24)
	if err != nil {
		t.Fatal(err)
	}
	v, err := x.ownVolume(c)
	if err != nil {
		t.Fatal(err)
	}
	return x, v
}

// TestDACVolumeKilled finds the level a DAC had before a MixMusic that was
// killed as it played, on the next start, and gives it back; not once the
// DAC was plugged in again, or Android started again, or for another DAC,
// whose level is its own.
func TestDACVolumeKilled(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(d *fakeDAC)
		back   float64
	}{
		{"the same", func(*fakeDAC) {}, -3},
		{"plugged in again", func(d *fakeDAC) { d.info.path = "/dev/bus/usb/001/003" }, -23},
		{"Android started again", func(d *fakeDAC) { d.boot = 8 }, -23},
		{"another product", func(d *fakeDAC) { d.info.product++ }, -23},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				path := filepath.Join(t.TempDir(), "devices.json")
				d := k.newDAC(k.alt24)
				d.volume = newVolume(-3, -60, 0, 0.5)
				d.records = &keeper{path: path, giveBack: nothingChanged}
				_, v := heldVolume(t, d.holder(), d)
				if err := v.open(0.1); err != nil {
					t.Fatal(err)
				}
				v.close()
				if db, _ := d.volumeAt(); !near(db, -23) {
					t.Fatalf("at %.2f dB, want 20 below -3", db)
				}

				// Killed: nothing gave it back. The next start reads the
				// file, and gives the computers' devices back.
				d.mu.Lock()
				c.change(d)
				d.volume.sets = nil
				d.mu.Unlock()
				d.records = &keeper{path: path, giveBack: nothingChanged}
				d.records.recover()
				h := d.holder()
				x, v := heldVolume(t, h, d)
				if err := v.open(1); err != nil {
					t.Fatal(err)
				}
				if db, _ := d.volumeAt(); !near(db, c.back) {
					t.Errorf("at %.2f dB at full volume, want %.2f", db, c.back)
				}
				v.close()
				h.drop(x)
				if db, _ := d.volumeAt(); !near(db, c.back) {
					t.Errorf("let go at %.2f dB, want %.2f", db, c.back)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("the file stayed: %v", err)
				}
			})
		})
	}
}

// TestDACVolumeKeptFirst has the levels the DAC was found at on disk before
// the driver first moves them, as it does to try them.
func TestDACVolumeKeptFirst(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		path := filepath.Join(t.TempDir(), "devices.json")
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.records = &keeper{path: path, giveBack: nothingChanged}
		early := false
		d.volume.fails = func(int, int) bool {
			next := &keeper{path: path}
			r, ok := next.record(d.info.id)
			if !ok || r.USB == nil || len(r.USB.Volumes) != 1 || r.USB.Volumes[0].Levels[0] != -3*256 {
				early = true
			}
			return false
		}
		heldVolume(t, d.holder(), d)
		if _, sets := d.volumeAt(); early || len(sets) == 0 {
			t.Errorf("moved before the levels were on disk: %v, of %d", early, len(sets))
		}
	})
}

// TestDACVolumeStays keeps the level found over the streams of one hold, as
// tracks of two rates one after the other: it doesn't get quieter with
// each, and the DAC is tried once.
func TestDACVolumeStays(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		dacGrace = time.Minute
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		var x *dacHold
		for i := range 3 {
			var v *dacVolume
			x, v = heldVolume(t, h, d)
			_, before := d.volumeAt()
			if err := v.open(0.1); err != nil {
				t.Fatal(err)
			}
			v.close()
			h.give(x)
			db, sets := d.volumeAt()
			if !near(db, -23) {
				t.Errorf("stream %d at %.2f dB, want -23", i, db)
			}
			if i > 0 && len(sets) != len(before) {
				t.Errorf("stream %d set %+v, want nothing at the same volume", i, sets[len(before):])
			}
		}
		h.drop(x)
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("let go at %.2f dB, want -3", db)
		}
	})
}

// TestDACVolumeKnob leaves the DAC at the level its own knob set since the
// driver did.
func TestDACVolumeKnob(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d)
		if err := v.open(0.1); err != nil {
			t.Fatal(err)
		}
		v.close()
		d.mu.Lock()
		d.volume.levels = []int{-40 * 256, -40 * 256, -40 * 256}
		d.mu.Unlock()
		h.drop(x)
		if db, _ := d.volumeAt(); db != -40 {
			t.Errorf("let go at %.2f dB, want the knob's -40", db)
		}
	})
}

// TestDACVolumeGlides reads the levels of a DAC that tells the one before a
// while again, rather than turn the samples down for it; and turns them
// down for one that stays louder than asked.
func TestDACVolumeGlides(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d)
		d.mu.Lock()
		d.volume.lag = 3
		d.mu.Unlock()
		if err := v.open(0.1); err != nil {
			t.Fatal(err)
		}
		defer v.close()
		if v.samples() != 1 {
			t.Errorf("samples at %v, want 1: the DAC got there", v.samples())
		}
		// It goes no lower than -30 dB, whatever its range tells.
		d.mu.Lock()
		d.volume.lag, d.volume.min = 0, -30*256
		d.mu.Unlock()
		v.ask(0.01)
		deadline := time.Now().Add(5 * time.Second)
		for math.Abs(20*math.Log10(v.samples())+10) > 0.6 {
			if time.Now().After(deadline) {
				t.Fatalf("samples at %.2f dB, want -10: 40 down, 30 on the DAC", 20*math.Log10(v.samples()))
			}
			time.Sleep(time.Millisecond)
		}
	})
}

// TestDACVolumeNewest asks for many volumes while the DAC takes its time
// over one: asking never waits, those passed over aren't set, and the DAC
// ends at the last.
func TestDACVolumeNewest(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d)
		if err := v.open(1); err != nil {
			t.Fatal(err)
		}
		defer v.close()
		gate := make(chan struct{})
		d.mu.Lock()
		d.volume.gate = gate
		before := len(d.volume.sets)
		d.mu.Unlock()
		asked := make(chan struct{})
		go func() {
			defer close(asked)
			for i := range 1000 {
				v.ask(1 - float64(i)/2000)
			}
			v.ask(0.1)
		}()
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatal("asking waits for the DAC")
		}
		close(gate)
		waitLevel(t, d, -20)
		if _, sets := d.volumeAt(); len(sets)-before > 20 {
			t.Errorf("%d levels set for 1,001 asked at once, want those between passed over", len(sets)-before)
		}
	})
}

// TestDACVolumeUnplugged forgets the record of a DAC that is unplugged,
// whose level goes with its power, and doesn't take its volume for one that
// failed.
func TestDACVolumeUnplugged(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d)
		if err := v.open(0.1); err != nil {
			t.Fatal(err)
		}
		d.unplug()
		v.ask(0.5)
		v.close()
		if v.failed {
			t.Error("the volume of a DAC unplugged counts as failed")
		}
		h.drop(x)
		if _, ok := d.records.record(d.info.id); ok {
			t.Error("the record of a DAC unplugged stayed")
		}
	})
}

// TestDACVolumeFailsAsItStops gives a DAC whose volume failed, as its stream
// stopped, its level back before the next stream of the same hold, which
// turns its samples down: both would play it twice as low.
func TestDACVolumeFailsAsItStops(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		dacGrace = time.Minute
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d)
		if err := v.open(0.1); err != nil {
			t.Fatal(err)
		}
		d.mu.Lock()
		d.volume.fails = func(_, level int) bool { return level != -3*256 }
		d.mu.Unlock()
		v.ask(0.05)
		channels := len(v.units[0].v.Channels)
		waitDAC(t, d, "the volume to fail twice", func() bool {
			n := 0
			for _, s := range d.volume.sets {
				if s.refused {
					n++
				}
			}
			return n >= 2*channels
		})
		v.close()
		h.give(x)
		if db, _ := d.volumeAt(); !near(db, -23) {
			t.Fatalf("at %.2f dB as the stream stopped, want -23 as before", db)
		}
		x, err := h.take(d.now())
		if err != nil {
			t.Fatal(err)
		}
		defer h.drop(x)
		c, err := x.choose(96000, 24)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := x.ownVolume(c); err == nil {
			t.Error("the volume that failed is used again")
		}
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("at %.2f dB for a stream that turns its samples down, want -3 as found", db)
		}
	})
}

// TestDACVolumeTriedAgain tries a volume that failed no more until the DAC
// is plugged in again, or Exclusive mode is turned off and on.
func TestDACVolumeTriedAgain(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.volume.stuck = true
		h := d.holder()
		own := func() error {
			t.Helper()
			h.list()
			x, err := h.take(d.now())
			if err != nil {
				t.Fatal(err)
			}
			defer h.drop(x)
			c, err := x.choose(96000, 24)
			if err != nil {
				t.Fatal(err)
			}
			_, err = x.ownVolume(c)
			return err
		}
		if err := own(); err == nil {
			t.Fatal("a volume that doesn't move works")
		}
		d.mu.Lock()
		d.volume.stuck = false
		d.volume.sets = nil
		d.mu.Unlock()
		if err := own(); err == nil {
			t.Error("tried again while plugged in")
		}
		if _, sets := d.volumeAt(); len(sets) > 0 {
			t.Errorf("set %+v on a volume that doesn't work", sets)
		}
		h.letGo()
		if err := own(); err != nil {
			t.Errorf("not tried once Exclusive mode was turned off and on: %v", err)
		}
		d.mu.Lock()
		d.volume.stuck = true
		d.mu.Unlock()
		h.letGo()
		if err := own(); err == nil {
			t.Error("a volume that doesn't move works")
		}
		d.mu.Lock()
		d.volume.stuck = false
		d.info.path = "/dev/bus/usb/001/003"
		d.mu.Unlock()
		if err := own(); err != nil {
			t.Errorf("not tried once plugged in again: %v", err)
		}
	})
}

// TestKeeperUSB keeps a USB DAC's record over a start, which the driver
// reads as it takes the DAC, and gives its fields back as they were.
func TestKeeperUSB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	r := deviceRecord{Device: "usb:Tiny DAC", USB: &usbRecord{Path: "/dev/bus/usb/001/002", Boot: 7, Vendor: 0x1234, Product: 0x5678,
		Volumes: []usbVolumeRecord{{Interface: 0, Unit: 2, Levels: []usbaudio.Level{-768, -1024}}}}}
	k := &keeper{path: path, giveBack: nothingChanged}
	k.put(r)
	k.put(deviceRecord{Device: "hdmi", Rate: 48000})
	next := &keeper{path: path, giveBack: nothingChanged}
	next.recover()
	got, ok := next.record(r.Device)
	if !ok || !got.USB.same(r.USB) || !slices.Equal(got.USB.Volumes[0].Levels, r.USB.Volumes[0].Levels) {
		t.Errorf("read %+v, %v", got, ok)
	}
	if _, ok := next.record("hdmi"); ok {
		t.Error("a record with nothing to give back stayed")
	}
	if unknown := (&usbRecord{Path: "a"}); unknown.same(unknown) {
		t.Error("two starts of Android that aren't known count as one")
	}
	if errors.Is(errDACMuted, usbaudio.ErrNoVolume) {
		t.Error("a muted DAC's volume counts as none")
	}
}
