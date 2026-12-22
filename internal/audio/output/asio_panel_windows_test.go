//go:build windows && (amd64 || arm64) && !noasio

package output

// The tests of an ASIO driver's own settings, its control panel, against
// the fake driver of asio_fake_windows_test.go: no window opens on a
// screen, as the windows of the process are the fake's (usePanel), or are
// on a desktop of the test's own, which no screen shows (testDesktop).

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

// panelWait has ASIOPanel and a stream wait d for a panel's call, for the
// test's length.
func panelWait(t *testing.T, d time.Duration) {
	wait := asioPanelWait
	asioPanelWait = d
	t.Cleanup(func() { asioPanelWait = wait })
}

// openPanel opens the fake's panel, and fails the test where it can't.
func openPanel(t *testing.T) <-chan struct{} {
	t.Helper()
	closed, err := ASIOPanel(asioPrefix + fakeCLSID)
	if err != nil {
		t.Fatalf("ASIOPanel: %v", err)
	}
	return closed
}

// waitClosed waits for the panel to be seen closed.
func waitClosed(t *testing.T, closed <-chan struct{}) {
	t.Helper()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the panel wasn't seen closed")
	}
}

// TestASIOPanelSharedWithPlayback opens the driver's panel while nothing
// plays: it loads the driver once, and a stream that starts as the panel
// shows plays through that driver, on its thread, not a second one. Once
// the panel closes the stream plays on, and once it stops the driver is
// let go of (#928).
func TestASIOPanelSharedWithPlayback(t *testing.T) {
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	usePanel(t, f)
	closed := openPanel(t)
	if f.count("controlPanel") != 1 || f.count("init") != 1 {
		calls, _, _, _, _, _ := f.snapshot()
		t.Fatalf("calls %v: want the driver loaded once, and its panel", calls)
	}
	s, told, _ := openFake(t, f, "", 48000)
	played(t, f, 4)
	_, threads, notSTA, refs, creates, _ := f.snapshot()
	if creates != 1 || f.count("init") != 1 || refs != 1 || threads != 1 || notSTA {
		t.Errorf("made %d times, init %d times, %d references, on %d threads: want the panel's driver, on its thread",
			creates, f.count("init"), refs, threads)
	}
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 {
		t.Errorf("told moved %v, reasons %v", moved, reasons)
	}
	f.closePanel()
	waitClosed(t, closed)
	played(t, f, 4)
	if _, _, _, refs, _, _ := f.snapshot(); refs != 1 {
		t.Errorf("the panel closed, and the stream's driver has %d references", refs)
	}
	s.Stop()
	checkClean(t, f, goroutines)
}

// TestASIOPanelWhilePlaying opens the panel of the driver a stream plays
// on: it shows through the stream's driver, and keeps it loaded once the
// stream stops, for the next stream, until it closes (#928).
func TestASIOPanelWhilePlaying(t *testing.T) {
	f := newFakeASIO()
	usePanel(t, f)
	s, _, goroutines := openFake(t, f, "", 48000)
	played(t, f, 4)
	closed := openPanel(t)
	_, threads, _, refs, creates, _ := f.snapshot()
	if creates != 1 || refs != 1 || threads != 1 || f.count("controlPanel") != 1 {
		t.Fatalf("made %d times, %d references, on %d threads, %d panels: want the stream's driver",
			creates, refs, threads, f.count("controlPanel"))
	}
	s.Stop()
	time.Sleep(300 * time.Millisecond)
	if _, _, _, refs, _, _ := f.snapshot(); refs != 1 || f.count("release") != 0 {
		t.Fatalf("the stream stopped as the panel shows, and the driver has %d references", refs)
	}
	s2, told, _ := openFake(t, f, "", 44100)
	played(t, f, 4)
	if _, _, _, _, creates, _ := f.snapshot(); creates != 1 {
		t.Errorf("the next stream made the driver again: %d", creates)
	}
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 {
		t.Errorf("the next stream: moved %v, reasons %v", moved, reasons)
	}
	s2.Stop()
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOPanelModal has the driver's panel hold the thread of its
// controlPanel, as a modal dialog does, while nothing plays: ASIOPanel
// returns before it closes, a stream that starts meanwhile plays on the
// default device at once, saying why, and the driver is let go of once
// the panel closes (#928).
func TestASIOPanelModal(t *testing.T) {
	callWait(t, 2*time.Second)
	panelWait(t, 200*time.Millisecond)
	f := newFakeASIO()
	f.panelHold = make(chan struct{})
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	usePanel(t, f)
	start := time.Now()
	closed := openPanel(t)
	if took := time.Since(start); took > time.Second {
		t.Errorf("ASIOPanel waited %v for a modal panel", took)
	}
	// Asked again as it shows, it doesn't show it once more after.
	start = time.Now()
	if again := openPanel(t); again != closed || time.Since(start) >= asioPanelWait {
		t.Errorf("asked again: another panel, or waited %v", time.Since(start))
	}
	start = time.Now()
	s, told, _ := openFake(t, f, "", 48000)
	if took := time.Since(start); took >= asioCallWait {
		t.Errorf("a stream waited %v for the driver its panel holds", took)
	}
	s.Stop()
	if _, _, reasons := told.told(); len(reasons) != 1 || !errors.Is(reasons[0], ErrASIOPanel) {
		t.Errorf("reasons %v, want the panel's", reasons)
	}
	if asioHung.Load() {
		t.Error("a driver whose panel shows is taken for hung")
	}
	f.closePanel()
	close(f.panelHold)
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
	if inits, panels := f.count("init"), f.count("controlPanel"); inits != 1 || panels != 1 {
		t.Errorf("init called %d times, controlPanel %d times", inits, panels)
	}
}

// TestASIOPanelModalWhilePlaying has the panel of the driver a stream
// plays on hold the driver's thread, as a modal dialog does, longer than
// asioCallWait and asioStall, as the driver stops switching its buffers
// and asks for a reset: the stream waits, and resets the driver once the
// panel closed, taking it neither for hung nor for stalled; and Stop, as
// the panel holds the thread, returns at once (#928).
func TestASIOPanelModalWhilePlaying(t *testing.T) {
	callWait(t, 500*time.Millisecond)
	panelWait(t, 100*time.Millisecond)
	f := newFakeASIO()
	usePanel(t, f)
	s, told, goroutines := openFake(t, f, "", 48000)
	played(t, f, 4)
	hold := make(chan struct{})
	f.panelHold = hold
	// The driver stops as the user changes its settings.
	f.onPanel = func(f *fakeASIO) { f.stopTheClock() }
	closed := openPanel(t)
	if r := f.message(asio.ResetRequest); r != 1 {
		t.Errorf("ResetRequest answered %d", r)
	}
	time.Sleep(max(2*asioCallWait, asioStall+500*time.Millisecond))
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 || asioHung.Load() {
		t.Fatalf("as the panel held the thread: moved %v, reasons %v, hung %v", moved, reasons, asioHung.Load())
	}
	if _, _, _, _, creates, _ := f.snapshot(); creates != 1 {
		t.Fatalf("reset as the panel held the thread: made %d times", creates)
	}
	f.closePanel()
	close(hold)
	waitFor(t, "the reset served", func() bool {
		_, _, _, _, creates, _ := f.snapshot()
		return creates == 2
	})
	played(t, f, 4)
	waitClosed(t, closed)

	// Stop returns at once as a modal panel holds the thread, which lets
	// the driver go of once it closes.
	hold = make(chan struct{})
	f.panelHold, f.onPanel = hold, nil
	closed = openPanel(t)
	start := time.Now()
	s.Stop()
	if took := time.Since(start); took >= asioCallWait {
		t.Errorf("Stop waited %v for the panel", took)
	}
	if asioHung.Load() {
		t.Error("the driver is taken for hung as its panel holds it")
	}
	f.closePanel()
	close(hold)
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 {
		t.Errorf("told moved %v, reasons %v", moved, reasons)
	}
}

// TestASIOPanelChangesTheDriver has the user pick another size of buffer
// and another rate in the panel as the driver plays, which asks for a
// reset from it, as drivers do, after asking whether the host takes
// BufferSizeChange, which it doesn't: the stream opens the driver again
// at its new size, and at the track's rate (#928).
func TestASIOPanelChangesTheDriver(t *testing.T) {
	f := newFakeASIO()
	usePanel(t, f)
	s, told, goroutines := openFake(t, f, "", 48000)
	played(t, f, 4)
	var sizeChange int32 = -1
	f.onPanel = func(f *fakeASIO) {
		f.mu.Lock()
		f.sizes.Preferred, f.rate = 960, 96000
		cb := f.callbacks
		f.mu.Unlock()
		r, _, _ := syscall.SyscallN(cb.Message, asio.SelectorSupported, asio.BufferSizeChange, 0, 0)
		sizeChange = int32(r)
		f.message(asio.ResetRequest)
	}
	closed := openPanel(t)
	waitFor(t, "the driver opened again", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.creates == 2 && f.frames == 960 && f.rate == 48000
	})
	played(t, f, 4)
	f.closePanel()
	waitClosed(t, closed)
	s.Stop()
	checkClean(t, f, goroutines)
	if moved, _, reasons := told.told(); !slices.Equal(moved, []bool{false}) || len(reasons) != 0 {
		t.Errorf("told moved %v, reasons %v", moved, reasons)
	}
	if sizeChange != 0 {
		t.Errorf("asked whether it takes BufferSizeChange, the host answered %d, want 0", sizeChange)
	}
}

// TestASIOPanelAskedAgainAsItCloses asks for the panel again as the one
// that shows closes, while the driver loads slowly: the driver isn't let
// go of before the second call, which shows the panel again (#928).
func TestASIOPanelAskedAgainAsItCloses(t *testing.T) {
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	usePanel(t, f)
	closed := openPanel(t)
	asioLoadsMu.Lock()
	l := asioLoads[fakeCLSID]
	asioLoadsMu.Unlock()
	// A slow call of the driver's keeps the second caller from posting
	// its call.
	l.mu.Lock()
	type result struct {
		closed <-chan struct{}
		err    error
	}
	again := make(chan result, 1)
	go func() {
		c, err := ASIOPanel(asioPrefix + fakeCLSID)
		again <- result{c, err}
	}()
	waitFor(t, "the panel asked for again", func() bool {
		asioLoadsMu.Lock()
		defer asioLoadsMu.Unlock()
		return l.panelAsks == 1
	})
	f.closePanel()
	time.Sleep(3 * tickEvery * time.Millisecond)
	if _, _, _, refs, _, _ := f.snapshot(); refs != 1 {
		t.Errorf("the panel closed as it was asked for again, and the driver has %d references", refs)
	}
	l.mu.Unlock()
	r := <-again
	if r.err != nil || r.closed != closed {
		t.Fatalf("asked again: %v, the same panel %v", r.err, r.closed == closed)
	}
	if _, _, _, _, creates, _ := f.snapshot(); creates != 1 || f.count("controlPanel") != 2 {
		t.Errorf("made %d times, controlPanel called %d times", creates, f.count("controlPanel"))
	}
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOPanelHoldsAnother has a modal panel of the driver that played
// hold its thread as its stream stops and another driver opens: that one
// gives way for the panel, which holds the slot of the stream that
// stopped, naming the driver whose settings show; once they close, it
// gets past the panel and the slot, to its own load, which the fake
// doesn't make (#928).
func TestASIOPanelHoldsAnother(t *testing.T) {
	callWait(t, 2*time.Second)
	panelWait(t, 100*time.Millisecond)
	f := newFakeASIO()
	usePanel(t, f)
	s, _, goroutines := openFake(t, f, "", 48000)
	listASIO = func() ([]ASIODriver, error) {
		return []ASIODriver{{Device: Device{ID: asioPrefix + fakeCLSID, Name: "Fake driver"}}}, nil
	}
	played(t, f, 4)
	hold := make(chan struct{})
	f.panelHold = hold
	closed := openPanel(t)
	s.Stop()
	const other = "{00000000-0000-0000-0000-0000000000B2}"
	h, err := openASIO(other, 0, 48000)
	var held *ASIOPanelHeld
	if h != nil || !errors.Is(err, ErrASIOPanel) || !errors.As(err, &held) || held.Name != "Fake driver" {
		t.Errorf("another driver as the panel held the thread: host %v, %v", h != nil, err)
	}
	f.closePanel()
	close(hold)
	waitClosed(t, closed)
	if h, err := openASIO(other, 0, 48000); h != nil || !errors.Is(err, ErrASIOMissing) {
		t.Errorf("another driver once the panel closed: host %v, %v", h != nil, err)
	}
	checkClean(t, f, goroutines)
}

// TestASIOPanelNone opens the panel of a driver that has none, of one
// whose init fails, and of one the registry has for 32-bit apps only: each
// says why, and nothing stays loaded (#928).
func TestASIOPanelNone(t *testing.T) {
	f := newFakeASIO()
	f.noPanel = true
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	usePanel(t, f)
	if _, err := ASIOPanel(asioPrefix + fakeCLSID); !errors.Is(err, ErrASIONoPanel) {
		t.Errorf("a driver with no panel: %v", err)
	}
	checkClean(t, f, goroutines)
	f.mu.Lock()
	f.fail = "init"
	f.mu.Unlock()
	var failure *ASIOFailure
	if _, err := ASIOPanel(asioPrefix + fakeCLSID); !errors.As(err, &failure) || failure.Call != "init" {
		t.Errorf("a driver whose init fails: %v", err)
	}
	checkClean(t, f, goroutines)
	listASIO = func() ([]ASIODriver, error) {
		return []ASIODriver{{Device: Device{ID: asioPrefix + fakeCLSID}, Unavailable: ErrASIO32Bit}}, nil
	}
	if _, err := ASIOPanel(asioPrefix + fakeCLSID); !errors.Is(err, ErrASIO32Bit) {
		t.Errorf("a driver for 32-bit apps: %v", err)
	}
	if _, _, _, _, creates, _ := f.snapshot(); creates != 2 {
		t.Errorf("a driver for 32-bit apps was loaded")
	}
}

// TestASIOProcessWindows lists the windows of the process: an apartment's
// own, of its thread, hidden.
func TestASIOProcessWindows(t *testing.T) {
	a, err := newApartment()
	if err != nil {
		t.Fatal(err)
	}
	var listed map[uintptr]processWindow
	if err := a.do(func() { listed = processWindows() }); err != nil {
		t.Fatal(err)
	}
	a.close()
	if w, ok := listed[a.window]; a.thread == 0 || !ok || w != (processWindow{a.thread, false}) {
		t.Errorf("thread %d's hidden window %#x: %+v, %v in %v", a.thread, a.window, w, ok, listed)
	}
}

// The calls of a desktop of a test's own, and of threads of the system's
// on it.
var (
	procCreateDesktopW            = user32.NewProc("CreateDesktopW")
	procCloseDesktop              = user32.NewProc("CloseDesktop")
	procSetThreadDesktop          = user32.NewProc("SetThreadDesktop")
	procOpenInputDesktop          = user32.NewProc("OpenInputDesktop")
	procGetUserObjectInformationW = user32.NewProc("GetUserObjectInformationW")
	procImmDisableIME             = syscall.NewLazyDLL("imm32.dll").NewProc("ImmDisableIME")
	procWaitForSingleObject       = kernel32.NewProc("WaitForSingleObject")
)

// testDesktop makes a desktop of the test's own, which no screen shows,
// as the user's input desktop isn't it, and closes it as the test ends,
// once the threads on it ended: user32 lets go of a thread a moment after
// it ended. Threads of Go's may stay on it, as the runtime starts some
// as a thread there runs Go, and Go keeps them: the desktop then stays,
// shown by no screen, until the test's process ends. It returns the
// desktop.
func testDesktop(t *testing.T) uintptr {
	t.Helper()
	const (
		genericAll  = 0x10000000
		desktopRead = 0x0001 // DESKTOP_READOBJECTS
		uoiName     = 2
	)
	deskName := func(d uintptr) string {
		buf := make([]uint16, 256)
		var n uint32
		if r, _, _ := procGetUserObjectInformationW.Call(d, uoiName, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2),
			uintptr(unsafe.Pointer(&n))); r == 0 {
			return ""
		}
		return syscall.UTF16ToString(buf)
	}
	name := fmt.Sprintf("mixmusic-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	desk, _, errno := procCreateDesktopW.Call(uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(name))), 0, 0, 0, genericAll, 0)
	if desk == 0 {
		t.Skipf("no desktop of the test's own: %v", errno)
	}
	if input, _, _ := procOpenInputDesktop.Call(0, 0, desktopRead); input != 0 {
		seen := deskName(input)
		procCloseDesktop.Call(input)
		if seen == "" || seen == name {
			procCloseDesktop.Call(desk)
			t.Fatalf("the user's input desktop is %q, the test's %q", seen, name)
		}
	}
	t.Cleanup(func() {
		for end := time.Now().Add(time.Second); ; time.Sleep(10 * time.Millisecond) {
			ok, _, errno := procCloseDesktop.Call(desk)
			if ok != 0 {
				return
			}
			if !time.Now().Before(end) {
				t.Logf("the test's desktop stays until the process ends: %v", errno)
				return
			}
		}
	})
	return desk
}

// onDesktop runs f on a thread of the system's, not Go's, on the desktop
// desk. f must neither wait on Go (a channel, a lock), but on the system,
// nor allocate, as far as it can: a thread the runtime starts as one of
// Go's waits, or as a collection starts, inherits the desktop, and holds
// it; the calls are by their addresses, as LazyProc.Call allocates. It
// returns once f returned, and the thread ended: f's error, or why the
// thread couldn't move to the desktop.
func onDesktop(t *testing.T, desk uintptr, f func() error) <-chan error {
	t.Helper()
	result := make(chan error, 1)
	setDesktop, disableIME := procSetThreadDesktop.Addr(), procImmDisableIME.Addr()
	run := syscall.NewCallback(func(uintptr) uintptr {
		if ok, _, errno := syscall.SyscallN(setDesktop, desk); ok == 0 {
			result <- fmt.Errorf("the thread can't move to the test's desktop: %v", errno)
			return 0
		}
		// Nor does an IME window of the thread's hold the desktop.
		syscall.SyscallN(disableIME, 0)
		result <- f()
		return 0
	})
	h, _, errno := procCreateThread.Call(0, 0, run, 0, 0, 0)
	if h == 0 {
		t.Fatalf("CreateThread: %v", errno)
	}
	ended := make(chan error, 1)
	go func() {
		syscall.WaitForSingleObject(syscall.Handle(h), syscall.INFINITE)
		syscall.CloseHandle(syscall.Handle(h))
		ended <- <-result
	}()
	return ended
}

// shownWindow is a window, at the top level of a thread of the system's,
// on a desktop of a test's own, as a driver shows its panel on a thread it
// starts: it shows until close.
type shownWindow struct {
	hwnd   atomic.Uintptr
	thread atomic.Uint32
	// shown and gone are events of the system's: the window shows, and
	// the thread is to close it.
	shown, gone syscall.Handle
	ended       <-chan error
}

// showWindow shows a window on a thread of the system's, on desk, and
// returns once it shows, or the thread ended without one.
func showWindow(t *testing.T, desk uintptr) *shownWindow {
	t.Helper()
	const (
		wsVisible    = 0x10000000
		wsOverlapped = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	)
	event := func() syscall.Handle {
		h, _, errno := procCreateEventW.Call(0, 1, 0, 0)
		if h == 0 {
			t.Fatalf("CreateEvent: %v", errno)
		}
		t.Cleanup(func() { syscall.CloseHandle(syscall.Handle(h)) })
		return syscall.Handle(h)
	}
	w := &shownWindow{shown: event(), gone: event()}
	class := syscall.StringToUTF16Ptr("STATIC")
	threadID, create, setEvent, wait, destroy := procGetCurrentThreadId.Addr(), procCreateWindowExW.Addr(),
		procSetEvent.Addr(), procWaitForSingleObject.Addr(), procDestroyWindow.Addr()
	w.ended = onDesktop(t, desk, func() error {
		tid, _, _ := syscall.SyscallN(threadID)
		w.thread.Store(uint32(tid))
		hwnd, _, errno := syscall.SyscallN(create, 0, uintptr(unsafe.Pointer(class)), 0, wsOverlapped|wsVisible, 0, 0, 100,
			100, 0, 0, 0, 0)
		if hwnd == 0 {
			syscall.SyscallN(setEvent, uintptr(w.shown))
			return fmt.Errorf("no window on the test's desktop: %v", errno)
		}
		w.hwnd.Store(hwnd)
		syscall.SyscallN(setEvent, uintptr(w.shown))
		syscall.SyscallN(wait, uintptr(w.gone), syscall.INFINITE)
		syscall.SyscallN(destroy, hwnd)
		return nil
	})
	syscall.WaitForSingleObject(w.shown, 5000)
	return w
}

// close closes the window, and returns once its thread ended, with why
// it showed none.
func (w *shownWindow) close() error {
	procSetEvent.Call(uintptr(w.gone))
	return <-w.ended
}

// TestASIOProcessWindowsShown lists the window that shows of another
// thread of the process, as a driver shows its panel on a thread it
// starts, with that thread: a thread of the system's, on a desktop of the
// test's own, which no screen shows, and which the test names, as its
// own thread is on the user's.
func TestASIOProcessWindowsShown(t *testing.T) {
	desk := testDesktop(t)
	w := showWindow(t, desk)
	shown := desktopWindows(desk)
	if err := w.close(); err != nil {
		t.Skip(err)
	}
	hwnd, owner := w.hwnd.Load(), w.thread.Load()
	if len(shown) != 1 || shown[hwnd] != (processWindow{owner, true}) {
		t.Errorf("the desktop's windows of the process are %v, want the window %#x of thread %d, shown", shown, hwnd, owner)
	}
	// Once it closed, it isn't listed.
	if gone := desktopWindows(desk); len(gone) != 0 {
		t.Errorf("once it closed, the desktop's windows are %v", gone)
	}
}

// useWindows has the windows of the process be those list returns, as
// the apartment's thread lists them, and the panel's grace be none, for
// the test's length.
func useWindows(t *testing.T, list func() map[uintptr]processWindow) {
	t.Helper()
	windows, grace := asioProcessWindows, asioPanelGrace
	asioProcessWindows, asioPanelGrace = list, 0
	t.Cleanup(func() { asioProcessWindows, asioPanelGrace = windows, grace })
}

// The app's thread and windows, as MixMusic's, which make every window of
// its on one thread: its main window, and a mini player.
const (
	appThread  = 0xA9971
	appWindow  = 0xA9970
	miniWindow = 0xA9972
)

// TestASIOPanelAppWindows opens the panel as the app's window shows, and
// a window of a thread started after the first load, as another driver's
// panel's: a mini player opens on the app's thread as the panel shows,
// and a second window on that later thread. None is the panel's, so the
// driver is let go of once the panel closes, though all still show: the
// app's thread is the app's, the later one showed a window as the panel
// opened (#928).
func TestASIOPanelAppWindows(t *testing.T) {
	const laterThread, laterWindow, laterSecond = 0xA99B1, 0xA99B0, 0xA99B2
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	var mini atomic.Bool
	useWindows(t, func() map[uintptr]processWindow {
		ws := map[uintptr]processWindow{appWindow: {appThread, true}}
		if mini.Load() {
			ws[miniWindow] = processWindow{appThread, true}
			ws[laterSecond] = processWindow{laterThread, true}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		// After the app's threads were taken, before the panel's call.
		if slices.Contains(f.calls, "init") {
			ws[laterWindow] = processWindow{laterThread, true}
		}
		if f.panelShown {
			ws[panelWindow] = processWindow{panelThread, true}
		}
		return ws
	})
	closed := openPanel(t)
	mini.Store(true)
	time.Sleep(3 * tickEvery * time.Millisecond)
	select {
	case <-closed:
		t.Fatal("the panel was let go of while its window showed")
	default:
	}
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOPanelOnTheApartmentThread has the driver show its panel on the
// apartment's thread, which showed a window of the driver's as the panel
// opened: the new window holds the driver, and the one from before
// doesn't, once the panel closed (#928).
func TestASIOPanelOnTheApartmentThread(t *testing.T) {
	const oldWindow, newWindow = 0xA9980, 0xA9981
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	// The apartment's thread lists the windows: they are its own.
	useWindows(t, func() map[uintptr]processWindow {
		thread, _, _ := procGetCurrentThreadId.Call()
		ws := map[uintptr]processWindow{oldWindow: {uint32(thread), true}}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.panelShown {
			ws[newWindow] = processWindow{uint32(thread), true}
		}
		return ws
	})
	closed := openPanel(t)
	time.Sleep(3 * tickEvery * time.Millisecond)
	select {
	case <-closed:
		t.Fatal("the panel was let go of while its window on the apartment's thread showed")
	default:
	}
	if _, _, _, refs, _, _ := f.snapshot(); refs != 1 {
		t.Errorf("the panel's window shows, and the driver has %d references", refs)
	}
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOPanelAppHiddenAtLoad hides the app's window, as to the tray,
// before the driver loads for its panel, and shows it again as the panel
// shows: it is the app's, whose thread had a window as the driver
// loaded, hidden, so the driver is let go of once the panel closes,
// though the app's window shows (#928).
func TestASIOPanelAppHiddenAtLoad(t *testing.T) {
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	var restored atomic.Bool
	useWindows(t, func() map[uintptr]processWindow {
		ws := map[uintptr]processWindow{appWindow: {appThread, restored.Load()}}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.panelShown {
			ws[panelWindow] = processWindow{panelThread, true}
		}
		return ws
	})
	closed := openPanel(t)
	restored.Store(true)
	time.Sleep(3 * tickEvery * time.Millisecond)
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOAppThreadsLeaveTheApartment loads a driver as the app's thread
// and the apartment's have a window each, hidden: the app's thread is
// among the app's threads, and the apartment's isn't, as it ends with the
// apartment, whose ID a driver's thread may get later (#928).
func TestASIOAppThreadsLeaveTheApartment(t *testing.T) {
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	useWindows(t, func() map[uintptr]processWindow {
		// The apartment's thread lists them.
		thread, _, _ := procGetCurrentThreadId.Call()
		ws := map[uintptr]processWindow{appWindow: {appThread, false}, 0xA99A0: {uint32(thread), false}}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.panelShown {
			ws[panelWindow] = processWindow{panelThread, true}
		}
		return ws
	})
	closed := openPanel(t)
	asioLoadsMu.Lock()
	apt := asioLoads[fakeCLSID].apt.thread
	asioLoadsMu.Unlock()
	if app := appThreads(); !app[appThread] || app[apt] {
		t.Errorf("the app's threads are %v: want %#x, not the apartment's %d", app, appThread, apt)
	}
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOAppThreadsOfTheFirstLoad has the driver start a thread with a
// hidden window as it first inits, which outlives it, as ASIO4ALL's
// panel's did: the app's threads are those of the first load, so the
// panel of the next load, on that thread, holds its driver past the grace
// (#928).
func TestASIOAppThreadsOfTheFirstLoad(t *testing.T) {
	const helperWindow = 0xA99C0
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	useWindows(t, func() map[uintptr]processWindow {
		ws := map[uintptr]processWindow{}
		f.mu.Lock()
		defer f.mu.Unlock()
		if slices.Contains(f.calls, "init") {
			ws[helperWindow] = processWindow{panelThread, false}
		}
		if f.panelShown {
			ws[panelWindow] = processWindow{panelThread, true}
		}
		return ws
	})
	closed := openPanel(t)
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
	// The next load, the thread's hidden window still there.
	closed = openPanel(t)
	time.Sleep(3 * tickEvery * time.Millisecond)
	select {
	case <-closed:
		t.Fatal("the next load's panel was let go of while its window showed")
	default:
	}
	if _, _, _, _, creates, _ := f.snapshot(); creates != 2 {
		t.Errorf("made %d times, want 2 loads", creates)
	}
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOPanelThreadOfTheDriversInit has the driver start a thread with
// a hidden window as it inits, and show its panel on that thread: the
// app's threads are those from before the driver loaded, so its panel
// holds it past the grace, and lets it go of once it closes (#928).
func TestASIOPanelThreadOfTheDriversInit(t *testing.T) {
	const helperWindow = 0xA9990
	f := newFakeASIO()
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	useWindows(t, func() map[uintptr]processWindow {
		ws := map[uintptr]processWindow{}
		f.mu.Lock()
		defer f.mu.Unlock()
		if slices.Contains(f.calls, "init") {
			ws[helperWindow] = processWindow{panelThread, false}
		}
		if f.panelShown {
			ws[panelWindow] = processWindow{panelThread, true}
		}
		return ws
	})
	closed := openPanel(t)
	time.Sleep(3 * tickEvery * time.Millisecond)
	select {
	case <-closed:
		t.Fatal("the panel was let go of while its window showed")
	default:
	}
	f.closePanel()
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}

// TestASIOPanelOnAThreadOfItsOwn has the driver show its panel on a thread
// it starts, as ASIO4ALL 2.15 does, not the apartment's: the driver stays
// loaded past the grace while the panel's window shows, and is let go of
// once it closes. The panel's thread and window are on a desktop of the
// test's own, which no screen shows, whose windows of the process are
// those the host watches (#928).
func TestASIOPanelOnAThreadOfItsOwn(t *testing.T) {
	desk := testDesktop(t)
	windows, grace := asioProcessWindows, asioPanelGrace
	asioProcessWindows = func() map[uintptr]processWindow { return desktopWindows(desk) }
	asioPanelGrace = 300 * time.Millisecond
	t.Cleanup(func() { asioProcessWindows, asioPanelGrace = windows, grace })

	f := newFakeASIO()
	panel := make(chan *shownWindow, 1)
	f.onPanel = func(*fakeASIO) { panel <- showWindow(t, desk) }
	goroutines := runtime.NumGoroutine()
	useFake(t, f, nil)
	closed := openPanel(t)
	w := <-panel
	if w.hwnd.Load() == 0 {
		err := w.close()
		waitClosed(t, closed)
		checkClean(t, f, goroutines)
		t.Skip(err)
	}
	asioLoadsMu.Lock()
	thread := asioLoads[fakeCLSID].apt.thread
	asioLoadsMu.Unlock()
	if w.thread.Load() == thread {
		t.Fatalf("the panel's window is on the apartment's thread %d", thread)
	}
	time.Sleep(asioPanelGrace + 3*tickEvery*time.Millisecond)
	select {
	case <-closed:
		t.Fatal("the panel was let go of while its window showed")
	default:
	}
	if _, _, _, refs, _, _ := f.snapshot(); refs != 1 {
		t.Errorf("the panel's window shows, and the driver has %d references", refs)
	}
	if err := w.close(); err != nil {
		t.Error(err)
	}
	waitClosed(t, closed)
	checkClean(t, f, goroutines)
}
