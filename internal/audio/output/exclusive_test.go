package output

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"
)

// TestExclusiveRates checks the rates an exclusive stream asks a device
// for, in turn (#657): the one asked first, then the higher ones of its
// family, then the other standard rates, the nearest first, each once.
func TestExclusiveRates(t *testing.T) {
	for _, c := range []struct {
		rate int
		want []int
	}{
		{44100, []int{44100, 88200, 176400, 352800, 705600, 48000, 96000, 192000, 384000, 768000}},
		{48000, []int{48000, 96000, 192000, 384000, 768000, 44100, 88200, 176400, 352800, 705600}},
		{96000, []int{96000, 192000, 384000, 768000, 88200, 48000, 44100, 176400, 352800, 705600}},
		{768000, []int{768000, 705600, 384000, 352800, 192000, 176400, 96000, 88200, 48000, 44100}},
		// A rate of no family: the nearest, the higher of two as near.
		{22050, []int{22050, 44100, 88200, 176400, 352800, 705600, 48000, 96000, 192000, 384000, 768000}},
		{32000, []int{32000, 44100, 48000, 88200, 96000, 176400, 192000, 352800, 384000, 705600, 768000}},
		{46050, []int{46050, 48000, 44100, 88200, 96000, 176400, 192000, 352800, 384000, 705600, 768000}},
	} {
		if got := exclusiveRates(c.rate); !slices.Equal(got, c.want) {
			t.Errorf("%d Hz: %v, want %v", c.rate, got, c.want)
		}
	}
	if got := rateOf(0); got != Rate {
		t.Errorf("rateOf(0) = %d, want Rate", got)
	}
}

// TestFormatsFor checks the formats an exclusive stream asks a device for,
// in turn: the narrowest integers that hold a track's samples first, then
// wider ones, floats, and 16 bits last; floats first for floats.
func TestFormatsFor(t *testing.T) {
	for _, c := range []struct {
		bits  int
		first sampleFormat
	}{
		{0, float32Samples},
		{8, int16Samples},
		{16, int16Samples},
		{20, int24Samples},
		{24, int24Samples},
		{32, int32Samples},
	} {
		got := formatsFor(c.bits)
		if len(got) != 5 || got[0] != c.first {
			t.Errorf("%d bits: %v", c.bits, got)
		}
		seen := map[sampleFormat]bool{}
		for _, f := range got {
			if seen[f] {
				t.Errorf("%d bits: %v twice in %v", c.bits, f, got)
			}
			seen[f] = true
		}
		if c.bits > 16 && got[len(got)-1] != int16Samples {
			t.Errorf("%d bits: 16 bits, which cut them, aren't last: %v", c.bits, got)
		}
	}
}

// TestChooseListed checks the format and the rate a stream that has a
// Mac's device to itself sets, of those the device lists (#659): the
// track's rate where a format of it holds the track's samples, in the
// narrowest integers that do, else a rate of its family, else the
// nearest; floats for floats, or where the device lists nothing else, as
// its built-in speakers do; never formats of other channels.
func TestChooseListed(t *testing.T) {
	dac := []listedFormat{
		{channels: 2, bits: 32, size: 32, float: true, least: 44100, most: 192000},
		{channels: 2, bits: 24, size: 32, least: 44100, most: 192000},
		{channels: 2, bits: 16, size: 16, least: 44100, most: 96000},
		{channels: 8, bits: 32, size: 32, least: 44100, most: 384000},
	}
	speakers := []listedFormat{{channels: 2, bits: 32, size: 32, float: true, least: 48000, most: 48000}}
	for _, c := range []struct {
		device     []listedFormat
		bits, rate int
		want       sampleFormat
		at         int
	}{
		{dac, 16, 44100, int16Samples, 44100},
		{dac, 24, 96000, int24Samples, 96000},
		{dac, 16, 192000, int24Samples, 192000},
		{dac, 0, 48000, float32Samples, 48000},
		{dac, 32, 48000, float32Samples, 48000},
		{dac, 24, 384000, int24Samples, 192000},
		{dac, 16, 22050, int16Samples, 44100},
		{speakers, 16, 44100, float32Samples, 48000},
	} {
		f, r, ok := choose(c.rate, formatsFor(c.bits), func(f sampleFormat, r int) bool {
			return slices.ContainsFunc(c.device, func(l listedFormat) bool { return l.takes(f, 2, r) })
		})
		if !ok || f != c.want || r != c.at {
			t.Errorf("%d bits at %d Hz: %+v at %d Hz, %v; want %+v at %d Hz", c.bits, c.rate, f, r, ok, c.want, c.at)
		}
	}
	if _, _, ok := choose(44100, formatsFor(16), func(f sampleFormat, r int) bool {
		return listedFormat{channels: 6, bits: 16, size: 16, least: 44100, most: 48000}.takes(f, 2, r)
	}); ok {
		t.Error("chose a format of other channels")
	}
}

// TestRawFormats checks the formats a stream asks a card's raw ALSA
// device for: those of formatsFor, in turn, 24 bits in the bottom of 32.
func TestRawFormats(t *testing.T) {
	for _, bits := range []int{0, 16, 24, 32} {
		got, want := rawFormats(bits), formatsFor(bits)
		for i := range want {
			if want[i] == int24Samples {
				want[i] = low24Samples
			}
		}
		if !slices.Equal(got, want) || slices.Contains(got, int24Samples) {
			t.Errorf("%d bits: %v", bits, got)
		}
	}
}

// TestSoundServer checks why a stream on Linux plays through the sound
// server: busy while it holds the card, else shared, at the card's rate.
func TestSoundServer(t *testing.T) {
	holds := error(&SoundServer{Name: "PipeWire", Holds: true})
	if !errors.Is(holds, ErrExclusiveBusy) || errors.Is(holds, ErrExclusiveShared) {
		t.Errorf("%v isn't busy", holds)
	}
	shares := error(&SoundServer{Name: "PipeWire", Rate: 44100})
	if !errors.Is(shares, ErrExclusiveShared) || errors.Is(shares, ErrExclusiveBusy) {
		t.Errorf("%v isn't shared", shares)
	}
	if a, b := (Mode{Shared: shares}), (Mode{Shared: &SoundServer{Name: "PipeWire", Rate: 48000}}); a.Equal(b) {
		t.Errorf("modes at 44.1 and 48 kHz are equal")
	}
}

// TestPackExact checks that samples a device's integers hold reach it as
// they are: those of a track of 16 bits in 16, 24 and 32 bits, with no
// dither, and those of 24 bits in 24 and 32, packed or not.
func TestPackExact(t *testing.T) {
	var d dither
	sixteen := []int32{0, 1, -1, 12345, -12345, 32767, -32768}
	src := make([]float32, len(sixteen))
	for i, n := range sixteen {
		src[i] = float32(n) / (1 << 15)
	}
	b := make([]byte, 4*len(src))
	pack(b, src, int16Samples, &d)
	for i, n := range sixteen {
		if got := int16(binary.LittleEndian.Uint16(b[2*i:])); int32(got) != n {
			t.Errorf("16 in 16 bits: %d became %d", n, got)
		}
	}
	pack(b, src, int24Samples, &d)
	for i, n := range sixteen {
		if got := int32(binary.LittleEndian.Uint32(b[4*i:])) >> 8; got != n<<8 {
			t.Errorf("16 in 24 bits: %d became %d", n<<8, got)
		}
	}
	pack(b, src, int32Samples, &d)
	for i, n := range sixteen {
		if got := int32(binary.LittleEndian.Uint32(b[4*i:])); got != n<<16 {
			t.Errorf("16 in 32 bits: %d became %d", n<<16, got)
		}
	}
	twentyFour := []int32{0, 1, -1, 4321987, -4321987, 1<<23 - 1, -1 << 23}
	for i, n := range twentyFour {
		src[i] = float32(n) / (1 << 23)
	}
	pack(b, src, packed24Samples, &d)
	for i, n := range twentyFour {
		got := int32(uint32(b[3*i])|uint32(b[3*i+1])<<8|uint32(b[3*i+2])<<16) << 8 >> 8
		if got != n {
			t.Errorf("24 in packed 24 bits: %d became %d", n, got)
		}
	}
	pack(b, src, int24Samples, &d)
	for i, n := range twentyFour {
		if got := int32(binary.LittleEndian.Uint32(b[4*i:])) >> 8; got != n {
			t.Errorf("24 in 24 bits: %d became %d", n, got)
		}
	}
	pack(b, src, low24Samples, &d)
	for i, n := range twentyFour {
		if got := int32(binary.LittleEndian.Uint32(b[4*i:])); got != n {
			t.Errorf("24 in the low 24 bits of 32: %d became %d", n, got)
		}
	}
	pack(b, src, float32Samples, &d)
	for i, v := range src {
		if got := math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])); got != v {
			t.Errorf("floats: %v became %v", v, got)
		}
	}
}

// TestPackDither checks that samples cut to 16 bits are dithered, at most
// a step from where they'd round either way, and that silence stays
// silent; and that every format clips what is beyond full scale.
func TestPackDither(t *testing.T) {
	var d dither
	src := make([]float32, 4096)
	for i := range src {
		src[i] = float32(0.25 + 0.3/(1<<15)*float64(i%7)/7)
	}
	b := make([]byte, 2*len(src))
	pack(b, src, int16Samples, &d)
	seen := map[int16]bool{}
	for i, v := range src {
		got := int16(binary.LittleEndian.Uint16(b[2*i:]))
		seen[got] = true
		if diff := float64(got) - float64(v)*(1<<15); math.Abs(diff) > 1.5 {
			t.Fatalf("%v became %d, %.2f steps away", v, got, diff)
		}
	}
	if len(seen) < 2 {
		t.Errorf("no dither: every sample became %v", seen)
	}
	silence := make([]float32, 64)
	pack(b, silence, int16Samples, &d)
	for i := range silence {
		if b[2*i] != 0 || b[2*i+1] != 0 {
			t.Fatalf("silence became noise: %x", b[:2*len(silence)])
		}
	}

	loud := []float32{1.5, -1.5, 1}
	tops := map[sampleFormat][2]int64{
		int16Samples:    {1<<15 - 1, -1 << 15},
		int24Samples:    {1<<23 - 1, -1 << 23},
		low24Samples:    {1<<23 - 1, -1 << 23},
		packed24Samples: {1<<23 - 1, -1 << 23},
		int32Samples:    {1<<31 - 1, -1 << 31},
	}
	for f, top := range tops {
		out := make([]byte, f.bytes()*len(loud))
		pack(out, loud, f, &d)
		for i, want := range []int64{top[0], top[1], top[0]} {
			if got := sampleAt(out, f, i); got != want {
				t.Errorf("%+v: %v became %d, want %d", f, loud[i], got, want)
			}
		}
	}
}

// sampleAt reads the sample i of b, in format f, as an integer of its bits.
func sampleAt(b []byte, f sampleFormat, i int) int64 {
	switch {
	case f.bits == 16:
		return int64(int16(binary.LittleEndian.Uint16(b[2*i:])))
	case f.size == 24:
		return int64(int32(uint32(b[3*i])|uint32(b[3*i+1])<<8|uint32(b[3*i+2])<<16) << 8 >> 8)
	case f.low:
		return int64(int32(binary.LittleEndian.Uint32(b[4*i:])))
	case f.bits == 24:
		return int64(int32(binary.LittleEndian.Uint32(b[4*i:])) >> 8)
	}
	return int64(int32(binary.LittleEndian.Uint32(b[4*i:])))
}

// TestVolumeLevel checks the level of a device's own volume for the gain
// of the volume: in dB, in the device's range, never above full scale,
// muted at none; and that opening never raises it.
func TestVolumeLevel(t *testing.T) {
	r := volumeRange{min: -65.25, max: 0}
	for _, c := range []struct {
		gain float64
		db   float64
		mute bool
	}{
		{1, 0, false},
		{0.5, 20 * math.Log10(0.5), false},
		{0.0001, -65.25, false},
		{0, -65.25, true},
	} {
		db, mute := r.level(c.gain)
		if math.Abs(db-c.db) > 1e-9 || mute != c.mute {
			t.Errorf("gain %v: %v dB, mute %v; want %v dB, %v", c.gain, db, mute, c.db, c.mute)
		}
	}
	if db, _ := (volumeRange{min: -20, max: 12}).level(1); db != 0 {
		t.Errorf("a device of 12 dB above full scale plays the volume at full at %v dB", db)
	}
	if db, _ := r.openLevel(1, -30); db != -30 {
		t.Errorf("opening raised the device's volume from -30 to %v dB", db)
	}
	if db, _ := r.openLevel(0.1, -10); math.Abs(db+20) > 1e-9 {
		t.Errorf("opening at the gain 0.1 set the device's volume to %v dB", db)
	}
}

// fakeVolume is a device's own volume, of one level for all its channels,
// that a test reads: one that rounds a level down to its step, where it has
// one, and one that is gone, as unplugged, takes nothing back.
type fakeVolume struct {
	level    float64
	mute     bool
	had      float64
	step     float64
	gone     bool
	sets     int
	restored bool
}

func (f *fakeVolume) setLevel(db float64) float64 {
	if f.step > 0 {
		db = math.Floor(db/f.step) * f.step
	}
	f.level = db
	f.sets++
	return db
}

func (f *fakeVolume) setMute(on bool) { f.mute = on }

func (f *fakeVolume) restore() bool {
	f.restored = true
	if f.gone {
		return false
	}
	f.level = f.had
	return true
}

// TestOwnVolume checks the volume of a device that has one of its own, as
// a stream that has the device to itself plays at it: opening never raises
// it, the volume bar then moves it up to full scale, none mutes it,
// setting the same gain again sets nothing, and closing gives it back the
// level and the mute it had, once.
func TestOwnVolume(t *testing.T) {
	f := &fakeVolume{level: -20, had: -20}
	v := newOwnVolume(f, volumeRange{min: -60, max: 6}, -20, false)
	v.open(1)
	if f.level != -20 || f.mute {
		t.Fatalf("opened at the gain 1: %v dB, mute %v; want -20 dB, as it was", f.level, f.mute)
	}
	v.set(0.8)
	v.set(1)
	if f.sets != 3 || f.level != 0 {
		t.Errorf("the bar moved to full: %v dB after %d sets, want 0 dB, never above", f.level, f.sets)
	}
	v.set(1)
	if f.sets != 3 {
		t.Errorf("the same gain set the level again: %d sets", f.sets)
	}
	v.set(0)
	if !f.mute || f.level != -60 {
		t.Errorf("the bar at none: %v dB, mute %v", f.level, f.mute)
	}
	v.set(0.5)
	if f.mute || math.Abs(f.level-20*math.Log10(0.5)) > 1e-9 {
		t.Errorf("the bar at half: %v dB, mute %v", f.level, f.mute)
	}
	v.set(0)
	v.restore()
	v.restore()
	if !f.restored || f.level != -20 || f.mute {
		t.Errorf("closed: %v dB, mute %v, restored %v", f.level, f.mute, f.restored)
	}

	// A device muted as the stream opened stays so: the stream never
	// unmutes what it didn't mute.
	g := &fakeVolume{level: -10, had: -10, mute: true}
	w := newOwnVolume(g, volumeRange{min: -60, max: 0}, -10, true)
	w.open(0)
	w.set(0.5)
	w.restore()
	if !g.mute {
		t.Errorf("a device muted before the stream was unmuted")
	}
}
