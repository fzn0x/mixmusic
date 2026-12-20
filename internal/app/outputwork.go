package app

import "sync"

// outputWork runs the engine's changes of the output device, one after
// another, beside the settings that ask for them (applyOutput): opening an
// output waits for its device, and an ASIO driver's for the driver to
// load and ask for its first buffers, up to asioCallWait a call for one
// that hangs, which a window saving its settings mustn't wait for (#928).
type outputWork struct {
	mu      sync.Mutex
	queue   []func()
	running bool
}

// do runs f after the work asked for before it, on a goroutine of the
// work's.
func (w *outputWork) do(f func()) {
	w.mu.Lock()
	w.queue = append(w.queue, f)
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
		if len(w.queue) == 0 {
			w.running = false
			w.mu.Unlock()
			return
		}
		f := w.queue[0]
		w.queue = w.queue[1:]
		w.mu.Unlock()
		f()
	}
}
