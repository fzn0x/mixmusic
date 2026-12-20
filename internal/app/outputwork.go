package app

import "sync"

// outputWork runs the engine's changes of the output device, one after
// another, beside the settings that ask for them (applyOutput): opening an
// output waits for its device, and an ASIO driver's for the driver to
// load and ask for its first buffers, up to asioCallWait a call for one
// that hangs, which a window saving its settings mustn't wait for (#928).
// It keeps no more than one change waiting: a change asked for as another
// waits takes its place, each reading the settings as they are when it
// runs, so that choices made meanwhile open the output once.
type outputWork struct {
	mu      sync.Mutex
	next    func()
	running bool
}

// do runs f after the work that runs now, on a goroutine of the work's, in
// place of any work that waits.
func (w *outputWork) do(f func()) {
	w.mu.Lock()
	w.next = f
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()
	go w.run()
}

// run runs the work asked for, in turn, until none is left.
func (w *outputWork) run() {
	for {
		w.mu.Lock()
		f := w.next
		if f == nil {
			w.running = false
			w.mu.Unlock()
			return
		}
		w.next = nil
		w.mu.Unlock()
		f()
	}
}
