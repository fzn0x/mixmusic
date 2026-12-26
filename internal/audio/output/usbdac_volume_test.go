package output

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

	// noRange refuses to tell its range, noLevel its levels, and
	// noLevels as many times; stuck has it take levels and stay as it was; lag is how many times it tells the level before a change
	// of it first. fails tells, where set, whether it refuses level, set
	// as the nth, from 0; gate, where set, is what each level set waits
	// for, outside the DAC's lock.
	noRange, noLevel, stuck bool
	noLevels                int
	// misread is what it tells once in the place of its level, where not 0.
	misread int
	lag     int
	fails   func(n, level int) bool
	gate    chan struct{}
	// deaf has it answer nothing while the DAC plays, and minMutes be silent
	// at its quietest. It goes back to 0 dB as the DAC does what resetOn
	// starts with, a rate or an alt setting, and as it plays the URB resetURB
	// since its alt setting, from 1.
	deaf, minMutes bool
	resetOn        string
	resetURB       int
	// resetTo is the level it goes to at resetOn, 0 dB where not set.
	resetTo int
	// hides has it tell the level set after it went back to 0 dB, until it's
	// set again; real, where not 0, is the step it works in, rounded down
	// from what it's told, where not res. It goes back to 0 dB again, back
	// URBs after the driver read each level it set, where not 0: backs
	// times, where not 0. With seen, it goes back as the driver looks the
	// next time, however late, rather than after URBs.
	hides, hidden       bool
	real                int
	back, backIn, backs int
	seen                bool
	// tooLong is how long the DAC played louder than most, where most is
	// set, of full scale, in URBs.
	most    float64
	tooLong int
	// channel is the one it plays at, where not the first the descriptors
	// give a volume.
	channel int

	// sets are the levels set, in turn, and atClose the levels as the DAC
	// was let go.
	sets    []levelSet
	atClose []int
	asks    int
	old     []int
	lags    int
	urbs    int
	// unread are the channels whose level was set, and not told since: a
	// DAC that goes up before the driver read the level set is one that
	// doesn't do as told, not one that went up by itself.
	unread [3]bool
	// loudest is the loudest sample the DAC played, at the level it was at
	// then, of full scale, since a test set it to 0.
	loudest float64
	// now is how loud the loudest sample of its last URB plays.
	now float64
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
	v.asks++
	if v.deaf && len(d.flight) > 0 {
		return 0, usbfs.ETIMEDOUT
	}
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
	case in && v.noLevel && (request == 0x01 || request == 0x81):
		return 0, stall
	case in && v.noLevels > 0 && (request == 0x01 || request == 0x81):
		v.noLevels--
		return 0, stall
	case in && v.misread != 0 && (request == 0x01 || request == 0x81):
		l := v.misread
		v.misread = 0
		return word(l)
	case in && (request == 0x01 || request == 0x81):
		if v.lags > 0 {
			v.lags--
			return word(v.old[ch])
		}
		if v.seen && v.backIn > 0 && v.readBack() {
			v.backIn = 0
			clear(v.levels)
		}
		v.unread[ch] = false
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
		d.step("level")
		if s.refused {
			return 0, stall
		}
		if !v.stuck {
			v.old, v.lags = slices.Clone(v.levels), v.lag
			v.levels[ch] = min(max(l, v.min), v.max)
			if v.real > 0 {
				v.levels[ch] = v.min + (v.levels[ch]-v.min)/v.real*v.real
			}
			v.hidden, v.backIn, v.unread[ch] = false, v.back, true
		}
		return 2, nil
	}
	return 0, stall
}

// hear keeps how loud the loudest sample of t plays, of 24 bits in 4 bytes,
// at the level of the channel ch. Under the DAC's lock.
func (v *fakeUnit) hear(t *usbfs.Transfer, ch int) {
	if v.urbs++; v.urbs == v.resetURB {
		if v.hidden = v.hides; !v.hides {
			clear(v.levels)
		}
	}
	if !v.seen && v.backIn > 0 && v.readBack() {
		if v.backIn--; v.backIn == 0 {
			clear(v.levels)
			if v.backs--; v.backs == 0 {
				v.back = 0
			}
		}
	}
	at := math.Pow(10, float64(v.levels[ch])/256/20)
	if v.hidden {
		at = 1
	}
	if v.minMutes && v.levels[ch] <= v.min {
		at = 0
	}
	n := 0
	for _, p := range t.Packets {
		n += p.Length
	}
	v.now = 0
	for i := 0; i+4 <= n; i += 4 {
		s := math.Abs(float64(int32(binary.LittleEndian.Uint32(t.Data[i:])))) / (1 << 31)
		v.now = max(v.now, s*at)
	}
	v.loudest = max(v.loudest, v.now)
	if v.most > 0 && v.now > v.most {
		v.tooLong++
	}
}

// event has the volume go back to 0 dB as the DAC does e, where it does.
// Under the DAC's lock.
func (v *fakeUnit) event(e string) {
	if v.resetOn != "" && strings.HasPrefix(e, v.resetOn) {
		v.levels = []int{v.resetTo, v.resetTo, v.resetTo}
	}
	if strings.HasPrefix(e, "alt") {
		v.urbs = 0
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

// readBack reports whether the driver read each level it set. Under the
// DAC's lock.
func (v *fakeUnit) readBack() bool { return v.unread == [3]bool{} }

// settled reports whether the DAC tells the level it's at.
func (d *fakeDAC) settled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.volume.lags == 0
}

func (d *fakeDAC) volumeChannel() int {
	if d.info.version == 1 {
		return 1
	}
	return d.volume.channel
}

// fastVolume has the driver wait less, for the test.
func fastVolume(t *testing.T) {
	t.Helper()
	fastClock(t)
	settle, grace, checks := levelSettle, dacGrace, levelChecks
	levelSettle, dacGrace = time.Millisecond, 20*time.Millisecond
	levelChecks = []time.Duration{5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond}
	t.Cleanup(func() { levelSettle, dacGrace, levelChecks = settle, grace, checks })
}

// atHalf is Android's media volume at half its gain.
var atHalf = mediaVolume{index: 5, max: 10, db: 20 * math.Log10(0.5), hasDB: true}

var atTop = mediaVolume{index: 10, max: 10, hasDB: true}

// near reports whether a and b, in dB, are within a step of 0.5 dB.
func near(a, b float64) bool { return math.Abs(a-b) <= 0.5 }

// waitLevel waits until the DAC is at db, within a step.
func waitLevel(t *testing.T, d *fakeDAC, db float64) {
	t.Helper()
	waitDAC(t, d, "the DAC's level", func() bool {
		return near(float64(d.volume.levels[d.volumeChannel()])/256, db) && d.volume.readBack()
	})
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
// at, by every gain: never above the level it was found at, at that level
// at full volume, not at the quietest of its range, which may be silence,
// and, with the samples' rest, no louder than asked but by the rounding the
// driver allows.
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
			u := &dacUnit{r: r, floor: floorOf(r, usbModel{}, leastStep), found: found}
			for g := 1.0; g > 1e-5; g *= 0.97 {
				db := min(20*math.Log10(g), 0)
				out := u.levels(db)
				u.now = out
				rest := 20 * math.Log10(u.rest(db))
				for i, l := range out {
					if l > found[i] {
						t.Fatalf("%s: found at %.2f dB, turned down by %.2f: at %.2f dB, louder than it was", name, found[i].DB(), db, l.DB())
					}
					if g == 1 && l != found[i] {
						t.Fatalf("%s: at full volume, at %.2f dB, not %.2f as found", name, l.DB(), found[i].DB())
					}
					if l <= r.Min() && found[i] > r.Min() {
						t.Fatalf("%s: found at %.2f dB, turned down by %.2f: at the quietest, %.2f dB", name, found[i].DB(), db, l.DB())
					}
					if got := l.DB() + rest; got > found[i].DB()+db+tooLoud.DB()+1e-9 {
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
				ch, d.volume.channel = 1, 1
			}
			var h heard
			o := steady(&h, h.tinyOptions(96000, 24))
			o.Volume = 0.5
			stop := make(chan struct{})
			playBoth(f, d, stop)
			s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
			if err != nil {
				t.Fatal(err)
			}
			m := firstMode(t, &h)
			if !m.Exclusive || !m.DeviceVolume || m.SamplesDown || m.Media != 0.5 {
				t.Errorf("told %+v, want the volume on the DAC", m)
			}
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
			if got, most := d.volume.loudest, 0.5*math.Pow(10, (-6-12.04)/20)*1.12; got > most {
				t.Errorf("played at %.4f of full scale, want %.4f at most", got, most)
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
				waitDAC(t, d, "the other channel, 20 dB below the -10 it was found at", func() bool { return near(float64(d.volume.levels[2])/256, -30) })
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
				stop := make(chan struct{})
				playBoth(f, d, stop)
				s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
				if err != nil {
					t.Fatal(err)
				}
				defer stopBoth(f, d, s)
				if m := firstMode(t, &h); !m.Exclusive || m.DeviceVolume || m.SamplesDown {
					t.Errorf("told %+v, want the driver, the volume in the samples", m)
				}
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
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, holder}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); !m.DeviceVolume || m.SamplesDown {
			t.Fatalf("told %+v, want the volume on the DAC", m)
		}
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
// volume doesn't, a step above its quietest, which is silence on many, and
// to nothing at none, and tells it; up again, the DAC is down before the
// samples are up. It finds the quietest that isn't silence of a DAC that
// works in coarser steps than it tells.
func TestPhoneStreamOwnVolumeQuiet(t *testing.T) {
	for name, res := range map[string]int{"steps of 1 dB": 256, "told of half a dB": 128, "told of 1/256 dB": 1} {
		t.Run(name, func(t *testing.T) { eachKind(t, func(t *testing.T, k dacKind) { ownVolumeQuiet(t, k, res) }) })
	}
}

func ownVolumeQuiet(t *testing.T, k dacKind, res int) {
	{
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -20, 0, 1)
		d.volume.minMutes = true
		d.volume.res, d.volume.real = res, 256
		d.media = mediaVolume{index: 0, max: 10}
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 1
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		if m := firstMode(t, &h); !m.DeviceVolume || !m.SamplesDown {
			t.Errorf("told %+v at no volume, want the samples down", m)
		}
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+10 })
		if got := d.samplesOf(0); len(got) > 0 {
			t.Errorf("samples %x at no volume", got)
		}
		// 40 dB down: 19 on the DAC, 21 in the samples.
		d.setMedia(mediaVolume{index: 1, max: 10, db: -40, hasDB: true})
		waitLevel(t, d, -19)
		waitDAC(t, d, "the samples of the rest", func() bool { return near(20*math.Log10(d.volume.now), -46) })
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
		// None is none at once, before the DAC does anything.
		gate := make(chan struct{})
		open := sync.OnceFunc(func() { close(gate) })
		defer open()
		d.mu.Lock()
		d.volume.gate = gate
		d.mu.Unlock()
		s.SetDeviceVolume(0)
		waitDAC(t, d, "silence, the DAC waiting", func() bool { return d.volume.now == 0 })
	}
}

// TestDACVolumeFloorKept uses the quietest level it found of a DAC once
// more after it let the DAC go, not the first it tried.
func TestDACVolumeFloorKept(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -37, 0, 1)
		d.volume.res, d.volume.real = 1, 256
		h := d.holder()
		for i := range 3 {
			x, v := heldVolume(t, h, d, 0.001)
			if db, _ := d.volumeAt(); db != -36 {
				t.Errorf("hold %d: at %.2f dB, want -36, above its quietest", i, db)
			}
			_ = v.stream.close()
			h.drop(x)
		}
	})
}

// TestPhoneStreamOwnVolumeResets plays no louder than asked on DACs that go
// back to 0 dB by themselves: at a new rate, at an alt setting, at the first
// URBs, and some time after; on the first stream, and on the next of the
// same hold. The level found is the one before.
func TestPhoneStreamOwnVolumeResets(t *testing.T) {
	for name, change := range map[string]func(*fakeUnit){
		"at a rate":              func(v *fakeUnit) { v.resetOn = "rate" },
		"at an alt setting":      func(v *fakeUnit) { v.resetOn = "alt" },
		"at the first URB":       func(v *fakeUnit) { v.resetURB = 1 },
		"at the seventh URB":     func(v *fakeUnit) { v.resetURB = dataURBs },
		"at the first, not told": func(v *fakeUnit) { v.resetURB, v.hides = 1, true },
		"some time after":        func(v *fakeUnit) { v.resetURB = 60 },
		"long after":             func(v *fakeUnit) { v.resetURB = 250 },
	} {
		t.Run(name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				dacGrace = time.Minute
				f := newFakePhone()
				d := k.newDAC(k.alt24)
				d.volume = newVolume(-20, -80, 0, 0.5)
				change(d.volume)
				late := d.volume.resetURB > dataURBs
				d.volume.most = 0.5 * 0.001 * 1.12
				d.media = atTop
				holder := d.holder()
				for i, rate := range []int{96000, 48000} {
					var h heard
					o := steady(&h, h.tinyOptions(rate, 24))
					o.Volume = 0.01
					d.mu.Lock()
					d.volume.loudest = 0
					d.mu.Unlock()
					stop := make(chan struct{})
					playBoth(f, d, stop)
					s, err := openPhone(dacPhone{f, holder}, o, errPhoneInterrupted)
					if err != nil {
						t.Fatal(err)
					}
					if m := firstMode(t, &h); !m.DeviceVolume || m.SamplesDown {
						t.Errorf("stream %d: told %+v, want the volume on the DAC", i, m)
					}
					waitDAC(t, d, "URBs", func() bool { return d.volume.urbs > max(dataURBs, d.volume.resetURB)+60 })
					waitLevel(t, d, -60)
					// Written while it was too loud, some play turned down.
					waitDAC(t, d, "the volume asked, 0.0005 of full scale", func() bool { return near(20*math.Log10(d.volume.now), -66) })
					d.mu.Lock()
					if got, most := d.volume.loudest, d.volume.most; got > most && !late {
						t.Errorf("stream %d: played at %.4f of full scale, want %.4f at most", i, got, most)
					}
					// Until the driver looks again, a URB each millisecond.
					if d.volume.tooLong > 60 {
						t.Errorf("stream %d: too loud for %d URBs, want only until the next look", i, d.volume.tooLong)
					}
					d.volume.tooLong = 0
					d.mu.Unlock()
					s.Stop()
					close(stop)
				}
				d.mu.Lock()
				d.volume.resetOn, d.volume.resetURB = "", 0
				d.mu.Unlock()
				holder.letGo()
				if db, _ := d.volumeAt(); db != -20 {
					t.Errorf("let go at %.2f dB, want the -20 it was found at before it reset", db)
				}
			})
		})
	}
}

// TestPhoneStreamOwnVolumeResetsOn plays the volume in the samples on a DAC
// that turns itself up again and again.
func TestPhoneStreamOwnVolumeResetsOn(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		d.media = atTop
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 0.1
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		firstMode(t, &h)
		d.mu.Lock()
		d.volume.most = 0.5 * 0.1 * 1.12
		d.mu.Unlock()
		waitUntil(t, "the volume given up", func() bool {
			// Not SamplesDown: the samples are down for a moment each time
			// the driver sets the DAC again, too. The record of the claim
			// stays, without the levels.
			if r, ok := d.records.record(d.info.id); !ok || r.USB == nil || len(r.USB.Volumes) == 0 {
				return true
			}
			// Up by itself each time the driver has it down.
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.volume.tooLong > 60 {
				t.Errorf("too loud for %d URBs, want only until the driver looks", d.volume.tooLong)
			}
			d.volume.tooLong = 0
			if near(float64(d.volume.levels[d.volumeChannel()])/256, -20) && d.volume.readBack() {
				clear(d.volume.levels)
			}
			return false
		})
		waitDAC(t, d, "the volume it had", func() bool { return near(20*math.Log10(d.volume.now), -26) && d.volume.levels[d.volumeChannel()] == 0 })
		waitMode(t, &h, "the volume in the samples", func(m Mode) bool { return m.SamplesDown })
	})
}

// TestPhoneStreamOwnVolumeDeaf plays the volume in the samples on a DAC
// that answers no request while it plays: from the start where it doesn't
// then, else from the first change, the DAC back at its level both times,
// though it takes it only once nothing plays.
func TestPhoneStreamOwnVolumeDeaf(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "from the start", true: "later"}[late], func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				dacGrace = time.Minute
				f := newFakePhone()
				d := k.newDAC(k.alt24)
				d.volume = newVolume(-3, -60, 0, 0.5)
				d.volume.deaf = !late
				d.media = atTop
				var h heard
				o := steady(&h, h.tinyOptions(96000, 24))
				o.Volume = 0.1
				stop := make(chan struct{})
				playBoth(f, d, stop)
				s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
				if err != nil {
					t.Fatal(err)
				}
				defer stopBoth(f, d, s)
				defer close(stop)
				if m := firstMode(t, &h); m.DeviceVolume != late {
					t.Errorf("told %+v first, want the volume on the DAC: %v", m, late)
				}
				if late {
					waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+40 })
					d.mu.Lock()
					d.volume.deaf = true
					d.volume.loudest = 0
					d.mu.Unlock()
					s.SetDeviceVolume(0.5)
					waitMode(t, &h, "the stream open again", func(m Mode) bool { return m.Exclusive && !m.DeviceVolume })
				}
				// The engine plays MixMusic's volume again, which this
				// render doesn't.
				waitDAC(t, d, "the volume in the samples", func() bool { return near(20*math.Log10(d.volume.now), -3-6.02) })
				if db, _ := d.volumeAt(); db != -3 {
					t.Errorf("the DAC at %.2f dB, want -3 as found", db)
				}
			})
		})
	}
}

// TestPhoneStreamOwnVolumeDeafToTheEnd gives a DAC its level back on the
// next stream that didn't take it as the driver let it go, its own volume
// failed.
func TestPhoneStreamOwnVolumeDeafToTheEnd(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.1)
		d.mu.Lock()
		d.volume.fails = func(int, int) bool { return true }
		d.mu.Unlock()
		v.ask(0.2)
		waitUntil(t, "the volume failed", v.failing.Load)
		_ = v.stream.close()
		h.drop(x)
		if db, _ := d.volumeAt(); !near(db, -23) {
			t.Fatalf("let go at %.2f dB, want -23: it took nothing", db)
		}
		d.mu.Lock()
		d.volume.fails = nil
		d.mu.Unlock()
		if _, _, err := openHeld(t, h, d, 1); err == nil {
			t.Error("the volume that failed is used again")
		}
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("at %.2f dB for samples turned down, want the -3 it was found at", db)
		}
		// Its knob is free then.
		d.turn(-10)
		h.letGo()
		if db, _ := d.volumeAt(); db != -10 {
			t.Errorf("let go at %.2f dB, want the knob's -10", db)
		}
	})
}

// TestPhoneStreamOwnVolumeLate plays no louder than asked on a DAC that goes
// back to 0 dB as it plays its first packets, long after the driver sent
// them, or after some were lost.
func TestPhoneStreamOwnVolumeLate(t *testing.T) {
	for name, late := range map[string]bool{"late": true, "lost": false} {
		t.Run(name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				f := newFakePhone()
				d := k.newDAC(k.alt24)
				d.volume = newVolume(0, -80, 0, 0.5)
				d.volume.resetURB = 1
				d.media = atTop
				if !late {
					d.lossy = func(n int) bool { return n < 3*dataURBs }
				}
				var h heard
				o := steady(&h, h.tinyOptions(96000, 24))
				o.Volume = 0.01
				stop := make(chan struct{})
				go playOn(f, stop)
				go func() {
					if late {
						time.Sleep(600 * time.Millisecond)
					}
					d.playing(stop, nil)
				}()
				s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
				if err != nil {
					t.Fatal(err)
				}
				defer stopBoth(f, d, s)
				defer close(stop)
				if m := firstMode(t, &h); !m.DeviceVolume || m.SamplesDown {
					t.Errorf("told %+v, want the volume on the DAC", m)
				}
				waitDAC(t, d, "URBs", func() bool { return d.volume.urbs > 100 })
				d.mu.Lock()
				defer d.mu.Unlock()
				if got, most := d.volume.loudest, 0.5*0.01*1.12; got > most {
					t.Errorf("played at %.4f of full scale, want %.4f at most", got, most)
				}
			})
		})
	}
}

// TestDACVolumeStalled has a stream whose DAC plays nothing fail as one that
// stalls, and doesn't take its volume for one that failed.
func TestDACVolumeStalled(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		defer func(was time.Duration) { stallTime = was }(stallTime)
		stallTime = 30 * time.Millisecond
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, err := h.take(d.now())
		if err != nil {
			t.Fatal(err)
		}
		defer h.drop(x)
		ds, _, err := playDAC(x, 96000, 24, false)
		if err != nil {
			t.Fatal(err)
		}
		defer ds.close()
		if err := ds.volume.open(0.1); !errors.Is(err, errDACStalled) {
			t.Errorf("opened: %v, want the stream stalled", err)
		}
		for id, err := range x.tried {
			if err != nil {
				t.Errorf("the volume %v counts as failed: %v", id, err)
			}
		}
	})
}

// TestPhoneStreamOwnVolumePause plays a pause of what renders as the music
// starts from the ring, as on a DAC without a volume of its own: no
// silence goes between the samples.
func TestPhoneStreamOwnVolumePause(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		d.media = atTop
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 0.1
		render, n := o.Render, 0
		o.Render = func(out []float32, delay int) {
			if n++; n == 2 {
				time.Sleep(60 * time.Millisecond)
			}
			render(out, delay)
		}
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		waitDAC(t, d, "samples", func() bool { return d.volume.now > 0 })
		d.mu.Lock()
		from := len(d.sent)
		d.mu.Unlock()
		waitDAC(t, d, "more URBs", func() bool { return len(d.sent) > from+20 })
		d.mu.Lock()
		defer d.mu.Unlock()
		music, gap := false, 0
		for _, u := range d.sent[:from] {
			for _, p := range u.packets {
				for i := 0; i+4 <= len(p); i += 4 {
					if v := binary.LittleEndian.Uint32(p[i:]); v != 0 {
						music = true
					} else if music {
						gap++
					}
				}
			}
		}
		if !music || gap > 0 {
			t.Errorf("music %v, %d samples of silence inside it", music, gap)
		}
	})
}

// TestDACVolumeResetWaits turns the samples down for a DAC that turned
// itself up before it sets it again, as that may wait on the DAC.
func TestDACVolumeResetWaits(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d, 0.1)
		defer v.stream.close()
		gate := make(chan struct{})
		open := sync.OnceFunc(func() { close(gate) })
		defer open()
		d.mu.Lock()
		d.volume.gate = gate
		clear(d.volume.levels)
		d.mu.Unlock()
		waitUntil(t, "the samples turned down", func() bool { return near(20*math.Log10(v.samples()), -20) })
		open()
		waitUntil(t, "the DAC down again", func() bool { return v.samples() == 1 })
		waitLevel(t, d, -20)
	})
}

// TestDACVolumeResetsLast has a DAC that turned itself up once too often
// down again before its volume fails: what was written before plays on.
func TestDACVolumeResetsLast(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d, 0.1)
		defer v.stream.close()
		for range maxResets + 1 {
			d.mu.Lock()
			clear(d.volume.levels)
			d.mu.Unlock()
			waitLevel(t, d, -20)
		}
		waitUntil(t, "the volume failed", v.failing.Load)
		// Nothing is written, so the driver waits before it gives the level
		// found back.
		if db, _ := d.volumeAt(); !near(db, -20) {
			t.Errorf("at %.2f dB as the samples written before play, want -20", db)
		}
	})
}

// TestDACVolumeResetsInSilence sets a DAC down again that turns itself up in
// the silence before the music, once the driver set it as it plays, before
// the stream's first samples.
func TestDACVolumeResetsInSilence(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		levelChecks = []time.Duration{time.Minute}
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		d.volume.backs = 1
		d.volume.fails = func(int, int) bool {
			if d.volume.urbs >= dataURBs && d.volume.backs > 0 {
				d.volume.back = 3
			}
			return false
		}
		_, v := heldVolume(t, d.holder(), d, 0.1)
		defer v.stream.close()
		d.mu.Lock()
		if d.volume.backs != 0 {
			t.Error("the DAC didn't turn itself up as the volume opened")
		}
		d.mu.Unlock()
		if db, _ := d.volumeAt(); !near(db, -20) || v.samples() != 1 {
			t.Errorf("at %.2f dB, samples at %v, want -20 before the first samples", db, v.samples())
		}
	})
}

// TestPhoneStreamOwnVolumePutsBack sends no sample to a DAC that puts its
// own level back a few packets after each one set, but at the volume asked:
// it's seen in the silence, and the samples play the volume.
func TestPhoneStreamOwnVolumePutsBack(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -80, 0, 0.5)
		d.volume.back = 3
		d.media = mediaVolume{index: 1, max: 10, db: -40, hasDB: true}
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 1
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		if m := firstMode(t, &h); !m.Exclusive || m.DeviceVolume {
			t.Errorf("told %+v, want the driver, the volume in the samples", m)
		}
		waitDAC(t, d, "samples", func() bool { return d.volume.now > 0 && d.volume.urbs > 60 })
		d.mu.Lock()
		defer d.mu.Unlock()
		if got, most := d.volume.loudest, 0.5*0.01*1.12; got > most {
			t.Errorf("played at %.4f of full scale, want %.4f at most", got, most)
		}
	})
}

// TestDACVolumeLooksSoon looks at a DAC's level soon after the volume moved,
// and soon after the DAC turned itself up each time, though the looks had
// grown rare. The DAC is up by each look, whenever that comes: one that
// went up after URBs could do so past the only look within a minute.
func TestDACVolumeLooksSoon(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		levelChecks = []time.Duration{10 * time.Millisecond, time.Minute}
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d, 0.1)
		defer v.stream.close()
		time.Sleep(50 * time.Millisecond)
		d.mu.Lock()
		d.volume.back, d.volume.seen = 1, true
		d.mu.Unlock()
		v.ask(0.2)
		waitUntil(t, "the volume to fail, once the DAC went up too often", v.failing.Load)
	})
}

// TestPhoneStreamOwnVolumeStalled plays through Android at first where the
// DAC plays nothing as its volume opens, and leaves the next try to
// retryWaits.
func TestPhoneStreamOwnVolumeStalled(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		defer func(stall time.Duration, waits []time.Duration) { stallTime, retryWaits = stall, waits }(stallTime, retryWaits)
		stallTime, retryWaits = 30*time.Millisecond, []time.Duration{time.Hour, time.Hour, time.Hour}
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.media = atTop
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 0.1
		stop := make(chan struct{})
		go playOn(f, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		if m := firstMode(t, &h); m.Exclusive {
			t.Errorf("told %+v, want Android's mixer until the driver tries again", m)
		}
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("the DAC at %.2f dB, want -3 as found", db)
		}
	})
}

// TestDACVolumeMissed fails a volume whose level the DAC doesn't tell as its
// stream opens, and one that doesn't twice in a row as it plays.
func TestDACVolumeMissed(t *testing.T) {
	deaf := func(usbaudio.Setup, []byte) ([]byte, error) { return nil, usbfs.ETIMEDOUT }
	for _, running := range []bool{false, true} {
		v := &dacVolume{running: running, units: []*dacUnit{{v: usbaudio.Volume{Version: usbaudio.V1, Channels: []int{1}}}}}
		if err := v.check(deaf); (err == nil) != running {
			t.Errorf("playing %v: the first look failed: %v", running, err)
		}
		if err := v.check(deaf); !errors.Is(err, usbfs.ETIMEDOUT) {
			t.Errorf("playing %v: the second look: %v", running, err)
		}
	}
}

// TestPhoneStreamOwnVolumeMutedAsItFails plays nothing once the user turns
// the volume to none while the DAC's fails, though the DAC goes back up.
func TestPhoneStreamOwnVolumeMutedAsItFails(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		d.media = atTop
		var h heard
		o := steady(&h, h.tinyOptions(96000, 24))
		o.Volume = 0.5
		stop := make(chan struct{})
		playBoth(f, d, stop)
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBoth(f, d, s)
		defer close(stop)
		firstMode(t, &h)
		waitDAC(t, d, "the DAC's URBs", func() bool { return len(d.sent) > dataURBs+40 })
		gate := make(chan struct{})
		open := sync.OnceFunc(func() { close(gate) })
		defer open()
		d.mu.Lock()
		d.volume.gate = gate
		d.volume.fails = func(_, level int) bool { return level != 0 }
		d.mu.Unlock()
		s.SetDeviceVolume(0.4)
		time.Sleep(20 * time.Millisecond)
		s.SetDeviceVolume(0)
		waitDAC(t, d, "silence", func() bool { return d.volume.now == 0 })
		d.mu.Lock()
		d.volume.loudest = 0
		d.mu.Unlock()
		open()
		waitLevel(t, d, 0)
		d.mu.Lock()
		from := len(d.sent)
		d.mu.Unlock()
		waitDAC(t, d, "URBs after the ring", func() bool { return len(d.sent) > from+40 })
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.volume.loudest > 0 {
			t.Errorf("played at %.4f of full scale at no volume", d.volume.loudest)
		}
	})
}

// TestPhoneStreamOwnVolumeKnown makes no request to the volume of a DAC
// known to lock up at one, and plays the volume in the samples.
func TestPhoneStreamOwnVolumeKnown(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		f := newFakePhone()
		d := k.newDAC(k.alt24)
		d.info.vendor, d.info.product = 0x25c4, 0x0003
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.media = atTop
		var h heard
		o := h.tinyOptions(96000, 24)
		o.Volume = 0.5
		s, err := openPhone(dacPhone{f, d.holder()}, o, errPhoneInterrupted)
		if err != nil {
			t.Fatal(err)
		}
		if m := firstMode(t, &h); !m.Exclusive || m.DeviceVolume {
			t.Errorf("told %+v, want the driver, the volume in the samples", m)
		}
		stopBoth(f, d, s)
		waitDAC(t, d, "the DAC let go", func() bool { return d.closes == 1 })
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.volume.asks > 0 {
			t.Errorf("%d requests to a volume that locks the DAC up", d.volume.asks)
		}
	})
}

// TestFloorOf stays a step above a range's quietest, and above where a DAC
// known to be silent higher up is.
func TestFloorOf(t *testing.T) {
	r := usbaudio.LevelRange{{Min: -60 * 256, Max: 0, Res: 128}}
	if l := floorOf(r, usbModel{}, leastStep); l != -60*256+128 {
		t.Errorf("%.2f dB, want -59.5", l.DB())
	}
	if l := floorOf(r, usbModel{0x31b2, 0x0111}, leastStep); l != -10880 {
		t.Errorf("%.2f dB for Moondrop's JU Jiu, want -42.5", l.DB())
	}
	if l := floorOf(r, usbModel{}, 2*leastStep); l != -59*256 {
		t.Errorf("%.2f dB for a step of 1 dB, want -59", l.DB())
	}
	if l := floorOf(usbaudio.LevelRange{{Min: -512, Max: 0, Res: 1024}}, usbModel{}, leastStep); l != 0 {
		t.Errorf("%.2f dB for a range of one step, want its loudest", l.DB())
	}
}

// openHeld has h take d, which plays until the test ends, for a stream of
// 24 bits at 96 kHz, and opens its own volume at gain. It returns what
// that failed with, the stream stopped then.
func openHeld(t *testing.T, h *dacHolder, d *fakeDAC, gain float64) (*dacHold, *dacVolume, error) {
	t.Helper()
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go d.playing(stop, nil)
	x, err := h.take(d.now())
	if err != nil {
		t.Fatal(err)
	}
	ds, _, err := playDAC(x, 96000, 24, false)
	if err != nil {
		t.Fatal(err)
	}
	v := ds.volume
	if v == nil {
		_ = ds.close()
		return x, nil, errors.New("no volume of its own used")
	}
	if err := v.open(gain); err != nil {
		_ = ds.close()
		return x, nil, err
	}
	return x, v, nil
}

// heldVolume is openHeld for a volume that works.
func heldVolume(t *testing.T, h *dacHolder, d *fakeDAC, gain float64) (*dacHold, *dacVolume) {
	t.Helper()
	x, v, err := openHeld(t, h, d, gain)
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
				_, v := heldVolume(t, d.holder(), d, 0.1)
				_ = v.stream.close()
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
				x, v := heldVolume(t, h, d, 1)
				if db, _ := d.volumeAt(); !near(db, c.back) {
					t.Errorf("at %.2f dB at full volume, want %.2f", db, c.back)
				}
				_ = v.stream.close()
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

// TestDACVolumeKilledUnused gives a DAC its level back that a MixMusic that
// was killed left at its own, though its volume isn't used now: muted since,
// or not telling its level or its range.
func TestDACVolumeKilledUnused(t *testing.T) {
	for name, change := range map[string]func(*fakeUnit){
		"muted":    func(v *fakeUnit) { v.muted = true },
		"no range": func(v *fakeUnit) { v.noRange = true },
		"no level": func(v *fakeUnit) { v.noLevel = true },
	} {
		t.Run(name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				path := filepath.Join(t.TempDir(), "devices.json")
				d := k.newDAC(k.alt24)
				d.volume = newVolume(-3, -60, 0, 0.5)
				d.records = &keeper{path: path, giveBack: nothingChanged}
				_, v := heldVolume(t, d.holder(), d, 0.1)
				_ = v.stream.close()
				d.mu.Lock()
				change(d.volume)
				d.mu.Unlock()
				d.records = &keeper{path: path, giveBack: nothingChanged}
				if _, _, err := openHeld(t, d.holder(), d, 1); err == nil {
					t.Error("its volume is used")
				}
				if db, _ := d.volumeAt(); db != -3 {
					t.Errorf("at %.2f dB for samples turned down, want the -3 it was found at", db)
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
		_, v := heldVolume(t, d.holder(), d, 1)
		_ = v.stream.close()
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
			_, before := d.volumeAt()
			x, v = heldVolume(t, h, d, 0.1)
			_ = v.stream.close()
			h.give(x)
			db, sets := d.volumeAt()
			if !near(db, -23) {
				t.Errorf("stream %d at %.2f dB, want -23", i, db)
			}
			for _, x := range sets[len(before):] {
				if i > 0 && !near(float64(x.level)/256, -23) {
					t.Errorf("stream %d set %+v, want the level it's at alone", i, x)
				}
			}
			if i > 0 && len(sets) == len(before) {
				t.Errorf("stream %d set nothing: the DAC may have gone back to its own", i)
			}
		}
		h.drop(x)
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("let go at %.2f dB, want -3", db)
		}
	})
}

// turn has the DAC's own knob set it to db.
func (d *fakeDAC) turn(db float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l := int(db * 256)
	d.volume.levels = []int{l, l, l}
}

// TestDACVolumeQuieterByItself doesn't take a DAC that goes to a quieter
// level of its own at a rate for one its knob turned down.
func TestDACVolumeQuieterByItself(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		dacGrace = time.Minute
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		d.volume.resetOn, d.volume.resetTo = "rate", -20*256
		h := d.holder()
		for i := range 2 {
			x, v := heldVolume(t, h, d, 1)
			if db, _ := d.volumeAt(); db != -3 {
				t.Errorf("stream %d at %.2f dB, want -3 at full volume", i, db)
			}
			_ = v.stream.close()
			h.give(x)
		}
		h.letGo()
		if db, _ := d.volumeAt(); db != -3 {
			t.Errorf("let go at %.2f dB, want -3", db)
		}
	})
}

// TestDACVolumeKnob has a DAC as much lower as its own knob turned it, at
// each volume after, on the next stream of the hold, and as the driver lets
// it go, and after a MixMusic that was killed; whether it was turned while
// the driver often looks at it, later, or as the stream stopped. Turned up
// again, it plays the volume asked for.
func TestDACVolumeKnob(t *testing.T) {
	for name, wait := range map[string]time.Duration{"at once": 0, "later": 60 * time.Millisecond, "as it stops": -1} {
		t.Run(name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, k dacKind) {
				fastVolume(t)
				dacGrace = time.Minute
				path := filepath.Join(t.TempDir(), "devices.json")
				d := k.newDAC(k.alt24)
				d.volume = newVolume(-3, -60, 0, 0.5)
				d.records = &keeper{path: path, giveBack: nothingChanged}
				h := d.holder()
				x, v := heldVolume(t, h, d, 0.1)
				if wait < 0 {
					_ = v.stream.close()
					d.turn(-40)
				} else {
					time.Sleep(wait)
					d.turn(-40)
					waitUntil(t, "the knob kept", func() bool {
						r, ok := d.records.record(d.info.id)
						return ok && near(r.USB.Volumes[0].Levels[0].DB(), -20)
					})
					if r, ok := (&keeper{path: path}).record(d.info.id); !ok || !near(r.USB.Volumes[0].Levels[0].DB(), -20) {
						t.Errorf("on disk %+v, want -20 dB, less the knob's 17", r.USB)
					}
					v.ask(0.2)
					waitLevel(t, d, -34)
					v.ask(0.1)
					waitLevel(t, d, -40)
					_ = v.stream.close()
				}
				h.give(x)
				x, v = heldVolume(t, h, d, 0.1)
				if db, _ := d.volumeAt(); !near(db, -40) || v.samples() != 1 {
					t.Errorf("the next stream at %.2f dB, samples at %v, want the knob's -40", db, v.samples())
				}
				if wait == 0 {
					d.turn(-23)
					waitUntil(t, "the knob turned up", func() bool {
						r, ok := d.records.record(d.info.id)
						return ok && r.USB.Volumes[0].Levels[0] == -3*256
					})
					d.turn(-40)
					waitUntil(t, "the knob kept", func() bool {
						r, ok := d.records.record(d.info.id)
						return ok && near(r.USB.Volumes[0].Levels[0].DB(), -20)
					})
				}
				_ = v.stream.close()
				back := -20.0
				if wait < 0 {
					d.turn(-50)
					back = -30
				} else {
					d.mu.Lock()
					d.volume.misread = -55 * 256
					d.mu.Unlock()
				}
				h.drop(x)
				if db, _ := d.volumeAt(); !near(db, back) {
					t.Errorf("let go at %.2f dB, want %v, the -3 it was found at less the knob's", db, back)
				}
			})
		})
	}
}

// TestDACVolumeKnobUp sets a DAC back to the volume asked for that its knob
// turned down, then up past it; and leaves the knob alone once it was
// turned up so too often, on the next stream and as the driver lets the DAC
// go.
func TestDACVolumeKnobUp(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		dacGrace = time.Minute
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.1)
		kept := func(db float64) {
			t.Helper()
			waitUntil(t, "the level to give back", func() bool {
				r, ok := d.records.record(d.info.id)
				return ok && near(r.USB.Volumes[0].Levels[0].DB(), db)
			})
		}
		for range maxResets {
			d.turn(-40)
			kept(-20)
			d.turn(-21)
			kept(-3)
			waitLevel(t, d, -23)
		}
		d.turn(-10)
		waitUntil(t, "the volume in the samples", v.failing.Load)
		go func() {
			for !v.stuck.Load() && v.rest.Load() != math.Float64bits(1) {
				v.samples()
				time.Sleep(time.Millisecond)
			}
		}()
		waitLevel(t, d, -3)
		waitUntil(t, "the level given back", func() bool { return v.rest.Load() == math.Float64bits(1) })
		_ = v.stream.close()
		h.give(x)
		d.turn(-1)
		if _, _, err := openHeld(t, h, d, 0.1); err == nil {
			t.Error("the volume is used again")
		}
		if db, _ := d.volumeAt(); db != -1 {
			t.Errorf("the next stream at %.2f dB, want the knob's -1", db)
		}
		h.letGo()
		if db, _ := d.volumeAt(); db != -1 {
			t.Errorf("let go at %.2f dB, want the knob's -1", db)
		}
	})
}

// TestDACVolumeKnobThenVolume keeps what a DAC's knob did just before the
// volume moved, before the driver looked; not what a DAC did that turned
// itself up then.
func TestDACVolumeKnobThenVolume(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		levelChecks = []time.Duration{time.Minute}
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.1)
		d.turn(-40)
		v.ask(0.2)
		waitLevel(t, d, -34)
		waitUntil(t, "-20 dB kept, less the knob's 17", func() bool {
			r, ok := d.records.record(d.info.id)
			return ok && near(r.USB.Volumes[0].Levels[0].DB(), -20)
		})
		d.turn(0)
		v.ask(0.1)
		waitLevel(t, d, -40)
		_ = v.stream.close()
		h.drop(x)
		if db, _ := d.volumeAt(); !near(db, -20) {
			t.Errorf("let go at %.2f dB, want -20", db)
		}
	})
}

// TestDACVolumeKnobAtFloor moves the volume by what a DAC's knob did where
// the volume has the DAC at its quietest, above where the knob had it.
func TestDACVolumeKnobAtFloor(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d, 0.316)
		defer v.stream.close()
		plays := func(want float64) {
			t.Helper()
			waitUntil(t, "the volume", func() bool {
				db, _ := d.volumeAt()
				return math.Abs(db+20*math.Log10(v.samples())-want) <= 1
			})
		}
		d.turn(-30)
		v.ask(0.00316)
		plays(-70)
		d.turn(-54.5)
		plays(-65)
		v.ask(0.316)
		plays(-25)
	})
}

// TestDACVolumeKnobRounded sees the knob of a DAC that rounds its levels by
// more than the driver allows for.
func TestDACVolumeKnobRounded(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		d.volume.real = 768
		_, v := heldVolume(t, d.holder(), d, 0.17)
		defer v.stream.close()
		time.Sleep(60 * time.Millisecond)
		d.turn(-36)
		waitUntil(t, "the knob kept", func() bool {
			r, ok := d.records.record(d.info.id)
			return ok && math.Abs(r.USB.Volumes[0].Levels[0].DB()+20.5) <= 1
		})
	})
}

// TestDACVolumeKnobSilence leaves a DAC at silence that its own knob turned
// there, whatever the volume, until the knob turns it up.
func TestDACVolumeKnobSilence(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -128, 0, 0.5)
		h := d.holder()
		x, v := heldVolume(t, h, d, 0.1)
		d.turn(-128)
		waitUntil(t, "silence", func() bool { return v.samples() == 0 })
		v.ask(0.5)
		time.Sleep(20 * time.Millisecond)
		if db, _ := d.volumeAt(); db != -128 {
			t.Errorf("at %.2f dB, want the knob's silence", db)
		}
		d.turn(-19)
		waitUntil(t, "the knob turned up", func() bool { return v.samples() == 1 })
		_ = v.stream.close()
		h.drop(x)
		if db, _ := d.volumeAt(); !near(db, -13) {
			t.Errorf("let go at %.2f dB, want the -3 it was found at less the knob's 10", db)
		}
	})
}

// TestDACVolumeRounds gives a DAC back at the level it was found at that
// rounds the levels it's set to: it isn't its knob.
func TestDACVolumeRounds(t *testing.T) {
	for _, real := range []int{256, 512, 768} {
		eachKind(t, func(t *testing.T, k dacKind) {
			fastVolume(t)
			d := k.newDAC(k.alt24)
			d.volume = newVolume(0, -60, 0, 0.5)
			d.volume.real = real
			h := d.holder()
			x, v := heldVolume(t, h, d, 0.17)
			time.Sleep(60 * time.Millisecond)
			d.mu.Lock()
			d.volume.lag = 20
			sets := len(d.volume.sets)
			d.mu.Unlock()
			v.ask(0.08)
			waitDAC(t, d, "the level told", func() bool { return len(d.volume.sets) > sets && d.volume.lags == 0 })
			time.Sleep(60 * time.Millisecond)
			_ = v.stream.close()
			h.drop(x)
			if db, _ := d.volumeAt(); db != 0 {
				t.Errorf("in steps of %d dB, let go at %.2f dB, want 0 as found", real/256, db)
			}
		})
	}
}

// TestDACVolumeRefusedOnce plays on at the DAC's own volume where it
// refused, or didn't answer, one look at its level.
func TestDACVolumeRefusedOnce(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(-3, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d, 0.1)
		defer v.stream.close()
		d.mu.Lock()
		d.volume.noLevels = 1
		d.mu.Unlock()
		waitDAC(t, d, "a look refused", func() bool { return d.volume.noLevels == 0 })
		d.mu.Lock()
		d.volume.deaf = true
		asks := d.volume.asks
		d.mu.Unlock()
		waitDAC(t, d, "a look not answered", func() bool {
			if d.volume.asks > asks {
				d.volume.deaf = false
			}
			return !d.volume.deaf
		})
		time.Sleep(30 * time.Millisecond)
		if v.failing.Load() || v.samples() != 1 {
			t.Errorf("failing %v, samples at %v, want the DAC's own volume still", v.failing.Load(), v.samples())
		}
		// Twice in a row, it fails.
		d.mu.Lock()
		d.volume.deaf = true
		d.mu.Unlock()
		waitUntil(t, "the volume failed", v.failing.Load)
	})
}

// TestDACVolumeTimeout doesn't ask a DAC again for a level it didn't answer
// to: each takes volumeTimeout, for each channel.
func TestDACVolumeTimeout(t *testing.T) {
	u := &dacUnit{v: usbaudio.Volume{Version: usbaudio.V1, Channels: []int{1, 2}}, r: usbaudio.LevelRange{{Min: -60 * 256, Max: 0, Res: 128}},
		found: []usbaudio.Level{0, 0}}
	for _, c := range []struct {
		err  error
		asks int
	}{{usbfs.ETIMEDOUT, 2}, {usbfs.EPIPE, 4}} {
		asks := 0
		_, err := u.move(func(usbaudio.Setup, []byte) ([]byte, error) {
			asks++
			return nil, c.err
		}, -20)
		if !errors.Is(err, c.err) || asks != c.asks {
			t.Errorf("%v after %d requests, want %d", err, asks, c.asks)
		}
	}
}

// TestDACVolumeGlides reads the levels of a DAC that tells the one before a
// while again, rather than turn the samples down for it; and turns them
// down for one that stays louder than asked.
func TestDACVolumeGlides(t *testing.T) {
	eachKind(t, func(t *testing.T, k dacKind) {
		fastVolume(t)
		d := k.newDAC(k.alt24)
		d.volume = newVolume(0, -60, 0, 0.5)
		_, v := heldVolume(t, d.holder(), d, 1)
		defer v.stream.close()
		d.mu.Lock()
		d.volume.lag = 3
		d.mu.Unlock()
		v.ask(0.1)
		waitLevel(t, d, -20)
		time.Sleep(20 * time.Millisecond)
		if v.samples() != 1 {
			t.Errorf("samples at %v, want 1: the DAC got there", v.samples())
		}
		// One that takes longer has the samples down until it's there, not
		// after.
		d.mu.Lock()
		d.volume.lag = 3 * levelReads
		d.mu.Unlock()
		v.ask(0.03)
		waitLevel(t, d, -30.5)
		waitUntil(t, "the samples up once the DAC is there", func() bool { return v.samples() == 1 && d.settled() })
		// It goes no lower than -30 dB, whatever its range tells.
		d.mu.Lock()
		d.volume.lag, d.volume.min = 0, -30*256
		d.mu.Unlock()
		v.ask(0.01)
		waitUntil(t, "10 dB in the samples, of 40, 30 on the DAC", func() bool { return math.Abs(20*math.Log10(v.samples())+10) < 0.6 })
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
		_, v := heldVolume(t, d.holder(), d, 1)
		defer v.stream.close()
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
		x, v := heldVolume(t, h, d, 0.1)
		d.unplug()
		v.ask(0.5)
		_ = v.stream.close()
		if v.failing.Load() {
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
		x, v := heldVolume(t, h, d, 0.1)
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
		_ = v.stream.close()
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
			x, v, err := openHeld(t, h, d, 1)
			if v != nil {
				_ = v.stream.close()
			}
			h.drop(x)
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
