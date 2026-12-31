package main

import (
	"testing"
	"time"
)

// TestAwayRestWaits: the window rests once it was away for restAfter, and
// not when it showed again in the meantime, nor twice for one wait.
func TestAwayRestWaits(t *testing.T) {
	var waits []func()
	rests := 0
	r := &awayRest{
		after: func(d time.Duration, fn func()) {
			if d != restAfter {
				t.Errorf("waited %v, not %v", d, restAfter)
			}
			waits = append(waits, fn)
		},
		rest: func() { rests++ },
	}

	r.away()
	waits[0]()
	if rests != 1 {
		t.Fatalf("away for restAfter: rested %d times, want 1", rests)
	}

	// Shown again before the wait ended.
	r.away()
	r.shown()
	waits[1]()
	if rests != 1 {
		t.Fatalf("shown again within the wait: rested %d times, want still 1", rests)
	}

	// Away twice, as minimized and hidden both: only the last wait rests.
	r.away()
	r.away()
	waits[2]()
	if rests != 1 {
		t.Fatalf("the first of two waits rested")
	}
	waits[3]()
	if rests != 2 {
		t.Fatalf("the last of two waits: rested %d times, want 2", rests)
	}
}

// awayTestWindow is a window a test minimizes, hides, restores and shows.
type awayTestWindow struct {
	minimized, hidden             bool
	minimize, hide, restore, show []func()
}

func (w *awayTestWindow) on(list *[]func(), fn func()) func() {
	*list = append(*list, fn)
	return func() { *list = nil }
}
func (w *awayTestWindow) OnMinimize(fn func()) func() { return w.on(&w.minimize, fn) }
func (w *awayTestWindow) OnHide(fn func()) func()     { return w.on(&w.hide, fn) }
func (w *awayTestWindow) OnRestore(fn func()) func()  { return w.on(&w.restore, fn) }
func (w *awayTestWindow) OnShow(fn func()) func()     { return w.on(&w.show, fn) }
func (w *awayTestWindow) IsMinimized() bool           { return w.minimized }
func (w *awayTestWindow) IsVisible() bool             { return !w.hidden }

func (w *awayTestWindow) fire(list []func()) {
	for _, fn := range list {
		fn()
	}
}

// TestRestWhenAway: a window rests once minimized or hidden for restAfter,
// and one that starts hidden in the tray too, but not one restored or
// shown within the wait, nor after its stop, nor a phone's.
func TestRestWhenAway(t *testing.T) {
	var waits []func()
	defer func(f func(time.Duration, func())) { awayAfter = f }(awayAfter)
	awayAfter = func(_ time.Duration, fn func()) { waits = append(waits, fn) }
	run := func() {
		for len(waits) > 0 {
			fn := waits[0]
			waits = waits[1:]
			fn()
		}
	}
	// ended counts the waits that ended, each of which looks at the
	// window before it rests.
	var ended int
	open := func(w *awayTestWindow) (rests *int, stop func()) {
		rests, ended = new(int), 0
		stop = restWhenAway(w, func(fn func()) { ended++; fn() }, func() { *rests++ })
		return rests, stop
	}

	for _, c := range []struct {
		name        string
		start       awayTestWindow
		steps       func(w *awayTestWindow)
		want, ended int
	}{
		{"minimized", awayTestWindow{}, func(w *awayTestWindow) { w.minimized = true; w.fire(w.minimize) }, 1, 1},
		{"hidden in the tray", awayTestWindow{}, func(w *awayTestWindow) { w.hidden = true; w.fire(w.hide) }, 1, 1},
		{"started hidden", awayTestWindow{hidden: true}, func(*awayTestWindow) {}, 1, 1},
		{"shown", awayTestWindow{}, func(*awayTestWindow) {}, 0, 0},
		{"restored within the wait", awayTestWindow{}, func(w *awayTestWindow) {
			w.minimized = true
			w.fire(w.minimize)
			w.minimized = false
			w.fire(w.restore)
		}, 0, 0},
		{"shown again with no event", awayTestWindow{}, func(w *awayTestWindow) {
			w.minimized = true
			w.fire(w.minimize)
			w.minimized = false
		}, 0, 1},
		{"shown within the wait", awayTestWindow{}, func(w *awayTestWindow) {
			w.hidden = true
			w.fire(w.hide)
			w.hidden = false
			w.fire(w.show)
		}, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := c.start
			rests, stop := open(&w)
			defer stop()
			c.steps(&w)
			run()
			if *rests != c.want || ended != c.ended {
				t.Errorf("rested %d times of %d waits ended, want %d of %d", *rests, ended, c.want, c.ended)
			}
		})
	}

	t.Run("stopped", func(t *testing.T) {
		w := awayTestWindow{}
		rests, stop := open(&w)
		w.minimized = true
		w.fire(w.minimize)
		stop()
		run()
		if *rests != 0 {
			t.Errorf("rested %d times after its stop", *rests)
		}
	})

	t.Run("phone", func(t *testing.T) {
		defer func(was bool) { onPhone = was }(onPhone)
		onPhone = true
		w := awayTestWindow{hidden: true}
		rests, stop := open(&w)
		defer stop()
		run()
		if *rests != 0 || len(w.hide) > 0 {
			t.Errorf("a phone's window rested %d times, or follows its hiding", *rests)
		}
	})
}
