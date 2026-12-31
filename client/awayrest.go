package main

// While the window is away, minimized or hidden in the tray, MixMusic still
// holds the memory its pages took to draw, which Task Manager counts: on
// Windows, some 85 MB after a while of browsing in a large window, of which
// what plays on reads about 35 (#1882). Once the window has been away for
// restAfter, MixMusic hands the rest back (diag.Rest), and it comes back as
// the window draws again. On macOS and Linux, only Go's free memory goes.

import (
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/diag"
)

// restAfter is how long the window stays away before MixMusic rests: one
// minimized for a moment, to reach the desktop, shows again with all it
// kept.
const restAfter = 10 * time.Second

// awayRest waits restAfter from when the window went away, then has rest
// run, unless the window showed again since.
type awayRest struct {
	mu sync.Mutex
	// gen counts the times the window went away or showed: a wait whose
	// count is no longer the last does nothing.
	gen uint64
	// after runs fn once d passed, as time.AfterFunc does, and rest rests.
	after func(d time.Duration, fn func())
	rest  func()
}

// away starts the wait, again if it ran.
func (r *awayRest) away() {
	r.mu.Lock()
	r.gen++
	gen := r.gen
	r.mu.Unlock()
	r.after(restAfter, func() {
		r.mu.Lock()
		due := r.gen == gen
		r.mu.Unlock()
		if due {
			r.rest()
		}
	})
}

// shown ends the wait.
func (r *awayRest) shown() {
	r.mu.Lock()
	r.gen++
	r.mu.Unlock()
}

// awayWindow is what restWhenAway reads of a window: *mygo.Window, or a
// test's.
type awayWindow interface {
	OnMinimize(fn func()) (off func())
	OnHide(fn func()) (off func())
	OnRestore(fn func()) (off func())
	OnShow(fn func()) (off func())
	IsMinimized() bool
	IsVisible() bool
}

// awayAfter runs fn once d passed: tests replace it.
var awayAfter = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }

// restWhenAway has MixMusic rest once the window was minimized or hidden
// for restAfter, and is still, as one that starts hidden in the tray, at
// login, is from its start. The system of a phone, a tablet or a TV takes
// memory from apps it doesn't show itself.
func (s *shell) restWhenAway() (stop func()) {
	return restWhenAway(s.win, s.update, func() {
		// A device MixMusic plays to on its own, in exclusive mode or
		// through ASIO, takes the samples in periods as short as 10 ms:
		// its pages stay, for no page of the stream to come back late.
		trim := !s.set.PlaysExclusive()
		go diag.Rest(trim)
	})
}

// restWhenAway is shell.restWhenAway of a window w, whose state update
// reads on its thread, and which rest runs with.
func restWhenAway(w awayWindow, update func(func()), rest func()) (stop func()) {
	if onPhone {
		return func() {}
	}
	gone := func() bool { return w.IsMinimized() || !w.IsVisible() }
	r := &awayRest{
		after: func(d time.Duration, fn func()) { awayAfter(d, fn) },
		rest: func() {
			update(func() {
				if gone() {
					rest()
				}
			})
		},
	}
	offs := []func(){w.OnMinimize(r.away), w.OnHide(r.away), w.OnRestore(r.shown), w.OnShow(r.shown)}
	if gone() {
		r.away()
	}
	return func() {
		r.shown()
		for _, off := range offs {
			off()
		}
	}
}
