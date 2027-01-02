package app

// The page of MixMusic's own Spotify device rests after its last Spotify
// track (#930). Its window, a whole WebView2 on Windows, stays open from
// the first Spotify track, rather than paying its start again at each
// Spotify track; resting, it costs little while other music plays. A
// Spotify track paused keeps it awake: the player asks the device what it
// plays all the while, and an ask gives a lowered page its memory back, as
// when the computer slept and its rest came before the ask.
//
// A moment after the device's last use, the page that plays nothing has
// its memory lowered. Minutes later, still playing nothing, its player
// leaves the user's Spotify devices and the page is suspended, as a browser
// puts a tab to sleep: a suspended page couldn't answer Spotify. The next
// Spotify track wakes it, and its player connects again as it plays. A
// suspended page leaves WebView2's other processes running, its decryption
// module's among them, up to 70 MB: half an hour after the last use, the
// window closes, and the next Spotify track opens it again, which takes a
// few seconds more (#1952).

import (
	"context"
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// hereRests tells whether the page of MixMusic's own Spotify device rests
// while it plays nothing: WebView2 lowers a page's memory and suspends it.
// WebKit can do neither for a page; on macOS the page keeps running, as
// Spotify's player there needs it to (herePage).
var hereRests = runtime.GOOS == "windows"

var (
	// hereLowAfter is how long after the device's last use its page,
	// playing nothing, has its memory lowered: a moment, past the gap
	// between two tracks.
	hereLowAfter = 10 * time.Second
	// hereSleepAfter is how long after the device's last use its page,
	// still playing nothing, leaves the user's Spotify devices and is
	// suspended.
	hereSleepAfter = 5 * time.Minute
	// hereCloseAfter is how long after its page fell asleep the window
	// closes, with all of its WebView2.
	hereCloseAfter = 25 * time.Minute
	// hereRestAsk is how long the page may take to tell whether it plays,
	// to leave the user's devices, or to be suspended, as it rests.
	hereRestAsk = 5 * time.Second
)

const (
	// hereAskTries is how many times in a row the page may not tell
	// whether it plays before it rests no further until the device's next
	// use.
	hereAskTries = 3
	// hereRefusals is how many times in a row the web view may refuse to
	// suspend the page before its player no longer leaves the user's
	// devices to sleep: it would leave them for nothing.
	hereRefusals = 2
)

const (
	// herePlaysCode tells whether Spotify's player in the page plays.
	herePlaysCode = "return (await mm.state())?.playing ?? false"
	// hereLeaveCode disconnects Spotify's player: MixMusic leaves the
	// user's devices until the next track connects it again.
	hereLeaveCode = "mm.close()"
)

// restingPage is what pageRest needs of the page: *mygo.Page's.
type restingPage interface {
	EvalContext(ctx context.Context, code string) (any, error)
	SetMemoryTarget(target mygo.MemoryTarget)
	Suspend(done func(err error))
	Resume()
}

// restState is how the page rests.
type restState int

const (
	pageAwake restState = iota
	// pageLow has its memory lowered.
	pageLow
	// pageAsleep is suspended, its player out of the user's devices.
	pageAsleep
)

// hereUse is how the device uses its page, and what of its rest it ends.
type hereUse int

const (
	// usePlay plays a track: it wakes the page from any rest.
	usePlay hereUse = iota
	// useCommand commands the player: a page that rests plays nothing, and
	// goes on resting, and one asleep has no player to command.
	useCommand
	// useAsk asks the player what it plays, as the player does each second
	// while a Spotify track of the device is its own, paused too: it wakes
	// from a lowered memory, where the rest came first, as the computer
	// woke from sleep. Asleep, the page has no player to ask.
	useAsk
	// useStir is the page telling that what its player plays changed, as
	// when it is played on from Spotify's apps: it wakes from a lowered
	// memory. Asleep, it doesn't tell.
	useStir
)

// pageRest has the page of the device rest while the device plays nothing,
// and wakes it before it is needed again.
type pageRest struct {
	// step is held across what rests the page and what wakes it, so that
	// neither runs halfway through the other. The main thread never takes
	// it: Suspend tells there that it's done.
	step sync.Mutex
	// state is how restPage rests; any other page is awake.
	state    restState
	restPage restingPage
	// cantSleep is set once the web view told it can't suspend a page, or
	// refused to hereRefusals times in a row, counted by refused: its
	// player no longer leaves the user's devices for nothing.
	cantSleep bool
	refused   int
	// unsure counts the times in a row the page didn't tell whether it
	// plays, since the device's last use.
	unsure int

	mu sync.Mutex
	// page is the page the device last used, nil once its window closed,
	// and uses counts its uses: a rest due from before one is dropped.
	page restingPage
	uses uint64
	// close closes the window of the page once it slept hereCloseAfter,
	// unless the device used it since uses (unused), where it's set
	// (spotifyHere's).
	close func(uses uint64)
	// stop stops the rest due next.
	stop func() bool
	// after runs f after d, and returns what stops it: time.AfterFunc,
	// unless tests replace it.
	after func(d time.Duration, f func()) (stop func() bool)
}

// use tells that the device uses page as use does, and first wakes the
// page from what rest use ends. It tells whether the page is there to use:
// not asleep, for a command.
func (r *pageRest) use(page restingPage, use hereUse) bool {
	if !hereRests {
		return true
	}
	r.step.Lock()
	defer r.step.Unlock()
	if r.restPage != page {
		r.restPage, r.state = page, pageAwake
	}
	switch {
	case use == useCommand && r.state != pageAwake, (use == useStir || use == useAsk) && r.state == pageAsleep:
		return r.state != pageAsleep
	}
	r.mu.Lock()
	r.page = page
	r.uses++
	r.due(r.uses, hereLowAfter)
	r.mu.Unlock()
	r.unsure = 0
	switch r.state {
	case pageAsleep:
		page.Resume()
		page.SetMemoryTarget(mygo.MemoryNormal)
	case pageLow:
		page.SetMemoryTarget(mygo.MemoryNormal)
	}
	r.state = pageAwake
	return true
}

// due has the page rest one step further after d, unless the device uses
// it again meanwhile. r.mu is held.
func (r *pageRest) due(uses uint64, d time.Duration) {
	if r.stop != nil {
		r.stop()
	}
	after := r.after
	if after == nil {
		after = func(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop }
	}
	r.stop = after(d, func() { r.rest(uses) })
}

// again has the page rest one step further after d, unless the device used
// it since uses.
func (r *pageRest) again(uses uint64, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.uses == uses && r.page != nil {
		r.due(uses, d)
	}
}

// rest has the page rest one step further, unless the device used it since
// uses, or its window closed: a page that plays nothing has its memory
// lowered, and later sleeps. One that plays, as when played on from
// Spotify's apps, stays awake.
func (r *pageRest) rest(uses uint64) {
	r.step.Lock()
	defer r.step.Unlock()
	r.mu.Lock()
	page := r.page
	if r.uses != uses {
		page = nil
	}
	closeWin := r.close
	r.mu.Unlock()
	if page == nil || page != r.restPage {
		return
	}
	if r.state == pageAsleep {
		// Asleep all the while: the window goes, off this step, as a play
		// meanwhile takes it (use).
		if closeWin != nil {
			go closeWin(uses)
		}
		return
	}
	plays, err := r.plays(page)
	if err != nil {
		log.Printf("mixmusic: Spotify's player didn't tell whether it plays: %v", err)
		// It is asked again a few times, and then after the device's next
		// use.
		if r.unsure++; r.unsure < hereAskTries {
			r.again(uses, hereLowAfter)
		}
		return
	}
	r.unsure = 0
	if plays {
		if r.state == pageLow {
			page.SetMemoryTarget(mygo.MemoryNormal)
			r.state = pageAwake
		}
		r.again(uses, hereLowAfter)
		return
	}
	if r.state == pageAwake {
		page.SetMemoryTarget(mygo.MemoryLow)
		r.state = pageLow
		r.again(uses, hereSleepAfter-hereLowAfter)
		return
	}
	if r.cantSleep {
		return
	}
	if r.sleep(page) {
		r.again(uses, hereCloseAfter)
	}
}

// plays tells whether Spotify's player in page plays.
func (r *pageRest) plays(page restingPage) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), hereRestAsk)
	defer cancel()
	return eval[bool](ctx, page, herePlaysCode)
}

// sleep has the player of page leave the user's devices, and suspends the
// page, and tells whether it's asleep. Where it isn't suspended, its memory
// stays low, and the next track connects its player again. r.step is held.
func (r *pageRest) sleep(page restingPage) bool {
	ctx, cancel := context.WithTimeout(context.Background(), hereRestAsk)
	defer cancel()
	if _, err := page.EvalContext(ctx, hereLeaveCode); err != nil {
		log.Printf("mixmusic: Spotify's player didn't leave your devices to sleep: %v", err)
		return false
	}
	done := make(chan error, 1)
	page.Suspend(func(err error) { done <- err })
	select {
	case err := <-done:
		if err != nil {
			r.refused++
			r.cantSleep = r.cantSleep || errors.Is(err, errors.ErrUnsupported) || r.refused >= hereRefusals
			log.Printf("mixmusic: Spotify's player stays awake: %v", err)
			return false
		}
	case <-ctx.Done():
		// It may yet be suspended: the next track resumes it, which does
		// nothing to a page that runs.
		log.Printf("mixmusic: Spotify's player didn't tell whether it sleeps")
	}
	r.refused = 0
	r.state = pageAsleep
	return true
}

// closes has the window of the page close with f once it slept
// hereCloseAfter.
func (r *pageRest) closes(f func(uses uint64)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.close = f
}

// unused tells whether the device used the page, still there, no more
// since uses.
func (r *pageRest) unused(uses uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.uses == uses && r.page != nil
}

// forget forgets the page, as its window closed: a rest due is dropped, and
// the next window's page starts awake.
func (r *pageRest) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.page = nil
	r.uses++
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
}
