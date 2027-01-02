package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// restFake is a page that tells what it was asked to do as it rests. A
// suspended page runs no script, as a real one: it would hang.
type restFake struct {
	mu         sync.Mutex
	playing    bool
	evalErr    error
	suspendErr error
	// hang has Suspend suspend the page and never tell.
	hang     bool
	asleep   bool
	targets  []mygo.MemoryTarget
	left     int
	suspends int
	resumes  int
}

func (f *restFake) EvalContext(_ context.Context, code string) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.asleep {
		return nil, errors.New("a script ran in a suspended page")
	}
	if f.evalErr != nil {
		return nil, f.evalErr
	}
	switch code {
	case herePlaysCode:
		return f.playing, nil
	case hereLeaveCode:
		f.left++
		return nil, nil
	}
	return nil, errors.New("unknown code " + code)
}

func (f *restFake) SetMemoryTarget(t mygo.MemoryTarget) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.targets = append(f.targets, t)
}

func (f *restFake) Suspend(done func(error)) {
	f.mu.Lock()
	f.suspends++
	err, hang := f.suspendErr, f.hang
	f.asleep = hang || err == nil
	f.mu.Unlock()
	if !hang {
		done(err)
	}
}

func (f *restFake) Resume() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumes++
	f.asleep = false
}

// target is the last memory target set, MemoryNormal if none.
func (f *restFake) target() mygo.MemoryTarget {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.targets) == 0 {
		return mygo.MemoryNormal
	}
	return f.targets[len(f.targets)-1]
}

// restClock runs the rests due by hand.
type restClock struct {
	mu   sync.Mutex
	f    func()
	d    time.Duration
	live bool
}

func (c *restClock) after(d time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.f, c.d, c.live = f, d, true
	return func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		was := c.live
		c.live = false
		return was
	}
}

// fire runs the rest due, and tells after how long it was, or 0 if none.
func (c *restClock) fire(t *testing.T) time.Duration {
	t.Helper()
	c.mu.Lock()
	f, d, live := c.f, c.d, c.live
	c.live = false
	c.mu.Unlock()
	if !live {
		return 0
	}
	f()
	return d
}

// due tells after how long the next rest is due, or 0 if none.
func (c *restClock) due() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.live {
		return 0
	}
	return c.d
}

func newRest(t *testing.T) (*pageRest, *restClock) {
	t.Helper()
	was := hereRests
	hereRests = true
	t.Cleanup(func() { hereRests = was })
	c := &restClock{}
	return &pageRest{after: c.after}, c
}

// TestHerePageRestsWhilePlayingNothing: the page that plays nothing has its
// memory lowered a moment after the device's last use, then leaves the
// user's devices and sleeps; a track wakes it, and a command doesn't.
func TestHerePageRestsWhilePlayingNothing(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{}
	if !r.use(page, usePlay) {
		t.Fatal("a play found no page")
	}
	if got := c.fire(t); got != hereLowAfter {
		t.Fatalf("the first rest was due after %v, want %v", got, hereLowAfter)
	}
	if got := page.target(); got != mygo.MemoryLow {
		t.Fatalf("after the first rest, the memory target is %v, want low", got)
	}
	if got := c.fire(t); got != hereSleepAfter-hereLowAfter {
		t.Fatalf("the second rest was due after %v, want %v", got, hereSleepAfter-hereLowAfter)
	}
	if page.left != 1 || page.suspends != 1 {
		t.Fatalf("asleep, the player left the devices %d times and the page was suspended %d times, want 1 and 1", page.left, page.suspends)
	}
	// Asleep, its window closes later (#1952), unless a track comes.
	if got := c.due(); got != hereCloseAfter {
		t.Fatalf("a sleeping page's window closes after %v, want %v", got, hereCloseAfter)
	}
	if r.use(page, useCommand) {
		t.Error("a command found the sleeping page there to use")
	}
	if r.use(page, useStir) {
		t.Error("a stir found the sleeping page there to use")
	}
	if page.resumes != 0 {
		t.Fatalf("a command or a stir resumed the sleeping page %d times", page.resumes)
	}
	if !r.use(page, usePlay) {
		t.Fatal("a play found no page")
	}
	if page.resumes != 1 || page.target() != mygo.MemoryNormal {
		t.Fatalf("a play resumed the page %d times, memory target %v; want once, normal", page.resumes, page.target())
	}
	if got := c.due(); got != hereLowAfter {
		t.Fatalf("after a play, the next rest is due after %v, want %v", got, hereLowAfter)
	}
}

// TestHerePageStaysAwakeWhileItPlays: a page whose player plays, as when
// played on from Spotify's apps, which MixMusic doesn't follow, keeps its
// memory and stays awake, and one lowered gets its memory back.
func TestHerePageStaysAwakeWhileItPlays(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{playing: true}
	r.use(page, usePlay)
	for range 3 {
		if got := c.fire(t); got != hereLowAfter {
			t.Fatalf("a rest was due after %v, want %v", got, hereLowAfter)
		}
	}
	if len(page.targets) != 0 || page.suspends != 0 || page.left != 0 {
		t.Fatalf("a page that plays rested: targets %v, left %d, suspended %d", page.targets, page.left, page.suspends)
	}
	page.playing = false
	c.fire(t)
	if page.target() != mygo.MemoryLow {
		t.Fatal("a page that stopped playing kept its memory")
	}
	page.playing = true
	c.fire(t)
	if page.target() != mygo.MemoryNormal || page.suspends != 0 {
		t.Fatalf("a lowered page that plays again: target %v, suspended %d; want normal, 0", page.target(), page.suspends)
	}
	if got := c.due(); got != hereLowAfter {
		t.Fatalf("the next rest is due after %v, want %v", got, hereLowAfter)
	}
}

// TestHerePageUsedMeanwhile: a use puts the rest off, a rest due from
// before it is dropped, and a play or a stir gives a lowered page its
// memory back, where a command doesn't.
func TestHerePageUsedMeanwhile(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{}
	r.use(page, usePlay)
	stale := c.f
	r.use(page, useCommand)
	stale()
	if len(page.targets) != 0 {
		t.Fatalf("a rest due from before a use lowered the memory: %v", page.targets)
	}
	c.fire(t)
	if page.target() != mygo.MemoryLow {
		t.Fatal("the rest due after the last use didn't lower the memory")
	}
	if !r.use(page, useCommand) {
		t.Fatal("a command found no page with its memory lowered")
	}
	if page.target() != mygo.MemoryLow {
		t.Error("a command gave the page its memory back")
	}
	if got := c.due(); got != hereSleepAfter-hereLowAfter {
		t.Errorf("a command to a lowered page put its sleep off: due after %v", got)
	}
	r.use(page, useStir)
	if page.target() != mygo.MemoryNormal || page.resumes != 0 {
		t.Fatalf("a stir: target %v, resumed %d; want normal, 0", page.target(), page.resumes)
	}
}

// TestHerePageAskedAfterALateRest: a Spotify track paused keeps the page
// awake, the player asking it each second what it plays; where the rest
// came first, as the computer woke from sleep, the ask gives the page its
// memory back and puts its rest off. Asleep, the page has no player to ask.
func TestHerePageAskedAfterALateRest(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{}
	r.use(page, usePlay)
	c.fire(t)
	if page.target() != mygo.MemoryLow {
		t.Fatal("the late rest didn't lower the memory")
	}
	if !r.use(page, useAsk) {
		t.Fatal("an ask found no page with its memory lowered")
	}
	if page.target() != mygo.MemoryNormal {
		t.Error("an ask left the page's memory low")
	}
	if got := c.due(); got != hereLowAfter {
		t.Errorf("after an ask, the next rest is due after %v, want %v", got, hereLowAfter)
	}
	c.fire(t)
	c.fire(t)
	if !page.asleep {
		t.Fatal("the page didn't sleep")
	}
	if r.use(page, useAsk) || page.resumes != 0 {
		t.Errorf("an ask found the page asleep, resumed %d times", page.resumes)
	}
}

// TestHerePageThatCantSleep: a page the web view doesn't suspend keeps its
// memory low; where it can't suspend one at all, the player no longer
// leaves the user's devices for nothing.
func TestHerePageThatCantSleep(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{suspendErr: errors.New("the page plays sound")}
	r.use(page, usePlay)
	c.fire(t)
	c.fire(t)
	if page.suspends != 1 || page.target() != mygo.MemoryLow {
		t.Fatalf("suspended %d times, target %v; want 1, low", page.suspends, page.target())
	}
	if !r.use(page, useCommand) {
		t.Fatal("a command found no page that couldn't sleep")
	}
	r.use(page, usePlay)
	if page.resumes != 0 || page.target() != mygo.MemoryNormal {
		t.Fatalf("a play on a page that didn't sleep: resumed %d, target %v; want 0, normal", page.resumes, page.target())
	}

	page.suspendErr = errors.ErrUnsupported
	c.fire(t)
	c.fire(t)
	r.use(page, usePlay)
	c.fire(t)
	c.fire(t)
	if page.left != 2 || page.suspends != 2 {
		t.Fatalf("where pages aren't suspended, the player left %d times and the page was suspended %d times, want 2 and 2", page.left, page.suspends)
	}
}

// TestHerePageRefusedTwice: a page the web view refuses to suspend twice in
// a row no longer has its player leave the user's devices to sleep.
func TestHerePageRefusedTwice(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{suspendErr: errors.New("kept awake, as one playing sound")}
	for range 3 {
		r.use(page, usePlay)
		c.fire(t)
		c.fire(t)
	}
	if page.left != 2 || page.suspends != 2 || page.target() != mygo.MemoryLow {
		t.Fatalf("refused each time, the player left %d times, the page was suspended %d times, target %v; want 2, 2, low", page.left, page.suspends, page.target())
	}
}

// TestHerePageSleepsOnceMore: a page suspended once, refused once, is asked
// to sleep again: only refusals in a row count.
func TestHerePageSleepsOnceMore(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{suspendErr: errors.New("kept awake")}
	for _, err := range []error{errors.New("kept awake"), nil, errors.New("kept awake"), nil} {
		page.suspendErr = err
		r.use(page, usePlay)
		c.fire(t)
		c.fire(t)
	}
	if page.suspends != 4 {
		t.Fatalf("the page was asked to sleep %d times, want 4", page.suspends)
	}
}

// TestHerePageThatDoesntTell: a page that doesn't tell whether it plays is
// asked again a few times, and rests once it tells; one that never does
// rests no further until the device's next use.
func TestHerePageThatDoesntTell(t *testing.T) {
	r, c := newRest(t)
	page := &restFake{evalErr: errors.New("slow")}
	r.use(page, usePlay)
	c.fire(t)
	if len(page.targets) != 0 || c.due() != hereLowAfter {
		t.Fatalf("a page that didn't tell once: targets %v, next rest after %v; want none, %v", page.targets, c.due(), hereLowAfter)
	}
	page.evalErr = nil
	c.fire(t)
	if page.target() != mygo.MemoryLow {
		t.Fatal("a page that told the second time didn't rest")
	}

	page.evalErr = errors.New("no mm")
	r.use(page, usePlay)
	for range hereAskTries {
		c.fire(t)
	}
	if page.target() != mygo.MemoryNormal || c.due() != 0 {
		t.Fatalf("a page that never told: target %v, next rest after %v; want normal, none", page.target(), c.due())
	}
}

// TestHerePageThatDoesntSayItSlept: a page suspended without telling is
// taken as asleep: a command doesn't reach it, and a play resumes it.
func TestHerePageThatDoesntSayItSlept(t *testing.T) {
	r, c := newRest(t)
	was := hereRestAsk
	hereRestAsk = 10 * time.Millisecond
	t.Cleanup(func() { hereRestAsk = was })
	page := &restFake{hang: true}
	r.use(page, usePlay)
	c.fire(t)
	c.fire(t)
	if r.use(page, useCommand) {
		t.Fatal("a command found the page that may sleep there to use")
	}
	if !r.use(page, usePlay) || page.resumes != 1 {
		t.Fatalf("a play resumed the page %d times, want 1", page.resumes)
	}
	if _, err := page.EvalContext(context.Background(), herePlaysCode); err != nil {
		t.Fatalf("the page resumed for a play runs no script: %v", err)
	}
}

// TestHerePageOfAClosedWindow: a window that closed drops the rest due, and
// the next window's page starts awake.
func TestHerePageOfAClosedWindow(t *testing.T) {
	r, c := newRest(t)
	old := &restFake{}
	r.use(old, usePlay)
	c.fire(t)
	c.fire(t)
	r.forget()
	if c.due() != 0 {
		t.Fatal("a rest is due after the window closed")
	}
	page := &restFake{}
	if !r.use(page, useCommand) {
		t.Fatal("a command found no page in a new window")
	}
	r.use(page, usePlay)
	if page.resumes != 0 || len(page.targets) != 0 {
		t.Fatalf("the new window's page was woken: resumed %d, targets %v", page.resumes, page.targets)
	}
	stale := c.f
	r.forget()
	stale()
	if len(page.targets) != 0 {
		t.Fatalf("a rest due before the window closed lowered the memory: %v", page.targets)
	}
}

// TestHerePageRestsOnlyOnWindows: elsewhere the page doesn't rest.
func TestHerePageRestsOnlyOnWindows(t *testing.T) {
	r, c := newRest(t)
	hereRests = false
	page := &restFake{}
	if !r.use(page, usePlay) || !r.use(page, useCommand) {
		t.Fatal("no page to use")
	}
	if c.due() != 0 {
		t.Fatal("a rest is due where pages don't rest")
	}
}

// TestHerePageWindowCloses closes the window of a page asleep for
// hereCloseAfter, with all its WebView2 (#1952); a play meanwhile keeps it,
// and a page that never fell asleep isn't closed.
func TestHerePageWindowCloses(t *testing.T) {
	r, c := newRest(t)
	closed := make(chan struct{}, 4)
	r.closes(func(uint64) { closed <- struct{}{} })
	page := &restFake{}
	r.use(page, usePlay)
	c.fire(t) // its memory lowered
	c.fire(t) // asleep
	if got := c.fire(t); got != hereCloseAfter {
		t.Fatalf("the close was due after %v, want %v", got, hereCloseAfter)
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the window of the page asleep didn't close")
	}
	if got := c.due(); got != 0 {
		t.Errorf("a rest is due after %v once the window closed", got)
	}

	// A play before the close keeps the window, and rests its page anew:
	// the close due from before it is dropped.
	r2, c2 := newRest(t)
	r2.closes(func(uint64) { closed <- struct{}{} })
	page2 := &restFake{}
	r2.use(page2, usePlay)
	c2.fire(t)
	c2.fire(t)
	stale := c2.f
	r2.use(page2, usePlay)
	stale()
	if page2.target() != mygo.MemoryNormal {
		t.Error("the close due from before a play rested the page")
	}
	if got := c2.due(); got != hereLowAfter {
		t.Fatalf("after a play, the next rest is due after %v, want %v", got, hereLowAfter)
	}
	// A play as the close runs keeps the window too: the close finds the
	// page used since (spotifyHere.closeIdle).
	r4, c4 := newRest(t)
	page4 := &restFake{}
	r4.closes(func(uses uint64) {
		r4.use(page4, usePlay)
		if r4.unused(uses) {
			closed <- struct{}{}
		}
	})
	r4.use(page4, usePlay)
	c4.fire(t)
	c4.fire(t)
	c4.fire(t)
	// A page that can't sleep stays, its window too.
	r3, c3 := newRest(t)
	r3.closes(func(uint64) { closed <- struct{}{} })
	page3 := &restFake{suspendErr: errors.ErrUnsupported}
	r3.use(page3, usePlay)
	c3.fire(t)
	c3.fire(t)
	if got := c3.due(); got != 0 {
		t.Errorf("a page that can't sleep has a rest due after %v", got)
	}
	select {
	case <-closed:
		t.Error("a window closed that it shouldn't")
	case <-time.After(100 * time.Millisecond):
	}
}
