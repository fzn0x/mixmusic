package player

// Waiting for the network: a track that can't play for want of it keeps
// its place, and plays on from there once the network answers, rather
// than failing, so that the queue doesn't skip on while the network is
// gone. Where the app tells which tracks play without the network, as
// those downloaded, the queue skips to the next of them instead, at once,
// and waits only once none is left.

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/locales"
)

// network returns the app's Network, if its services have it.
func (p *Player) network() (Network, bool) {
	n, ok := p.svc.(Network)
	return n, ok
}

// offline has the current track wait for the network at at when err, why
// it couldn't play, is ErrOffline, and tells whether it does. It plays
// once the network answers when willPlay.
func (p *Player) offline(err error, at time.Duration, willPlay bool) bool {
	if _, ok := p.network(); !ok || !errors.Is(err, ErrOffline) {
		return false
	}
	p.wait(at, willPlay)
	return true
}

// radioOffline reports whether err, why the radio couldn't be found, is
// that the network is gone, as the app tells it.
func (p *Player) radioOffline(err error) bool {
	_, ok := p.network()
	return ok && errors.Is(err, ErrOffline)
}

// checkOnline asks whether the network answers, beside the player's
// goroutine, and runs offline or online on it with the answer, unless
// another track loaded meanwhile. Without a Network, it runs online.
func (p *Player) checkOnline(offline, online func()) {
	n, ok := p.network()
	if !ok {
		online()
		return
	}
	token := p.loadToken
	await(p, func(ctx context.Context) (bool, error) { return n.Online(ctx), nil }, func(up bool, _ error) {
		if token != p.loadToken {
			return
		}
		if up {
			online()
		} else {
			offline()
		}
	})
}

// wait has the current track wait for the network at at, and play from
// there once it answers when willPlay. The engine lets go of it
// meanwhile, and a Spotify device the player left for it pauses: what the
// device tells of its own track would move this one, or end it.
func (p *Player) wait(at time.Duration, willPlay bool) {
	p.clearLoop() // it loads anew then, as another track does
	p.loaded = false
	p.stream.Unload()
	p.connect.stop(true)
	p.s.Position = at
	p.s.Playing, p.s.Loading, p.s.Buffering = false, false, false
	p.waitFor(willPlay, false, func(play bool) { p.playAt(p.s.Index, p.s.Position, play) })
}

// waitRadio has the radio wait for the network at the end of the queue,
// where the queue stopped once its last track ended, and then play.
func (p *Player) waitRadio() {
	p.stopAtEnd(true)
	p.waitFor(true, true, func(play bool) {
		token := p.loadToken
		seed, ok := p.radioSeed()
		if !ok {
			p.report() // the wait is over, and nothing plays
			return
		}
		p.extendWithRadio(seed, func(added bool, err error) {
			switch i := p.s.nextIndex(); {
			case token != p.loadToken:
			case added && play && p.skipsAI():
				// Past what the queue passes over, and what YouTube labels as
				// made with AI, checked.
				m, at := p.moveOn(true)
				p.step(m, at+1)
			case added && i > p.s.Index:
				p.playAt(i, 0, play)
			case errors.Is(err, ErrOffline):
				p.waitRadio() // gone again
			default:
				p.report() // no radio: the wait is over, and nothing plays
			}
		})
	})
}

// waitFor shows the wait, tells the user once that the network is gone,
// and has resume run once it answers, with whether to play, unless
// another track loaded meanwhile.
func (p *Player) waitFor(willPlay, radio bool, resume func(play bool)) {
	n, _ := p.network()
	p.endWait()
	p.s.Waiting, p.s.WillPlay = true, willPlay
	p.s.Error = ""
	p.radioWaits = radio
	p.emit(StateChange)
	p.report()
	if !p.toldOffline {
		p.toldOffline = true
		p.notify(Notice{Message: locales.PlayerOffline()})
		// Once the network answers, the next loss is told too, also when the
		// user left this wait for a track that plays without the network.
		await(p, func(ctx context.Context) (struct{}, error) { return struct{}{}, n.WaitOnline(ctx) }, func(_ struct{}, err error) {
			if err == nil {
				p.toldOffline = false
			}
		})
	}
	token := p.loadToken
	ctx, cancel := context.WithCancel(p.ctx)
	p.stopWait = cancel
	await(p, func(context.Context) (struct{}, error) { return struct{}{}, n.WaitOnline(ctx) }, func(_ struct{}, err error) {
		if err != nil || token != p.loadToken || !p.s.Waiting {
			return
		}
		play := p.s.WillPlay
		p.endWait()
		p.failures = 0
		resume(play)
	})
}

// willPlay has the track that waits for the network play once it answers,
// or stay paused then, and tells the app, as a phone keeps MixMusic running
// in the background only while music plays or is to play on (#1590).
func (p *Player) willPlay(on bool) {
	p.s.WillPlay = on
	p.report()
	p.emit(StateChange)
}

// endWait ends the wait for the network, if any.
func (p *Player) endWait() {
	if p.stopWait != nil {
		p.stopWait()
		p.stopWait = nil
	}
	if p.s.Waiting {
		p.s.Waiting, p.s.WillPlay, p.radioWaits = false, false, false
		p.emit(StateChange)
	}
}

// watchStall asks whether the network answers once the stream buffered
// for stallCheck, and has the track wait for it when it doesn't: a
// download that stalled may sit for minutes before it fails. A track that
// plays without the network goes on from what is kept of it (playKept).
func (p *Player) watchStall(buffering bool) {
	p.stalls++
	if _, ok := p.network(); !ok || !buffering || !p.loaded {
		return
	}
	token, stall := p.loadToken, p.stalls
	stalled := func() bool { return token == p.loadToken && stall == p.stalls && p.loaded && p.s.Buffering }
	p.after(stallCheck, func() {
		if stalled() {
			p.checkOnline(func() {
				switch {
				case !stalled():
				case p.playsOffline():
					p.playKept(stalled)
				default:
					p.wait(p.s.Position, !p.paused)
				}
			}, func() {})
		}
	})
}

// playKept loads the current track again, whose stream stalled as the network
// went, to go on from the audio kept of it, as a copy of a lower quality than
// it streamed in: unless it plays on meanwhile, as stalled tells. It waits for
// the network when what it would play isn't kept, as one of its audio tracks.
func (p *Player) playKept(stalled func() bool) {
	cur, ok := p.s.Current()
	if !ok {
		return
	}
	chosen := p.chosenFor(cur.UID)
	await(p, func(ctx context.Context) (Source, error) { return p.svc.Prepare(chosen(PlayingNow(ctx)), cur.Track) }, func(src Source, err error) {
		switch {
		case !stalled():
		case err == nil && src.Mode == ModeStream && src.Cached:
			p.told = toldSurround{} // its 5.1 audio would stream
			p.playAt(p.s.Index, p.s.Position, !p.paused)
		default:
			p.wait(p.s.Position, !p.paused)
		}
	})
}

// prefetchOnline prepares the next track again once the network answers:
// it couldn't for want of it.
func (p *Player) prefetchOnline(uid string) {
	n, ok := p.network()
	if !ok {
		return
	}
	await(p, func(ctx context.Context) (struct{}, error) { return struct{}{}, n.WaitOnline(ctx) }, func(struct{}, error) {
		if p.prefetched == uid {
			p.prefetched = ""
		}
	})
}

// Woke takes in the computer waking. A track that waits for the network
// checks it at once. Once the network answers, the current track's stream
// is found again, should its address have expired overnight, and the next
// track prepared again, so that both play at once.
func (p *Player) Woke() {
	p.do(func() {
		p.prefetched = ""
		p.retry.n = 0
		n, ok := p.network()
		if !ok {
			return
		}
		if p.s.Waiting {
			n.KickOnline()
			return
		}
		cur, ok := p.s.Current()
		if !ok || p.s.Source == nil || p.s.Source.Mode != ModeStream {
			return
		}
		chosen := p.chosenFor(cur.UID)
		await(p, func(ctx context.Context) (Source, error) {
			ctx, cancel := context.WithTimeout(ctx, wakeRefresh)
			defer cancel()
			if err := n.WaitOnline(ctx); err != nil {
				return Source{}, err
			}
			return p.svc.PrepareStream(chosen(ctx), cur.Track)
		}, func(Source, error) {})
	})
}

// Sleeping takes in the computer going to sleep. What MixMusic plays
// itself pauses, a track that loads stays paused once loaded, and a track
// that waits for the network doesn't play once it's back: the computer
// may wake somewhere quiet. A Spotify Connect device elsewhere plays on.
// The sleep timer ends (sleep.go).
func (p *Player) Sleeping() {
	p.do(func() {
		switch {
		case p.s.Waiting:
			p.willPlay(false)
		case p.s.Loading:
			p.playAt(p.s.Index, p.s.Position, false)
		case p.s.Playing && (p.s.Source == nil || p.s.Source.Mode != ModeConnect):
			p.pause()
		}
		p.sleepAsleep()
	})
}

// kept returns the app's Offline, if its services have it.
func (p *Player) kept() (Offline, bool) {
	k, ok := p.svc.(Offline)
	return k, ok
}

// playsOffline reports whether the current track plays without the
// network, as the app tells: a file on this computer, or a download. When
// its stream fails, the network isn't what it lacks.
func (p *Player) playsOffline() bool {
	k, ok := p.kept()
	cur, has := p.s.Current()
	return ok && has && k.PlaysOffline(cur.Track)
}

// playsKept reports whether the entry plays without the network, as the app
// tells of the track its turn plays (song.go).
func (p *Player) playsKept(k Offline, it Item) bool {
	t, _ := p.fetched(it)
	return k.PlaysOffline(t)
}

// playsOfflineFrom returns the first entry, from the one at i on, or from
// the one after it when after, that plays without the network, in the
// order the queue plays: around to its start when it repeats, and past
// those it passes over. It tells false when none does.
func (p *Player) playsOfflineFrom(i int, after bool) (int, bool) {
	k, ok := p.kept()
	q := p.s.Queue
	if !ok || i < 0 || i >= len(q) {
		return -1, false
	}
	start := i
	if after {
		start = i + 1
	}
	for step := range len(q) {
		j := start + step
		if j >= len(q) {
			if p.s.Repeat != RepeatAll {
				return -1, false
			}
			j -= len(q)
		}
		if after && j == i {
			return -1, false // around the whole queue
		}
		if q[j].Skip == "" && p.playsKept(k, q[j]) {
			return j, true
		}
	}
	return -1, false
}

// skipOffline plays, in place of the entry at i, which can't play for want
// of the network, the next that plays without it, and tells whether there
// was one: it skips the others at once, without an error for each, and
// without telling the app of each as what plays. It skips no more entries
// than the queue holds before one plays: the track waits for the network
// then.
func (p *Player) skipOffline(i int, autoplay bool) bool {
	if p.offlineSkips >= len(p.s.Queue) {
		return false
	}
	j, ok := p.playsOfflineFrom(i, true)
	if !ok {
		return false
	}
	p.offlineSkips++
	log.Printf("mixmusic: the network is gone; playing %s, which plays without it, in place of %s",
		p.s.Queue[j].Track.ID, p.s.Queue[i].Track.ID)
	p.playAt(j, 0, autoplay)
	return true
}

// offlineFrom is the entry at i, as the queue goes on to it, or, while the
// network is known to be gone, the first from it that plays without it,
// rather than one that can't load.
func (p *Player) offlineFrom(i int) int {
	if k, ok := p.kept(); ok && k.Offline() && !p.playsKept(k, p.s.Queue[i]) {
		if j, ok := p.playsOfflineFrom(i, false); ok {
			return j
		}
	}
	return i
}
