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
				ui.Box().Style(style.Width(style.Percent(100/float32(count))), style.Height(style.Fill), style.NoShrink(true)).Children(func() {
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

// pageDrag follows the finger along the pages: at is how far it took them
// from where they rest, and release tells where it let go, and how fast.
type pageDrag struct {
	c        *ui.Context
	at       *ui.Signal[float32]
	dragging *ui.Signal[bool]
	// bounds tells how far they go each way, past which they follow a
	// third as far.
	bounds        func() (lo, hi float32)
	release       func(pos, velocity float32)
	start, lo, hi float32
	samples       []pageSample
}

// pageSample is where the finger was at a time.
type pageSample struct {
	t time.Time
	x float32
}

func (d *pageDrag) pointer(ev ui.PointerEvent) {
	x := ev.Window.X
	if ev.Kind == ui.PointerPress {
		if ev.Button != 0 {
			return
		}
		d.start = x - d.at.Peek()
		d.lo, d.hi = d.bounds()
		d.samples = d.samples[:0]
		d.sample(x)
		d.dragging.Set(true)
		return
	}
	if !d.dragging.Peek() {
		return
	}
	d.sample(x)
	switch ev.Kind {
	case ui.PointerMove:
		v := x - d.start
		switch {
		case v < d.lo:
			v = d.lo + (v-d.lo)/3
		case v > d.hi:
			v = d.hi + (v-d.hi)/3
		}
		d.at.Set(v)
	case ui.PointerRelease, ui.PointerCancel:
		pos, velocity := d.at.Peek(), float32(0)
		if ev.Kind == ui.PointerRelease {
			velocity = d.velocity()
		}
		d.dragging.Set(false)
		d.release(pos, velocity)
		d.at.Set(0)
	}
}

// sample keeps where the finger is now, and the three before.
func (d *pageDrag) sample(x float32) {
	if len(d.samples) == 4 {
		copy(d.samples, d.samples[1:])
		d.samples = d.samples[:3]
	}
	d.samples = append(d.samples, pageSample{d.c.Now(), x})
}

// velocity is how fast the finger went over its last tenth of a second, in
// DIPs a second.
func (d *pageDrag) velocity() float32 {
	last := d.samples[len(d.samples)-1]
	first := last
	for _, s := range d.samples {
		if last.t.Sub(s.t) <= 100*time.Millisecond {
			first = s
			break
		}
	}
	dt := float32(last.t.Sub(first.t).Seconds())
	if dt <= 0 {
		return 0
	}
	return (last.x - first.x) / dt
}
