//go:build windows && (amd64 || arm64) && !noasio

package output

// The apartment an ASIO driver lives on (#928): a thread of its own, in a
// single-threaded apartment of COM, with a message loop, which makes every
// call of the driver, and gives up on one that doesn't return, but the
// call of its own settings, its control panel, which may keep the thread
// until the panel closes (asio_panel_windows.go).

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                          = syscall.NewLazyDLL("user32.dll")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDestroyWindow               = user32.NewProc("DestroyWindow")
	procPeekMessageW                = user32.NewProc("PeekMessageW")
	procTranslateMessage            = user32.NewProc("TranslateMessage")
	procDispatchMessageW            = user32.NewProc("DispatchMessageW")
	procMsgWaitForMultipleObjectsEx = user32.NewProc("MsgWaitForMultipleObjectsEx")
	procGetCurrentThreadId          = kernel32.NewProc("GetCurrentThreadId")
)

const (
	coinitApartmentThreaded = 0x2

	qsAllInput         = 0x04FF
	mwmoInputAvailable = 0x0004
	pmRemove           = 0x0001
	infinite           = 0xFFFFFFFF
)

// msg is MSG, a message of a thread's queue.
type msg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

// apartment is a thread of its own in a single-threaded apartment of COM,
// with a message loop, on which a driver lives: do runs each call of it
// there. Its window, hidden, is the one the driver's init takes, which
// some drivers fail without; thread is the thread's ID.
type apartment struct {
	work   chan func()
	wake   syscall.Handle
	window uintptr
	thread uint32
	// inPanel counts the calls of the driver's control panel posted that
	// haven't returned: while one may hold the thread, as a modal panel
	// does until it closes, the stream makes no call it waits for, and
	// await doesn't wait for the thread.
	inPanel atomic.Int32
	// tick, which only the thread touches, runs after each pass of the
	// loop, and at least every tickEvery, while it reports true: it
	// watches the windows of a panel (asio_panel_windows.go).
	tick func() bool
	// msg is the message pump dispatches, here, on the heap: a driver's
	// window may call the host back as it handles it, which may move the
	// goroutine's stack.
	msg     msg
	closing atomic.Bool
	// hung is set once a call didn't return within asioCallWait, and ended
	// once the thread ended, which closed wake: apartmentsMu guards ended.
	hung  atomic.Bool
	ended bool
	done  chan struct{}
}

var (
	// apartmentsMu orders an apartment's end against what may still touch
	// it from other goroutines: a wait that gives up on it, which sets
	// asioHung, and a signal of its event. It guards hungApartments, the
	// apartments marked hung whose threads haven't ended: asioHung is set
	// while there is one.
	apartmentsMu   sync.Mutex
	hungApartments int
	// apartmentEnding, when set, runs as an apartment's thread ends, after
	// its window and COM: tests have it take long.
	apartmentEnding atomic.Pointer[func()]
)

// tickEvery is how long the thread waits at most, in milliseconds, while
// it has a tick to run.
const tickEvery = 100

// newApartment starts an apartment's thread, and returns once it can work.
func newApartment() (*apartment, error) {
	h, _, errno := syscall.SyscallN(procCreateEventW.Addr(), 0, 0, 0, 0)
	if h == 0 {
		return nil, &ASIOFailure{Call: "CreateEvent", Err: errno}
	}
	a := &apartment{work: make(chan func(), 8), wake: syscall.Handle(h), done: make(chan struct{})}
	ready := make(chan error, 1)
	go a.run(ready)
	if err := <-ready; err != nil {
		<-a.done
		return nil, err
	}
	return a, nil
}

// run is the apartment's thread: it runs the work posted, and the messages
// of its queue, until close once the work is done. The thread ends with
// it, never unlocked, and with it what COM and the driver left on it.
func (a *apartment) run(ready chan<- error) {
	runtime.LockOSThread()
	defer a.end()
	id, _, _ := syscall.SyscallN(procGetCurrentThreadId.Addr())
	a.thread = uint32(id)
	if r, _, _ := syscall.SyscallN(procCoInitializeEx.Addr(), 0, coinitApartmentThreaded); int32(r) < 0 {
		ready <- &ASIOFailure{Call: "CoInitializeEx", Err: hresult(uint32(r))}
		return
	}
	defer syscall.SyscallN(procCoUninitialize.Addr())
	class, _ := syscall.UTF16PtrFromString("STATIC")
	w, _, errno := syscall.SyscallN(procCreateWindowExW.Addr(), 0, uintptr(unsafe.Pointer(class)), 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0)
	if w == 0 {
		ready <- &ASIOFailure{Call: "CreateWindowEx", Err: errno}
		return
	}
	a.window = w
	defer syscall.SyscallN(procDestroyWindow.Addr(), w)
	ready <- nil
	for {
		for more := true; more; {
			select {
			case f := <-a.work:
				f()
			default:
				more = false
			}
		}
		if a.closing.Load() && len(a.work) == 0 {
			return
		}
		a.pump()
		wait := uintptr(infinite)
		if a.tick != nil {
			if !a.tick() {
				a.tick = nil
			}
			if a.closing.Load() {
				continue
			}
			if a.tick != nil {
				wait = tickEvery
			}
		}
		syscall.SyscallN(procMsgWaitForMultipleObjectsEx.Addr(), 1, uintptr(unsafe.Pointer(&a.wake)), wait,
			qsAllInput, mwmoInputAvailable)
	}
}

// end ends the apartment, last of its thread: no driver of it is hung
// any more, and its event is closed.
func (a *apartment) end() {
	if f := apartmentEnding.Load(); f != nil {
		(*f)()
	}
	apartmentsMu.Lock()
	a.ended = true
	if a.hung.Load() {
		hungApartments--
	}
	asioHung.Store(hungApartments > 0)
	syscall.CloseHandle(a.wake)
	apartmentsMu.Unlock()
	close(a.done)
}

// signal sets the apartment's event, unless its thread ended.
func (a *apartment) signal() {
	apartmentsMu.Lock()
	defer apartmentsMu.Unlock()
	if !a.ended {
		syscall.SyscallN(procSetEvent.Addr(), uintptr(a.wake))
	}
}

// pump dispatches the messages of the thread's queue.
func (a *apartment) pump() {
	m := &a.msg
	for {
		if r, _, _ := syscall.SyscallN(procPeekMessageW.Addr(), uintptr(unsafe.Pointer(m)), 0, 0, 0, pmRemove); r == 0 {
			return
		}
		syscall.SyscallN(procTranslateMessage.Addr(), uintptr(unsafe.Pointer(m)))
		syscall.SyscallN(procDispatchMessageW.Addr(), uintptr(unsafe.Pointer(m)))
	}
}

// post has the thread run f, without waiting for it, and reports whether
// it will.
func (a *apartment) post(f func()) bool {
	select {
	case a.work <- f:
	default:
		// The thread is stuck in a driver's call, with work waiting: what
		// more can't run any sooner.
		return false
	}
	a.signal()
	return true
}

// do runs f on the thread, and waits for it asioCallWait at most: it
// returns ErrASIOHung after, while f may still run, and the error of a
// panic in f.
func (a *apartment) do(f func()) error {
	done := make(chan error, 1)
	select {
	case a.work <- func() {
		defer func() {
			if v := recover(); v != nil {
				done <- &ASIOFailure{Call: "panic", Err: fmt.Errorf("%v", v)}
			}
		}()
		f()
		done <- nil
	}:
	default:
		a.stuck()
		return ErrASIOHung
	}
	a.signal()
	t := time.NewTimer(asioCallWait)
	defer t.Stop()
	select {
	case err := <-done:
		return err
	case <-t.C:
		a.stuck()
		return ErrASIOHung
	}
}

// stuck notes that a call on the thread didn't return within
// asioCallWait, unless the thread ended meanwhile.
func (a *apartment) stuck() {
	apartmentsMu.Lock()
	defer apartmentsMu.Unlock()
	if a.ended {
		return
	}
	if !a.hung.Swap(true) {
		hungApartments++
	}
	asioHung.Store(hungApartments > 0)
}

// close ends the thread once the work posted is done, and waits for it
// to, as await does.
func (a *apartment) close() {
	a.closing.Store(true)
	a.signal()
	a.await(a.done)
}

// await waits for done, of work posted to the thread, asioCallWait at
// most, and reports whether it came: not at all while a call hung, nor
// while a driver's panel may hold the thread, as a modal one does until
// the user closes it. The work then runs once the driver returns. Past
// asioCallWait, the thread is taken for hung.
func (a *apartment) await(done <-chan struct{}) bool {
	if a.hung.Load() || a.inPanel.Load() > 0 {
		return false
	}
	select {
	case <-done:
		return true
	case <-time.After(asioCallWait):
		a.stuck()
		return false
	}
}
