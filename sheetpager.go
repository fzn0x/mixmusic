package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sheetPager shows one of count pages, which build makes, and turns to the
// next or the one before as the finger drags it: MyGo's mobile.PageView
// (MIT License, Copyright (c) 2026 MyGo contributors), but that it reads
// the direction of the line once (lineWay). PageView follows it, and an
// element in a page given its own direction, as the seek bar's row, has it
// make its pages again without end. It can go once MyGo fixes that
// (egoist/mygo#4388).
func sheetPager(page *ui.Signal[int], count int, build func(i int)) ui.Element {
	c := ui.Current()
	box := ui.Box().Style(style.Grow(1), style.Overflow(style.Clip)).Role(ui.RoleGroup)
	at := func() int { return max(0, min(page.Get(), count-1)) }
	// side is which way the next page is: 1 for the right, -1 for the left,
	// right to left, where the row lays the pages out from the right.
	side := float32(1)
	if lineWay() == ui.RightToLeft {
		side = -1
	}
	d := &pageDrag{c: c, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
	settle := &ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}
	d.landsOn(box)
	box.Children(func() {
		track := ui.Row().Style(style.Dynamic(func() style.Attr {
			moves := settle
			if d.dragging.Get() {
				moves = nil
			}
			return style.Of(style.Direction(style.Horizontal), style.Position(style.Absolute), style.InsetStart(0), style.Top(0), style.Bottom(0),
				style.Width(style.Percent(float32(count)*100)),
				style.X(d.at.Get()), style.TranslatePercent(-100*side*float32(at())/float32(count), 0), style.Scale(1), ui.Animate(moves))
		}))
		track.DragAxis(style.Horizontal).OnPointer(d.pointer)
		d.bounds = func() (float32, float32) {
			w, p := box.Bounds().W, float32(ui.Untrack(at))
			before, after := p*w, float32(count-1-int(p))*w
			if side < 0 {
				return -before, after
			}
			return -after, before
		}
		d.release = func(pos, velocity float32) {
			w := box.Bounds().W
			if w <= 0 {
				return
			}
			// As left to right: to the left is on to the next page.
			page.Set(max(0, min(pageAfter(ui.Untrack(at), pos*side, velocity*side, w), count-1)))
		}
		track.Children(func() {
			for i := range count {
				// The pages beside the one shown are built, for the finger that
				// brings them: a screen reader would go on into them.
				ui.Box().Style(style.Width(style.Percent(100/float32(count))), style.Height(style.Fill), style.NoShrink(true)).AccessHidden(func() bool { return i != at() }).Children(func() {
					ui.Show(func() bool { p := at(); return i >= p-1 && i <= p+1 }, func() { build(i) })
				})
			}
		})
	})
	return box
}

// pageFlingDistance is how far, in DIPs, and pageFlingSpeed how fast, in
// DIPs a second, a finger goes before it throws a page on: slower, a page
// turns once it is half way.
const (
	pageFlingDistance = 25
	pageFlingSpeed    = 400
)

// pageAfter is the page a finger that let go of page p leaves, pos past
// where it rests in a window w wide, at velocity.
func pageAfter(p int, pos, velocity, w float32) int {
	switch {
	case math.Abs(float64(pos)) > pageFlingDistance && math.Abs(float64(velocity)) > pageFlingSpeed:
		// Thrown: the way it went, if it went far enough.
		switch {
		case velocity < 0 && pos < 0:
			return p + 1
		case velocity > 0 && pos > 0:
			return p - 1
		}
	case pos < -w/2:
		return p + 1
	case pos > w/2:
		return p - 1
	}
	return p
}

// pageDrag follows the finger along the pages, down a sheet (phoneSheet), or
// along a song's row (phoneRow): at is how far it took them from where they rest, and
// release tells where it let go, and how fast.
type pageDrag struct {
	c        *ui.Context
	down     bool
	at       *ui.Signal[float32]
	dragging *ui.Signal[bool]
	// bounds tells how far they go each way, past which they follow a
	// third as far.
	bounds        func() (lo, hi float32)
	release       func(pos, velocity float32)
	start, lo, hi float32
	// across is how far the finger went the other way since it came down,
	// at side.
	side, across float32
	// landed is when the finger came down on what drags, by the window's
	// clock, and from where: what it drags may take it only later. pressed
	// is when it did by the system's.
	landed  time.Time
	pressed time.Time
	from    float32
	samples []pageSample
	heard   time.Time // when sample last ran, by the window's clock
}

// pageRests is how long a finger stays where it is before it lifts to have
// stopped: one that lifts sooner was still on its way.
const pageRests = 40 * time.Millisecond

// pageSample is where the finger was at a time.
type pageSample struct {
	t time.Time
	x float32
}

// landsOn has d see when a finger comes down on el, which holds what drags.
// Over what scrolls, or what another drags, MyGo presses it with a finger
// only once it is on its way, at the time of that move.
func (d *pageDrag) landsOn(el ui.Element) {
	el.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown {
			d.landed = d.c.Now()
		}
	})
}

func (d *pageDrag) pointer(ev ui.PointerEvent) {
	x, y := ev.Window.X, ev.Window.Y
	if d.down {
		x, y = y, x
	}
	// The time the finger was there, which the system tells with the event:
	// phones hand over many at once, late, as a frame or the finger's lift
	// comes.
	at := d.c.Now()
	if ev.Time > 0 {
		at = time.UnixMicro(int64(ev.Time * 1000))
	}
	if ev.Kind == ui.PointerPress {
		if ev.Button != 0 {
			return
		}
		d.start, d.side, d.across = x-d.at.Peek(), y, 0
		d.lo, d.hi = d.bounds()
		d.samples, d.from, d.pressed = d.samples[:0], x, at
		d.sample(at, x)
		d.dragging.Set(true)
		return
	}
	if !d.dragging.Peek() {
		return
	}
	switch ev.Kind {
	case ui.PointerMove:
		// As the system takes a touch away, MyGo moves it to the window's
		// corner first.
		if ev.Window == (ui.Point{}) {
			return
		}
		d.sample(at, x)
		d.across = y - d.side
		v := x - d.start
		switch {
		case v < d.lo:
			v = d.lo + (v-d.lo)/3
		case v > d.hi:
			v = d.hi + (v-d.hi)/3
		}
		d.at.Set(v)
	case ui.PointerRelease:
		// Android tells the lift after the last move, where that was: as
		// a place of its own, it would slow a throw.
		last := d.samples[len(d.samples)-1]
		if x != last.x {
			d.sample(at, x)
		}
		pos, velocity := d.at.Peek(), d.velocity()
		if at.Sub(last.t) > pageRests {
			velocity = 0
		}
		d.dragging.Set(false)
		d.release(pos, velocity)
		d.at.Set(0)
	case ui.PointerCancel:
		// Taken by another gesture, as a second finger's or the system's
		// back: nothing was let go.
		d.stop()
	}
}

// stop lets go of what the finger holds, where it rests: as the system takes
// the touch away, or as the app closes the sheet, whose element goes before
// the finger lifts and hears no release.
func (d *pageDrag) stop() {
	d.dragging.Set(false)
	d.at.Set(0)
}

// sample keeps where the finger was at t, and before, as far back as
// velocity asks. Of two at one time the last counts: a finger that turns
// from the pages to the sheet comes down on it where it first came down,
// and moves to where it is at once. Of two at one place heard at once the
// last counts too: MyGo's beta 15 tells what Android hands over at once each
// at its own time, but all at the last one's place, as if the finger stood
// still between frames (#1700).
func (d *pageDrag) sample(t time.Time, x float32) {
	now := d.c.Now()
	atOnce := now.Sub(d.heard) < heardAtOnce
	d.heard = now
	if n := len(d.samples); n > 0 {
		last := &d.samples[n-1]
		if last.t.Equal(t) || last.x == x && atOnce {
			*last = pageSample{t, x}
			return
		}
		// Nothing told for long, it stood still there until just now.
		if t.Sub(last.t) > pageRests {
			last.t = t.Add(-pageRests)
		}
	}
	for len(d.samples) > 1 && t.Sub(d.samples[1].t) >= pageRests {
		d.samples = append(d.samples[:0], d.samples[1:]...)
	}
	d.samples = append(d.samples, pageSample{t, x})
}

// heardAtOnce is how soon after one another the moves come that the system
// hands over together: sooner than any screen's next frame.
const heardAtOnce = 4 * time.Millisecond

// velocity is how fast the finger went since where it was pageRests before
// its last place, or somewhat earlier, in DIPs a second. Over its last two
// places alone, a finger thrown down goes back up: Android's last move of a
// frame runs ahead, to where it expects the finger, and the lift tells where
// it last saw it. One held for less than that went as fast as since it came
// down, or faster if it stood still first.
func (d *pageDrag) velocity() float32 {
	speed := func(way float32, in time.Duration) float32 {
		if in <= 0 {
			return 0
		}
		return way / float32(in.Seconds())
	}
	last := d.samples[len(d.samples)-1]
	for i := len(d.samples) - 1; i >= 0; i-- {
		if s := d.samples[i]; last.t.Sub(s.t) >= pageRests {
			return speed(last.x-s.x, last.t.Sub(s.t))
		}
	}
	way, held := last.x-d.from, d.samples[0]
	// It came down when it was heard to, or before, by the system's time: a
	// phone that stalls tells the whole drag at once, a slow one too.
	whole := speed(way, max(d.c.Now().Sub(d.landed), last.t.Sub(d.pressed)))
	if v := speed(last.x-held.x, last.t.Sub(held.t)); v*way > 0 && abs32(v) > abs32(whole) {
		return v
	}
	return whole
}
