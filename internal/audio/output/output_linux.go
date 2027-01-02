//go:build linux && !android && (amd64 || arm64)

package output

// Linux plays through PulseAudio's simple API, which PipeWire serves as
// well, or else ALSA's default device, as MyGo's audio does. Both block
// while the device holds enough: the stream's goroutine renders a period,
// writes it, and goes on. PulseAudio and PipeWire move the stream to the
// default device when it changes. A stream of 5.1 is one where PulseAudio's
// sink has a center, an LFE and surrounds, as its introspection tells;
// ALSA's stays stereo. A stream that asks for a device plays on that sink,
// or that ALSA device, and checks every second, beside its goroutine, that
// the device is there: when it went away, the stream plays on the default
// device, and goes back to the device once it's there again. A stream that
// asks for a card's raw device to itself opens it as it is
// (exclusive_linux.go).

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	pulseOnce sync.Once
	pulseErr  error

	paSimpleNew        func(server, name *byte, dir int32, dev, stream *byte, spec *paSampleSpec, chmap, attr unsafe.Pointer, err *int32) uintptr
	paSimpleWrite      func(s uintptr, data unsafe.Pointer, bytes uintptr, err *int32) int32
	paSimpleFlush      func(s uintptr, err *int32) int32
	paSimpleGetLatency func(s uintptr, err *int32) uint64
	paSimpleFree       func(s uintptr)
	paStrerror         func(err int32) string

	introspectOnce sync.Once
	introspectErr  error

	paMainloopNew              func() uintptr
	paMainloopGetAPI           func(m uintptr) uintptr
	paMainloopIterate          func(m uintptr, block int32, retval *int32) int32
	paMainloopFree             func(m uintptr)
	paContextNew               func(api uintptr, name *byte) uintptr
	paContextConnect           func(c uintptr, server *byte, flags int32, api uintptr) int32
	paContextGetState          func(c uintptr) int32
	paContextDisconnect        func(c uintptr)
	paContextUnref             func(c uintptr)
	paContextGetSinkInfoByName func(c uintptr, name *byte, cb uintptr, userdata uintptr) uintptr
	paContextGetSinkInfoList   func(c uintptr, cb uintptr, userdata uintptr) uintptr
	paOperationGetState        func(op uintptr) int32
	paOperationUnref           func(op uintptr)
	paContextGetServerInfo     func(c uintptr, cb uintptr, userdata uintptr) uintptr
	paProplistGets             func(p uintptr, key *byte) *byte
	// sinkCallback is the pa_sink_info_cb_t of the queries, made once, as
	// callbacks are limited; it keeps the sinks it hears of in sinkHeard,
	// which sinkMu guards with the queries. serverCallback, the
	// pa_server_info_cb_t, keeps the server's name in serverHeard.
	sinkCallback   uintptr
	serverCallback uintptr
	sinkMu         sync.Mutex
	sinkHeard      []pulseSink
	serverHeard    string

	alsaOnce sync.Once
	alsaErr  error

	sndPcmOpen      func(pcm *uintptr, name *byte, stream int32, mode int32) int32
	sndPcmSetParams func(pcm uintptr, format, access int32, channels, rate uint32, softResample int32, latency uint32) int32
	sndPcmWritei    func(pcm uintptr, buf unsafe.Pointer, frames uintptr) int
	sndPcmRecover   func(pcm uintptr, err int32, silent int32) int32
	sndPcmDelay     func(pcm uintptr, delay *int) int32
	sndPcmDrop      func(pcm uintptr) int32
	sndPcmClose     func(pcm uintptr) int32
	sndStrerror     func(err int32) string
)

// paSampleSpec is pa_sample_spec.
type paSampleSpec struct {
	format   int32
	rate     uint32
	channels uint8
}

// paChannelMap is pa_channel_map, of PA_CHANNELS_MAX positions.
type paChannelMap struct {
	channels uint8
	position [32]int32
}

// paSinkInfo is the start of pa_sink_info, as 64-bit systems lay it out:
// all its fields a query reads, up to its properties.
type paSinkInfo struct {
	name              *byte
	index             uint32
	description       *byte
	sampleSpec        paSampleSpec
	channelMap        paChannelMap
	ownerModule       uint32
	volume            paCVolume
	mute              int32
	monitorSource     uint32
	monitorSourceName *byte
	latency           uint64
	driver            *byte
	flags             int32
	proplist          uintptr
}

// paCVolume is pa_cvolume, of PA_CHANNELS_MAX volumes.
type paCVolume struct {
	channels uint8
	values   [32]uint32
}

// paServerInfo is the start of pa_server_info: up to the server's name.
type paServerInfo struct {
	userName, hostName, serverVersion, serverName *byte
}

// paBufferAttr is pa_buffer_attr.
type paBufferAttr struct {
	maxLength, tLength, preBuf, minReq, fragSize uint32
}

const (
	paStreamPlayback  = 1
	paSampleFloat32LE = 5

	paContextNoAutospawn = 1
	paContextReady       = 4
	paContextFailed      = 5
	paContextTerminated  = 6
	paOperationRunning   = 0

	sndPcmStreamPlayback      = 0
	sndPcmFormatFloatLE       = 14
	sndPcmAccessRWInterleaved = 3

	// sinkTimeout bounds a query of PulseAudio's sinks.
	sinkTimeout = time.Second
	// defaultSink is the name PulseAudio's queries take for the default
	// sink.
	defaultSink = "@DEFAULT_SINK@"
)

func loadPulse() error {
	pulseOnce.Do(func() {
		lib, err := purego.Dlopen("libpulse-simple.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pulseErr = fmt.Errorf("output: PulseAudio: %w", err)
			return
		}
		purego.RegisterLibFunc(&paSimpleNew, lib, "pa_simple_new")
		purego.RegisterLibFunc(&paSimpleWrite, lib, "pa_simple_write")
		purego.RegisterLibFunc(&paSimpleFlush, lib, "pa_simple_flush")
		purego.RegisterLibFunc(&paSimpleGetLatency, lib, "pa_simple_get_latency")
		purego.RegisterLibFunc(&paSimpleFree, lib, "pa_simple_free")
		purego.RegisterLibFunc(&paStrerror, lib, "pa_strerror")
	})
	return pulseErr
}

// loadIntrospect loads what of PulseAudio's library tells its sinks: their
// names and channels.
func loadIntrospect() error {
	introspectOnce.Do(func() {
		lib, err := purego.Dlopen("libpulse.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			introspectErr = fmt.Errorf("output: PulseAudio: %w", err)
			return
		}
		purego.RegisterLibFunc(&paMainloopNew, lib, "pa_mainloop_new")
		purego.RegisterLibFunc(&paMainloopGetAPI, lib, "pa_mainloop_get_api")
		purego.RegisterLibFunc(&paMainloopIterate, lib, "pa_mainloop_iterate")
		purego.RegisterLibFunc(&paMainloopFree, lib, "pa_mainloop_free")
		purego.RegisterLibFunc(&paContextNew, lib, "pa_context_new")
		purego.RegisterLibFunc(&paContextConnect, lib, "pa_context_connect")
		purego.RegisterLibFunc(&paContextGetState, lib, "pa_context_get_state")
		purego.RegisterLibFunc(&paContextDisconnect, lib, "pa_context_disconnect")
		purego.RegisterLibFunc(&paContextUnref, lib, "pa_context_unref")
		purego.RegisterLibFunc(&paContextGetSinkInfoByName, lib, "pa_context_get_sink_info_by_name")
		purego.RegisterLibFunc(&paContextGetSinkInfoList, lib, "pa_context_get_sink_info_list")
		purego.RegisterLibFunc(&paOperationGetState, lib, "pa_operation_get_state")
		purego.RegisterLibFunc(&paOperationUnref, lib, "pa_operation_unref")
		purego.RegisterLibFunc(&paContextGetServerInfo, lib, "pa_context_get_server_info")
		purego.RegisterLibFunc(&paProplistGets, lib, "pa_proplist_gets")
		sinkCallback = purego.NewCallback(func(c uintptr, info *paSinkInfo, eol int32, user uintptr) {
			if eol != 0 || info == nil {
				return
			}
			sinkHeard = append(sinkHeard, sinkOf(info))
		})
		serverCallback = purego.NewCallback(func(c uintptr, info *paServerInfo, user uintptr) {
			if info != nil {
				serverHeard = cString(info.serverName)
			}
		})
	})
	return introspectErr
}

// sinkOf returns what a pa_sink_info tells of its sink: of an ALSA card,
// the card's index and its device's, as PulseAudio's and PipeWire's
// properties alsa.card and alsa.device tell them.
func sinkOf(info *paSinkInfo) pulseSink {
	n := min(int(info.channelMap.channels), len(info.channelMap.position))
	return pulseSink{
		name:        cString(info.name),
		description: cString(info.description),
		positions:   append([]int32(nil), info.channelMap.position[:n]...),
		card:        propertyNumber(info.proplist, "alsa.card"),
		device:      propertyNumber(info.proplist, "alsa.device"),
	}
}

// propertyNumber returns the property of the key of a sink's properties
// that is a number, -1 for none.
func propertyNumber(proplist uintptr, key string) int {
	if proplist == 0 {
		return -1
	}
	n, err := strconv.Atoi(cString(paProplistGets(proplist, cstr(key))))
	if err != nil {
		return -1
	}
	return n
}

// cString returns the string of C at p, which ends at its first 0.
func cString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// pulseQuery asks PulseAudio, as PipeWire's PulseAudio server answers too,
// for the sinks of the query that start begins on a context, and returns
// those it heard of. It reports false when no server answered within
// sinkTimeout.
func pulseQuery(start func(c uintptr) uintptr) ([]pulseSink, bool) {
	sinkMu.Lock()
	defer sinkMu.Unlock()
	sinkHeard = nil
	if !pulseAsk(start) {
		return nil, false
	}
	return sinkHeard, true
}

// ServerName returns the sound server that answers as PulseAudio's:
// "PipeWire" or "PulseAudio", "" when none answers, or on other systems.
func ServerName() string { return pulseServer() }

// pulseServer returns the sound server that answers as PulseAudio's:
// "PipeWire" or "PulseAudio", "" when none answers.
func pulseServer() string {
	sinkMu.Lock()
	defer sinkMu.Unlock()
	serverHeard = ""
	if !pulseAsk(func(c uintptr) uintptr { return paContextGetServerInfo(c, serverCallback, 0) }) || serverHeard == "" {
		return ""
	}
	return serverNamed(serverHeard)
}

// pulseAsk runs the query that start begins on a context of PulseAudio's,
// whose callbacks hear what it answers, and reports whether a server
// answered within sinkTimeout. Under sinkMu.
func pulseAsk(start func(c uintptr) uintptr) bool {
	if loadIntrospect() != nil {
		return false
	}
	m := paMainloopNew()
	if m == 0 {
		return false
	}
	defer paMainloopFree(m)
	c := paContextNew(paMainloopGetAPI(m), cstr(pulseApp))
	if c == 0 {
		return false
	}
	defer paContextUnref(c)
	if paContextConnect(c, nil, paContextNoAutospawn, 0) < 0 {
		return false
	}
	defer paContextDisconnect(c)
	deadline := time.Now().Add(sinkTimeout)
	// iterate runs the main loop, without blocking in it, until done.
	iterate := func(done func() bool) bool {
		for !done() {
			if time.Now().After(deadline) || paMainloopIterate(m, 0, nil) < 0 {
				return false
			}
			if !done() {
				time.Sleep(2 * time.Millisecond)
			}
		}
		return true
	}
	settled := func() bool {
		st := paContextGetState(c)
		return st == paContextReady || st == paContextFailed || st == paContextTerminated
	}
	if !iterate(settled) || paContextGetState(c) != paContextReady {
		return false
	}
	op := start(c)
	if op == 0 {
		return false
	}
	defer paOperationUnref(op)
	return iterate(func() bool { return paOperationGetState(op) != paOperationRunning })
}

// pulseSinks returns PulseAudio's sinks, false when no server answers.
func pulseSinks() ([]pulseSink, bool) {
	return pulseQuery(func(c uintptr) uintptr { return paContextGetSinkInfoList(c, sinkCallback, 0) })
}

// sinkNamed returns PulseAudio's sink of the name, defaultSink for the
// default one, false when there is none or no server answers.
func sinkNamed(name string) (pulseSink, bool) {
	sinks, ok := pulseQuery(func(c uintptr) uintptr { return paContextGetSinkInfoByName(c, cstr(name), sinkCallback, 0) })
	if !ok || len(sinks) == 0 {
		return pulseSink{}, false
	}
	return sinks[0], true
}

func loadALSA() error {
	alsaOnce.Do(func() {
		lib, err := purego.Dlopen("libasound.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			alsaErr = fmt.Errorf("output: ALSA: %w", err)
			return
		}
		purego.RegisterLibFunc(&sndPcmOpen, lib, "snd_pcm_open")
		purego.RegisterLibFunc(&sndPcmSetParams, lib, "snd_pcm_set_params")
		purego.RegisterLibFunc(&sndPcmWritei, lib, "snd_pcm_writei")
		purego.RegisterLibFunc(&sndPcmRecover, lib, "snd_pcm_recover")
		purego.RegisterLibFunc(&sndPcmDelay, lib, "snd_pcm_delay")
		purego.RegisterLibFunc(&sndPcmDrop, lib, "snd_pcm_drop")
		purego.RegisterLibFunc(&sndPcmClose, lib, "snd_pcm_close")
		purego.RegisterLibFunc(&sndStrerror, lib, "snd_strerror")
		registerHints(lib)
	})
	return alsaErr
}

// Available returns nil where PulseAudio's or ALSA's library is installed,
// else why there is no output.
func Available() error {
	perr := loadPulse()
	if perr == nil {
		return nil
	}
	aerr := loadALSA()
	if aerr == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrUnsupported, errors.Join(perr, aerr))
}

// Devices returns PulseAudio's sinks, sorted by name, the default one
// marked, or, where no PulseAudio server answers, ALSA's output devices.
func Devices() ([]Device, error) {
	if err := Available(); err != nil {
		return nil, err
	}
	if sinks, ok := pulseSinks(); ok {
		def, _ := sinkNamed(defaultSink)
		return pulseDevices(sinks, def.name), nil
	}
	if loadALSA() == nil {
		return alsaDevices(alsaHints()), nil
	}
	return nil, ErrNoDevice
}

// present reports whether the device of the ID id is there, as Devices
// would list it, and false for ok when the system doesn't tell.
func present(id string) (here, ok bool) {
	if name, isALSA := strings.CutPrefix(id, alsaPrefix); isALSA {
		if loadALSA() != nil {
			return false, false
		}
		for _, h := range alsaHints() {
			if h.name == name {
				return true, true
			}
		}
		return false, true
	}
	sinks, ok := pulseSinks()
	if !ok {
		return false, false
	}
	for _, s := range sinks {
		if s.name == id {
			return true, true
		}
	}
	return false, true
}

// device is PulseAudio's stream or ALSA's.
type device interface {
	// channels returns the channels of its frames: 2, or Surround.
	channels() int
	// rate returns the rate of its frames, in Hz.
	rate() int
	// write plays interleaved frames after those before, waiting while the
	// device holds enough.
	write(samples []float32) error
	// delay returns the frames written that the device has yet to play.
	delay() int64
	// close drops what the device holds, and closes it.
	close()
}

// wish is what a stream asks of the devices it opens: its channels, its
// rate, and whether to have the device it asks for to itself, for samples
// of bits, which it dithers with dither where it cuts them.
type wish struct {
	channels, rate int
	exclusive      bool
	bits           int
	dither         *dither
}

// openDevice opens the device a stream that asks for the device want plays
// on: want, while it's there and the stream may try it, else the default
// device, and reports whether that is in want's place. When want is there
// but fails to open, the default device plays, and a keeps the stream from
// trying want for a while. A stream that asks for want to itself plays
// shared on it, or through the sound server on its card, from its first
// buffer, when it can't have it so, and shared says why: that isn't a
// failure.
func openDevice(want string, a *avoid, w wish) (d device, fallback bool, shared error, err error) {
	if err := Available(); err != nil {
		return nil, false, nil, err
	}
	if want != "" && a.may(time.Now()) {
		d, why, ok := openWanted(want, w)
		if ok {
			return d, false, why, nil
		}
		if here, _ := present(want); here {
			a.failed(time.Now())
			// Nor shared: the default device plays, and the stream says
			// why it doesn't have want.
			shared = why
		}
	}
	var perr, aerr error
	if loadPulse() == nil {
		d, err := openPulse("", w.channels, w.rate)
		if err == nil {
			return d, want != "", shared, nil
		}
		perr = err
	}
	if loadALSA() == nil {
		d, err := openALSA("default", w.rate)
		if err == nil {
			return d, want != "", shared, nil
		}
		aerr = err
	}
	return nil, false, nil, fmt.Errorf("%w: %w", ErrNoDevice, errors.Join(perr, aerr))
}

// openWanted opens the device of the ID want, and tells why it plays
// shared where the stream asks for it to itself, false when it isn't there
// or can't open. A card's raw device plays to itself where the stream asks
// for it so and can have it, else through the sound server on its card,
// or ALSA's plughw, which converts; a sink of the sound server plays
// shared, whose card's rate shared tells.
func openWanted(want string, w wish) (device, error, bool) {
	if name, isALSA := strings.CutPrefix(want, alsaPrefix); isALSA {
		if loadALSA() != nil {
			return nil, nil, false
		}
		if card, dev, raw := rawCard(name); raw {
			var shared error
			if w.exclusive {
				d, err := openRaw(name, card, dev, w.bits, w.rate, w.dither)
				if err == nil {
					return d, nil, true
				}
				shared = err
			}
			d, err := openOnCard(card, dev, w)
			return d, shared, err == nil
		}
		d, err := openALSA(name, w.rate)
		var shared error
		if w.exclusive {
			shared = fmt.Errorf("output: ALSA: %s is no card's raw device (hw:)", name)
		}
		return d, shared, err == nil
	}
	if loadPulse() != nil {
		return nil, nil, false
	}
	// A sound server may put a stream asked for a sink that isn't there on
	// another: only a sink that is there is asked for.
	sink, here := sinkNamed(want)
	if !here {
		return nil, nil, false
	}
	p, err := openPulse(want, w.channels, w.rate)
	if err != nil {
		return nil, nil, false
	}
	var shared error
	if w.exclusive {
		p.card, p.pcm, p.server = sink.card, sink.device, cmp.Or(pulseServer(), "PulseAudio")
		shared = p.shares()
	}
	return p, shared, true
}

// openOnCard opens a shared stream on the card of the raw device dev: on
// the sound server's sink of the card, of that device where the server
// tells, else on ALSA's plughw of it, which converts.
func openOnCard(card string, dev int, w wish) (device, error) {
	index := -1
	if loadRaw() == nil {
		index = cardIndex(card)
	}
	if loadPulse() == nil && index >= 0 {
		if sinks, ok := pulseSinks(); ok {
			if name := cardSink(sinks, index, dev); name != "" {
				if d, err := openPulse(name, w.channels, w.rate); err == nil {
					return d, nil
				}
			}
		}
	}
	return openALSA(fmt.Sprintf("plughw:CARD=%s,DEV=%d", card, dev), w.rate)
}

type pulseDevice struct {
	s  uintptr
	ch int
	r  int
	// card and pcm are the ALSA card and device of the sink, -1 where it
	// has none, and server the sound server, while a stream that asked
	// for the sink to itself plays shared on it.
	card, pcm int
	server    string
}

// openPulse opens a stream of channels at rate on the sink of the name,
// the default sink for "": of Surround where the sink has 5.1 or more,
// else stereo. The sound server converts the rate to the sink's.
func openPulse(sink string, channels, rate int) (*pulseDevice, error) {
	ch := 2
	var chmap unsafe.Pointer
	if channels == Surround {
		name := sink
		if name == "" {
			name = defaultSink
		}
		if s, ok := sinkNamed(name); ok {
			if m, ok := pulseSurroundMap(s.positions); ok {
				cm := &paChannelMap{channels: Surround}
				copy(cm.position[:], m[:])
				ch, chmap = Surround, unsafe.Pointer(cm)
			}
		}
	}
	spec := paSampleSpec{format: paSampleFloat32LE, rate: uint32(rate), channels: uint8(ch)}
	frameBytes := uint32(4 * ch)
	// bufferDuration ahead, asked for more every period.
	attr := paBufferAttr{
		maxLength: ^uint32(0),
		tLength:   uint32(int64(rate)*int64(bufferDuration)/int64(time.Second)) * frameBytes,
		preBuf:    ^uint32(0),
		minReq:    uint32(periodOf(rate)) * frameBytes,
		fragSize:  ^uint32(0),
	}
	var dev *byte
	if sink != "" {
		dev = cstr(sink)
	}
	var code int32
	s := paSimpleNew(nil, cstr(pulseApp), paStreamPlayback, dev, cstr("Music"), &spec, chmap, unsafe.Pointer(&attr), &code)
	if s == 0 {
		if ch == Surround {
			return openPulse(sink, 2, rate)
		}
		return nil, fmt.Errorf("output: PulseAudio: %s", paStrerror(code))
	}
	return &pulseDevice{s: s, ch: ch, r: rate, card: -1, pcm: -1}, nil
}

// shares is why a stream that asked for the sink to itself plays shared
// on it: the server shares it, at the rate its card plays at.
func (d *pulseDevice) shares() error {
	return &SoundServer{Name: d.server, Rate: cardRate(d.card, d.pcm)}
}

func (d *pulseDevice) channels() int { return d.ch }
func (d *pulseDevice) rate() int     { return d.r }

func (d *pulseDevice) write(samples []float32) error {
	var code int32
	if paSimpleWrite(d.s, unsafe.Pointer(&samples[0]), uintptr(len(samples)*4), &code) < 0 {
		return fmt.Errorf("output: PulseAudio: %s", paStrerror(code))
	}
	return nil
}

func (d *pulseDevice) delay() int64 {
	var code int32
	us := paSimpleGetLatency(d.s, &code)
	if us == ^uint64(0) {
		return 0
	}
	return int64(us) * int64(d.r) / 1_000_000
}

func (d *pulseDevice) close() {
	var code int32
	paSimpleFlush(d.s, &code)
	paSimpleFree(d.s)
}

type alsaDevice struct {
	pcm uintptr
	r   int
}

// openALSA opens ALSA's device of the name, in stereo at rate, which ALSA
// converts to the device's where it must.
func openALSA(name string, rate int) (*alsaDevice, error) {
	var pcm uintptr
	if e := sndPcmOpen(&pcm, cstr(name), sndPcmStreamPlayback, 0); e < 0 {
		return nil, fmt.Errorf("output: ALSA: %s", sndStrerror(e))
	}
	latency := uint32(bufferDuration / time.Microsecond)
	if e := sndPcmSetParams(pcm, sndPcmFormatFloatLE, sndPcmAccessRWInterleaved, 2, uint32(rate), 1, latency); e < 0 {
		sndPcmClose(pcm)
		return nil, fmt.Errorf("output: ALSA: %s", sndStrerror(e))
	}
	return &alsaDevice{pcm, rate}, nil
}

func (d *alsaDevice) channels() int { return 2 }
func (d *alsaDevice) rate() int     { return d.r }

func (d *alsaDevice) write(samples []float32) error {
	for len(samples) > 0 {
		n := sndPcmWritei(d.pcm, unsafe.Pointer(&samples[0]), uintptr(len(samples)/2))
		if n < 0 {
			// An underrun or a suspend, recovered from by preparing the
			// device again.
			if e := sndPcmRecover(d.pcm, int32(n), 1); e < 0 {
				return fmt.Errorf("output: ALSA: %s", sndStrerror(e))
			}
			continue
		}
		samples = samples[2*n:]
	}
	return nil
}

func (d *alsaDevice) delay() int64 {
	var n int
	if sndPcmDelay(d.pcm, &n) < 0 {
		return 0
	}
	return int64(max(n, 0))
}

func (d *alsaDevice) close() {
	sndPcmDrop(d.pcm)
	sndPcmClose(d.pcm)
}

// Stream plays what its render function makes on the default output, or
// on the device its Options name, while that one is there.
type Stream struct {
	render func([]float32, int)
	// asked is the channels the stream asks for, rate the rate it asks
	// for, and want the device it asks for, "" for the default.
	asked int
	rate  int
	want  string
	avoid avoid
	mover *mover
	// exclusive and bits are what the stream asks of the device it asks
	// for, to itself (exclusive_linux.go); mode is told how it plays,
	// told is what it was told last, shared why the device plays shared,
	// and dither the noise of samples cut to 16 bits.
	exclusive bool
	bits      int
	mode      func(Mode)
	told      *Mode
	shared    error
	dither    dither
	// volume is the gain of the volume, as SetDeviceVolume set it last,
	// in the bits of a float64, for a device that plays it itself.
	volume atomic.Uint64
	// dev is the device that plays, which the stream's goroutine changes;
	// fallback is set while it is the default device in want's place, and
	// move once the stream should open its device again, as the device it
	// asks for went away or came back.
	dev      device
	fallback atomic.Bool
	move     atomic.Bool
	stopping atomic.Bool
	done     chan struct{}
	delay    atomic.Int64 // frames
	// playing is the rate of the device that plays.
	playing atomic.Int64
}

// Open starts a stream as o tells: of o.Channels, 2, or Surround for 5.1,
// which it plays where PulseAudio's sink has 5.1 or more, else stereo, on
// o.Device or the default device. A stream of 5.1 on the default device
// stays one when the default sink changes, which the sound server then
// mixes down. Open returns once the device is open.
func Open(o Options) (*Stream, error) {
	s := &Stream{render: o.Render, asked: o.Channels, rate: rateOf(o.Rate), want: o.Device, mover: newMover(o), done: make(chan struct{}),
		exclusive: o.Exclusive, bits: o.Bits, mode: o.Mode}
	s.volume.Store(math.Float64bits(o.Volume))
	dev, fallback, shared, err := openDevice(s.want, &s.avoid, s.wish())
	if err != nil {
		return nil, err
	}
	s.dev = dev
	s.fallback.Store(fallback)
	s.opened(shared)
	s.mover.tell(fallback)
	if s.want != "" {
		go s.watch()
	}
	go func() {
		err := s.run()
		s.dev.close()
		close(s.done)
		if err != nil && o.Failed != nil {
			o.Failed(err)
		}
	}()
	return s, nil
}

// wish is what the stream asks of the devices it opens.
func (s *Stream) wish() wish {
	return wish{channels: s.asked, rate: s.rate, exclusive: s.exclusive, bits: s.bits, dither: &s.dither}
}

// opened gives a device that plays the volume itself the volume's level,
// and tells Mode how the device that plays does, shared being why it plays
// shared, unless it told so last, before render plays on it.
func (s *Stream) opened(shared error) {
	s.playing.Store(int64(s.dev.rate()))
	raw, exclusive := s.dev.(*rawDevice)
	if exclusive && raw.volume != nil {
		raw.volume.open(math.Float64frombits(s.volume.Load()))
	}
	s.shared = shared
	if s.mode == nil || !s.exclusive {
		return
	}
	m := Mode{Rate: s.dev.rate(), Channels: s.dev.channels(), Shared: shared}
	if exclusive {
		m.Exclusive, m.Bits, m.Float, m.DeviceVolume = true, raw.format.bits, raw.format.float, raw.volume != nil
	}
	if s.told != nil && s.told.Equal(m) {
		return
	}
	s.told = &m
	s.mode(m)
}

// SetDeviceVolume sets the gain of the volume, from 0 to 1, that a device
// the stream has to itself plays at, while its Mode tells DeviceVolume:
// the stream's goroutine sets it on the device by the next period.
func (s *Stream) SetDeviceVolume(gain float64) { s.volume.Store(math.Float64bits(gain)) }

// Stop stops the stream and closes the device. It waits for the stream's
// goroutine to end; render is not called after.
func (s *Stream) Stop() {
	s.stopping.Store(true)
	<-s.done
}

// Delay returns how long what render makes now waits before it plays.
func (s *Stream) Delay() time.Duration {
	return time.Duration(s.delay.Load()) * time.Second / time.Duration(s.playing.Load())
}

// watch checks, every checkInterval until the stream ends, whether the
// device the stream asks for went away, or came back, and has the stream
// open its device again then. It asks the sound server beside the stream's
// goroutine, which a slow answer would hold up.
func (s *Stream) watch() {
	t := time.NewTicker(checkInterval)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		here, ok := present(s.want)
		if ok && here == s.fallback.Load() {
			s.move.Store(true)
		}
	}
}

func (s *Stream) run() error {
	var buf []float32
	lastCheck := time.Now()
	for !s.stopping.Load() {
		if s.move.Swap(false) && s.moves() {
			if err := s.reopen(); err != nil {
				return err
			}
		}
		ch := s.dev.channels()
		if period := periodOf(s.dev.rate()); len(buf) != ch*period {
			buf = make([]float32, ch*period)
		}
		if err := s.fill(buf, ch); err != nil {
			return err
		}
		if err := s.dev.write(buf); err != nil {
			if s.want == "" || s.fallback.Load() {
				return err
			}
			// The device asked for went away: the default device plays.
			if err := s.reopen(); err != nil {
				return err
			}
			continue
		}
		s.delay.Store(s.dev.delay())
		if raw, ok := s.dev.(*rawDevice); ok && raw.volume != nil {
			raw.volume.set(math.Float64frombits(s.volume.Load()))
		}
		if time.Since(lastCheck) >= checkInterval {
			lastCheck = time.Now()
			s.rateChanged()
		}
	}
	return nil
}

// rateChanged tells Mode the rate the card under the sound server's sink
// a stream that asked for it to itself plays at, as it changes: PipeWire
// switches it to the stream's once the stream plays, where its
// default.clock.allowed-rates lists that rate.
func (s *Stream) rateChanged() {
	d, ok := s.dev.(*pulseDevice)
	if !ok || s.shared == nil || d.server == "" {
		return
	}
	if shared := d.shares(); shared.Error() != s.shared.Error() {
		s.opened(shared)
	}
}

// moves reports whether the stream, which watch asked to move, opens its
// device again: not while it plays on the default device after the device
// it asks for failed to open, until it may try that one again.
func (s *Stream) moves() bool {
	return !s.fallback.Load() || s.avoid.may(time.Now())
}

// reopen closes the device that plays, and opens the one the stream should
// play on: what the device before held is dropped.
func (s *Stream) reopen() error {
	s.dev.close()
	s.delay.Store(0)
	dev, fallback, shared, err := openDevice(s.want, &s.avoid, s.wish())
	if err != nil {
		// The stream's end closes a device: this one is closed already.
		s.dev = closed{}
		return err
	}
	s.dev = dev
	s.fallback.Store(fallback)
	s.opened(shared)
	s.mover.tell(fallback)
	return nil
}

// closed is the device of a stream whose device closed, and couldn't open
// again.
type closed struct{}

func (closed) channels() int         { return 2 }
func (closed) rate() int             { return Rate }
func (closed) write([]float32) error { return ErrNoDevice }
func (closed) delay() int64          { return 0 }
func (closed) close()                {}

// fill renders into buf, of ch channels, turning a panic of render into an
// error.
func (s *Stream) fill(buf []float32, ch int) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("output: rendering the audio failed: %v", v)
		}
	}()
	s.render(buf, ch)
	return nil
}
