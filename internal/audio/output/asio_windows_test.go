//go:build windows && (amd64 || arm64) && !noasio

package output

// The ASIO host's tests, against the fake driver of
// asio_fake_windows_test.go: they open no device of the system's, and the
// default device that plays in a driver's place is a stand-in too.

import (
	"encoding/binary"
	"errors"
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

var procGetProcessHandleCount = kernel32.NewProc("GetProcessHandleCount")

// counted is what a stream told: where it plays, how, and, from the
// stand-in for the default device, why it plays there.
type counted struct {
	mu      sync.Mutex
	moved   []bool
	modes   []Mode
	reasons []error
	// frame is the frames rendered.
	frame int
}

// render renders a ramp, frame k at k%16384/32768 on the left and its
// opposite on the right, which every format holds exactly.
func (c *counted) render(out []float32, channels int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := 0; i+channels <= len(out); i += channels {
		v := float32(c.frame%16384) / 32768
		out[i], out[i+1] = v, -v
		c.frame++
	}
}

func (c *counted) told() ([]bool, []Mode, []error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.moved), slices.Clone(c.modes), slices.Clone(c.reasons)
}

// fallback is the stand-in for the default device, which plays in the
// driver's place: it opens as a shared device does, and plays until Stop.
func (c *counted) fallback(s *Stream, ready chan<- error) error {
	c.mu.Lock()
	c.reasons = append(c.reasons, s.why)
	c.mu.Unlock()
	s.opened(&device{rate: s.rate, channels: 2, fallback: true})
	s.mover.tell(true)
	started(ready, nil)
	for !s.stopping.Load() {
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}

// openFake opens a stream at rate on the fake driver f, or on the device
// of the ID, and returns it and what it tells, and the goroutines before.
func openFake(t *testing.T, f *fakeASIO, id string, rate int) (*Stream, *counted, int) {
	t.Helper()
	goroutines := runtime.NumGoroutine()
	c := &counted{}
	useFake(t, f, c.fallback)
	if id == "" {
		id = asioPrefix + fakeCLSID
	}
	s, err := Open(Options{
		Render: c.render, Device: id, Rate: rate,
		Moved: func(fallback bool) {
			c.mu.Lock()
			c.moved = append(c.moved, fallback)
			c.mu.Unlock()
		},
		Mode: func(m Mode) {
			c.mu.Lock()
			c.modes = append(c.modes, m)
			c.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s, c, goroutines
}

// played waits for n more halves played.
func played(t *testing.T, f *fakeASIO, n int) {
	t.Helper()
	_, _, _, _, _, before := f.snapshot()
	waitFor(t, "halves played", func() bool {
		_, _, _, _, _, now := f.snapshot()
		return now >= before+n
	})
}

// checkClean checks the driver was released, and the host and its
// goroutines ended, and that its calls but outputReady's ran on one
// thread of a single-threaded apartment.
func checkClean(t *testing.T, f *fakeASIO, goroutines int) {
	t.Helper()
	waitFor(t, "the driver released", func() bool {
		_, _, _, refs, _, _ := f.snapshot()
		return refs == 0
	})
	waitFor(t, "the host ended", func() bool { return asioActive.Load() == nil && len(asioSlot) == 0 })
	waitFor(t, "its goroutines ended", func() bool { return runtime.NumGoroutine() <= goroutines })
	calls, threads, notSTA, _, creates, _ := f.snapshot()
	if creates > 0 && (threads != 1 || notSTA) {
		t.Errorf("the driver's calls ran on %d threads, outside a single-threaded apartment: %v", threads, notSTA)
	}
	if slices.Contains(calls, "old host") {
		t.Error("the host told an engine version below 2")
	}
}

// decode returns the samples of the half b, in the format t, in steps of
// 16 bits.
func decode(t asio.SampleType, b []byte) []int {
	var out []int
	switch t {
	case asio.Int16LSB:
		for i := 0; i+2 <= len(b); i += 2 {
			out = append(out, int(int16(binary.LittleEndian.Uint16(b[i:]))))
		}
	case asio.Int24LSB:
		for i := 0; i+3 <= len(b); i += 3 {
			n := int32(uint32(b[i])<<8|uint32(b[i+1])<<16|uint32(b[i+2])<<24) >> 8
			out = append(out, int(n)/256)
		}
	case asio.Float32LSB:
		for i := 0; i+4 <= len(b); i += 4 {
			out = append(out, int(math.Float32frombits(binary.LittleEndian.Uint32(b[i:]))*32768))
		}
	case asio.Float64LSB:
		for i := 0; i+8 <= len(b); i += 8 {
			out = append(out, int(math.Float64frombits(binary.LittleEndian.Uint64(b[i:]))*32768))
		}
	default:
		shift := map[asio.SampleType]int{asio.Int32LSB: 16, asio.Int32LSB16: 0, asio.Int32LSB18: 2,
			asio.Int32LSB20: 4, asio.Int32LSB24: 8}[t]
		for i := 0; i+4 <= len(b); i += 4 {
			out = append(out, int(int32(binary.LittleEndian.Uint32(b[i:]))>>shift))
		}
	}
	return out
}

// checkRamp checks the halves played hold the ramp render made, from its
// start, on both outputs, the first, filled before the driver started,
// too, but for the halves of silence where the ring ran dry; and returns
// how many those were.
func checkRamp(t *testing.T, f *fakeASIO, types [2]asio.SampleType) (dry int) {
	t.Helper()
	f.mu.Lock()
	halves := slices.Clone(f.played)
	f.mu.Unlock()
	want := 0
	for i, h := range halves {
		left, right := decode(types[0], h[0]), decode(types[1], h[1])
		if !slices.ContainsFunc(left, func(v int) bool { return v != 0 }) {
			if i == 0 {
				t.Fatal("the half filled before the driver started is silent")
			}
			dry++
			continue
		}
		for k := range left {
			if left[k] != want%16384 || right[k] != -left[k] {
				t.Fatalf("half %d, frame %d: %d and %d, want %d and %d", i, k, left[k], right[k], want%16384, -(want % 16384))
			}
			want++
		}
	}
	if dry > len(halves)/2 {
		t.Errorf("%d halves of %d played silence", dry, len(halves))
	}
	return dry
}

// TestASIOPlays plays a stream on the fake driver in each format it takes,
// and checks what it played, what the stream told, and that it let the
// driver go after.
func TestASIOPlays(t *testing.T) {
	for _, c := range []struct {
		typ   asio.SampleType
		bits  int
		float bool
	}{
		{asio.Int32LSB, 32, false},
		{asio.Int16LSB, 16, false},
		{asio.Int24LSB, 24, false},
		{asio.Int32LSB16, 16, false},
		{asio.Int32LSB18, 18, false},
		{asio.Int32LSB20, 20, false},
		{asio.Int32LSB24, 24, false},
		{asio.Float32LSB, 32, true},
		{asio.Float64LSB, 64, true},
	} {
		t.Run(c.typ.String(), func(t *testing.T) {
			f := newFakeASIO()
			f.types = []asio.SampleType{c.typ, c.typ}
			s, told, goroutines := openFake(t, f, "", 48000)
			played(t, f, 12)
			s.Stop()
			checkClean(t, f, goroutines)
			checkRamp(t, f, [2]asio.SampleType{c.typ, c.typ})
			moved, modes, reasons := told.told()
			want := Mode{Exclusive: true, Bits: c.bits, Float: c.float, Rate: 48000, Channels: 2, Outputs: 2}
			if !slices.Equal(moved, []bool{false}) || len(modes) != 1 || !modes[0].Equal(want) || len(reasons) != 0 {
				t.Errorf("told moved %v, modes %v, reasons %v; want [false], %v", moved, modes, reasons, want)
			}
			calls, _, _, _, _, _ := f.snapshot()
			for _, call := range []string{"init", "createBuffers", "start", "stop", "disposeBuffers", "release"} {
				if !slices.Contains(calls, call) {
					t.Errorf("no %s in %v", call, calls)
				}
			}
			f.mu.Lock()
			window, windowOK := f.window, f.windowOK
			f.mu.Unlock()
			if window == 0 || !windowOK {
				t.Errorf("init took %#x, not a window", window)
			}
		})
	}
}

// TestASIOOutputsApart plays on each output in its own format, of a
// driver whose outputs differ.
func TestASIOOutputsApart(t *testing.T) {
	f := newFakeASIO()
	types := [2]asio.SampleType{asio.Int16LSB, asio.Float32LSB}
	f.types = types[:]
	s, told, goroutines := openFake(t, f, "", 48000)
	played(t, f, 10)
	s.Stop()
	checkClean(t, f, goroutines)
	checkRamp(t, f, types)
	if _, modes, _ := told.told(); len(modes) != 1 || modes[0].Bits != 16 || modes[0].Float {
		t.Errorf("modes %v, want 16 bits, of the narrower", modes)
	}
}

// TestASIOThreadsAndTimeInfo plays on drivers that switch buffers on
// threads Windows made, which Go borrows for its callbacks, that call
// BufferSwitchTimeInfo, and that take outputReady, from their own threads.
func TestASIOThreadsAndTimeInfo(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(f *fakeASIO)
	}{
		{"native threads", func(f *fakeASIO) { f.native = true }},
		{"time info", func(f *fakeASIO) { f.timeInfo = true }},
		{"outputReady", func(f *fakeASIO) { f.outputReady = true }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeASIO()
			c.set(f)
			s, _, goroutines := openFake(t, f, "", 48000)
			played(t, f, 12)
			s.Stop()
			checkClean(t, f, goroutines)
			checkRamp(t, f, [2]asio.SampleType{asio.Int32LSB, asio.Int32LSB})
			f.mu.Lock()
			defer f.mu.Unlock()
			switch {
			case f.timeInfo && (!f.usingTimeInfo || !f.timeInfoBack):
				t.Errorf("time info: used %v, given back %v", f.usingTimeInfo, f.timeInfoBack)
			case f.outputReady && f.readies == 0:
				t.Error("outputReady never called")
			}
		})
	}
}

// TestASIORates opens streams at the rates of tracks, on drivers that
// play at some, or, on an external clock, at their own only.
func TestASIORates(t *testing.T) {
	for _, c := range []struct {
		name      string
		rates     []float64
		ask, want int
		set       bool
	}{
		{"the track's", nil, 44100, 44100, true},
		{"already", nil, 48000, 48000, false},
		{"its double", []float64{48000, 88200}, 44100, 88200, true},
		{"the nearest", []float64{44100, 48000, 96000}, 88200, 96000, true},
		{"an external clock", []float64{}, 44100, 48000, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeASIO()
			if c.rates != nil {
				f.rates = c.rates
			}
			s, told, goroutines := openFake(t, f, "", c.ask)
			played(t, f, 6)
			s.Stop()
			checkClean(t, f, goroutines)
			calls, _, _, _, _, _ := f.snapshot()
			if set := slices.Contains(calls, "rate "+itoa(c.want)); set != c.set {
				t.Errorf("set to %d: %v, want %v (%v)", c.want, set, c.set, calls)
			}
			if _, modes, _ := told.told(); len(modes) != 1 || modes[0].Rate != c.want {
				t.Errorf("modes %v, want the rate %d", modes, c.want)
			}
		})
	}
}

// TestASIOResets has the driver ask for a reset, change its rate of
// itself, and its latencies: the stream closes it and opens it again, at
// its rate, and plays on.
func TestASIOResets(t *testing.T) {
	f := newFakeASIO()
	s, told, goroutines := openFake(t, f, "", 48000)
	played(t, f, 6)
	if r := f.message(asio.ResetRequest); r != 1 {
		t.Errorf("ResetRequest answered %d", r)
	}
	waitFor(t, "the driver opened again", func() bool {
		_, _, _, _, creates, _ := f.snapshot()
		return creates == 2
	})
	played(t, f, 6)
	f.changeRate(96000)
	waitFor(t, "the driver back at 48 kHz", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.rate == 48000 && f.creates == 3
	})
	played(t, f, 6)
	f.mu.Lock()
	f.latency = 4800
	f.mu.Unlock()
	if r := f.message(asio.LatenciesChanged); r != 1 {
		t.Errorf("LatenciesChanged answered %d", r)
	}
	waitFor(t, "the latency counted", func() bool { return s.Delay() >= 100*time.Millisecond })
	s.Stop()
	checkClean(t, f, goroutines)
	moved, modes, reasons := told.told()
	if !slices.Equal(moved, []bool{false}) || len(modes) != 1 || len(reasons) != 0 {
		t.Errorf("told moved %v, modes %v, reasons %v", moved, modes, reasons)
	}
	calls, _, _, _, _, _ := f.snapshot()
	inits := 0
	for _, c := range calls {
		if c == "init" {
			inits++
		}
	}
	if inits != 3 {
		t.Errorf("init called %d times, want 3: %v", inits, calls)
	}
}

// callWait has a stream wait d for a driver's call, for the test's length.
func callWait(t *testing.T, d time.Duration) {
	wait := asioCallWait
	asioCallWait = d
	t.Cleanup(func() { asioCallWait = wait })
}

// TestASIOFallsBack has the driver fail each way it may before it plays:
// the stream plays on the default device, and says why.
func TestASIOFallsBack(t *testing.T) {
	hwMalfunction := error(asio.HWMalfunction)
	for _, c := range []struct {
		name string
		set  func(f *fakeASIO)
		id   string
		// call and err are those of an ASIOFailure, or why the error
		// wraps, as call is "".
		call string
		err  error
	}{
		{name: "not installed", id: "asio:{00000000-0000-0000-0000-000000000001}", err: ErrASIOMissing},
		{name: "init", set: func(f *fakeASIO) { f.fail = "init" }, call: "init"},
		{name: "getChannels", set: func(f *fakeASIO) { f.fail = "getChannels" }, call: "getChannels", err: hwMalfunction},
		{name: "getChannelInfo", set: func(f *fakeASIO) { f.fail = "getChannelInfo" }, call: "getChannelInfo",
			err: asio.InvalidParameter},
		{name: "getBufferSize", set: func(f *fakeASIO) { f.fail = "getBufferSize" }, call: "getBufferSize", err: hwMalfunction},
		{name: "getSampleRate", set: func(f *fakeASIO) { f.fail = "getSampleRate"; f.rates = nil }, call: "getSampleRate",
			err: hwMalfunction},
		{name: "createBuffers", set: func(f *fakeASIO) { f.fail = "createBuffers" }, call: "createBuffers", err: hwMalfunction},
		{name: "start", set: func(f *fakeASIO) { f.fail = "start" }, call: "start", err: hwMalfunction},
		{name: "one output", set: func(f *fakeASIO) { f.outputs = 1 }, err: ErrASIOOutputs},
		{name: "big-endian", set: func(f *fakeASIO) { f.types = []asio.SampleType{asio.Int32MSB} }, err: ErrASIOFormat},
		{name: "DSD", set: func(f *fakeASIO) { f.types = []asio.SampleType{asio.Int32LSB, asio.DSDInt8LSB1} }, err: ErrASIOFormat},
		{name: "never calls back", set: func(f *fakeASIO) { f.silent = true }, err: ErrASIOStalled},
		{name: "hangs", set: func(f *fakeASIO) { f.hang = "init" }, err: ErrASIOHung},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeASIO()
			if c.set != nil {
				c.set(f)
			}
			if f.hang != "" {
				callWait(t, 500*time.Millisecond)
			}
			s, told, goroutines := openFake(t, f, c.id, 48000)
			waitFor(t, "the default device playing", func() bool {
				moved, _, _ := told.told()
				return slices.Contains(moved, true)
			})
			s.Stop()
			if f.hang != "" {
				close(f.release)
			}
			checkClean(t, f, goroutines)
			moved, modes, reasons := told.told()
			if len(reasons) != 1 || moved[len(moved)-1] != true || len(modes) == 0 {
				t.Fatalf("told moved %v, modes %v, reasons %v", moved, modes, reasons)
			}
			why := reasons[0]
			var failure *ASIOFailure
			switch {
			case c.call != "" && (!errors.As(why, &failure) || failure.Call != c.call || failure.Err != c.err ||
				failure.Message != "Fake: "+c.call+" failed"):
				t.Errorf("why = %#v, want the failure of %s, %v", why, c.call, c.err)
			case c.call == "" && !errors.Is(why, c.err):
				t.Errorf("why = %v, want %v", why, c.err)
			}
			last := modes[len(modes)-1]
			if last.Exclusive || last.Shared != why || last.Rate != 48000 || last.Channels != 2 {
				t.Errorf("last mode %+v, want shared, for %v", last, why)
			}
			calls, _, _, _, _, _ := f.snapshot()
			if c.name == "start" && slices.Contains(calls, "stop") || slices.Contains(calls, "createBuffers") &&
				c.name != "createBuffers" && !slices.Contains(calls, "disposeBuffers") {
				t.Errorf("calls %v: stopped what never started, or left buffers", calls)
			}
		})
	}
}

// TestASIOSlowSteps plays on a driver whose init, rate and buffers each
// take most of asioCallWait: each call has the whole time, not the steps
// together.
func TestASIOSlowSteps(t *testing.T) {
	callWait(t, 500*time.Millisecond)
	f := newFakeASIO()
	f.slow = map[string]time.Duration{"init": 300 * time.Millisecond, "setSampleRate": 300 * time.Millisecond,
		"createBuffers": 300 * time.Millisecond}
	s, told, goroutines := openFake(t, f, "", 44100)
	played(t, f, 4)
	s.Stop()
	checkClean(t, f, goroutines)
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 {
		t.Errorf("told moved %v, reasons %v", moved, reasons)
	}
}

// TestASIOFallsBackFrom32Bit falls back from a driver the registry has for
// 32-bit apps only, without loading it.
func TestASIOFallsBackFrom32Bit(t *testing.T) {
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	told := &counted{}
	useFake(t, f, told.fallback)
	listASIO = func() ([]ASIODriver, error) {
		return []ASIODriver{{Device: Device{ID: asioPrefix + fakeCLSID, Name: "Fake"}, Unavailable: ErrASIO32Bit}}, nil
	}
	s, err := Open(Options{Render: told.render, Device: asioPrefix + fakeCLSID})
	if err != nil {
		t.Fatal(err)
	}
	s.Stop()
	checkClean(t, f, goroutines)
	if _, _, reasons := told.told(); len(reasons) != 1 || !errors.Is(reasons[0], ErrASIO32Bit) {
		t.Errorf("reasons %v", reasons)
	}
	if _, _, _, _, creates, _ := f.snapshot(); creates != 0 {
		t.Errorf("the driver was loaded %d times", creates)
	}
}

// TestASIOFallsBackFromX64 has CoCreateInstance fail with
// ERROR_BAD_EXE_FORMAT, as for a driver's file of another machine that the
// list didn't tell of: on Arm the driver is for x64 apps only; on x64, the
// load failed, as for any other error.
func TestASIOFallsBackFromX64(t *testing.T) {
	arch := asioArch
	t.Cleanup(func() { asioArch = arch })
	for _, c := range []struct {
		arch string
		x64  bool
	}{{"arm64", true}, {"amd64", false}} {
		t.Run(c.arch, func(t *testing.T) {
			asioArch = c.arch
			f := newFakeASIO()
			goroutines := runtime.NumGoroutine()
			told := &counted{}
			useFake(t, f, told.fallback)
			asioCreate = func(*guid) (*asio.Driver, error) { return nil, hresult(eBadExeFormat) }
			s, err := Open(Options{Render: told.render, Device: asioPrefix + fakeCLSID})
			if err != nil {
				t.Fatal(err)
			}
			s.Stop()
			checkClean(t, f, goroutines)
			_, _, reasons := told.told()
			if len(reasons) != 1 {
				t.Fatalf("reasons %v", reasons)
			}
			if x64 := errors.Is(reasons[0], ErrASIOX64); x64 != c.x64 {
				t.Errorf("reason %v: ErrASIOX64 %v, want %v", reasons[0], x64, c.x64)
			}
			if !errors.Is(reasons[0], hresult(eBadExeFormat)) {
				t.Errorf("reason %v doesn't wrap CoCreateInstance's error", reasons[0])
			}
		})
	}
}

// TestASIOStalls has the driver stop asking for samples as it plays, and
// ask for resets over and over: the stream goes on on the default device.
func TestASIOStalls(t *testing.T) {
	most := asioResetsMost
	asioResetsMost = 2
	t.Cleanup(func() { asioResetsMost = most })
	for _, c := range []struct {
		name string
		set  func(f *fakeASIO)
		do   func(t *testing.T, f *fakeASIO)
		want error
	}{
		{name: "stalls", set: func(f *fakeASIO) { f.switchesMost = 12 }, want: ErrASIOStalled},
		{name: "resets", do: func(t *testing.T, f *fakeASIO) {
			for n := 2; n <= 4; n++ {
				f.message(asio.ResetRequest)
				waitFor(t, "a reset served", func() bool {
					f.mu.Lock()
					defer f.mu.Unlock()
					return f.creates == n || n == 4
				})
				if n < 4 {
					played(t, f, 2)
				}
			}
		}, want: ErrASIOResets},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeASIO()
			if c.set != nil {
				c.set(f)
			}
			s, told, goroutines := openFake(t, f, "", 48000)
			played(t, f, 4)
			if c.do != nil {
				c.do(t, f)
			}
			waitFor(t, "the default device playing", func() bool {
				moved, _, _ := told.told()
				return slices.Equal(moved, []bool{false, true})
			})
			s.Stop()
			checkClean(t, f, goroutines)
			_, modes, reasons := told.told()
			if len(reasons) != 1 || !errors.Is(reasons[0], c.want) || len(modes) != 2 || !modes[0].Exclusive ||
				modes[1].Exclusive || modes[1].Shared != reasons[0] {
				t.Errorf("modes %v, reasons %v, want %v", modes, reasons, c.want)
			}
		})
	}
}

// TestASIOHangsStopping has the driver hang in stop: Stop returns after
// asioCallWait, the next stream plays on the default device at once, and
// the driver is let go once it returns.
func TestASIOHangsStopping(t *testing.T) {
	callWait(t, time.Second)
	f := newFakeASIO()
	f.hang = "stop"
	s, _, goroutines := openFake(t, f, "", 48000)
	played(t, f, 4)
	start := time.Now()
	s.Stop()
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Stop took %v", took)
	}
	// While the driver hasn't returned, the next stream doesn't wait for
	// it.
	next := &counted{}
	playWASAPI = next.fallback
	start = time.Now()
	s, err := Open(Options{Render: next.render, Device: asioPrefix + fakeCLSID})
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > asioCallWait {
		t.Errorf("Open took %v", took)
	}
	s.Stop()
	if _, _, reasons := next.told(); len(reasons) != 1 || !errors.Is(reasons[0], ErrASIOHung) {
		t.Errorf("the next stream's reasons: %v", reasons)
	}
	close(f.release)
	checkClean(t, f, goroutines)
	if asioHung.Load() {
		t.Error("still hung once the driver returned")
	}
}

// TestASIOHungEndsWithItsThread has an apartment's thread take longer to
// end than asioCallWait, after the driver let go, so that Stop gives up
// on it: once it ended, no driver is taken for hung, and the next stream
// plays on the driver.
func TestASIOHungEndsWithItsThread(t *testing.T) {
	callWait(t, 300*time.Millisecond)
	slow := func() { time.Sleep(600 * time.Millisecond) }
	f := newFakeASIO()
	s, _, goroutines := openFake(t, f, "", 48000)
	played(t, f, 2)
	apartmentEnding.Store(&slow)
	t.Cleanup(func() { apartmentEnding.Store(nil) })
	s.Stop()
	checkClean(t, f, goroutines)
	apartmentEnding.Store(nil)
	if asioHung.Load() {
		t.Fatal("a driver is taken for hung after its thread ended")
	}
	s, told, goroutines := openFake(t, f, "", 48000)
	played(t, f, 2)
	s.Stop()
	checkClean(t, f, goroutines)
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 {
		t.Errorf("the next stream: moved %v, reasons %v", moved, reasons)
	}
}

// TestASIOHungUntilEveryApartmentEnds marks two apartments hung, as when
// one hangs in its teardown while the next hangs in init: the end of one
// leaves the driver of the other taken for hung.
func TestASIOHungUntilEveryApartmentEnds(t *testing.T) {
	var apts [2]*apartment
	for i := range apts {
		a, err := newApartment()
		if err != nil {
			t.Fatal(err)
		}
		apts[i] = a
		a.stuck()
		a.stuck()
	}
	for i, a := range apts {
		a.close()
		select {
		case <-a.done:
		case <-time.After(5 * time.Second):
			t.Fatalf("apartment %d didn't end", i)
		}
		if hung, want := asioHung.Load(), i == 0; hung != want {
			t.Errorf("after %d of 2 ended: hung %v, want %v", i+1, hung, want)
		}
	}
}

// TestASIOPanicIsAFailure has a driver's call panic, as a driver that
// returns garbage can have it: why is an ASIOFailure, which the app tells
// in the driver's name, not MixMusic's own "output: ASIO:" (#928).
func TestASIOPanicIsAFailure(t *testing.T) {
	a, err := newApartment()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		a.close()
		<-a.done
	}()
	err = a.do(func() { panic("garbage") })
	var failure *ASIOFailure
	if !errors.As(err, &failure) || failure.Err == nil || failure.Err.Error() != "garbage" {
		t.Errorf("a call that panicked: %#v, want an ASIOFailure of the panic", err)
	}
}

// TestASIOOneAtATime opens a second stream on a driver while the first
// plays: drivers play for one at a time, so it plays on the default
// device.
func TestASIOOneAtATime(t *testing.T) {
	callWait(t, time.Second)
	f := newFakeASIO()
	s, _, goroutines := openFake(t, f, "", 48000)
	played(t, f, 2)
	second := &counted{}
	playWASAPI = second.fallback
	s2, err := Open(Options{Render: second.render, Device: asioPrefix + fakeCLSID})
	if err != nil {
		t.Fatal(err)
	}
	s2.Stop()
	s.Stop()
	checkClean(t, f, goroutines)
	if _, _, reasons := second.told(); len(reasons) != 1 || !errors.Is(reasons[0], ErrASIOBusy) {
		t.Errorf("the second stream's reasons: %v", reasons)
	}
}

// TestASIOOutputPair opens a driver on its third and fourth outputs.
func TestASIOOutputPair(t *testing.T) {
	f := newFakeASIO()
	f.outputs = 4
	f.types = []asio.SampleType{asio.Int16LSB, asio.Int16LSB, asio.Int32LSB, asio.Int24LSB}
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	h, err := openASIO(fakeCLSID, 2, 48000)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	infos := slices.Clone(f.infos)
	f.mu.Unlock()
	if len(infos) != 2 || infos[0].ChannelNum != 2 || infos[1].ChannelNum != 3 || infos[0].IsInput != asio.False {
		t.Errorf("buffers %+v, want outputs 2 and 3", infos)
	}
	if h.formats != [2]sampleFormat{int32Samples, packed24Samples} {
		t.Errorf("formats %v", h.formats)
	}
	h.close()
	checkClean(t, f, goroutines)
	if _, err := openASIO(fakeCLSID, 3, 48000); !errors.Is(err, ErrASIOOutputs) {
		t.Errorf("outputs 4 and 5 of 4: %v", err)
	}
	checkClean(t, f, goroutines)
}

// TestASIOMessages checks the answers to a driver's messages, through the
// callback a driver calls.
func TestASIOMessages(t *testing.T) {
	for _, c := range []struct {
		selector, value, want int32
	}{
		{asio.SelectorSupported, asio.ResetRequest, 1},
		{asio.SelectorSupported, asio.SupportsTimeInfo, 1},
		{asio.SelectorSupported, asio.Overload, 1},
		{asio.SelectorSupported, asio.SupportsTimeCode, 0},
		{asio.SelectorSupported, asio.BufferSizeChange, 0},
		{asio.SelectorSupported, 99, 0},
		{asio.EngineVersion, 0, 2},
		{asio.SupportsTimeInfo, 0, 1},
		{asio.SupportsTimeCode, 0, 0},
		{asio.BufferSizeChange, 512, 0},
		{asio.ResyncRequest, 0, 1},
		{asio.ResetRequest, 0, 1},
		{99, 0, 0},
	} {
		r, _, _ := syscall.SyscallN(callbacks().Message, uintptr(c.selector), uintptr(c.value), 0, 0)
		if int32(r) != c.want {
			t.Errorf("message %d of %d = %d, want %d", c.selector, c.value, int32(r), c.want)
		}
	}
}

// TestASIOLeaksNothing opens and stops streams on the driver, and checks
// the process's handles don't grow with them. Go's runtime keeps the
// threads it makes, and makes more now and then, a thread's handles at a
// time: so the handles are counted over two runs of 30 streams, after 5,
// and a leak of a stream's grows both.
func TestASIOLeaksNothing(t *testing.T) {
	handles := func() int {
		var n uint32
		p, _ := syscall.GetCurrentProcess()
		syscall.SyscallN(procGetProcessHandleCount.Addr(), uintptr(p), uintptr(unsafe.Pointer(&n)))
		return int(n)
	}
	f := newFakeASIO()
	var counts []int
	for i := range 65 {
		s, _, goroutines := openFake(t, f, "", 48000)
		played(t, f, 2)
		s.Stop()
		checkClean(t, f, goroutines)
		if i%30 == 4 {
			counts = append(counts, handles())
		}
	}
	if grew := min(counts[1]-counts[0], counts[2]-counts[1]); grew > 6 {
		t.Errorf("handles grew by %d at least over 30 streams: %v", grew, counts)
	}
}

func TestParseGUID(t *testing.T) {
	g, ok := parseGUID("{232685c6-6548-49D8-846D-4141A3EF7560}")
	want := guid{0x232685C6, 0x6548, 0x49D8, [8]byte{0x84, 0x6D, 0x41, 0x41, 0xA3, 0xEF, 0x75, 0x60}}
	if !ok || g != want {
		t.Errorf("parseGUID = %+v, %v", g, ok)
	}
	if _, ok := parseGUID("232685C6-6548-49D8-846D-4141A3EF7560"); ok {
		t.Error("a CLSID without braces parsed")
	}
}
