package output

// Exclusive mode (#658): a stream that has its output device to itself,
// so that what it renders reaches the device as it is, with no mixing and
// no conversion by the system, as WASAPI's exclusive mode has it on
// Windows. What it does apart from the system's calls is here, so that
// tests run it on every system: the formats it asks the device for, how
// it packs its samples into them, and the device's own volume.

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

var (
	// ErrExclusiveBusy is why an Exclusive stream plays shared while
	// another app has the device to itself.
	ErrExclusiveBusy = errors.New("output: another app has the device to itself")
	// ErrExclusiveRefused is why an Exclusive stream plays shared on a
	// device that lets no app have it to itself, as on Windows while its
	// "Allow applications to take exclusive control of this device" box
	// is cleared.
	ErrExclusiveRefused = errors.New("output: the device lets no app have it to itself")
	// ErrExclusiveFormat is why an Exclusive stream plays shared on a
	// device that takes none of the formats the stream asks for, at any
	// of the rates it asks for.
	ErrExclusiveFormat = errors.New("output: the device takes no format the stream can play")
)

// Mode is how a stream that asks for its device to itself plays, as
// Options.Mode tells it.
type Mode struct {
	// Exclusive is set while the stream has the device to itself: what
	// render makes reaches it as it is, in samples of Bits, floating-point
	// while Float.
	Exclusive bool
	// Bits is the bits of a sample the device takes while Exclusive: 16,
	// 24 or 32.
	Bits int
	// Float is set while the device takes floating-point samples, of 32
	// bits.
	Float bool
	// Rate is the stream's sample rate, in Hz, which render makes: the
	// one Options ask for, or, on a device to itself that doesn't take
	// it, the one of exclusiveRates it takes.
	Rate int
	// Channels is the channels the device plays: 2, or Surround.
	Channels int
	// DeviceVolume is set while the device plays the volume itself, as
	// Stream.SetDeviceVolume sets it: what render makes then stays at full
	// scale, which the device's own volume turns down.
	DeviceVolume bool
	// Shared is why the stream doesn't have the device it asks for to
	// itself: an error that wraps ErrExclusiveBusy, ErrExclusiveRefused or
	// ErrExclusiveFormat, or the system's own. The stream plays shared on
	// that device, or, where it can't, as while another app has it, on the
	// default device (Options.Moved tells it). It is nil while Exclusive,
	// and while the device asked for isn't there.
	Shared error
}

// Equal reports whether m and n tell the same, their reasons alike.
func (m Mode) Equal(n Mode) bool {
	sm, sn := m.Shared, n.Shared
	m.Shared, n.Shared = nil, nil
	return m == n && (sm == nil) == (sn == nil) && (sm == nil || sm.Error() == sn.Error())
}

// sampleFormat is a format of samples a device may take: of bits, in
// containers of size bits, little-endian, integers but where float.
type sampleFormat struct {
	bits, size int
	float      bool
}

var (
	int16Samples = sampleFormat{bits: 16, size: 16}
	// int24Samples are 24 bits in the top of 32, as most devices of 24
	// bits take them, and packed24Samples are packed in 3 bytes, as some
	// USB devices do.
	int24Samples    = sampleFormat{bits: 24, size: 32}
	packed24Samples = sampleFormat{bits: 24, size: 24}
	int32Samples    = sampleFormat{bits: 32, size: 32}
	float32Samples  = sampleFormat{bits: 32, size: 32, float: true}
)

// bytes is the size of a sample, in bytes.
func (f sampleFormat) bytes() int { return f.size / 8 }

// formatsFor returns the formats an Exclusive stream asks a device for,
// in turn, for samples of bits, 0 for floating-point ones or none known:
// the narrowest integers that hold them, then wider ones, then floats,
// then 16 bits, which are dithered; for floats, floats first, then the
// widest integers. Integers of 16 or 24 bits hold the engine's samples of
// a track of as many bits exactly, which it renders as floats.
func formatsFor(bits int) []sampleFormat {
	switch {
	case bits <= 0:
		return []sampleFormat{float32Samples, int32Samples, int24Samples, packed24Samples, int16Samples}
	case bits <= 16:
		return []sampleFormat{int16Samples, int24Samples, packed24Samples, int32Samples, float32Samples}
	case bits <= 24:
		return []sampleFormat{int24Samples, packed24Samples, int32Samples, float32Samples, int16Samples}
	}
	return []sampleFormat{int32Samples, float32Samples, int24Samples, packed24Samples, int16Samples}
}

// exclusiveRates returns the rates an Exclusive stream asks a device for,
// in turn, for rate, the one its Options ask (#657): rate itself, then the
// higher rates of its family among Rates, its doubles, as 88.2 and 176.4
// kHz for 44.1 kHz, then the others of Rates, the nearest first, and the
// higher of two as near. Its first other than rate is the rate a track of
// rate plays at where the device takes none of its family.
func exclusiveRates(rate int) []int {
	out := []int{rate}
	for r := 2 * rate; r <= Rates[len(Rates)-1]; r *= 2 {
		if slices.Contains(Rates[:], r) {
			out = append(out, r)
		}
	}
	var rest []int
	for _, r := range Rates {
		if !slices.Contains(out, r) {
			rest = append(rest, r)
		}
	}
	slices.SortStableFunc(rest, func(a, b int) int {
		if da, db := abs(a-rate), abs(b-rate); da != db {
			return da - db
		}
		return b - a
	})
	return append(out, rest...)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// dither is the noise of triangular distribution, of one step of 16 bits
// either way at most, that packing into 16 bits adds to samples that 16
// bits don't hold: a xorshift generator, which needs no lock, as one
// stream's goroutine packs.
type dither struct{ state uint64 }

// uniform returns a number from 0 to 1.
func (d *dither) uniform() float64 {
	if d.state == 0 {
		d.state = 0x9E3779B97F4A7C15
	}
	d.state ^= d.state << 13
	d.state ^= d.state >> 7
	d.state ^= d.state << 17
	return float64(d.state>>11) / (1 << 53)
}

// tpdf returns the next noise, in steps.
func (d *dither) tpdf() float64 { return d.uniform() - d.uniform() }

// onGrid reports whether 16 bits hold every sample of src as it is: a
// track of 16 bits, as the engine renders it untouched.
func onGrid(src []float32) bool {
	for _, v := range src {
		x := float64(v) * (1 << 15)
		if x != math.Trunc(x) || x < -(1<<15) || x >= 1<<15 {
			return false
		}
	}
	return true
}

// pack writes the samples of src into dst, in format f: rounded to the
// nearest step of its bits, and clipped, but for 16 bits that don't hold
// them, which are dithered first, as a cut to 16 bits is. Floats are
// copied as they are. dst holds f.bytes() for each sample of src.
func pack(dst []byte, src []float32, f sampleFormat, d *dither) {
	switch {
	case f.float:
		for i, v := range src {
			binary.LittleEndian.PutUint32(dst[4*i:], math.Float32bits(v))
		}
	case f.bits == 16:
		exact := onGrid(src)
		for i, v := range src {
			x := float64(v) * (1 << 15)
			if !exact {
				x += d.tpdf()
			}
			binary.LittleEndian.PutUint16(dst[2*i:], uint16(int16(quantize(x, 16))))
		}
	case f.bits == 24 && f.size == 24:
		for i, v := range src {
			n := uint32(quantize(float64(v)*(1<<23), 24))
			dst[3*i], dst[3*i+1], dst[3*i+2] = byte(n), byte(n>>8), byte(n>>16)
		}
	case f.bits == 24:
		for i, v := range src {
			binary.LittleEndian.PutUint32(dst[4*i:], uint32(quantize(float64(v)*(1<<23), 24)<<8))
		}
	default:
		for i, v := range src {
			binary.LittleEndian.PutUint32(dst[4*i:], uint32(quantize(float64(v)*(1<<31), 32)))
		}
	}
}

// quantize rounds x to the nearest integer of bits, clipped.
func quantize(x float64, bits int) int32 {
	top := float64(int64(1)<<(bits-1)) - 1
	x = math.RoundToEven(x)
	switch {
	case x > top:
		return int32(top)
	case x < -top-1:
		return int32(-top - 1)
	case math.IsNaN(x):
		return 0
	}
	return int32(x)
}

// volumeRange is the range of a device's own volume, in dB, as the device
// tells it.
type volumeRange struct{ min, max float64 }

// level returns the level of the device's volume, in dB, for the gain of
// the volume, from 0 to 1: in the device's range, at most 0 dB, which is
// full scale, so that the volume never plays louder on the device than at
// full; and whether the device should be muted, for none.
func (r volumeRange) level(gain float64) (db float64, mute bool) {
	top := min(r.max, 0)
	if gain <= 0 || math.IsNaN(gain) {
		return r.min, true
	}
	return min(max(20*math.Log10(gain), r.min), top), false
}

// openLevel returns the level the device's volume takes as a stream opens
// on it, for the gain of the volume: as level gives it, but never above
// the level it had, so that opening never raises it.
func (r volumeRange) openLevel(gain, had float64) (db float64, mute bool) {
	db, mute = r.level(gain)
	return min(db, had), mute
}
