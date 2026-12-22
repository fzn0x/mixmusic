//go:build windows && (amd64 || arm64) && !noasio

package output

// The tests of an ASIO driver's own settings, its control panel, against
// the fake driver of asio_fake_windows_test.go: no window of the system's
// opens, as the windows of the host's thread are the fake's (usePanel).

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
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

// TestASIOThreadWindows lists the windows of an apartment's thread that
// show: its own, hidden, isn't one.
func TestASIOThreadWindows(t *testing.T) {
	a, err := newApartment()
	if err != nil {
		t.Fatal(err)
	}
	var shown []uintptr
	if err := a.do(func() { shown = threadWindows(a.thread) }); err != nil {
		t.Fatal(err)
	}
	a.close()
	if a.thread == 0 || len(shown) != 0 {
		t.Errorf("thread %d shows %v", a.thread, shown)
	}
}

// TestASIOThreadWindowsShown lists a window that shows, at the top level
// of a thread of the system's, not Go's, on a desktop of the test's own,
// which no screen shows: the user's input desktop isn't it. The thread
// ends, and the desktop closes, before the test does.
func TestASIOThreadWindowsShown(t *testing.T) {
	var (
		createDesktop    = user32.NewProc("CreateDesktopW")
		closeDesktop     = user32.NewProc("CloseDesktop")
		setThreadDesktop = user32.NewProc("SetThreadDesktop")
		openInput        = user32.NewProc("OpenInputDesktop")
		userObjectInfo   = user32.NewProc("GetUserObjectInformationW")
		createThread     = kernel32.NewProc("CreateThread")
		waitFor          = kernel32.NewProc("WaitForSingleObject")
		disableIME       = syscall.NewLazyDLL("imm32.dll").NewProc("ImmDisableIME")
	)
	const (
		genericAll   = 0x10000000
		desktopRead  = 0x0001 // DESKTOP_READOBJECTS
		uoiName      = 2
		wsVisible    = 0x10000000
		wsOverlapped = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	)
	deskName := func(d uintptr) string {
		buf := make([]uint16, 256)
		var n uint32
		if r, _, _ := userObjectInfo.Call(d, uoiName, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&n))); r == 0 {
			return ""
		}
		return syscall.UTF16ToString(buf)
	}
	name := fmt.Sprintf("mixmusic-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	desk, _, errno := createDesktop.Call(uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(name))), 0, 0, 0, genericAll, 0)
	if desk == 0 {
		t.Skipf("no desktop of the test's own: %v", errno)
	}
	if input, _, _ := openInput.Call(0, 0, desktopRead); input != 0 {
		seen := deskName(input)
		closeDesktop.Call(input)
		if seen == "" || seen == name {
			closeDesktop.Call(desk)
			t.Fatalf("the user's input desktop is %q, the test's %q", seen, name)
		}
	}

	var (
		thread uint32
		window uintptr
		shown  []uintptr
		skip   string
	)
	// The thread is the system's, so that it ends as it returns, which
	// lets go of the desktop: user32 keeps a thread on the desktop it
	// moved to, and a thread of Go's may not end.
	run := syscall.NewCallback(func(uintptr) uintptr {
		tid, _, _ := procGetCurrentThreadId.Call()
		thread = uint32(tid)
		if ok, _, errno := setThreadDesktop.Call(desk); ok == 0 {
			skip = fmt.Sprintf("the thread can't move to the test's desktop: %v", errno)
			return 0
		}
		// Nor does an IME window of the thread's hold the desktop.
		disableIME.Call(0)
		w, _, errno := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("STATIC"))),
			0, wsOverlapped|wsVisible, 0, 0, 100, 100, 0, 0, 0, 0)
		if w == 0 {
			skip = fmt.Sprintf("no window on the test's desktop: %v", errno)
			return 0
		}
		window = w
		shown = threadWindows(thread)
		procDestroyWindow.Call(w)
		return 0
	})
	h, _, errno := createThread.Call(0, 0, run, 0, 0, 0)
	if h == 0 {
		closeDesktop.Call(desk)
		t.Fatalf("CreateThread: %v", errno)
	}
	ended, _, _ := waitFor.Call(h, 5000)
	syscall.CloseHandle(syscall.Handle(h))
	if ended != 0 {
		t.Fatal("the thread didn't end")
	}
	// user32 lets go of the thread a moment after it ended.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		ok, _, errno := closeDesktop.Call(desk)
		if ok != 0 {
			break
		}
		if !time.Now().Before(end) {
			t.Errorf("the test's desktop didn't close: %v", errno)
			break
		}
	}
	if skip != "" {
		t.Skip(skip)
	}
	if !slices.Equal(shown, []uintptr{window}) {
		t.Errorf("thread %d shows %v, want its window %#x", thread, shown, window)
	}
}
