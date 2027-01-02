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
	<-w.m.held
	if err := wait(t, w.play(context.Background()), "a track as the window closes"); err != nil {
		t.Fatal(err)
	}
	wins := w.wins()
	if len(wins) != 2 || !first.isClosed() || wins[1].isClosed() {
		t.Fatalf("made %d windows, the first closed %v", len(wins), first.isClosed())
	}
	w.h.mu.Lock()
	ours := w.h.win == wins[1]
	w.h.mu.Unlock()
	if !ours {
		t.Error("the device lost its new window")
	}
}

// TestHereWindowIdleCloseKeepsAPlay: the close of the idle window skips a
// window whose page a track used since the rest; a track that took the
// page of the window as it closed opens another.
func TestHereWindowIdleCloseKeepsAPlay(t *testing.T) {
	w := newHereWins(t)
	wait(t, w.play(context.Background()), "the first track")
	rested := w.uses()
	wait(t, w.play(context.Background()), "a second track")
	w.h.closeIdle(rested)
	if wins := w.wins(); len(wins) != 1 || wins[0].isClosed() {
		t.Fatal("the idle close closed a window a track used since")
	}

	took := make(chan struct{})
	goOn := make(chan struct{})
	hereTook = func() { took <- struct{}{}; <-goOn }
	t.Cleanup(func() { hereTook = func() {} })
	done := w.play(context.Background())
	<-took
	hereTook = func() {}
	w.h.closeIdle(w.uses())
	close(goOn)
	if err := wait(t, done, "a track whose window closed idle"); err != nil {
		t.Fatal(err)
	}
	if wins := w.wins(); len(wins) != 2 || !wins[0].isClosed() || wins[1].isClosed() {
		t.Fatalf("a track whose window closed idle: %d windows", len(wins))
	}
}

// TestHereWindowClosedOnPurpose: a track that waits for the page as the
// sign-in or the settings close the window opens no other, nor does one
// that went away; a window made as they close it closes at once.
func TestHereWindowClosedOnPurpose(t *testing.T) {
	w := newHereWins(t)
	w.slow = true
	done := w.play(context.Background())
	for len(w.wins()) == 0 {
		time.Sleep(time.Millisecond)
	}
	w.h.close()
	w.release <- true
	if err := wait(t, done, "a track as the window closes"); err == nil {
		t.Error("a track whose window closed on purpose played")
	}
	if n := len(w.wins()); n != 1 {
		t.Errorf("a track whose window closed on purpose opened %d windows", n)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := wait(t, w.play(ctx), "a track that went away"); err == nil || len(w.wins()) != 1 {
		t.Errorf("a track that went away: %v, %d windows", err, len(w.wins()))
	}

	w.hold = true
	done = w.play(context.Background())
	for {
		w.h.mu.Lock()
		opening := w.h.opening != nil
		w.h.mu.Unlock()
		if opening {
			break
		}
		time.Sleep(time.Millisecond)
	}
	w.h.close()
	w.release <- true
	if err := wait(t, done, "a track as its window opens"); err == nil {
		t.Error("a track whose window closed as it opened played")
	}
	if wins := w.wins(); len(wins) != 2 || !wins[1].isClosed() {
		t.Error("a window made as it was closed stayed open")
	}
}

// TestHereWindowRestsOnceLoaded: a page that loads after its track went
// away rests all the same, and a page that doesn't load closes its window.
func TestHereWindowRestsOnceLoaded(t *testing.T) {
	w := newHereWins(t)
	w.slow = true
	ctx, cancel := context.WithCancel(context.Background())
	done := w.play(ctx)
	for len(w.wins()) == 0 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	wait(t, done, "a track that went away")
	w.release <- true
	deadline := time.Now().Add(5 * time.Second)
	for w.clock.due() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := w.clock.due(); got != hereLowAfter {
		t.Fatalf("a page loaded with no track waiting rests after %v, want %v", got, hereLowAfter)
	}

	w2 := newHereWins(t)
	w2.slow = true
	done = w2.play(context.Background())
	for len(w2.wins()) == 0 {
		time.Sleep(time.Millisecond)
	}
	w2.release <- false
	for deadline := time.Now().Add(5 * time.Second); !w2.wins()[0].isClosed() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if !w2.wins()[0].isClosed() {
		t.Fatal("the window of a page that didn't load stayed open")
	}
	w2.h.mu.Lock()
	gone := w2.h.win == nil
	w2.h.mu.Unlock()
	if !gone {
		t.Error("the device kept the window of a page that didn't load")
	}
	if err := wait(t, done, "a track whose page didn't load"); err == nil {
		t.Error("a track whose page didn't load played")
	}
}
