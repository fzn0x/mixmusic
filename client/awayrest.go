package main

// While the window is away, minimized or hidden in the tray, MixMusic still
// holds the memory its pages took to draw, which Task Manager counts: some
// 85 MB after a while of browsing in a large window, of which what plays on
// reads about 35 (#1882). Once the window has been away for restAfter,
// MixMusic hands the rest back (diag.Rest), and it comes back as the window
// draws again.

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
	// after runs fn once d passed, as time.AfterFunc does, and rest rests:
	// tests replace them.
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

// restWhenAway has MixMusic rest once the window was minimized or hidden
// for restAfter, and is still. A phone's system takes memory from apps it
// doesn't show itself.
func (s *shell) restWhenAway() (stop func()) {
	if onPhone {
		return func() {}
	}
	r := &awayRest{
		after: func(d time.Duration, fn func()) { time.AfterFunc(d, fn) },
		rest: func() {
			s.update(func() {
				if s.win.IsMinimized() || !s.win.IsVisible() {
					go diag.Rest()
				}
			})
		},
	}
	offs := []func(){s.win.OnMinimize(r.away), s.win.OnHide(r.away), s.win.OnRestore(r.shown), s.win.OnShow(r.shown)}
	return func() {
		r.shown()
		for _, off := range offs {
			off()
		}
	}
}
