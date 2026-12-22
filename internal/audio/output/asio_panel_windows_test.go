//go:build windows && (amd64 || arm64) && !noasio

package output

// The tests of an ASIO driver's own settings, its control panel, against
// the fake driver of asio_fake_windows_test.go: no window of the system's
// opens, as the windows of the host's thread are the fake's (usePanel).

import (
	"errors"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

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

// TestASIOPanelNone opens the panel of a driver that has none, and of one
// the registry has for 32-bit apps only: each says why, and nothing stays
// loaded (#928).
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
	listASIO = func() ([]ASIODriver, error) {
		return []ASIODriver{{Device: Device{ID: asioPrefix + fakeCLSID}, Unavailable: ErrASIO32Bit}}, nil
	}
	if _, err := ASIOPanel(asioPrefix + fakeCLSID); !errors.Is(err, ErrASIO32Bit) {
		t.Errorf("a driver for 32-bit apps: %v", err)
	}
	if _, _, _, _, creates, _ := f.snapshot(); creates != 1 {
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
