package main

// Pull to refresh: the page shown, pulled down past its top by a touchpad,
// a touchscreen or a mouse wheel turned up there, refreshes as Refresh
// this page does once let go past pullFar (refresh.go).
//
// MyGo tells a touchpad's scrolling, which goes by pixels (Precise), from a
// wheel's notches, and on macOS the momentum that goes on once the fingers
// left (Momentum). Windows and Linux send their momentum, where there is
// some, as any other scrolling. So a pull starts only on a page at rest at
// its top: scrolling that came up to the top, a fling's momentum among
// it, goes on to its gesture's end without pulling. A gesture ends once no
// scrolling came for pullRest, which lets go of its pull; or as the
// fingers leave, which macOS and Linux tell with an event that scrolls
// nothing, and macOS with the momentum that starts.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

const (
	// pullFar is how far a pull goes, in DIPs, for letting go to refresh
	// the page.
	pullFar = 120
	// pullNotch is how far a notch of a mouse wheel pulls, however far it
	// scrolls: three in a row go far enough, one never does.
	pullNotch = 40
	// pullRest is how long scrolling stops for its gesture to end.
	pullRest = 250 * time.Millisecond
	// pullBar is how tall the strip above the page opens at pullFar, and
	// pullStretch how much taller it opens past it, at most.
	pullBar, pullStretch = 56, 16
)

// pullState is a pull of the page shown, and the gesture it's of.
type pullState struct {
	// by is how far the page at is pulled, 0 while it isn't, and was how
	// far it was in the last frame it was, which the strip shows as it
	// closes: 0 for a pull that went back without refreshing.
	by, was float32
	at      string
	// byN and wasN follow by and was, which the strip shows (sync); touchN is
	// a phone's pull, which MyGo draws (touchPull); wait ends a pull no
	// scrolling came for (pullWait).
	byN, wasN *ui.Signal[float32]
	touchN    *ui.Signal[bool]
	wait      func()
	// last is when the gesture's last scrolling came, and momentum whether
	// it was momentum.
	last     time.Time
	momentum bool
	// held is set once the gesture can pull no more, until it ends: it
	// scrolled the page, sideways, or what is inside the page, it's
	// momentum, its pull was let go, or the page had nothing to refresh.
	held bool
	// inside is set by a scroller inside the page, as the lyrics, for the
	// scrolling over it, which the page takes next (scrollsInside).
	inside bool
}

// sync tells the strip of the pull as it is now: how far it is pulled, and
// how far it was while it was.
func (p *pullState) sync() {
	if p.by > 0 {
		p.was = p.by
	}
	if p.byN == nil {
		p.byN, p.wasN = ui.NewSignal(p.by), ui.NewSignal(p.was)
		return
	}
	p.byN.Set(p.by)
	p.wasN.Set(p.was)
}

// sigs are the signals of the pull the strip follows.
func (p *pullState) sigs() (by, was *ui.Signal[float32]) {
	if p.byN == nil {
		p.byN, p.wasN = ui.NewSignal(p.by), ui.NewSignal(p.was)
	}
	return p.byN, p.wasN
}

// take takes ev, scrolling over the page, at rest at its top or not, which
// can't refresh while off, and reports whether it took ev, which the page
// doesn't scroll by, and whether letting go refreshes the page.
func (p *pullState) take(ev ui.ScrollEvent, now time.Time, top, off bool) (taken, refresh bool) {
	inside := p.inside
	p.inside = false
	if p.by > 0 && now.Sub(p.last) >= pullRest {
		// Its gesture ended before the frame after came.
		refresh = p.letGo()
	}
	if ev.DX == 0 && ev.DY == 0 {
		// The fingers left the touchpad.
		if p.by > 0 {
			refresh, taken = p.letGo(), true
		}
		return taken, refresh && !off
	}
	if now.Sub(p.last) >= pullRest || p.momentum && !ev.Momentum {
		// A gesture starts, as the fingers come back on macOS.
		p.held = false
	}
	p.last, p.momentum = now, ev.Momentum
	pulled := p.by > 0
	switch {
	case ev.Momentum && pulled:
		// The fingers left the touchpad, with a fling.
		refresh, taken = p.letGo(), true
	case ev.Momentum, inside, off, ev.Mods != 0, !pulled && abs32(ev.DX) > abs32(ev.DY):
		// No pull, as Shift+wheel scrolls sideways; one before goes back
		// without refreshing.
		p.by, p.was, p.held = 0, 0, true
	case pulled:
		// Scrolled down, a pull goes back first.
		p.by, taken = max(0, p.by+pullOf(ev)), true
	case ev.DY < 0 && top && !p.held:
		p.by, taken = pullOf(ev), true
	default:
		// It scrolls the page.
		p.held = true
	}
	return taken, refresh && !off
}

// rest lets go of a pull no scrolling came for since pullRest, by now, and
// reports whether it refreshes the page.
func (p *pullState) rest(now time.Time) bool {
	return p.by > 0 && now.Sub(p.last) >= pullRest && p.letGo()
}

// letGo lets go of the pull, which its gesture pulls no more, and reports
// whether it went far enough to refresh the page.
func (p *pullState) letGo() bool {
	far := p.by >= pullFar
	p.by, p.held = 0, true
	return far
}

// pullOf is how far ev pulls the page, back as it scrolls down: a
// touchpad's or a touchscreen's distance, a wheel's notch pullNotch.
func pullOf(ev ui.ScrollEvent) float32 {
	switch {
	case ev.Precise:
		return -ev.DY
	case ev.DY < 0:
		return pullNotch
	case ev.DY > 0:
		return -pullNotch
	}
	return 0
}

func abs32(v float32) float32 { return max(v, -v) }

// pullHeight is how tall the strip opens for a pull of by: in step with
// it to pullBar at pullFar, then less and less, to pullStretch more.
func pullHeight(by float32) float32 {
	if by <= pullFar {
		return by * pullBar / pullFar
	}
	over := by - pullFar
	return pullBar + pullStretch*over/(over+pullFar)
}

// touchPull lets a finger pull the page shown past its top to refresh it,
// on a phone or a tablet, with the system's own indicator (#891), which
// spins until what the page asked again for came.
func (s *shell) touchPull(page ui.Element) {
	p := &s.pull
	if p.touchN == nil {
		p.touchN = ui.NewSignal(false)
	}
	r := p.touchN
	pullToRefresh(page, r, s.refreshPage)
	ui.Watch(func() bool { return r.Get() && !s.refreshing() }, func(done, _ bool) {
		if done {
			r.Set(false)
		}
	})
}

// pullToRefresh is MyGo's pull to refresh of page, which sets refreshing as
// it starts, and runs refresh. Tests pull with it: a desktop's scrolling,
// which tests run on, has no overscroll to pull.
var pullToRefresh = func(page ui.Element, refreshing *ui.Signal[bool], refresh func()) {
	page.PullToRefresh(refreshing, refresh)
}

// pullInput is the scroll handler of the page shown: the scrolling over it
// may pull it. What a pull takes, the page doesn't scroll by, which it
// couldn't anyway, at its top.
func (s *shell) pullInput(ev ui.ScrollEvent) bool {
	c := ui.Current()
	p := &s.pull
	s.swipe.fingersLeft(ev)
	s.swipe.sync()
	s.pullAt()
	sc := s.pageScrolled()
	taken, refresh := p.take(ev, c.Now(), sc.Y() <= 0 && !sc.Scrolling(), s.nothingToRefresh() || s.refreshing())
	if refresh {
		s.refreshPage()
	}
	p.sync()
	s.pullWait()
	p.inside = false
	return taken
}

// scrollsInside is the scroll handler of a scroller inside a page, as the
// lyrics of the now playing page: the scrolling over it goes on to the
// page's handler, and never pulls the page.
func (s *shell) scrollsInside(ev ui.ScrollEvent) bool { return s.scrolledInside(ev) }

// pullAt drops a pull of a page the window no longer shows.
func (s *shell) pullAt() {
	p := &s.pull
	if loc := s.router.Location(); p.at != loc {
		p.by, p.was, p.at = 0, 0, loc
		p.sync()
	}
}

// pullWait lets go of a pull once no scrolling came for it since pullRest,
// which refreshes the page past pullFar.
func (s *shell) pullWait() {
	c := ui.Current()
	p := &s.pull
	if p.wait != nil {
		p.wait()
		p.wait = nil
	}
	if p.by <= 0 {
		return
	}
	p.wait = c.After(max(pullRest-c.Now().Sub(p.last), time.Millisecond), func() {
		p.wait = nil
		if p.rest(c.Now()) && !s.nothingToRefresh() && !s.refreshing() {
			s.refreshPage()
		}
		p.sync()
		if p.by > 0 {
			s.pullWait()
		}
	})
}

// pullStrip is the strip above the page shown that a pull opens, as far as
// pullHeight says (pullInput lets go of a pull no scrolling came for, which
// refreshes the page past pullFar). It shows a ring that fills as the pull
// goes and an arrow that turns with it, and past pullFar the ring filled
// with the accent. Let go, it closes on a spring, saying the page
// refreshes when it does. While the computer asks for less motion, it opens
// whole and closes at once, and its arrow stays still. It builds nothing
// while it's closed.
func (s *shell) pullStrip() {
	c := ui.Current()
	k := &s.lk
	by, was := s.pull.sigs()
	still := func() bool { return c.Preferences().ReduceMotion }
	open := ui.NewAnimated(0, k.spring(true))
	ui.Watch(by.Get, func(v, _ float32) {
		switch {
		case v > 0 && still():
			open.Jump(pullBar)
		case v > 0:
			open.Jump(pullHeight(v))
		default:
			open.Animate(0, k.spring(true))
		}
	})
	height := func() float32 {
		if h := open.Get(); h >= 0.5 {
			return h
		}
		return 0
	}
	far := func() bool { return was.Get() >= pullFar }
	ui.Show(func() bool { return by.Get() > 0 || height() > 0 }, func() {
		strip := ui.Column().Key("pull-strip").Style(style.NoShrink(true), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center),
			style.Height(height), style.Opacity(func() float32 { return min(1, height()/(pullBar*0.75)) }))
		strip.Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				badge := ui.Box().Style(style.Width(28), style.Height(28), style.NoShrink(true), style.Radius(14), style.Align(style.Center), style.Justify(style.Center),
					style.Background(func() style.Color {
						if far() {
							return k.accent
						}
						return style.Transparent
					}))
				track, fill := k.border, k.accent
				ui.Effect(func() {
					was.Get()
					badge.Repaint()
				})
				badge.Draw(func(pt *ui.Painter, r ui.Rect) {
					if was.Peek() < pullFar {
						pullRing(pt, r, min(was.Peek()/pullFar, 1), track, fill)
					}
				})
				badge.Children(func() {
					arrow := ui.Icon(icon("refresh")).Style(style.FontSize(16), style.TextColor(func() style.Color {
						if far() {
							return k.accentText
						}
						return k.muted
					}))
					arrow.Style(style.Rotate(func() float32 {
						if still() {
							return 0
						}
						return min(was.Get()/pullFar, 1) * 270
					}))
				})
				ui.Text(func() string {
					switch {
					case far() && by.Get() > 0:
						return k.sentence(locales.PullRefreshRelease())
					case far():
						return k.sentence(locales.PullRefreshRefreshing())
					}
					return k.sentence(locales.PullRefreshPull())
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		})
	})
}

// pullRing paints the ring of a pull in r: its track, and from the top
// round to gone of it, the part filled.
func pullRing(p *ui.Painter, r ui.Rect, gone float32, track, fill style.Color) {
	const width = 2
	cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, min(r.W, r.H)/2-width/2
	var ring ui.Path
	p.StrokePath(ring.Circle(cx, cy, rad), width, track)
	if gone <= 0 {
		return
	}
	// Round from the top, as a clock's hand.
	const k = 0.5522847498
	ring.Reset().MoveTo(cx, cy-rad).
		CubeTo(cx+rad*k, cy-rad, cx+rad, cy-rad*k, cx+rad, cy).
		CubeTo(cx+rad, cy+rad*k, cx+rad*k, cy+rad, cx, cy+rad).
		CubeTo(cx-rad*k, cy+rad, cx-rad, cy+rad*k, cx-rad, cy).
		CubeTo(cx-rad, cy-rad*k, cx-rad*k, cy-rad, cx, cy-rad).
		Trim(0, gone)
	p.StrokePath(&ring, width, fill)
}
