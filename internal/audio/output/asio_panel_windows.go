//go:build windows && (amd64 || arm64) && !noasio

package output

// An ASIO driver's own settings, its control panel (#928): the driver
// shows them as the host calls controlPanel, on the driver's apartment,
// whose loop runs the panel's messages. The SDK tells no "panel closed":
// some drivers show a window of the apartment's thread and return at once,
// whose loop runs it; some a modal dialog, and return once it closes; some
// start an app of their own. The driver stays loaded while the panel's
// call hasn't returned, while a window of the thread that wasn't there
// before shows, and asioPanelGrace after the call, for a window that
// shows late. A stream that starts meanwhile plays through the driver the
// panel loaded; one that plays makes no call it waits for while a modal
// panel holds the thread, and doesn't take the driver for hung.

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

var (
	procEnumThreadWindows = user32.NewProc("EnumThreadWindows")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
)

// asioPanelGrace is how long a panel whose call returned shows no window
// of the apartment's thread before it's taken for closed: one that
// another app of the driver's shows, or that the driver shows as a
// message it posted comes.
var asioPanelGrace = 2 * time.Second

// asioThreadWindows lists the windows of the thread that show, at its top
// level: tests list others.
var asioThreadWindows = threadWindows

var (
	// threadWindowsMu guards found, which the callback of
	// EnumThreadWindows adds to, made once: Go never frees a callback.
	threadWindowsMu    sync.Mutex
	found              []uintptr
	threadWindowsFound = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(func(w, _ uintptr) uintptr {
			if r, _, _ := syscall.SyscallN(procIsWindowVisible.Addr(), w); r != 0 {
				found = append(found, w)
			}
			return 1
		})
	})
)

// threadWindows lists the windows of the thread that show, at its top
// level.
func threadWindows(thread uint32) []uintptr {
	threadWindowsMu.Lock()
	defer threadWindowsMu.Unlock()
	found = nil
	syscall.SyscallN(procEnumThreadWindows.Addr(), uintptr(thread), threadWindowsFound(), 0)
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

// seeBefore keeps the windows of the apartment's thread that show as the
// panel opens, on the thread, unless it kept them since: they aren't the
// panel's.
func (l *asioLoad) seeBefore() {
	if l.panelBefore != nil {
		return
	}
	l.panelBefore = map[uintptr]bool{}
	for _, w := range asioThreadWindows(l.apt.thread) {
		l.panelBefore[w] = true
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
// while a call of it hasn't returned, a window of the thread that wasn't
// there as it opened shows, or its grace lasts. Once none does, the panel
// lets go of the driver (unpanel), unless it's asked for again, whose
// call watches it once posted, and watchPanel reports false.
func (l *asioLoad) watchPanel() bool {
	if l.apt.inPanel.Load() > 0 {
		return true
	}
	for _, w := range asioThreadWindows(l.apt.thread) {
		if !l.panelBefore[w] {
			return true
		}
	}
	if time.Now().Before(l.panelUntil) {
		return true
	}
	l.panelBefore, l.panelUntil = nil, time.Time{}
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
