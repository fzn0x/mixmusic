//go:build darwin && !ios && (amd64 || arm64)

package output

// Core Audio's hog mode (#659): a stream that has a Mac's output device to
// itself takes it in hog mode, which leaves its IO to MixMusic's process
// alone, and sets its nominal rate and the physical format of its output
// stream to the track's: one of the rates the device lists, in the
// narrowest integers of 16, 24 or 32 bits that hold the track's samples,
// else floats, as on Windows, which it reads back. The stream's Audio
// Queue then plays on it at that rate, in the process that has it: Core
// Audio turns the queue's floats into the device's integers, which a
// track of as many bits or fewer goes through as it is. The device's own volume, where it
// has one, plays the volume. As the stream stops, the device gets back its
// rate, its format and its volume, and hog mode goes.

import (
	"fmt"
	"math"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// The properties of hog mode, of a device's rate, its streams, their
	// physical formats, and its volume: 'oink', 'nsrt', 'stm#', 'pft ',
	// 'pfta', 'vold', 'vdb#' and 'mute'.
	kAudioDevicePropertyHogMode                  = 0x6F696E6B
	kAudioDevicePropertyNominalSampleRate        = 0x6E737274
	kAudioDevicePropertyStreams                  = 0x73746D23
	kAudioStreamPropertyPhysicalFormat           = 0x70667420
	kAudioStreamPropertyAvailablePhysicalFormats = 0x70667461
	kAudioDevicePropertyVolumeDecibels           = 0x766F6C64
	kAudioDevicePropertyVolumeRangeDecibels      = 0x76646223
	kAudioDevicePropertyMute                     = 0x6D757465

	kAudioFormatFlagIsSignedInteger  = 0x4
	kAudioFormatFlagIsNonInterleaved = 0x20

	// settleFor is how long a device takes to play at the format and the
	// rate it was given, which Core Audio sets beside the caller.
	settleFor = time.Second
)

// audioStreamRangedDescription is AudioStreamRangedDescription: a format a
// stream lists, at the rates of its range.
type audioStreamRangedDescription struct {
	format      audioStreamBasicDescription
	least, most float64
}

var (
	hogOnce sync.Once
	hogErr  error
	// hogs are the UIDs of the devices a stream of this process has to
	// itself: hog mode is the process's, which a second stream mustn't
	// take as its own.
	hogs sync.Map

	audioObjectSetPropertyData    func(object uint32, addr *audioObjectPropertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size uint32, data unsafe.Pointer) int32
	audioObjectIsPropertySettable func(object uint32, addr *audioObjectPropertyAddress, settable *uint8) int32
	audioObjectHasProperty        func(object uint32, addr *audioObjectPropertyAddress) bool
)

// loadHog loads what of Core Audio sets a device's properties.
func loadHog() error {
	hogOnce.Do(func() {
		if err := loadCoreFoundation(); err != nil {
			hogErr = err
			return
		}
		ca, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			hogErr = fmt.Errorf("output: CoreAudio: %w", err)
			return
		}
		purego.RegisterLibFunc(&audioObjectSetPropertyData, ca, "AudioObjectSetPropertyData")
		purego.RegisterLibFunc(&audioObjectIsPropertySettable, ca, "AudioObjectIsPropertySettable")
		purego.RegisterLibFunc(&audioObjectHasProperty, ca, "AudioObjectHasProperty")
	})
	return hogErr
}

// getProperty reads a property of an object, of the size of v.
func getProperty[T any](object, selector, scope, element uint32, v *T) bool {
	addr := audioObjectPropertyAddress{selector, scope, element}
	size := uint32(unsafe.Sizeof(*v))
	return audioObjectGetPropertyData(object, &addr, 0, nil, &size, unsafe.Pointer(v)) == 0 && size == uint32(unsafe.Sizeof(*v))
}

// setProperty sets a property of an object to v.
func setProperty[T any](object, selector, scope, element uint32, v *T) int32 {
	addr := audioObjectPropertyAddress{selector, scope, element}
	return audioObjectSetPropertyData(object, &addr, 0, nil, uint32(unsafe.Sizeof(*v)), unsafe.Pointer(v))
}

// settable reports whether an object has a property it lets be set.
func settable(object, selector, scope, element uint32) bool {
	addr := audioObjectPropertyAddress{selector, scope, element}
	if !audioObjectHasProperty(object, &addr) {
		return false
	}
	var ok uint8
	return audioObjectIsPropertySettable(object, &addr, &ok) == 0 && ok != 0
}

// listProperty reads a property of an object that is a list of T.
func listProperty[T any](object, selector, scope uint32) []T {
	addr := audioObjectPropertyAddress{selector, scope, 0}
	var zero T
	each := uint32(unsafe.Sizeof(zero))
	var size uint32
	if audioObjectGetPropertyDataSize(object, &addr, 0, nil, &size) != 0 || size < each || size > 1<<16 {
		return nil
	}
	out := make([]T, size/each)
	if audioObjectGetPropertyData(object, &addr, 0, nil, &size, unsafe.Pointer(&out[0])) != 0 {
		return nil
	}
	return out[:min(int(size/each), len(out))]
}

// hogDevice is a Mac's output device a stream has to itself, in hog mode,
// at a format and a rate it set.
type hogDevice struct {
	mu     sync.Mutex
	id     uint32
	uid    string
	stream uint32
	// format and rate are what the device plays at; volume is its own,
	// nil where it has none.
	format sampleFormat
	rate   int
	volume *ownVolume
	// had is what the device had before; hogged is set while the stream
	// has it in hog mode, and gone once the device got it all back.
	had    deviceRecord
	hadFmt audioStreamBasicDescription
	hogged bool
	gone   bool
	forget func()
}

// takeHog takes the device of the UID uid to itself in hog mode, at the
// first of exclusiveRates(rate) and the first of formatsFor(bits) its
// output stream lists at it, of the stream's own channels. Its error says
// why the
// device can't be had so, wrapping ErrExclusiveBusy while another process
// has it, and ErrExclusiveFormat when it lists none of those formats, or
// doesn't play at the one it was given.
func takeHog(uid string, bits, rate int) (*hogDevice, error) {
	if err := loadHog(); err != nil {
		return nil, err
	}
	id, _, ok := outputDevice(uid)
	if !ok {
		return nil, ErrNoDevice
	}
	if _, held := hogs.LoadOrStore(uid, true); held {
		return nil, fmt.Errorf("%w (MixMusic)", ErrExclusiveBusy)
	}
	// A device a run before left changed gets back what it had first.
	records.leftover(uid)
	h, err := takeHogOf(id, uid, bits, rate)
	if err != nil {
		hogs.Delete(uid)
	}
	return h, err
}

// takeHogOf takes the device id of the UID uid, as takeHog does.
func takeHogOf(id uint32, uid string, bits, rate int) (*hogDevice, error) {
	pid := int32(os.Getpid())
	var owner int32
	if getProperty(id, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, 0, &owner) && owner != -1 && owner != pid {
		return nil, fmt.Errorf("%w (process %d)", ErrExclusiveBusy, owner)
	}
	streams := listProperty[uint32](id, kAudioDevicePropertyStreams, kAudioDevicePropertyScopeOutput)
	if len(streams) == 0 {
		return nil, fmt.Errorf("output: Core Audio: the device has no output stream")
	}
	h := &hogDevice{id: id, uid: uid, stream: streams[0]}
	if !getProperty(h.stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, 0, &h.hadFmt) {
		return nil, fmt.Errorf("output: Core Audio: the device tells no format")
	}
	var hadRate float64
	getProperty(id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, 0, &hadRate)
	listed := listProperty[audioStreamRangedDescription](h.stream, kAudioStreamPropertyAvailablePhysicalFormats, kAudioObjectPropertyScopeGlobal)
	channels := int(h.hadFmt.channelsPerFrame)
	var asbd audioStreamBasicDescription
	f, r, found := choose(rate, formatsFor(bits), func(f sampleFormat, r int) bool {
		for _, l := range listed {
			if listedOf(l).takes(f, channels, r) {
				asbd = l.format
				return true
			}
		}
		return false
	})
	if !found {
		return nil, fmt.Errorf("%w: %d Hz", ErrExclusiveFormat, rate)
	}
	asbd.sampleRate = float64(r)
	h.format, h.rate = f, r
	volume, levels, mute := openCoreAudioVolume(id)
	h.had = deviceRecord{Device: uid, Rate: hadRate, Format: physicalOf(h.hadFmt), Levels: levels, Mute: mute}
	records.keep(h.had)

	owner = pid
	if st := setProperty(id, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, 0, &owner); st != 0 {
		h.giveBack()
		return nil, fmt.Errorf("output: Core Audio: hog mode (OSStatus %d)", st)
	}
	if owner != pid {
		h.giveBack()
		return nil, fmt.Errorf("%w (process %d)", ErrExclusiveBusy, owner)
	}
	h.hogged = true
	st := setProperty(h.stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, 0, &asbd)
	nominal := float64(r)
	if st == 0 {
		st = setProperty(id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, 0, &nominal)
	}
	if st != 0 {
		h.giveBack()
		return nil, fmt.Errorf("%w: %d Hz (OSStatus %d)", ErrExclusiveFormat, r, st)
	}
	if got, ok := h.settled(asbd); !ok {
		h.giveBack()
		return nil, fmt.Errorf("%w: %d Hz, %d bits asked, %v Hz, %d bits played", ErrExclusiveFormat, r, f.bits, got.sampleRate, got.bitsPerChannel)
	}
	h.volume = volume
	h.forget = hold(h.release)
	return h, nil
}

// settled waits for the device to play at the format it was given, for
// settleFor at most, and reports whether it does: its physical format,
// read back, and its nominal rate.
func (h *hogDevice) settled(want audioStreamBasicDescription) (audioStreamBasicDescription, bool) {
	deadline := time.Now().Add(settleFor)
	for {
		var got audioStreamBasicDescription
		var rate float64
		ok := getProperty(h.stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, 0, &got) &&
			getProperty(h.id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, 0, &rate) &&
			got.sampleRate == want.sampleRate && got.bitsPerChannel == want.bitsPerChannel &&
			got.bytesPerFrame == want.bytesPerFrame && got.formatFlags == want.formatFlags && rate == want.sampleRate
		if ok || time.Now().After(deadline) {
			return got, ok
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// listedOf is what a ranged description lists: a format of no channels
// unless of interleaved linear PCM, of floats or signed integers.
func listedOf(l audioStreamRangedDescription) listedFormat {
	f := l.format
	size := 0
	if f.channelsPerFrame > 0 {
		size = int(f.bytesPerFrame/f.channelsPerFrame) * 8
	}
	least, most := l.least, l.most
	if f.sampleRate != 0 {
		least, most = f.sampleRate, f.sampleRate
	}
	lf := listedFormat{
		channels: int(f.channelsPerFrame),
		bits:     int(f.bitsPerChannel),
		size:     size,
		float:    f.formatFlags&kAudioFormatFlagIsFloat != 0,
		least:    least,
		most:     most,
	}
	if f.formatID != kAudioFormatLinearPCM || f.formatFlags&kAudioFormatFlagIsNonInterleaved != 0 ||
		!lf.float && f.formatFlags&kAudioFormatFlagIsSignedInteger == 0 {
		lf.channels = 0 // takes none
	}
	return lf
}

// physicalOf is the record of a physical format.
func physicalOf(f audioStreamBasicDescription) *physicalFormat {
	return &physicalFormat{Rate: f.sampleRate, ID: f.formatID, Flags: f.formatFlags, BytesPerPacket: f.bytesPerPacket,
		FramesPerPacket: f.framesPerPacket, BytesPerFrame: f.bytesPerFrame, Channels: f.channelsPerFrame, Bits: f.bitsPerChannel}
}

// basicOf is the physical format of a record.
func basicOf(p *physicalFormat) audioStreamBasicDescription {
	return audioStreamBasicDescription{sampleRate: p.Rate, formatID: p.ID, formatFlags: p.Flags, bytesPerPacket: p.BytesPerPacket,
		framesPerPacket: p.FramesPerPacket, bytesPerFrame: p.BytesPerFrame, channelsPerFrame: p.Channels, bitsPerChannel: p.Bits}
}

// setVolume sets the device's own volume for the gain of the volume.
func (h *hogDevice) setVolume(gain float64, opening bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.volume == nil || h.gone {
		return
	}
	if opening {
		h.volume.open(gain)
	} else {
		h.volume.set(gain)
	}
}

// release gives the device back what it had, and lets hog mode go, once:
// as the stream's queue on it stopped, or as MixMusic quits.
func (h *hogDevice) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gone {
		return
	}
	if h.forget != nil {
		h.forget()
	}
	if h.volume != nil {
		h.volume.restore()
	}
	h.giveBack()
	hogs.Delete(h.uid)
}

// giveBack gives the device back its format and its rate while the stream
// has it in hog mode, then lets hog mode go, and forgets its record once
// the device has it all back, its volume too, as release gave it: one that
// went away keeps its record, for when it's back.
func (h *hogDevice) giveBack() {
	h.gone = true
	ok := setProperty(h.stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, 0, &h.hadFmt) == 0
	if h.had.Rate > 0 {
		rate := h.had.Rate
		ok = setProperty(h.id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, 0, &rate) == 0 && ok
	}
	if h.hogged {
		// Setting hog mode lets go of it, for the process that has it.
		var owner int32
		if getProperty(h.id, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, 0, &owner) && owner == int32(os.Getpid()) {
			setProperty(h.id, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, 0, &owner)
		}
		h.hogged = false
	}
	switch {
	case h.volume != nil:
		records.letGo(h.uid, ok && h.volume.back, h.volume.left)
	case ok:
		records.drop(h.uid)
	}
}

func init() { giveBackDevice = giveBackHog }

// giveBackHog gives a Mac's device back the format, the rate and the
// volume its record holds, and reports whether it could: false while the
// device isn't there. Hog mode went with the process that had it.
func giveBackHog(r deviceRecord) bool {
	if loadHog() != nil {
		return false
	}
	id, _, ok := outputDevice(r.Device)
	if !ok {
		return false
	}
	if r.Format != nil {
		if streams := listProperty[uint32](id, kAudioDevicePropertyStreams, kAudioDevicePropertyScopeOutput); len(streams) > 0 {
			f := basicOf(r.Format)
			setProperty(streams[0], kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, 0, &f)
		}
	}
	if r.Rate > 0 {
		rate := r.Rate
		setProperty(id, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, 0, &rate)
	}
	elements := make([]uint32, len(r.Levels))
	for i, l := range r.Levels {
		elements[i] = l.Channel
	}
	if loudest, ok := hogLoudest(id, elements); ok && r.turned(loudest) {
		return true
	}
	for _, l := range r.Levels {
		db := float32(l.DB)
		setProperty(id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, l.Channel, &db)
	}
	if len(r.Levels) > 0 && settable(id, kAudioDevicePropertyMute, kAudioDevicePropertyScopeOutput, 0) {
		mute := uint32(0)
		if r.Mute {
			mute = 1
		}
		setProperty(id, kAudioDevicePropertyMute, kAudioDevicePropertyScopeOutput, 0, &mute)
	}
	return true
}

// hogLoudest returns the level the loudest of the elements has now on the
// device id, in dB, and false where it tells none.
func hogLoudest(id uint32, elements []uint32) (float64, bool) {
	loudest, ok := math.Inf(-1), false
	for _, e := range elements {
		var db float32
		if getProperty(id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, e, &db) {
			loudest, ok = max(loudest, float64(db)), true
		}
	}
	return loudest, ok
}

// coreAudioVolume is a Mac's device's own volume: that of its main
// element, or else of each of its channels' elements, in dB, and its mute.
type coreAudioVolume struct {
	id       uint32
	elements []uint32
	had      []float64
	mute     bool
}

// openCoreAudioVolume returns the volume of the device, and the levels and
// the mute it has, nil where it has no volume it lets be set.
func openCoreAudioVolume(id uint32) (*ownVolume, []channelLevel, bool) {
	var elements []uint32
	if settable(id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, 0) {
		elements = []uint32{0}
	} else {
		for e := uint32(1); e <= uint32(max(deviceChannels(id), 0)) && e <= 32; e++ {
			if settable(id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, e) {
				elements = append(elements, e)
			}
		}
	}
	if len(elements) == 0 {
		return nil, nil, false
	}
	var r [2]float64
	if !getProperty(id, kAudioDevicePropertyVolumeRangeDecibels, kAudioDevicePropertyScopeOutput, elements[0], &r) || !(r[1] > r[0]) {
		return nil, nil, false
	}
	v := &coreAudioVolume{id: id, elements: elements}
	loudest := math.Inf(-1)
	var levels []channelLevel
	for _, e := range elements {
		var db float32
		if !getProperty(id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, e, &db) {
			return nil, nil, false
		}
		v.had = append(v.had, float64(db))
		levels = append(levels, channelLevel{Channel: e, DB: float64(db)})
		loudest = max(loudest, float64(db))
	}
	var muted uint32
	v.mute = settable(id, kAudioDevicePropertyMute, kAudioDevicePropertyScopeOutput, 0)
	if v.mute {
		getProperty(id, kAudioDevicePropertyMute, kAudioDevicePropertyScopeOutput, 0, &muted)
	}
	return newOwnVolume(v, volumeRange{min: r[0], max: r[1]}, loudest, muted != 0), levels, muted != 0
}

func (v *coreAudioVolume) setLevel(db float64) float64 {
	level := float32(db)
	for _, e := range v.elements {
		setProperty(v.id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, e, &level)
	}
	if now, ok := hogLoudest(v.id, v.elements); ok {
		return now
	}
	return db
}

func (v *coreAudioVolume) setMute(on bool) {
	if !v.mute {
		return
	}
	m := uint32(0)
	if on {
		m = 1
	}
	setProperty(v.id, kAudioDevicePropertyMute, kAudioDevicePropertyScopeOutput, 0, &m)
}

func (v *coreAudioVolume) restore() bool {
	back := true
	for i, e := range v.elements {
		level := float32(v.had[i])
		if setProperty(v.id, kAudioDevicePropertyVolumeDecibels, kAudioDevicePropertyScopeOutput, e, &level) != 0 {
			back = false
		}
	}
	return back
}
