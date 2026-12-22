//go:build windows && (amd64 || arm64) && !noasio

package output

// An ASIO driver loaded (#928), on its apartment, apart from the host of
// the stream that plays on it: it is let go of once nothing holds it, and
// a driver is never loaded again before it was.

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

// asioLoad is an ASIO driver loaded on its apartment, for the host of a
// stream that plays on it.
type asioLoad struct {
	apt *apartment
	// id is the driver's CLSID, as asioLoads keys it, and clsid the same,
	// parsed.
	id    string
	clsid guid
	// driver and inited, whether its init succeeded, and loadErr, why
	// CoCreateInstance failed, are what only the apartment's thread
	// writes: the host's stream reads them once their call returned, and
	// the buffer switches read driver while bound.
	driver  *asio.Driver
	inited  bool
	loadErr error

	// What asioLoadsMu guards: host, the host of the stream that plays on
	// the driver; and ending, set once nothing holds the driver, as it is
	// let go of, which done is closed after.
	host   *asioHost
	ending bool
	done   chan struct{}
}

var (
	// asioLoadsMu guards asioLoads, the drivers loaded by their CLSID, and
	// what asioLoad says it guards.
	asioLoadsMu sync.Mutex
	asioLoads   = map[string]*asioLoad{}
)

// holdASIO returns the driver of clsid loaded, held for h, the host of a
// stream: the one loaded already, or a new one, on an apartment of its
// own, which load loads. It waits for a driver of clsid that is let go of
// to be, asioCallWait at most.
func holdASIO(clsid string, h *asioHost) (*asioLoad, error) {
	g, ok := parseGUID(clsid)
	if !ok {
		return nil, ErrASIOMissing
	}
	deadline := time.Now().Add(asioCallWait)
	for {
		asioLoadsMu.Lock()
		l := asioLoads[clsid]
		if l != nil && l.ending {
			done := l.done
			asioLoadsMu.Unlock()
			select {
			case <-done:
				continue
			case <-time.After(time.Until(deadline)):
				return nil, ErrASIOHung
			}
		}
		if l == nil {
			apt, err := newApartment()
			if err != nil {
				asioLoadsMu.Unlock()
				return nil, err
			}
			l = &asioLoad{apt: apt, id: clsid, clsid: g, done: make(chan struct{})}
			asioLoads[clsid] = l
		}
		defer asioLoadsMu.Unlock()
		if l.host != nil {
			// Streams take asioSlot, one at a time: this one can't be.
			return nil, ErrASIOBusy
		}
		l.host = h
		return l, nil
	}
}

// load makes the driver, unless it's made, and inits it, unless it's
// inited, on the apartment's thread: each call has its own asioCallWait.
// A driver whose init fails is let go of at once, as ASIO has it.
func (l *asioLoad) load() error {
	if l.driver != nil && l.inited {
		return nil
	}
	if l.driver == nil {
		if err := l.apt.do(func() { l.driver, l.loadErr = asioCreate(&l.clsid) }); err != nil {
			return err
		}
		if err := l.loadErr; err != nil {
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
	}
	var err error
	if aerr := l.apt.do(func() {
		if !l.driver.Init(l.apt.window) {
			err = &ASIOFailure{Call: "init", Message: l.driver.ErrorMessage()}
			l.driver.Release()
			l.driver = nil
			return
		}
		l.inited = true
	}); aerr != nil {
		return aerr
	}
	return err
}

// leave lets the host go of the driver, on the apartment's thread, and
// reports whether nothing holds it now: the caller then lets it go
// (release).
func (l *asioLoad) leave() bool {
	asioLoadsMu.Lock()
	defer asioLoadsMu.Unlock()
	l.host = nil
	l.ending = true
	return l.ending
}

// release releases the driver, on the apartment's thread, once nothing
// holds it, and ends the thread after the work posted: a driver of its
// CLSID may load again then.
func (l *asioLoad) release() {
	if l.driver != nil {
		l.driver.Release()
		l.driver = nil
	}
	l.inited = false
	asioLoadsMu.Lock()
	if asioLoads[l.id] == l {
		delete(asioLoads, l.id)
	}
	asioLoadsMu.Unlock()
	close(l.done)
	l.apt.closing.Store(true)
}

// asioListed tells why this build can't load the driver of clsid, as the
// registry lists it: nil for one it can, or that it doesn't list.
func asioListed(clsid string) error {
	drivers, err := listASIO()
	if err != nil {
		return nil
	}
	for _, d := range drivers {
		if d.ID == asioPrefix+clsid && d.Unavailable != nil {
			return d.Unavailable
		}
	}
	return nil
}
