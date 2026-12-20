//go:build windows && (amd64 || arm64) && !noasio

package output

// The host of ASIO drivers (#928). A driver is a COM object of its own
// class, which CoCreateInstance makes with the class's CLSID as the ID of
// its interface too, IASIO, in a single-threaded apartment only: drivers
// are apartment-threaded, and some post messages to the thread that made
// them. So each driver lives on an apartment of its own, a thread with a
// message loop, which makes every call of it (asio_apartment_windows.go).
// The driver calls the host
// back from a thread of its own, as each half of its double buffer is due:
// the callbacks only copy the samples a stream's goroutine packed into a
// ring, and wake it. Go runs callbacks from threads it didn't make, as
// syscall.NewCallback's are, by borrowing a thread of its own for each.

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

var (
	// asioCallWait is how long a stream waits for a driver's call to
	// return before it plays on the default device in its place.
	asioCallWait = 10 * time.Second
	// asioStall is how long a driver that plays may go without asking for
	// samples, or one that starts before it asks for the first, before the
	// stream plays on the default device in its place.
	asioStall = time.Second
	// asioResetsMost are the most resets a driver asks for within
	// asioResetsWithin that a stream makes: past them, it plays on the
	// default device.
	asioResetsMost   = 5
	asioResetsWithin = 10 * time.Second
)

const (
	clsctxInprocServer = 0x1
	// regdbEClassNotReg is REGDB_E_CLASSNOTREG: no class of the CLSID is
	// registered, for 64-bit apps.
	regdbEClassNotReg = 0x80040154
	// eBadExeFormat is ERROR_BAD_EXE_FORMAT as an HRESULT: the class's
	// file isn't for this app's machine.
	eBadExeFormat = 0x800700C1
)

// asioArch is the machine MixMusic is built for, as runtime.GOARCH names
// it, whose drivers' files it loads: tests set another.
var asioArch = runtime.GOARCH

// asioHung is set while a driver's call hasn't returned within
// asioCallWait, until it does and its apartment ends, or another
// apartment's call hasn't: streams then play on the default device at
// once, rather than wait for the driver.
var asioHung atomic.Bool

// asioCreate makes the driver of the class clsid, on an apartment's
// thread: tests make others.
var asioCreate = func(clsid *guid) (*asio.Driver, error) {
	var d *asio.Driver
	if err := check(coCreate(uintptr(unsafe.Pointer(clsid)), uintptr(unsafe.Pointer(&d)))); err != nil {
		return nil, err
	}
	if d == nil {
		return nil, hresult(eNoInterface)
	}
	return d, nil
}

// coCreate makes the object of the class clsid in this process, with
// clsid as the ID of its interface too, and writes it to out. The
// directive moves what clsid and out point to to the heap, which Go never
// moves, for the call: the driver may call the host back as it loads,
// which may move the goroutine's stack.
//
//go:uintptrescapes
func coCreate(clsid, out uintptr) uintptr {
	r, _, _ := syscall.SyscallN(procCoCreateInstance.Addr(), clsid, 0, clsctxInprocServer, clsid, out)
	return r
}

// parseGUID reads a CLSID as the registry writes it,
// {XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}.
func parseGUID(s string) (guid, bool) {
	if !isCLSID(s) {
		return guid{}, false
	}
	hex := func(from, to int) uint64 {
		var n uint64
		for _, c := range []byte(s[from:to]) {
			switch {
			case c >= 'a':
				c -= 'a' - 10
			case c >= 'A':
				c -= 'A' - 10
			default:
				c -= '0'
			}
			n = n<<4 | uint64(c)
		}
		return n
	}
	g := guid{data1: uint32(hex(1, 9)), data2: uint16(hex(10, 14)), data3: uint16(hex(15, 19))}
	g.data4[0], g.data4[1] = byte(hex(20, 22)), byte(hex(22, 24))
	for i := range 6 {
		g.data4[2+i] = byte(hex(25+2*i, 27+2*i))
	}
	return g, true
}

// asioFormat is the format of samples of an ASIO driver's type, false for
// those the engine doesn't make: big-endian ones, of Macs of old, and DSD.
func asioFormat(t asio.SampleType) (sampleFormat, bool) {
	switch t {
	case asio.Int16LSB:
		return int16Samples, true
	case asio.Int24LSB:
		return packed24Samples, true
	case asio.Int32LSB:
		return int32Samples, true
	case asio.Float32LSB:
		return float32Samples, true
	case asio.Float64LSB:
		return float64Samples, true
	case asio.Int32LSB16:
		return low16Samples, true
	case asio.Int32LSB18:
		return low18Samples, true
	case asio.Int32LSB20:
		return low20Samples, true
	case asio.Int32LSB24:
		return low24Samples, true
	}
	return sampleFormat{}, false
}

var (
	// asioActive is the host whose driver the callbacks serve. Drivers
	// play for one host at a time: asioSlot is taken from a host's start
	// to its end.
	asioActive atomic.Pointer[asioHost]
	asioSlot   = make(chan struct{}, 1)
	// asioCallbacks are the callbacks every driver is given, made once:
	// Go never frees a callback.
	asioCallbacks     asio.Callbacks
	asioCallbacksOnce sync.Once
)

// callbacks returns the host's callbacks, made the first time.
func callbacks() *asio.Callbacks {
	asioCallbacksOnce.Do(func() {
		asioCallbacks = asio.Callbacks{
			BufferSwitch: syscall.NewCallback(func(index, _ uintptr) uintptr {
				asioSwitch(index)
				return 0
			}),
			// The rate, a double, comes in a register Go's callbacks don't
			// read: the stream asks the driver for it.
			SampleRateDidChange: syscall.NewCallback(func(uintptr) uintptr {
				asioServe(func(h *asioHost) { h.rateMoved.Store(true) })
				return 0
			}),
			Message: syscall.NewCallback(func(selector, value, _, _ uintptr) uintptr {
				return uintptr(uint32(asioMessage(int32(selector), int32(value))))
			}),
			BufferSwitchTimeInfo: syscall.NewCallback(func(params, index, _ uintptr) uintptr {
				asioSwitch(index)
				return params
			}),
		}
	})
	return &asioCallbacks
}

// asioServe runs f on the host that plays, if one does, and wakes its
// stream. A panic, which can't unwind through the driver, is dropped.
func asioServe(f func(h *asioHost)) {
	defer func() { recover() }()
	h := asioActive.Load()
	if h == nil {
		return
	}
	h.inside.Add(1)
	defer h.inside.Add(-1)
	if asioActive.Load() != h {
		return
	}
	f(h)
	syscall.SyscallN(procSetEvent.Addr(), uintptr(h.wake))
}

// asioSwitch fills the half of the index of the buffers of the driver
// that plays.
func asioSwitch(index uintptr) {
	asioServe(func(h *asioHost) { h.bufferSwitch(int(index & 1)) })
}

// asioMessage answers a driver's message of selector (asio.h:446-486), at
// once: what it asks of the stream, the stream does on its goroutine.
func asioMessage(selector, value int32) int32 {
	switch selector {
	case asio.SelectorSupported:
		switch value {
		case asio.EngineVersion, asio.ResetRequest, asio.ResyncRequest, asio.LatenciesChanged,
			asio.SupportsTimeInfo, asio.Overload:
			return 1
		}
	case asio.EngineVersion:
		return 2
	case asio.ResetRequest:
		asioServe(func(h *asioHost) { h.resetAsked.Store(true) })
		return 1
	case asio.ResyncRequest:
		// The stream keeps no time of the driver's to sync.
		return 1
	case asio.LatenciesChanged:
		asioServe(func(h *asioHost) { h.latencyMoved.Store(true) })
		return 1
	case asio.SupportsTimeInfo:
		return 1
	case asio.Overload:
		asioServe(func(h *asioHost) { h.overloads.Add(1) })
		return 1
	}
	return 0
}

// asioHost is an ASIO driver a stream plays on: on its apartment, the
// driver, and what the stream chose of it; and what its callbacks touch.
type asioHost struct {
	apt   *apartment
	clsid guid
	// first is the first of the two outputs the stream plays on, and
	// outputs those the driver has, as setup found them.
	first, outputs int
	// driver, created and started are the driver's state, and loadErr why
	// CoCreateInstance failed, which only the apartment's thread writes: the
	// stream's goroutine reads loadErr once that call returned, and the
	// buffer switches driver while bound.
	driver           *asio.Driver
	created, started bool
	loadErr          error

	// What setup chose, which the stream reads between calls, and the
	// callbacks while running: the rate, the frames of each half, the
	// format of each output, the output's latency in frames, whether the
	// driver takes outputReady, and each output's halves.
	rate    int
	frames  int
	formats [2]sampleFormat
	latency atomic.Int64
	ready   bool
	infos   []asio.BufferInfo
	halves  [2][2][]byte
	// The ring of blocks the stream packs, each output's samples from its
	// offset, and the stream's samples of a block, interleaved, and of an
	// output.
	ring    *blockRing
	offsets [3]int
	mix     []float32
	scratch []float32

	// wake wakes the stream: after each buffer switch, and as the driver
	// asks for something.
	wake syscall.Handle
	// running is set while the callbacks fill the halves from the ring,
	// and bound while the halves are the driver's, which they fill with
	// silence while not running; inside counts the callbacks running.
	running, bound atomic.Bool
	inside         atomic.Int32
	// switches, underruns and overloads count the buffer switches, those
	// the ring had no block for, and the overloads the driver told.
	switches, underruns, overloads atomic.Uint64
	// What the driver asked for, which the stream does: a reset, a look
	// at its rate, and at its latencies.
	resetAsked, rateMoved, latencyMoved atomic.Bool
	// resets are when the stream reset the driver, of the last
	// asioResetsWithin.
	resets []time.Time
}

// openASIO opens the driver of the class clsid for a stream at rate on its
// outputs from first: it loads it on an apartment of its own, and readies
// its buffers, at rate or the rate of exclusiveRates it takes, else at its
// own. Its error says why the stream can't play on it.
func openASIO(clsid string, first, rate int) (*asioHost, error) {
	g, ok := parseGUID(clsid)
	if !ok {
		return nil, ErrASIOMissing
	}
	if drivers, err := listASIO(); err == nil {
		for _, d := range drivers {
			if d.ID == asioPrefix+clsid && d.Unavailable != nil {
				return nil, d.Unavailable
			}
		}
	}
	if asioHung.Load() {
		return nil, ErrASIOHung
	}
	select {
	case asioSlot <- struct{}{}:
	case <-time.After(asioCallWait):
		return nil, ErrASIOBusy
	}
	apt, err := newApartment()
	if err != nil {
		<-asioSlot
		return nil, err
	}
	ev, _, errno := syscall.SyscallN(procCreateEventW.Addr(), 0, 0, 0, 0)
	if ev == 0 {
		apt.close()
		<-asioSlot
		return nil, &ASIOFailure{Call: "CreateEvent", Err: errno}
	}
	h := &asioHost{apt: apt, clsid: g, first: first, wake: syscall.Handle(ev)}
	err = h.load()
	if err == nil {
		err = h.setup(rate)
	}
	if err != nil {
		h.close()
		return nil, err
	}
	h.prepare()
	return h, nil
}

// on runs f, a call of the driver, on the apartment's thread, and returns
// its error, or ErrASIOHung once it went asioCallWait without returning:
// each call has its own time.
func (h *asioHost) on(f func(d *asio.Driver) error) error {
	var err error
	if aerr := h.apt.do(func() { err = f(h.driver) }); aerr != nil {
		return aerr
	}
	return err
}

// failure is why the driver's method call failed with err, in its own
// words too, on the apartment's thread.
func (h *asioHost) failure(call string, err error) error {
	return &ASIOFailure{Call: call, Err: err, Message: h.driver.ErrorMessage()}
}

// load makes the driver, and inits it.
func (h *asioHost) load() error {
	if err := h.apt.do(func() { h.driver, h.loadErr = asioCreate(&h.clsid) }); err != nil {
		return err
	}
	if err := h.loadErr; err != nil {
		if errors.Is(err, hresult(regdbEClassNotReg)) {
			return fmt.Errorf("%w (%w)", ErrASIOMissing, err)
		}
		// On Arm, a file not for Arm64 that the list didn't tell of, as
		// one it couldn't read: the 64-bit view names x64's, as a 32-bit
		// file there is told of beforehand.
		if asioArch == "arm64" && errors.Is(err, hresult(eBadExeFormat)) {
			return fmt.Errorf("%w (%w)", ErrASIOX64, err)
		}
		return &ASIOFailure{Call: "CoCreateInstance", Err: err}
	}
	return h.on(func(d *asio.Driver) error {
		if !d.Init(h.apt.window) {
			return &ASIOFailure{Call: "init", Message: d.ErrorMessage()}
		}
		return nil
	})
}

// setup readies the driver's buffers for a stream at rate: the format of
// each output, the rate, the size of buffer, and the buffers, whose
// callbacks serve h from then on.
func (h *asioHost) setup(rate int) error {
	var outputs int
	if err := h.on(func(d *asio.Driver) (err error) {
		if _, outputs, err = d.Channels(); err != nil {
			return h.failure("getChannels", err)
		}
		return nil
	}); err != nil {
		return err
	}
	h.outputs = outputs
	if outputs < h.first+2 {
		return &ASIOOutputs{First: h.first, Outputs: outputs}
	}
	for ch := range 2 {
		var info asio.ChannelInfo
		if err := h.on(func(d *asio.Driver) (err error) {
			if info, err = d.ChannelInfo(h.first+ch, false); err != nil {
				return h.failure("getChannelInfo", err)
			}
			return nil
		}); err != nil {
			return err
		}
		f, ok := asioFormat(info.Type)
		if !ok {
			return fmt.Errorf("%w: %v", ErrASIOFormat, info.Type)
		}
		h.formats[ch] = f
	}
	var err error
	if h.rate, err = h.chooseRate(rate); err != nil {
		return err
	}
	var sizes asio.BufferSizes
	if err := h.on(func(d *asio.Driver) (err error) {
		if sizes, err = d.BufferSize(); err != nil {
			return h.failure("getBufferSize", err)
		}
		return nil
	}); err != nil {
		return err
	}
	h.frames = asioBufferFrames(sizes.Min, sizes.Max, sizes.Preferred, sizes.Granularity, h.rate)
	if h.frames <= 0 {
		return &ASIOFailure{Call: "getBufferSize", Err: asio.InvalidParameter}
	}
	h.infos = []asio.BufferInfo{{ChannelNum: int32(h.first)}, {ChannelNum: int32(h.first + 1)}}
	asioActive.Store(h)
	if err := h.on(func(d *asio.Driver) error {
		if err := d.CreateBuffers(h.infos, h.frames, callbacks()); err != nil {
			return h.failure("createBuffers", err)
		}
		h.created = true
		return nil
	}); err != nil {
		return err
	}
	for ch, info := range h.infos {
		for half, p := range info.Buffers {
			if p == nil {
				return &ASIOFailure{Call: "createBuffers", Err: asio.NoMemory}
			}
			h.halves[ch][half] = unsafe.Slice((*byte)(p), h.frames*h.formats[ch].bytes())
		}
	}
	h.bound.Store(true)
	h.latency.Store(int64(h.frames))
	return h.on(func(d *asio.Driver) error {
		if _, out, err := d.Latencies(); err == nil && out > 0 {
			h.latency.Store(int64(out))
		}
		h.ready = d.OutputReady() == nil
		return nil
	})
}

// chooseRate sets the driver to the first rate of exclusiveRates(rate) it
// takes, and returns it, or else, as on an external clock, the rate it
// plays at.
func (h *asioHost) chooseRate(rate int) (int, error) {
	var (
		now    float64
		nowErr error
	)
	if err := h.on(func(d *asio.Driver) error { now, nowErr = d.SampleRate(); return nil }); err != nil {
		return 0, err
	}
	for _, r := range exclusiveRates(rate) {
		var takes bool
		if err := h.on(func(d *asio.Driver) error { takes = d.CanSampleRate(float64(r)) == nil; return nil }); err != nil {
			return 0, err
		}
		if !takes {
			continue
		}
		if nowErr == nil && now == float64(r) {
			return r, nil
		}
		var set bool
		if err := h.on(func(d *asio.Driver) error { set = d.SetSampleRate(float64(r)) == nil; return nil }); err != nil {
			return 0, err
		}
		if set {
			return r, nil
		}
	}
	if err := h.on(func(d *asio.Driver) error {
		if now, nowErr = d.SampleRate(); nowErr != nil {
			return h.failure("getSampleRate", nowErr)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	if now < 1 || math.IsNaN(now) || now > 1e7 {
		return 0, &ASIOFailure{Call: "getSampleRate", Err: asio.NoClock}
	}
	return int(math.Round(now)), nil
}

// prepare makes the ring of the buffers setup readied, and what the stream
// packs it with.
func (h *asioHost) prepare() {
	h.offsets[1] = h.frames * h.formats[0].bytes()
	h.offsets[2] = h.offsets[1] + h.frames*h.formats[1].bytes()
	h.ring = newBlockRing(asioBlocks(h.frames, h.rate), h.offsets[2])
	h.mix = make([]float32, 2*h.frames)
	h.scratch = make([]float32, h.frames)
}

// unload stops the driver, lets its buffers go and releases it, on the
// apartment's thread, once no buffer switch fills its buffers.
func (h *asioHost) unload() {
	h.running.Store(false)
	d := h.driver
	if d == nil {
		return
	}
	if h.started {
		d.Stop()
		h.started = false
	}
	h.bound.Store(false)
	h.quiet()
	if h.created {
		d.DisposeBuffers()
		h.created = false
	}
	d.Release()
	h.driver = nil
}

// quiet waits for the callbacks that run to return, a second at most.
func (h *asioHost) quiet() {
	for i := 0; i < 1000 && h.inside.Load() > 0; i++ {
		time.Sleep(time.Millisecond)
	}
}

// close unloads the driver and ends its apartment, and with them the host,
// which frees the slot: at once, or, while a call of the driver hasn't
// returned, once it does.
func (h *asioHost) close() {
	h.running.Store(false)
	h.apt.post(func() {
		h.unload()
		asioActive.CompareAndSwap(h, nil)
		h.quiet()
		syscall.CloseHandle(h.wake)
		<-asioSlot
	})
	h.apt.close()
}

// bufferSwitch fills the half of the index of each output's buffer with a
// block of the ring, else with silence, on the driver's thread: it copies,
// and calls the driver's outputReady, nothing more. While the stream
// stops, or opens the driver again, it fills it with silence, which the
// driver plays rather than the half it played last, until it stops.
func (h *asioHost) bufferSwitch(half int) {
	if !h.bound.Load() {
		return
	}
	var block []byte
	if h.running.Load() {
		block = h.ring.front()
	}
	for ch := range 2 {
		dst := h.halves[ch][half]
		if block != nil {
			copy(dst, block[h.offsets[ch]:h.offsets[ch+1]])
		} else {
			clear(dst)
		}
	}
	switch {
	case block != nil:
		h.ring.pop()
	case h.running.Load():
		h.underruns.Add(1)
	}
	if h.ready {
		h.driver.OutputReady()
	}
	h.switches.Add(1)
}

// prime fills the halves before the driver starts: it plays half 1 first,
// then asks for half 0 (asio.h:23-43). The stream's goroutine reads the
// ring here, as no buffer switch does yet.
func (h *asioHost) prime() {
	block := h.ring.front()
	for ch := range 2 {
		clear(h.halves[ch][0])
		if block != nil {
			copy(h.halves[ch][1], block[h.offsets[ch]:h.offsets[ch+1]])
		} else {
			clear(h.halves[ch][1])
		}
	}
	if block != nil {
		h.ring.pop()
	}
}

// mode is how the stream plays on the driver.
func (h *asioHost) mode() Mode {
	f := h.formats[0]
	if g := h.formats[1]; g.bits < f.bits {
		f = g
	}
	return Mode{Exclusive: true, Bits: f.bits, Float: f.float, Rate: h.rate, Channels: 2}
}
