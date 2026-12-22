//go:build windows && (amd64 || arm64) && !noasio

package output

// An ASIO driver's own settings, its control panel (#928): the driver
// shows them as the host calls controlPanel, on the driver's apartment.
// The SDK tells no "panel closed": some drivers show a window of the
// apartment's thread and return at once, whose loop runs it; some a
// window of a thread they start, as ASIO4ALL 2.15 does; some a modal
// dialog, and return once it closes; some start an app of their own. The
// driver stays loaded while the panel's call hasn't returned, while a
// window of the process that wasn't there before shows, on the
// apartment's thread or on a thread that showed none as the panel opened
// and had none as the first driver loaded, and asioPanelGrace after the
// call, for a window that shows late. A
// stream that starts meanwhile plays through the driver the panel loaded;
// one that plays makes no call it waits for while a modal panel holds the
// thread, and doesn't take the driver for hung.

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

var (
	procEnumWindows              = user32.NewProc("EnumWindows")
	procEnumDesktopWindows       = user32.NewProc("EnumDesktopWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
)

// asioPanelGrace is how long a panel whose call returned shows no new
// window of the process before it's taken for closed: one that another
// app of the driver's shows, or that the driver shows late, as a message
// it posted comes.
var asioPanelGrace = 2 * time.Second

// processWindow is a window of this process at the top level: the thread
// it is of, and whether it shows.
type processWindow struct {
	thread uint32
	shows  bool
}

// asioProcessWindows lists the windows of this process at their top level,
// shown or hidden, on the desktop of the calling thread: tests list
// others.
var asioProcessWindows = processWindows

var (
	// processWindowsMu guards found, which the callback of EnumWindows
	// adds to, made once: Go never frees a callback.
	processWindowsMu    sync.Mutex
	found               map[uintptr]processWindow
	processWindowsFound = sync.OnceValue(func() uintptr {
		pid := uint32(os.Getpid())
		return syscall.NewCallback(func(w, _ uintptr) uintptr {
			var of uint32
			thread, _, _ := syscall.SyscallN(procGetWindowThreadProcessId.Addr(), w, uintptr(unsafe.Pointer(&of)))
			if of != pid {
				return 1
			}
			shows, _, _ := syscall.SyscallN(procIsWindowVisible.Addr(), w)
			found[w] = processWindow{thread: uint32(thread), shows: shows != 0}
			return 1
		})
	})
)

// processWindows lists the windows of this process at their top level,
// shown or hidden, on the desktop of the calling thread.
func processWindows() map[uintptr]processWindow { return desktopWindows(0) }

// desktopWindows lists the windows of this process at their top level,
// shown or hidden, on the desktop desk: on the calling thread's for 0.
func desktopWindows(desk uintptr) map[uintptr]processWindow {
	processWindowsMu.Lock()
	defer processWindowsMu.Unlock()
	found = map[uintptr]processWindow{}
	if desk == 0 {
		syscall.SyscallN(procEnumWindows.Addr(), processWindowsFound(), 0)
	} else {
		syscall.SyscallN(procEnumDesktopWindows.Addr(), desk, processWindowsFound(), 0)
	}
	return found
}

// showASIOPanel is ASIOPanel (asio.go).
func showASIOPanel(id string) (<-chan struct{}, error) {
	clsid, ok := asioCLSID(id)
	if !ok {
		return nil, ErrASIOMissing
	}
	if err := asioListed(clsid); err != nil {
		return nil, err
	}
	if asioHung.Load() {
		return nil, ErrASIOHung
	}
	l, err := holdASIO(clsid, nil)
	if err != nil {
		return nil, err
	}
	return l.showPanel()
}

// showPanel loads the driver, unless it's loaded, and has it show its
// panel, on the apartment's thread. It returns once the call returned,
// with its error, or after asioPanelWait, as a modal panel's call doesn't,
// and closed, which is closed once the panel is seen closed. The driver
// stays loaded for the panel until then: the panel asks for it from
// holdASIO until its call, or the watch of its failure, is posted.
func (l *asioLoad) showPanel() (closed <-chan struct{}, err error) {
	l.mu.Lock()
	asioLoadsMu.Lock()
	if l.panelClosed == nil {
		l.panelClosed = make(chan struct{})
	}
	closed = l.panelClosed
	asioLoadsMu.Unlock()
	// asked has the panel no more asked for by this caller, once the call
	// that watches it is posted, or before the watch of its failure is.
	asked := func() {
		asioLoadsMu.Lock()
		l.panelAsks--
		asioLoadsMu.Unlock()
	}
	shown := make(chan error, 1)
	err = l.load()
	if err == nil && l.apt.inPanel.Load() > 0 {
		// A panel's call holds the thread, as a modal one does until it
		// closes: the driver shows it already, and won't again after.
		asked()
		l.mu.Unlock()
		return closed, nil
	}
	if err == nil {
		l.apt.inPanel.Add(1)
		if !l.apt.post(func() { shown <- l.callPanel() }) {
			l.apt.inPanel.Add(-1)
			err = ErrASIOHung
		}
	}
	asked()
	if err != nil {
		// The thread watches no panel: it lets the driver go of now,
		// unless a stream holds it, or the panel is asked for again.
		l.apt.post(func() { l.watching(0) })
	}
	l.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case err = <-shown:
	case <-time.After(asioPanelWait):
	}
	if err != nil {
		return nil, err
	}
	return closed, nil
}

// callPanel calls the driver's controlPanel, on the apartment's thread, and
// watches its panel after. Its error says why the driver shows none:
// ErrASIONoPanel for one that has none.
func (l *asioLoad) callPanel() (err error) {
	l.seeBefore()
	defer func() {
		if v := recover(); v != nil {
			err = &ASIOFailure{Call: "panic", Err: fmt.Errorf("%v", v)}
		}
		grace := asioPanelGrace
		if err != nil {
			grace = 0
		}
		l.apt.inPanel.Add(-1)
		l.watching(grace)
	}()
	if l.driver == nil || !l.inited {
		// A reset that failed let it go of before the call came.
		return ErrASIOStalled
	}
	switch err := l.driver.ControlPanel(); {
	case err == nil:
		return nil
	case errors.Is(err, asio.NotPresent):
		return ErrASIONoPanel
	default:
		return &ASIOFailure{Call: "controlPanel", Err: err, Message: l.driver.ErrorMessage()}
	}
}

// asioAppThreads are the threads of the process that had a window at the
// top level, shown or hidden, as the first driver loaded in it: the app's
// own, as MixMusic's has its hidden window from its start, which no
// window of theirs is the panel's, though the app hid them all to the
// tray as the driver loaded, and shows one again as the panel shows. No
// driver's thread is among them: one, as ASIO4ALL's for its panel, may
// outlive the driver that started it, and serve the next load of it. Nor
// is the apartment's thread that loads it, whose hidden window is listed
// too: it ends with its apartment, and the system may give its ID to a
// thread a driver starts later. Tests take them again
// (forgetAppThreads).
var asioAppThreads struct {
	sync.Mutex
	set map[uint32]bool
}

// seeAppThreads keeps the threads of the process that have a window at the
// top level, as the first driver loads, unless it kept them since: on the
// apartment's thread, which it leaves out.
func seeAppThreads() {
	asioAppThreads.Lock()
	defer asioAppThreads.Unlock()
	if asioAppThreads.set != nil {
		return
	}
	set := map[uint32]bool{}
	for _, w := range asioProcessWindows() {
		set[w.thread] = true
	}
	self, _, _ := syscall.SyscallN(procGetCurrentThreadId.Addr())
	delete(set, uint32(self))
	asioAppThreads.set = set
}

// appThreads returns the app's threads, as seeAppThreads kept them.
func appThreads() map[uint32]bool {
	asioAppThreads.Lock()
	defer asioAppThreads.Unlock()
	return asioAppThreads.set
}

// seeBefore keeps the windows of the process that show as the panel
// opens, and the threads they are of, on the apartment's thread, unless it
// kept them since: they aren't the panel's, nor are those that show
// later on those threads, as the app's own, as a mini player opened
// meanwhile, but on the apartment's own thread, where a new one is the
// panel's (watchPanel).
func (l *asioLoad) seeBefore() {
	if l.panelBefore != nil {
		return
	}
	l.panelBefore, l.panelThreads = map[uintptr]bool{}, map[uint32]bool{}
	for w, pw := range asioProcessWindows() {
		if pw.shows {
			l.panelBefore[w], l.panelThreads[pw.thread] = true, true
		}
	}
}

// watching has the apartment's thread watch the panel, grace from now at
// least, on the thread.
func (l *asioLoad) watching(grace time.Duration) {
	l.seeBefore()
	if until := time.Now().Add(grace); until.After(l.panelUntil) {
		l.panelUntil = until
	}
	l.apt.tick = l.watchPanel
}

// watchPanel tells whether the panel may show, on the apartment's thread:
// while a call of it hasn't returned, a window of the process that wasn't
// there as it opened shows, on the apartment's thread or a thread that
// showed none then and isn't the app's (asioAppThreads), as a thread the
// driver starts for its panel, or its grace lasts. Once none does, the panel lets go of the driver (unpanel),
// unless it's asked for again, whose call watches it once posted, and
// watchPanel reports false.
func (l *asioLoad) watchPanel() bool {
	if l.apt.inPanel.Load() > 0 {
		return true
	}
	app := appThreads()
	for w, pw := range asioProcessWindows() {
		if pw.shows && !l.panelBefore[w] && (pw.thread == l.apt.thread || !l.panelThreads[pw.thread] && !app[pw.thread]) {
			return true
		}
	}
	if time.Now().Before(l.panelUntil) {
		return true
	}
	l.panelBefore, l.panelThreads, l.panelUntil = nil, nil, time.Time{}
	l.unpanel()
	return false
}

// unpanel lets the panel go of the driver, on the apartment's thread,
// which is let go of too, unless a stream holds it, and closes the
// panel's closed: unless a caller of ASIOPanel asked for it again, and
// hasn't yet posted its call.
func (l *asioLoad) unpanel() {
	asioLoadsMu.Lock()
	if l.panelAsks > 0 {
		asioLoadsMu.Unlock()
		return
	}
	l.panel = false
	closed := l.panelClosed
	l.panelClosed = nil
	last := l.host == nil && !l.ending
	if last {
		l.ending = true
	}
	asioLoadsMu.Unlock()
	if last {
		l.release()
	}
	if closed != nil {
		close(closed)
	}
}

// asioPanelHolds tells why a stream can't play on the driver of clsid
// now: ErrASIOPanel while its panel's call holds its apartment's thread,
// asioPanelWait after the stream asked, and an ASIOPanelHeld while
// another driver's panel holds that of the driver a stream played on,
// whose slot the stream would wait for.
func asioPanelHolds(clsid string) error {
	// holds returns the CLSID of the other driver whose panel holds it,
	// if one does, and the error.
	holds := func() (other string, err error) {
		asioLoadsMu.Lock()
		defer asioLoadsMu.Unlock()
		if l := asioLoads[clsid]; l != nil && l.apt.inPanel.Load() > 0 {
			return "", ErrASIOPanel
		}
		for _, l := range asioLoads {
			if l.host != nil && l.apt.inPanel.Load() > 0 {
				return l.id, ErrASIOPanel
			}
		}
		return "", nil
	}
	end := time.Now().Add(asioPanelWait)
	for {
		other, err := holds()
		if err != nil && other != "" && !time.Now().Before(end) {
			return &ASIOPanelHeld{Name: asioName(other)}
		}
		if err == nil || !time.Now().Before(end) {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// asioName returns the name of the driver of clsid, as the registry names
// it: "" where it doesn't.
func asioName(clsid string) string {
	drivers, _ := listASIO()
	for _, d := range drivers {
		if d.ID == asioPrefix+clsid {
			return d.Name
		}
	}
	return ""
}
