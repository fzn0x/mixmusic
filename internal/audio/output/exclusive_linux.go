//go:build linux && !android && (amd64 || arm64)

package output

// A card's raw ALSA device to itself (#659): a stream that asks for one,
// as hw:CARD=DAC,DEV=0, with exclusive mode on, opens it with no plug
// layer and no resampling, at the first of exclusiveRates the card takes,
// in the first of rawFormats it takes at it, and reads back what it got.
// The card's mixer, where it has a volume, plays the volume. Where
// PulseAudio or PipeWire holds the card, or the card takes none of those
// formats, the stream plays through the sound server on the same card, or
// through ALSA's plughw, which converts, and says why. A sink of the sound
// server itself plays shared, at the rate the stream asks for, and the
// stream tells the rate the card under it plays at: PipeWire switches it
// to a track's where its default.clock.allowed-rates lists it.

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// sndPcmNonblock opens a PCM device without waiting for it, as a busy
	// one would have the stream wait until it's free.
	sndPcmNonblock = 1
	// errBusy is -EBUSY, as snd_pcm_open returns it for a device another
	// process has open.
	errBusy = -16
	// The formats of ALSA's samples, snd_pcm_format_t.
	sndPcmFormatS16LE  = 2
	sndPcmFormatS24LE  = 6
	sndPcmFormatS32LE  = 10
	sndPcmFormatS243LE = 32
)

var (
	rawOnce sync.Once
	rawErr  error

	sndPcmNonblockMode              func(pcm uintptr, nonblock int32) int32
	sndPcmHwParamsMalloc            func(p *uintptr) int32
	sndPcmHwParamsFree              func(p uintptr)
	sndPcmHwParamsCopy              func(dst, src uintptr)
	sndPcmHwParamsAny               func(pcm, p uintptr) int32
	sndPcmHwParamsSetAccess         func(pcm, p uintptr, access int32) int32
	sndPcmHwParamsSetRateResample   func(pcm, p uintptr, val uint32) int32
	sndPcmHwParamsTestChannels      func(pcm, p uintptr, channels uint32) int32
	sndPcmHwParamsSetChannels       func(pcm, p uintptr, channels uint32) int32
	sndPcmHwParamsSetFormat         func(pcm, p uintptr, format int32) int32
	sndPcmHwParamsTestRate          func(pcm, p uintptr, rate uint32, dir int32) int32
	sndPcmHwParamsSetRate           func(pcm, p uintptr, rate uint32, dir int32) int32
	sndPcmHwParamsSetBufferTimeNear func(pcm, p uintptr, us *uint32, dir *int32) int32
	sndPcmHwParamsSetPeriodTimeNear func(pcm, p uintptr, us *uint32, dir *int32) int32
	sndPcmHwParams                  func(pcm, p uintptr) int32
	sndPcmHwParamsGetRate           func(p uintptr, rate *uint32, dir *int32) int32
	sndPcmHwParamsGetFormat         func(p uintptr, format *int32) int32
	sndPcmHwParamsGetChannels       func(p uintptr, channels *uint32) int32
	sndPcmHwParamsGetBufferSize     func(p uintptr, frames *uint64) int32
	sndPcmSwParamsMalloc            func(p *uintptr) int32
	sndPcmSwParamsFree              func(p uintptr)
	sndPcmSwParamsCurrent           func(pcm, p uintptr) int32
	sndPcmSwParamsSetStartThreshold func(pcm, p uintptr, frames uint64) int32
	sndPcmSwParams                  func(pcm, p uintptr) int32
	sndCardGetIndex                 func(name *byte) int32

	sndMixerOpen                      func(m *uintptr, mode int32) int32
	sndMixerAttach                    func(m uintptr, name *byte) int32
	sndMixerSelemRegister             func(m uintptr, options, classp uintptr) int32
	sndMixerLoad                      func(m uintptr) int32
	sndMixerClose                     func(m uintptr) int32
	sndMixerFirstElem                 func(m uintptr) uintptr
	sndMixerElemNext                  func(e uintptr) uintptr
	sndMixerSelemGetName              func(e uintptr) string
	sndMixerSelemIsActive             func(e uintptr) int32
	sndMixerSelemHasPlaybackVolume    func(e uintptr) int32
	sndMixerSelemHasPlaybackChannel   func(e uintptr, channel int32) int32
	sndMixerSelemHasPlaybackSwitch    func(e uintptr) int32
	sndMixerSelemGetPlaybackDBRange   func(e uintptr, least, most *int64) int32
	sndMixerSelemGetPlaybackDB        func(e uintptr, channel int32, value *int64) int32
	sndMixerSelemSetPlaybackDB        func(e uintptr, channel int32, value int64, dir int32) int32
	sndMixerSelemSetPlaybackDBAll     func(e uintptr, value int64, dir int32) int32
	sndMixerSelemGetPlaybackSwitch    func(e uintptr, channel int32, value *int32) int32
	sndMixerSelemSetPlaybackSwitchAll func(e uintptr, value int32) int32
)

// loadRaw loads what of ALSA's library opens a raw device as the stream
// asks, and drives a card's mixer.
func loadRaw() error {
	rawOnce.Do(func() {
		if err := loadALSA(); err != nil {
			rawErr = err
			return
		}
		lib, err := purego.Dlopen("libasound.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			rawErr = fmt.Errorf("output: ALSA: %w", err)
			return
		}
		for _, f := range []struct {
			fn   any
			name string
		}{
			{&sndPcmNonblockMode, "snd_pcm_nonblock"},
			{&sndPcmHwParamsMalloc, "snd_pcm_hw_params_malloc"},
			{&sndPcmHwParamsFree, "snd_pcm_hw_params_free"},
			{&sndPcmHwParamsCopy, "snd_pcm_hw_params_copy"},
			{&sndPcmHwParamsAny, "snd_pcm_hw_params_any"},
			{&sndPcmHwParamsSetAccess, "snd_pcm_hw_params_set_access"},
			{&sndPcmHwParamsSetRateResample, "snd_pcm_hw_params_set_rate_resample"},
			{&sndPcmHwParamsTestChannels, "snd_pcm_hw_params_test_channels"},
			{&sndPcmHwParamsSetChannels, "snd_pcm_hw_params_set_channels"},
			{&sndPcmHwParamsSetFormat, "snd_pcm_hw_params_set_format"},
			{&sndPcmHwParamsTestRate, "snd_pcm_hw_params_test_rate"},
			{&sndPcmHwParamsSetRate, "snd_pcm_hw_params_set_rate"},
			{&sndPcmHwParamsSetBufferTimeNear, "snd_pcm_hw_params_set_buffer_time_near"},
			{&sndPcmHwParamsSetPeriodTimeNear, "snd_pcm_hw_params_set_period_time_near"},
			{&sndPcmHwParams, "snd_pcm_hw_params"},
			{&sndPcmHwParamsGetRate, "snd_pcm_hw_params_get_rate"},
			{&sndPcmHwParamsGetFormat, "snd_pcm_hw_params_get_format"},
			{&sndPcmHwParamsGetChannels, "snd_pcm_hw_params_get_channels"},
			{&sndPcmHwParamsGetBufferSize, "snd_pcm_hw_params_get_buffer_size"},
			{&sndPcmSwParamsMalloc, "snd_pcm_sw_params_malloc"},
			{&sndPcmSwParamsFree, "snd_pcm_sw_params_free"},
			{&sndPcmSwParamsCurrent, "snd_pcm_sw_params_current"},
			{&sndPcmSwParamsSetStartThreshold, "snd_pcm_sw_params_set_start_threshold"},
			{&sndPcmSwParams, "snd_pcm_sw_params"},
			{&sndCardGetIndex, "snd_card_get_index"},
			{&sndMixerOpen, "snd_mixer_open"},
			{&sndMixerAttach, "snd_mixer_attach"},
			{&sndMixerSelemRegister, "snd_mixer_selem_register"},
			{&sndMixerLoad, "snd_mixer_load"},
			{&sndMixerClose, "snd_mixer_close"},
			{&sndMixerFirstElem, "snd_mixer_first_elem"},
			{&sndMixerElemNext, "snd_mixer_elem_next"},
			{&sndMixerSelemGetName, "snd_mixer_selem_get_name"},
			{&sndMixerSelemIsActive, "snd_mixer_selem_is_active"},
			{&sndMixerSelemHasPlaybackVolume, "snd_mixer_selem_has_playback_volume"},
			{&sndMixerSelemHasPlaybackChannel, "snd_mixer_selem_has_playback_channel"},
			{&sndMixerSelemHasPlaybackSwitch, "snd_mixer_selem_has_playback_switch"},
			{&sndMixerSelemGetPlaybackDBRange, "snd_mixer_selem_get_playback_dB_range"},
			{&sndMixerSelemGetPlaybackDB, "snd_mixer_selem_get_playback_dB"},
			{&sndMixerSelemSetPlaybackDB, "snd_mixer_selem_set_playback_dB"},
			{&sndMixerSelemSetPlaybackDBAll, "snd_mixer_selem_set_playback_dB_all"},
			{&sndMixerSelemGetPlaybackSwitch, "snd_mixer_selem_get_playback_switch"},
			{&sndMixerSelemSetPlaybackSwitchAll, "snd_mixer_selem_set_playback_switch_all"},
		} {
			purego.RegisterLibFunc(f.fn, lib, f.name)
		}
	})
	return rawErr
}

// alsaFormatOf is the snd_pcm_format_t of samples of f.
func alsaFormatOf(f sampleFormat) int32 {
	switch f {
	case int16Samples:
		return sndPcmFormatS16LE
	case low24Samples:
		return sndPcmFormatS24LE
	case packed24Samples:
		return sndPcmFormatS243LE
	case int32Samples:
		return sndPcmFormatS32LE
	case float32Samples:
		return sndPcmFormatFloatLE
	}
	return -1
}

// rawDevice is a card's raw device a stream has to itself, in stereo, in
// samples of format at r Hz.
type rawDevice struct {
	pcm    uintptr
	format sampleFormat
	r      int
	buf    []byte
	dither *dither
	// volume is the card's mixer, nil where it has no volume; it is
	// given back as the device closes, or as MixMusic quits.
	volume *keptVolume
}

// cardIndex returns the index of the card of the name or the number, -1
// where there is none.
func cardIndex(card string) int {
	if n, err := strconv.Atoi(card); err == nil {
		return n
	}
	return int(sndCardGetIndex(cstr(card)))
}

// cardKey names the card in the records of the devices streams changed.
func cardKey(card string) string { return "hw:CARD=" + card }

// openRaw opens the raw device of the name, of the card and the device of
// it, for a stream of samples of bits at rate, which it packs into the
// device's with d. Its error says why the device can't be had so: a
// SoundServer while PulseAudio or PipeWire holds it, ErrExclusiveBusy
// while another process does, ErrExclusiveFormat when it takes none of
// the formats, or doesn't play at the one it was given.
func openRaw(name, card string, device, bits, rate int, d *dither) (*rawDevice, error) {
	if err := loadRaw(); err != nil {
		return nil, err
	}
	index := cardIndex(card)
	var pcm uintptr
	if e := sndPcmOpen(&pcm, cstr(name), sndPcmStreamPlayback, sndPcmNonblock); e < 0 {
		if e == errBusy {
			return nil, holder(index, device)
		}
		return nil, fmt.Errorf("output: ALSA: %s", sndStrerror(e))
	}
	dev := &rawDevice{pcm: pcm, dither: d}
	fail := func(err error) (*rawDevice, error) {
		sndPcmClose(pcm)
		return nil, err
	}
	// Written to, it waits for room, as a stream's goroutine does.
	sndPcmNonblockMode(pcm, 0)
	var params, scratch uintptr
	if sndPcmHwParamsMalloc(&params) < 0 || sndPcmHwParamsMalloc(&scratch) < 0 {
		return fail(fmt.Errorf("output: ALSA: no memory"))
	}
	defer sndPcmHwParamsFree(params)
	defer sndPcmHwParamsFree(scratch)
	if e := sndPcmHwParamsAny(pcm, params); e < 0 {
		return fail(fmt.Errorf("output: ALSA: %s", sndStrerror(e)))
	}
	sndPcmHwParamsSetAccess(pcm, params, sndPcmAccessRWInterleaved)
	sndPcmHwParamsSetRateResample(pcm, params, 0)
	if sndPcmHwParamsTestChannels(pcm, params, 2) < 0 || sndPcmHwParamsSetChannels(pcm, params, 2) < 0 {
		return fail(fmt.Errorf("%w: no stereo", ErrExclusiveFormat))
	}
	f, r, ok := choose(rate, rawFormats(bits), func(f sampleFormat, r int) bool {
		sndPcmHwParamsCopy(scratch, params)
		return sndPcmHwParamsSetFormat(pcm, scratch, alsaFormatOf(f)) >= 0 && sndPcmHwParamsTestRate(pcm, scratch, uint32(r), 0) >= 0
	})
	if !ok {
		return fail(fmt.Errorf("%w: %d Hz", ErrExclusiveFormat, rate))
	}
	if sndPcmHwParamsSetFormat(pcm, params, alsaFormatOf(f)) < 0 || sndPcmHwParamsSetRate(pcm, params, uint32(r), 0) < 0 {
		return fail(fmt.Errorf("%w: %d Hz", ErrExclusiveFormat, r))
	}
	buffer, period := uint32(2*bufferDuration/time.Microsecond), uint32(10*time.Millisecond/time.Microsecond)
	var dir int32
	sndPcmHwParamsSetBufferTimeNear(pcm, params, &buffer, &dir)
	sndPcmHwParamsSetPeriodTimeNear(pcm, params, &period, &dir)
	if e := sndPcmHwParams(pcm, params); e < 0 {
		return fail(fmt.Errorf("%w: %d Hz (%s)", ErrExclusiveFormat, r, sndStrerror(e)))
	}
	// What the card took, read back.
	var gotRate, gotChannels uint32
	var gotFormat int32
	sndPcmHwParamsGetRate(params, &gotRate, &dir)
	sndPcmHwParamsGetFormat(params, &gotFormat)
	sndPcmHwParamsGetChannels(params, &gotChannels)
	if int(gotRate) != r || gotFormat != alsaFormatOf(f) || gotChannels != 2 {
		return fail(fmt.Errorf("%w: %d Hz asked, %d Hz played", ErrExclusiveFormat, r, gotRate))
	}
	var frames uint64
	sndPcmHwParamsGetBufferSize(params, &frames)
	var sw uintptr
	if sndPcmSwParamsMalloc(&sw) >= 0 {
		// It starts once its buffer is full, not to start with an
		// underrun.
		if sndPcmSwParamsCurrent(pcm, sw) >= 0 && frames > 0 {
			sndPcmSwParamsSetStartThreshold(pcm, sw, frames)
			sndPcmSwParams(pcm, sw)
		}
		sndPcmSwParamsFree(sw)
	}
	dev.format, dev.r = f, r
	if index >= 0 {
		records.leftover(cardKey(card))
		if v, levels, mute := openMixer(index); v != nil {
			records.keep(deviceRecord{Device: cardKey(card), Levels: levels, Mute: mute})
			dev.volume = keepVolume(v, cardKey(card))
		}
	}
	return dev, nil
}

// holder is why the device of the card of the index can't be had while
// another process has it: a SoundServer where that is PipeWire or
// PulseAudio, as /proc/asound tells, else ErrExclusiveBusy.
func holder(index, device int) error {
	if index >= 0 {
		status, _ := os.ReadFile(fmt.Sprintf("/proc/asound/card%d/pcm%dp/sub0/status", index, device))
		if pid := statusOwner(string(status)); pid > 0 {
			comm, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
			if server := serverOf(string(comm)); server != "" {
				return &SoundServer{Name: server, Holds: true}
			}
			return fmt.Errorf("%w (%s, process %d)", ErrExclusiveBusy, strings.TrimSpace(string(comm)), pid)
		}
	}
	return ErrExclusiveBusy
}

// cardRate returns the rate the device of the card of the index plays at,
// as /proc/asound tells it, 0 while it's closed, or for no card.
func cardRate(index, device int) int {
	if index < 0 || device < 0 {
		return 0
	}
	params, _ := os.ReadFile(fmt.Sprintf("/proc/asound/card%d/pcm%dp/sub0/hw_params", index, device))
	return hwParamsRate(string(params))
}

func (d *rawDevice) channels() int { return 2 }
func (d *rawDevice) rate() int     { return d.r }

func (d *rawDevice) write(samples []float32) error {
	frames := len(samples) / 2
	frameBytes := 2 * d.format.bytes()
	if len(d.buf) < frames*frameBytes {
		d.buf = make([]byte, frames*frameBytes)
	}
	b := d.buf[:frames*frameBytes]
	pack(b, samples, d.format, d.dither)
	for frames > 0 {
		n := sndPcmWritei(d.pcm, unsafe.Pointer(&b[0]), uintptr(frames))
		if n < 0 {
			if e := sndPcmRecover(d.pcm, int32(n), 1); e < 0 {
				return fmt.Errorf("output: ALSA: %s", sndStrerror(e))
			}
			continue
		}
		b, frames = b[n*frameBytes:], frames-n
	}
	return nil
}

func (d *rawDevice) delay() int64 {
	var n int
	if sndPcmDelay(d.pcm, &n) < 0 {
		return 0
	}
	return int64(max(n, 0))
}

func (d *rawDevice) close() {
	sndPcmDrop(d.pcm)
	sndPcmClose(d.pcm)
	if d.volume != nil {
		d.volume.release()
	}
}

// alsaMixer is a card's own volume: the playback volume of its mixer's
// Master control, else PCM's, else its first, in dB, on each of its
// channels, and its switch, which mutes it.
type alsaMixer struct {
	m        uintptr
	elem     uintptr
	channels []int32
	had      []int64 // hundredths of a dB
	switches bool
}

// mixerChannels are the channels of a control, snd_mixer_selem_channel_id_t.
const mixerChannels = 32

// openMixer returns the volume of the card of the index, and the levels
// and the mute it has, nil where its mixer has no playback volume in dB.
func openMixer(index int) (*ownVolume, []channelLevel, bool) {
	var m uintptr
	if sndMixerOpen(&m, 0) < 0 {
		return nil, nil, false
	}
	if sndMixerAttach(m, cstr(fmt.Sprintf("hw:%d", index))) < 0 || sndMixerSelemRegister(m, 0, 0) < 0 || sndMixerLoad(m) < 0 {
		sndMixerClose(m)
		return nil, nil, false
	}
	elem := mixerControl(m, "")
	if elem == 0 {
		sndMixerClose(m)
		return nil, nil, false
	}
	var least, most int64
	if sndMixerSelemGetPlaybackDBRange(elem, &least, &most) < 0 || !(most > least) {
		sndMixerClose(m)
		return nil, nil, false
	}
	x := &alsaMixer{m: m, elem: elem, switches: sndMixerSelemHasPlaybackSwitch(elem) != 0}
	name := sndMixerSelemGetName(elem)
	loudest := math.Inf(-1)
	var levels []channelLevel
	for ch := int32(0); ch < mixerChannels; ch++ {
		var v int64
		if sndMixerSelemHasPlaybackChannel(elem, ch) == 0 || sndMixerSelemGetPlaybackDB(elem, ch, &v) < 0 {
			continue
		}
		x.channels, x.had = append(x.channels, ch), append(x.had, v)
		levels = append(levels, channelLevel{Control: name, Channel: uint32(ch), DB: float64(v) / 100})
		loudest = max(loudest, float64(v)/100)
	}
	if len(x.channels) == 0 {
		sndMixerClose(m)
		return nil, nil, false
	}
	muted := false
	if x.switches {
		var on int32
		if sndMixerSelemGetPlaybackSwitch(elem, x.channels[0], &on) >= 0 {
			muted = on == 0
		}
	}
	return newOwnVolume(x, volumeRange{min: float64(least) / 100, max: float64(most) / 100}, loudest, muted), levels, muted
}

// mixerControl returns the control of the mixer m of the name, or, for "",
// the one of the card's volume: Master's, else PCM's, else the first that
// has a playback volume in dB; 0 for none.
func mixerControl(m uintptr, name string) uintptr {
	var first, pcm uintptr
	for e := sndMixerFirstElem(m); e != 0; e = sndMixerElemNext(e) {
		if sndMixerSelemIsActive(e) == 0 || sndMixerSelemHasPlaybackVolume(e) == 0 {
			continue
		}
		var least, most int64
		if sndMixerSelemGetPlaybackDBRange(e, &least, &most) < 0 || !(most > least) {
			continue
		}
		switch n := sndMixerSelemGetName(e); {
		case name != "":
			if n == name {
				return e
			}
		case n == "Master":
			return e
		case n == "PCM" && pcm == 0:
			pcm = e
		case first == 0:
			first = e
		}
	}
	if pcm != 0 {
		return pcm
	}
	return first
}

func (x *alsaMixer) setLevel(db float64) float64 {
	// Rounded down to the control's step, never louder than asked.
	sndMixerSelemSetPlaybackDBAll(x.elem, int64(math.Round(db*100)), -1)
	loudest, read := math.Inf(-1), false
	for _, ch := range x.channels {
		var v int64
		if sndMixerSelemGetPlaybackDB(x.elem, ch, &v) >= 0 {
			loudest, read = max(loudest, float64(v)/100), true
		}
	}
	if !read {
		return db
	}
	return loudest
}

func (x *alsaMixer) setMute(on bool) {
	if !x.switches {
		return
	}
	v := int32(1)
	if on {
		v = 0
	}
	sndMixerSelemSetPlaybackSwitchAll(x.elem, v)
}

func (x *alsaMixer) restore() bool {
	back := true
	for i, ch := range x.channels {
		if sndMixerSelemSetPlaybackDB(x.elem, ch, x.had[i], 0) < 0 {
			back = false
		}
	}
	sndMixerClose(x.m)
	return back
}

func init() { giveBackDevice = giveBackMixer }

// giveBackMixer gives a card's mixer back the levels and the mute its
// record holds, and reports whether it could: false while the card isn't
// there.
func giveBackMixer(r deviceRecord) bool {
	card, ok := strings.CutPrefix(r.Device, "hw:CARD=")
	if !ok {
		return true
	}
	if loadRaw() != nil {
		return false
	}
	index := cardIndex(card)
	if index < 0 {
		return false
	}
	var m uintptr
	if sndMixerOpen(&m, 0) < 0 {
		return false
	}
	defer sndMixerClose(m)
	if sndMixerAttach(m, cstr(fmt.Sprintf("hw:%d", index))) < 0 || sndMixerSelemRegister(m, 0, 0) < 0 || sndMixerLoad(m) < 0 {
		return false
	}
	if db, ok := mixerLoudest(m, r.Levels); ok && r.turned(db) {
		return true
	}
	for _, l := range r.Levels {
		if e := mixerControl(m, l.Control); e != 0 {
			sndMixerSelemSetPlaybackDB(e, int32(l.Channel), int64(math.Round(l.DB*100)), 0)
		}
	}
	if len(r.Levels) > 0 {
		if e := mixerControl(m, r.Levels[0].Control); e != 0 && sndMixerSelemHasPlaybackSwitch(e) != 0 {
			v := int32(1)
			if r.Mute {
				v = 0
			}
			sndMixerSelemSetPlaybackSwitchAll(e, v)
		}
	}
	return true
}

// mixerLoudest returns the level the loudest of the channels of levels has
// now on the mixer m, in dB, and false where the mixer tells none.
func mixerLoudest(m uintptr, levels []channelLevel) (float64, bool) {
	loudest, ok := math.Inf(-1), false
	for _, l := range levels {
		var v int64
		if e := mixerControl(m, l.Control); e != 0 && sndMixerSelemGetPlaybackDB(e, int32(l.Channel), &v) >= 0 {
			loudest, ok = max(loudest, float64(v)/100), true
		}
	}
	return loudest, ok
}

// systemRawDevices returns the raw devices of ALSA's cards.
func systemRawDevices() []Device {
	if loadALSA() != nil {
		return nil
	}
	return rawDevices(alsaHints())
}
