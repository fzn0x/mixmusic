//go:build windows && (amd64 || arm64) && !noasio

package output

// A fake ASIO driver, in the test's own process, as the ASIO tests of
// comparable hosts have: a COM object whose methods are Go callbacks,
// which tests have the host make in place of CoCreateInstance
// (asioCreate). It plays nothing: a goroutine of its own, or threads of
// Windows' own, switch its buffers in time, and it keeps what the host
// wrote in each half, as hardware would play it.

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

var (
	procCreateThread       = kernel32.NewProc("CreateThread")
	procIsWindow           = user32.NewProc("IsWindow")
	procCoGetApartmentType = ole32.NewProc("CoGetApartmentType")
)

// fakeCLSID is the fake driver's class, which no registry lists.
const fakeCLSID = "{0F8A51E0-6F5B-4F0B-9C1E-7D2A3B4C5D6E}"

// fakeASIO is a fake driver. The fields up to mu are what it is, which a
// test sets before the host makes it; those after, what it went through.
type fakeASIO struct {
	vtbl *asio.Vtbl

	outputs int
	// types are the formats of its outputs, Int32LSB past them.
	types []asio.SampleType
	// rates are those it plays at, none for an external clock; rate is
	// the one it plays at.
	rates []float64
	sizes asio.BufferSizes
	// latency is its outputs', in frames.
	latency int
	// outputReady is set when it takes outputReady; timeInfo when it
	// calls BufferSwitchTimeInfo once the host answers SupportsTimeInfo.
	outputReady, timeInfo bool
	// native has it switch buffers on threads CreateThread makes, which
	// Go didn't, as hardware drivers do.
	native bool
	// period is the time between two buffer switches.
	period time.Duration
	// fail is the method that fails, by its name in the SDK; hang the one
	// that waits for release to close before it returns.
	fail, hang string
	release    chan struct{}
	// slow are the methods that take long, and how long.
	slow map[string]time.Duration
	// switchesMost is the buffer switches it makes, 0 for no end; silent
	// has it make none.
	switchesMost int
	silent       bool
	// noPanel has its controlPanel tell it has none; panelHold, while
	// open, has controlPanel wait for it, as a modal panel does until the
	// user closes it; onPanel runs in controlPanel, on the host's thread.
	// Its panel shows a window (panelWindow, of panelThread) once
	// controlPanel ran, until closePanel.
	noPanel   bool
	panelHold chan struct{}
	onPanel   func(f *fakeASIO)

	mu   sync.Mutex
	rate float64
	refs int
	// creates counts the host's makes of it; calls are the methods called,
	// in order.
	creates int
	calls   []string
	// threads are those of the calls, but outputReady's, and notSTA is set
	// when one ran outside a single-threaded apartment.
	threads map[uint32]bool
	notSTA  bool
	// window is init's, and windowOK whether it was one.
	window   uintptr
	windowOK bool
	// callbacks, infos, frames and buffers are those of createBuffers;
	// usingTimeInfo is set once the host answered SupportsTimeInfo.
	callbacks     *asio.Callbacks
	infos         []asio.BufferInfo
	frames        int
	buffers       [][2][]byte
	usingTimeInfo bool
	// played are the halves the host filled, as played, each output's
	// bytes; readies counts outputReady's calls, off its own threads.
	played  [][][]byte
	readies int
	// timeBuffer is the ASIOTime BufferSwitchTimeInfo is given, and
	// timeInfoBack is set while it gave it back.
	timeBuffer   *[asio.TimeSize]byte
	timeInfoBack bool
	stopClock    chan struct{}
	clockDone    chan struct{}
	// panelShown is set while its panel's window shows.
	panelShown bool
}

// newFakeASIO returns a driver of 2 outputs of Int32LSB, at 48 kHz of
// those of Rates, of buffers of 480 frames, switching them every 2 ms.
func newFakeASIO() *fakeASIO {
	return &fakeASIO{
		vtbl: fakeVtbl(), outputs: 2, rates: []float64{44100, 48000, 88200, 96000, 176400, 192000}, rate: 48000,
		sizes: asio.BufferSizes{Min: 64, Max: 2048, Preferred: 480, Granularity: 1}, latency: 480,
		period: 2 * time.Millisecond, release: make(chan struct{}), threads: map[uint32]bool{}, timeInfoBack: true,
	}
}

func (f *fakeASIO) driver() *asio.Driver { return (*asio.Driver)(unsafe.Pointer(f)) }

// called notes the call of method, and whether it runs on one thread, of
// a single-threaded apartment; it reports whether method is the one that
// fails, and waits while it's the one that hangs.
func (f *fakeASIO) called(method string) bool {
	id, _, _ := syscall.SyscallN(procGetCurrentThreadId.Addr())
	var kind, qualifier int32
	r, _, _ := syscall.SyscallN(procCoGetApartmentType.Addr(), uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&qualifier)))
	f.mu.Lock()
	f.calls = append(f.calls, method)
	f.threads[uint32(id)] = true
	// APTTYPE_STA and APTTYPE_MAINSTA.
	if int32(r) < 0 || kind != 0 && kind != 3 {
		f.notSTA = true
	}
	f.mu.Unlock()
	if method == f.hang {
		<-f.release
	}
	time.Sleep(f.slow[method])
	return method == f.fail
}

// code is what a method returns for e.
func code(e asio.Error) uintptr { return uintptr(uint32(e)) }

// result is what a method returns: OK, or HWMalfunction where it fails.
func result(fails bool) uintptr {
	if fails {
		return code(asio.HWMalfunction)
	}
	return 0
}

// writeString writes s, and a 0, at p.
func writeString(p *byte, s string) {
	b := unsafe.Slice(p, len(s)+1)
	copy(b, s)
	b[len(s)] = 0
}

var fakeVtbl = sync.OnceValue(func() *asio.Vtbl {
	nb := syscall.NewCallback
	notPresent := code(asio.NotPresent)
	return &asio.Vtbl{
		QueryInterface: nb(func(*fakeASIO, uintptr, *uintptr) uintptr { return eNoInterface }),
		AddRef: nb(func(f *fakeASIO) uintptr {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.refs++
			return uintptr(f.refs)
		}),
		Release: nb(func(f *fakeASIO) uintptr {
			f.called("release")
			f.mu.Lock()
			defer f.mu.Unlock()
			f.refs--
			return uintptr(f.refs)
		}),
		Init: nb(func(f *fakeASIO, window uintptr) uintptr {
			fails := f.called("init")
			ok, _, _ := syscall.SyscallN(procIsWindow.Addr(), window)
			f.mu.Lock()
			f.window, f.windowOK = window, ok != 0
			f.mu.Unlock()
			if fails {
				return asio.False
			}
			return asio.True
		}),
		GetDriverName: nb(func(f *fakeASIO, name *byte) uintptr {
			f.called("getDriverName")
			writeString(name, "Fake")
			return 0
		}),
		GetDriverVersion: nb(func(f *fakeASIO) uintptr {
			f.called("getDriverVersion")
			return 1
		}),
		GetErrorMessage: nb(func(f *fakeASIO, message *byte) uintptr {
			f.mu.Lock()
			fail := f.fail
			f.mu.Unlock()
			writeString(message, "Fake: "+fail+" failed")
			return 0
		}),
		Start: nb(func(f *fakeASIO) uintptr {
			if f.called("start") {
				return result(true)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			// The half the host filled before start plays first.
			f.keep(1)
			f.stopClock, f.clockDone = make(chan struct{}), make(chan struct{})
			go f.clock(f.stopClock, f.clockDone)
			return 0
		}),
		Stop: nb(func(f *fakeASIO) uintptr {
			fails := f.called("stop")
			f.stopTheClock()
			return result(fails)
		}),
		GetChannels: nb(func(f *fakeASIO, inputs, outputs *int32) uintptr {
			if f.called("getChannels") {
				return result(true)
			}
			*inputs, *outputs = 0, int32(f.outputs)
			return 0
		}),
		GetLatencies: nb(func(f *fakeASIO, input, output *int32) uintptr {
			if f.called("getLatencies") {
				return result(true)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			*input, *output = 0, int32(f.latency)
			return 0
		}),
		GetBufferSize: nb(func(f *fakeASIO, least, most, preferred, granularity *int32) uintptr {
			if f.called("getBufferSize") {
				return result(true)
			}
			*least, *most, *preferred, *granularity = int32(f.sizes.Min), int32(f.sizes.Max), int32(f.sizes.Preferred),
				int32(f.sizes.Granularity)
			return 0
		}),
		CanSampleRate: nb(func(f *fakeASIO, bits uintptr) uintptr {
			if f.called("canSampleRate") || !slices.Contains(f.rates, math.Float64frombits(uint64(bits))) {
				return code(asio.NoClock)
			}
			return 0
		}),
		GetSampleRate: nb(func(f *fakeASIO, rate *float64) uintptr {
			if f.called("getSampleRate") {
				return result(true)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			*rate = f.rate
			return 0
		}),
		SetSampleRate: nb(func(f *fakeASIO, bits uintptr) uintptr {
			rate := math.Float64frombits(uint64(bits))
			if f.called("setSampleRate") || !slices.Contains(f.rates, rate) {
				return code(asio.NoClock)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.rate = rate
			f.calls = append(f.calls, "rate "+itoa(int(rate)))
			return 0
		}),
		GetClockSources:   nb(func(*fakeASIO, uintptr, uintptr) uintptr { return notPresent }),
		SetClockSource:    nb(func(*fakeASIO, uintptr) uintptr { return notPresent }),
		GetSamplePosition: nb(func(*fakeASIO, uintptr, uintptr) uintptr { return notPresent }),
		GetChannelInfo: nb(func(f *fakeASIO, info *asio.ChannelInfo) uintptr {
			if f.called("getChannelInfo") || info.Channel < 0 || int(info.Channel) >= f.outputs || info.IsInput != asio.False {
				return code(asio.InvalidParameter)
			}
			info.Type = asio.Int32LSB
			if int(info.Channel) < len(f.types) {
				info.Type = f.types[info.Channel]
			}
			info.ChannelGroup = 0
			copy(info.Name[:], "Out "+itoa(int(info.Channel)+1)+"\x00")
			return 0
		}),
		CreateBuffers: nb(func(f *fakeASIO, infos *asio.BufferInfo, n, size uintptr, callbacks *asio.Callbacks) uintptr {
			if f.called("createBuffers") {
				return result(true)
			}
			all := slices.Clone(unsafe.Slice(infos, int(int32(n))))
			f.mu.Lock()
			f.callbacks, f.frames = callbacks, int(int32(size))
			f.buffers = make([][2][]byte, len(all))
			for i := range all {
				t := asio.Int32LSB
				if c := int(all[i].ChannelNum); c < len(f.types) {
					t = f.types[c]
				}
				bytes := map[asio.SampleType]int{asio.Int16LSB: 2, asio.Int24LSB: 3, asio.Float64LSB: 8}[t]
				if bytes == 0 {
					bytes = 4
				}
				for half := range 2 {
					f.buffers[i][half] = make([]byte, f.frames*bytes)
					all[i].Buffers[half] = unsafe.Pointer(&f.buffers[i][half][0])
				}
			}
			f.infos = all
			copy(unsafe.Slice(infos, len(all)), all)
			timeInfo := f.timeInfo
			f.mu.Unlock()
			// Drivers ask the host what it supports as they ready buffers.
			if v, _, _ := syscall.SyscallN(callbacks.Message, asio.EngineVersion, 0, 0, 0); int32(v) < 2 {
				f.mu.Lock()
				f.calls = append(f.calls, "old host")
				f.mu.Unlock()
			}
			if timeInfo {
				if v, _, _ := syscall.SyscallN(callbacks.Message, asio.SupportsTimeInfo, 0, 0, 0); int32(v) == 1 {
					f.mu.Lock()
					f.usingTimeInfo = true
					f.mu.Unlock()
				}
			}
			return 0
		}),
		DisposeBuffers: nb(func(f *fakeASIO) uintptr {
			fails := f.called("disposeBuffers")
			f.stopTheClock()
			f.mu.Lock()
			f.callbacks, f.buffers = nil, nil
			f.mu.Unlock()
			return result(fails)
		}),
		ControlPanel: nb(func(f *fakeASIO) uintptr {
			if f.called("controlPanel") || f.noPanel {
				return notPresent
			}
			f.mu.Lock()
			f.panelShown = true
			f.mu.Unlock()
			if f.onPanel != nil {
				f.onPanel(f)
			}
			if f.panelHold != nil {
				<-f.panelHold
			}
			return 0
		}),
		Future: nb(func(*fakeASIO, uintptr, uintptr) uintptr { return code(asio.InvalidParameter) }),
		OutputReady: nb(func(f *fakeASIO) uintptr {
			if !f.outputReady {
				return notPresent
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.readies++
			return 0
		}),
	}
})

// itoa formats n.
func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// keep keeps the half of the index of each buffer as played. Its caller
// holds mu.
func (f *fakeASIO) keep(half int) {
	block := make([][]byte, len(f.buffers))
	for i, b := range f.buffers {
		block[i] = slices.Clone(b[half])
	}
	f.played = append(f.played, block)
}

// stopTheClock stops the buffer switches, and returns once none runs.
func (f *fakeASIO) stopTheClock() {
	f.mu.Lock()
	stop, done := f.stopClock, f.clockDone
	f.stopClock = nil
	f.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
}

// clock switches the buffers every period, from a thread of its own, or
// from threads CreateThread makes, until stop.
func (f *fakeASIO) clock(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t := time.NewTicker(f.period)
	defer t.Stop()
	// On the heap, kept by f: the host's callback, on this goroutine's
	// stack, may move the stack.
	info := new([asio.TimeSize]byte)
	f.mu.Lock()
	f.timeBuffer = info
	f.mu.Unlock()
	half := 0
	for n := 0; ; n++ {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		if f.silent || f.switchesMost > 0 && n >= f.switchesMost {
			continue
		}
		f.mu.Lock()
		cb, timeInfo := f.callbacks, f.usingTimeInfo
		f.mu.Unlock()
		if cb == nil {
			continue
		}
		switch {
		case f.native:
			// A thread of Windows' own, which runs the host's BufferSwitch
			// as its procedure, of the index as its parameter.
			h, _, _ := syscall.SyscallN(procCreateThread.Addr(), 0, 0, cb.BufferSwitch, uintptr(half), 0, 0)
			if h != 0 {
				syscall.WaitForSingleObject(syscall.Handle(h), syscall.INFINITE)
				syscall.CloseHandle(syscall.Handle(h))
			}
		case timeInfo:
			back, _, _ := syscall.SyscallN(cb.BufferSwitchTimeInfo, uintptr(unsafe.Pointer(info)), uintptr(half), asio.True)
			if back != uintptr(unsafe.Pointer(info)) {
				f.mu.Lock()
				f.timeInfoBack = false
				f.mu.Unlock()
			}
		default:
			syscall.SyscallN(cb.BufferSwitch, uintptr(half), asio.True)
		}
		f.mu.Lock()
		f.keep(half)
		f.mu.Unlock()
		half ^= 1
	}
}

// message sends the host the message of selector, as the driver would.
func (f *fakeASIO) message(selector int32) int32 {
	f.mu.Lock()
	cb := f.callbacks
	f.mu.Unlock()
	if cb == nil {
		return -1
	}
	r, _, _ := syscall.SyscallN(cb.Message, uintptr(selector), 0, 0, 0)
	return int32(r)
}

// changeRate has the driver play at rate, of itself, and tell the host.
func (f *fakeASIO) changeRate(rate float64) {
	f.mu.Lock()
	f.rate = rate
	cb := f.callbacks
	f.mu.Unlock()
	if cb != nil {
		syscall.SyscallN(cb.SampleRateDidChange, uintptr(math.Float64bits(rate)))
	}
}

// panelWindow stands for the window of the fake's panel, as the windows of
// the host's thread list it.
const panelWindow = 0xFA4E1

// closePanel closes the panel's window, as the user would.
func (f *fakeASIO) closePanel() {
	f.mu.Lock()
	f.panelShown = false
	f.mu.Unlock()
}

// count returns how many times method was called.
func (f *fakeASIO) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == method {
			n++
		}
	}
	return n
}

// panelThread stands for the thread of the fake's panel's window, as a
// driver starts one, as the windows of the process list it.
const panelThread = 0xFA4E2

// usePanel has the windows of the process be the fake's panel's while it
// shows, and its grace be none, for the test's length.
func usePanel(t *testing.T, f *fakeASIO) {
	t.Helper()
	windows, grace := asioProcessWindows, asioPanelGrace
	asioProcessWindows = func() map[uintptr]processWindow {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.panelShown {
			return map[uintptr]processWindow{panelWindow: {panelThread, true}}
		}
		return nil
	}
	asioPanelGrace = 0
	t.Cleanup(func() { asioProcessWindows, asioPanelGrace = windows, grace })
}

// snapshot returns what the driver went through, under its lock.
func (f *fakeASIO) snapshot() (calls []string, threads int, notSTA bool, refs, creates int, played int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls), len(f.threads), f.notSTA, f.refs, f.creates, len(f.played)
}

// forgetAppThreads has the next driver that loads take the app's threads
// again (asioAppThreads), from the windows the test lists, and the host
// forget them after the test too.
func forgetAppThreads(t *testing.T) {
	forget := func() {
		asioAppThreads.Lock()
		asioAppThreads.set = nil
		asioAppThreads.Unlock()
	}
	forget()
	t.Cleanup(forget)
}

// useFake has the host make f in place of a driver, the registry list no
// drivers, and the default device play, in the place of the driver, as
// fallback does, for the test's length.
func useFake(t *testing.T, f *fakeASIO, fallback func(s *Stream, ready chan<- error) error) {
	t.Helper()
	create, list, wasapi := asioCreate, listASIO, playWASAPI
	asioCreate = func(clsid *guid) (*asio.Driver, error) {
		want, _ := parseGUID(fakeCLSID)
		if *clsid != want {
			return nil, hresult(regdbEClassNotReg)
		}
		f.mu.Lock()
		f.creates++
		f.refs++
		// Each host's calls run on its own apartment's thread.
		f.threads = map[uint32]bool{}
		f.mu.Unlock()
		return f.driver(), nil
	}
	listASIO = func() ([]ASIODriver, error) { return nil, nil }
	playWASAPI = fallback
	forgetAppThreads(t)
	t.Cleanup(func() {
		select {
		case <-f.release:
		default:
			close(f.release)
		}
		asioCreate, listASIO, playWASAPI = create, list, wasapi
	})
}
