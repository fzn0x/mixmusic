package app

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// hereMain is the main thread of the fake windows: it runs what they post,
// one at a time, as mygo's does, and a window waits for it.
type hereMain struct {
	tasks chan hereTask
	// gate has the first close posted wait for the next task, and run
	// first: a window closing as another opens.
	gate atomic.Bool
	// held tells that the gated close waits.
	held chan struct{}
}

type hereTask struct {
	what string
	f    func()
	done chan struct{}
}

func newHereMain(t *testing.T) *hereMain {
	m := &hereMain{tasks: make(chan hereTask), held: make(chan struct{}, 1)}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		run := func(task hereTask) { task.f(); close(task.done) }
		for {
			select {
			case task := <-m.tasks:
				if task.what == "close" && m.gate.CompareAndSwap(true, false) {
					m.held <- struct{}{}
					select {
					case next := <-m.tasks:
						run(task)
						run(next)
					case <-stop:
						return
					}
					continue
				}
				run(task)
			case <-stop:
				return
			}
		}
	}()
	return m
}

// post runs f on the main thread, and waits for it.
func (m *hereMain) post(what string, f func()) {
	done := make(chan struct{})
	m.tasks <- hereTask{what, f, done}
	<-done
}

// hereWin is a window of the fake main thread.
type hereWin struct {
	m        *hereMain
	mu       sync.Mutex
	onClosed []func()
	closed   bool
}

func (w *hereWin) Page() *mygo.Page { return nil }

func (w *hereWin) OnClosed(fn func()) func() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onClosed = append(w.onClosed, fn)
	return func() {}
}

func (w *hereWin) Close() {
	w.m.post("close", func() {
		w.mu.Lock()
		fns, was := w.onClosed, w.closed
		w.closed = true
		w.mu.Unlock()
		if !was {
			for _, f := range fns {
				f()
			}
		}
	})
}

func (w *hereWin) isClosed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

// hereWins is the device of fake windows, and the windows it made, the
// last last. Its pages load as release tells, at once by default.
type hereWins struct {
	h     *spotifyHere
	m     *hereMain
	clock *restClock
	mu    sync.Mutex
	made  []*hereWin
	// hold has the window made next wait for release to be made, and
	// slow has its page wait for release to load.
	hold, slow bool
	release    chan bool
}

func newHereWins(t *testing.T) *hereWins {
	t.Helper()
	was, wasAvailable := hereRests, webViewAvailable
	hereRests, webViewAvailable = true, func() bool { return true }
	t.Cleanup(func() { hereRests, webViewAvailable = was, wasAvailable })
	m := newHereMain(t)
	w := &hereWins{m: m, clock: &restClock{}, release: make(chan bool, 1)}
	h := &spotifyHere{}
	h.rest.after = w.clock.after
	h.newWin = func() hereWindow {
		w.mu.Lock()
		hold := w.hold
		w.hold = false
		w.mu.Unlock()
		if hold {
			<-w.release
		}
		win := &hereWin{m: m}
		m.post("create", func() {})
		w.mu.Lock()
		w.made = append(w.made, win)
		w.mu.Unlock()
		return win
	}
	h.loads = func(hereWindow) bool {
		w.mu.Lock()
		slow := w.slow
		w.slow = false
		w.mu.Unlock()
		if slow {
			return <-w.release
		}
		return true
	}
	w.h = h
	return w
}

// wins returns the windows made.
func (w *hereWins) wins() []*hereWin {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]*hereWin(nil), w.made...)
}

// play takes the device's page, as a Spotify track does, in its own
// goroutine: what it returns comes on the channel.
func (w *hereWins) play(ctx context.Context) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := w.h.page(ctx)
		done <- err
	}()
	return done
}

// wait waits for what play returns.
func wait(t *testing.T, done <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatalf("%s hangs", what)
		return nil
	}
}

// uses is how many uses the device's page had.
func (w *hereWins) uses() uint64 {
	w.h.rest.mu.Lock()
	defer w.h.rest.mu.Unlock()
	return w.h.rest.uses
}

// holds tells whether the device's window is win.
func (w *hereWins) holds(win *hereWin) bool { return w.h.holds(win) }

// recv waits for ch, and fails the test after 5 s.
func recv[T any](t *testing.T, what string, ch <-chan T) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("waited 5 s for %s", what)
	}
}

// first waits for the device's first window, held as its own.
func (w *hereWins) first(t *testing.T) *hereWin {
	t.Helper()
	until(t, "the window", func() bool { wins := w.wins(); return len(wins) > 0 && w.holds(wins[0]) })
	return w.wins()[0]
}

// TestHereWindowOpensAsOneCloses: a Spotify track that opens the window as
// the idle one closes waits for neither, though the main thread takes the
// device's lock as a window closes (#1952). Made under it, the new window
// would wait for the main thread, and the main thread for the lock: every
// window of MixMusic would hang.
func TestHereWindowOpensAsOneCloses(t *testing.T) {
	w := newHereWins(t)
	if err := wait(t, w.play(context.Background()), "the first track"); err != nil {
		t.Fatal(err)
	}
	first := w.wins()[0]
	w.m.gate.Store(true)
	go w.h.closeIdle(w.uses())
	recv(t, "the close on the main thread", w.m.held)
	if err := wait(t, w.play(context.Background()), "a track as the window closes"); err != nil {
		t.Fatal(err)
	}
	wins := w.wins()
	if len(wins) != 2 || !first.isClosed() || wins[1].isClosed() || !w.holds(wins[1]) {
		t.Fatalf("made %d windows, the first closed %v", len(wins), first.isClosed())
	}
}

// TestHereWindowIdleCloseKeepsAPlay: the close of the idle window skips a
// window whose page a track used since the rest; a track that took the
// window, or was about to use its page, as it closed opens another.
func TestHereWindowIdleCloseKeepsAPlay(t *testing.T) {
	w := newHereWins(t)
	wait(t, w.play(context.Background()), "the first track")
	rested := w.uses()
	wait(t, w.play(context.Background()), "a second track")
	w.h.closeIdle(rested)
	if wins := w.wins(); len(wins) != 1 || wins[0].isClosed() {
		t.Fatal("the idle close closed a window a track used since")
	}

	for _, hook := range []*func(){&hereTook, &hereUses} {
		w := newHereWins(t)
		wait(t, w.play(context.Background()), "the first track")
		at := make(chan struct{})
		goOn := make(chan struct{})
		*hook = func() { at <- struct{}{}; <-goOn }
		t.Cleanup(func() { hereTook, hereUses = func() {}, func() {} })
		done := w.play(context.Background())
		recv(t, "the track to take the window", at)
		*hook = func() {}
		w.h.closeIdle(w.uses())
		close(goOn)
		if err := wait(t, done, "a track whose window closed idle"); err != nil {
			t.Fatal(err)
		}
		if wins := w.wins(); len(wins) != 2 || !wins[0].isClosed() || wins[1].isClosed() || !w.holds(wins[1]) {
			t.Fatalf("a track whose window closed idle: %d windows", len(wins))
		}
	}

	// Closed idle, then on purpose, as the track took the window: it opens
	// none.
	w = newHereWins(t)
	wait(t, w.play(context.Background()), "the first track")
	at := make(chan struct{})
	goOn := make(chan struct{})
	hereTook = func() { at <- struct{}{}; <-goOn }
	done := w.play(context.Background())
	recv(t, "the track to take the window", at)
	hereTook = func() {}
	w.h.closeIdle(w.uses())
	w.h.close()
	close(goOn)
	if err := wait(t, done, "a track whose window closed idle, then on purpose"); err == nil || len(w.wins()) != 1 {
		t.Errorf("a track whose window closed idle, then on purpose: %v, %d windows", err, len(w.wins()))
	}
}

// TestHereWindowClosedOnPurpose: a track that waits for the page as the
// sign-in or the settings close the window opens no other, nor does one
// that went away, nor one that waited for a window opening; a window made
// as they close it closes at once.
func TestHereWindowClosedOnPurpose(t *testing.T) {
	w := newHereWins(t)
	w.slow = true
	done := w.play(context.Background())
	w.first(t)
	w.h.close()
	w.release <- true
	if err := wait(t, done, "a track as the window closes"); err == nil {
		t.Error("a track whose window closed on purpose played")
	}
	if n := len(w.wins()); n != 1 {
		t.Errorf("a track whose window closed on purpose opened %d windows", n)
	}

	w = newHereWins(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := wait(t, w.play(ctx), "a track that went away"); err == nil || len(w.wins()) != 0 {
		t.Errorf("a track that went away: %v, %d windows", err, len(w.wins()))
	}

	// One track opens the window, and another waits for it, as the
	// player closes.
	w = newHereWins(t)
	w.hold = true
	first := w.play(context.Background())
	until(t, "the window to open", func() bool {
		w.h.mu.Lock()
		defer w.h.mu.Unlock()
		return w.h.opening != nil
	})
	second := w.play(context.Background())
	time.Sleep(10 * time.Millisecond)
	w.h.close()
	w.release <- true
	if wait(t, first, "a track as its window opens") == nil || wait(t, second, "a track that waited for it") == nil {
		t.Error("a track from before the player closed played")
	}
	if wins := w.wins(); len(wins) != 1 || !wins[0].isClosed() {
		t.Errorf("tracks from before the player closed: %d windows", len(wins))
	}
	// A track after it opens one.
	if err := wait(t, w.play(context.Background()), "a track after"); err != nil || len(w.wins()) != 2 {
		t.Errorf("a track after the player closed: %v, %d windows", err, len(w.wins()))
	}
}

// TestHereWindowRestsOnceLoaded: a page that loads after its track went
// away rests all the same, and a page that doesn't load closes its window.
func TestHereWindowRestsOnceLoaded(t *testing.T) {
	w := newHereWins(t)
	w.slow = true
	ctx, cancel := context.WithCancel(context.Background())
	done := w.play(ctx)
	w.first(t)
	cancel()
	wait(t, done, "a track that went away")
	w.release <- true
	until(t, "the rest of the page loaded", func() bool { return w.clock.due() != 0 })
	if got := w.clock.due(); got != hereLowAfter {
		t.Fatalf("a page loaded with no track waiting rests after %v, want %v", got, hereLowAfter)
	}

	// The close of the window waits on the main thread: the track learns
	// that it's gone before it closes.
	w = newHereWins(t)
	w.slow = true
	done = w.play(context.Background())
	win := w.first(t)
	w.m.gate.Store(true)
	w.release <- false
	recv(t, "the close on the main thread", w.m.held)
	if err := wait(t, done, "a track whose page didn't load"); err == nil {
		t.Error("a track whose page didn't load played")
	}
	if w.holds(win) {
		t.Error("the device kept the window of a page that didn't load")
	}
	w.m.post("next", func() {})
	until(t, "the window of a page that didn't load to close", win.isClosed)
}
