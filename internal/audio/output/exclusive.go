package output

// Exclusive mode (#658, #659): a stream that has its output device to
// itself, so that what it renders reaches the device as it is, with no
// mixing and no conversion by the system: WASAPI's exclusive mode on
// Windows, Core Audio's hog mode on macOS, and a card's raw ALSA device on
// Linux. What it does apart from the system's calls is here, so that
// tests run it on every system: the formats it asks the device for, how
// it packs its samples into them, and the device's own volume.

import (
	"encoding/binary"
	"errors"
	"fmt"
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
	// ErrExclusiveShared is why an Exclusive stream plays shared on a
	// device of Linux's sound server, PulseAudio or PipeWire, which mixes
	// what every app plays on it: a SoundServer error tells it.
	ErrExclusiveShared = errors.New("output: the sound server shares the device")
)

// SoundServer is why an Exclusive stream on Linux plays through the sound
// server (#659): the device it asks for is one of the server's, which the
// server shares, or the server holds the card of the raw device it asks
// for, as ErrExclusiveShared and ErrExclusiveBusy tell.
type SoundServer struct {
	// Name is the server's: "PipeWire" or "PulseAudio".
	Name string
	// Holds is set while the server holds the card of the raw device the
	// stream asks for, which it then plays through the server on.
	Holds bool
	// Rate is the rate the card under the server's device plays at, as
	// ALSA tells it, in Hz: 0 while it doesn't, as for a device of no
	// card.
	Rate int
}

func (e *SoundServer) Error() string {
	switch {
	case e.Holds:
		return fmt.Sprintf("output: %s holds the card", e.Name)
	case e.Rate > 0:
		return fmt.Sprintf("output: %s shares the device, at %d Hz", e.Name, e.Rate)
	}
	return fmt.Sprintf("output: %s shares the device", e.Name)
}

// Is reports whether e is ErrExclusiveBusy, while the server holds the
// card, or else ErrExclusiveShared.
func (e *SoundServer) Is(target error) bool {
	return e.Holds && target == ErrExclusiveBusy || !e.Holds && target == ErrExclusiveShared
}

// Mode is how a stream that asks for its device to itself plays, as
// Options.Mode tells it.
type Mode struct {
	// Exclusive is set while the stream has the device to itself: what
	// render makes reaches it as it is, in samples of Bits, floating-point
	// while Float.
	Exclusive bool
	// Bits is the bits of a sample the device takes while Exclusive: 16,
	// 24 or 32, or, on an ASIO driver, 18, 20, or 64 for floats.
	Bits int
	// Float is set while the device takes floating-point samples, of 32
	// bits, or of 64 on an ASIO driver.
	Float bool
	// Rate is the stream's sample rate, in Hz, which render makes: the
	// one Options ask for, or, on a device to itself that doesn't take
	// it, the one of exclusiveRates it takes.
	Rate int
	// Channels is the channels the device plays: 2, or Surround.
	Channels int
	// Outputs is the outputs of the ASIO driver the stream asks for, as
	// the driver told them while the stream opened it, its fallback too:
	// 0 before it did, and on other devices (#928).
	Outputs int
	// DeviceVolume is set while the device plays the volume itself, as
	// Stream.SetDeviceVolume sets it: what render makes then stays at full
	// scale, which the device's own volume turns down.
	DeviceVolume bool
	// SamplesDown is set, beside DeviceVolume, while the device doesn't
	// play the whole volume, as MixMusic's own driver of USB DACs has it
	// (#1209) for a DAC that doesn't go as quiet as asked, or whose volume
	// failed: the samples are turned down for the rest.
	SamplesDown bool
	// USB is the version of the USB Audio Class of the DAC that MixMusic's
	// own driver plays to on Android (#1209), 1 or 2, while it plays
	// through the driver: 0 elsewhere. Media is then the share of the steps
	// of Android's media volume it plays at, times MixMusic's own: 1 at the
	// top, where the sound is bit-perfect, at MixMusic's full volume, on a
	// DAC with no volume of its own.
	USB   int
	Media float64
	// Shared is why the stream doesn't have the device it asks for to
	// itself: an error that wraps ErrExclusiveBusy, ErrExclusiveRefused,
	// ErrExclusiveFormat or ErrExclusiveShared, a SoundServer on Linux, an
	// AndroidMixer, ErrUSBAsking or ErrUSBRefused on Android, or the
	// system's own. The stream plays shared on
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
// containers of size bits, little-endian, integers but where float, in
// the top of their container but where low.
type sampleFormat struct {
	bits, size int
	float, low bool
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
	// low24Samples are 24 bits in the bottom of 32, as ALSA's S24_LE has
	// them; low16Samples, low18Samples and low20Samples 16, 18 and 20,
	// as some ASIO drivers take them (#928).
	low24Samples = sampleFormat{bits: 24, size: 32, low: true}
	low16Samples = sampleFormat{bits: 16, size: 32, low: true}
	low18Samples = sampleFormat{bits: 18, size: 32, low: true}
	low20Samples = sampleFormat{bits: 20, size: 32, low: true}
	// float64Samples are floating-point samples of 64 bits, as some ASIO
	// drivers take them.
	float64Samples = sampleFormat{bits: 64, size: 64, float: true}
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

// rawFormats returns the formats of formatsFor(bits) as a card's raw
// ALSA device takes them, in turn: 24 bits in the bottom of 32, as its
// S24_LE has them, for those in the top.
func rawFormats(bits int) []sampleFormat {
	out := formatsFor(bits)
	for i, f := range out {
		if f == int24Samples {
			out[i] = low24Samples
		}
	}
	return out
}

// choose returns the format and the rate a stream that has its device to
// itself plays at, asked for rate in one of formats: at the first of
// exclusiveRates(rate) the device takes, as takes tells, the first of
// formats it takes at it.
func choose(rate int, formats []sampleFormat, takes func(f sampleFormat, rate int) bool) (sampleFormat, int, bool) {
	for _, r := range exclusiveRates(rate) {
		for _, f := range formats {
			if takes(f, r) {
				return f, r, true
			}
		}
	}
	return sampleFormat{}, 0, false
}

// listedFormat is a format a device lists that it takes, as a Mac's
// device's stream lists its physical formats: of channels, in samples of
// bits in containers of size bits, integers or floats, at the rates from
// least to most.
type listedFormat struct {
	channels, bits, size int
	float                bool
	least, most          float64
}

// takes reports whether l is f at rate, of channels.
func (l listedFormat) takes(f sampleFormat, channels, rate int) bool {
	return l.float == f.float && l.channels == channels && l.bits == f.bits && l.size == f.size &&
		l.least <= float64(rate) && float64(rate) <= l.most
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
// copied as they are, widened for 64 bits. Samples in the bottom of 32
// bits fill the top ones with their sign. dst holds f.bytes() for each
// sample of src.
func pack(dst []byte, src []float32, f sampleFormat, d *dither) {
	switch {
	case f.float && f.size == 64:
		for i, v := range src {
			binary.LittleEndian.PutUint64(dst[8*i:], math.Float64bits(float64(v)))
		}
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
			n := quantize(x, 16)
			if f.low {
				binary.LittleEndian.PutUint32(dst[4*i:], uint32(n))
			} else {
				binary.LittleEndian.PutUint16(dst[2*i:], uint16(int16(n)))
			}
		}
	case f.low:
		scale := float64(int64(1) << (f.bits - 1))
		for i, v := range src {
			binary.LittleEndian.PutUint32(dst[4*i:], uint32(quantize(float64(v)*scale, f.bits)))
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

// packChannel packs the samples of the channel ch of frames, of channels
// interleaved, into dst, in format f, as pack does those of a channel,
// through scratch, which holds those samples: as an ASIO driver takes
// them, a buffer for each channel (#928).
func packChannel(dst []byte, frames []float32, ch, channels int, f sampleFormat, scratch []float32, d *dither) {
	n := len(frames) / channels
	scratch = scratch[:n]
	for i := range scratch {
		scratch[i] = frames[i*channels+ch]
	}
	pack(dst, scratch, f, d)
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

// volumeControl is a device's own volume, as a system sets it, which an
// ownVolume drives.
type volumeControl interface {
	// setLevel sets the level of each of the device's channels, in dB,
	// and returns the level its loudest took, as the device reads it
	// back, rounded to its steps: db where it doesn't tell.
	setLevel(db float64) float64
	// setMute mutes the device, or unmutes it.
	setMute(on bool)
	// restore gives each of the device's channels the level it had as
	// the stream opened, and lets the control go. It reports whether the
	// device took it: false where it isn't there, as once unplugged.
	restore() bool
}

// ownVolume is the volume of a device that has one of its own, which a
// stream that has the device to itself plays at, as the volume bar moves
// it: what it was as the stream opened, which it gets again as the stream
// closes, and what the stream set.
type ownVolume struct {
	c volumeControl
	r volumeRange
	// had and hadMute are the level and the mute the device had, the
	// level of its loudest channel; muted is set while the stream muted
	// it, which it wasn't.
	had     float64
	hadMute bool
	muted   bool
	// gain is the gain of the volume the stream set last, -1 before, and
	// left the level the device took last, in dB, had before.
	gain     float64
	left     float64
	restored bool
	// back is whether the device took back the level it had.
	back bool
}

// newOwnVolume returns the volume of a device whose control c moves it in
// the range r, which is at had dB, muted for hadMute.
func newOwnVolume(c volumeControl, r volumeRange, had float64, hadMute bool) *ownVolume {
	return &ownVolume{c: c, r: r, had: had, hadMute: hadMute, gain: -1, left: had}
}

// open sets the device's volume for the gain of the volume as the stream
// opens: never above the level it had.
func (v *ownVolume) open(gain float64) {
	db, mute := v.r.openLevel(gain, v.had)
	v.apply(db, mute)
	v.gain = gain
}

// set sets the device's volume for the gain of the volume, unless it was
// set so last.
func (v *ownVolume) set(gain float64) {
	if gain == v.gain {
		return
	}
	db, mute := v.r.level(gain)
	v.apply(db, mute)
	v.gain = gain
}

// apply sets the device's level to db, and mutes it for mute, or unmutes
// it if the stream muted it.
func (v *ownVolume) apply(db float64, mute bool) {
	v.left = v.c.setLevel(db)
	switch {
	case mute && !v.hadMute && !v.muted:
		v.c.setMute(true)
		v.muted = true
	case !mute && v.muted:
		v.c.setMute(false)
		v.muted = false
	}
}

// restore gives the device the volume it had as the stream opened, once,
// and reports whether the device took it: false where it isn't there.
func (v *ownVolume) restore() bool {
	if v.restored {
		return v.back
	}
	v.restored = true
	if v.muted {
		v.c.setMute(false)
		v.muted = false
	}
	v.back = v.c.restore()
	return v.back
}
