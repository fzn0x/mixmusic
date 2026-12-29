package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

// sheetGoes is how long a sheet takes to go, before it leaves the window.
const sheetGoes = 400 * time.Millisecond

// phoneSheet shows a panel coming up from the foot of the window while
// open is true, over what is under it, dimmed. A finger drags it down and
// away, which sets open to false, as do a tap outside it and back. What it
// holds that scrolls scrolls first.
//
// It is MyGo's mobile.Sheet (MIT License, Copyright (c) 2026 MyGo
// contributors) at one height, o.DetentsFunc's first, in o.Background and
// named o.Label, with the border edge. While joined, it is one with the
// system's bar right over it, of the same colour: its corners are round only
// as a finger pulls it down from there, and its color goes on under the bar, where
// an iPhone's shows it. It differs too in when a finger closes it
// (sheetCloses). MyGo's goes to the nearest of where it rests and closed: on
// a tall phone, that took half the screen, and a swipe of 160 DIPs at 1,500 a
// second left it open (#1230). It can go once MyGo's sheets close by such a
// swipe.
func phoneSheet(open *ui.Signal[bool], o mobile.SheetOptions, edge style.Attr, joined func() bool, content func()) {
	c := ui.Current()
	radius := float32(28)
	if mobile.Current() == mobile.Cupertino {
		radius = 14
	}
	corners := func(down float32) float32 {
		if joined() {
			return max(min(radius, down), 0)
		}
		return radius
	}
	// up is whether it rests open; shown says it is in the window, which it
	// stays in as it goes down.
	up, shown := ui.NewSignal(false), ui.NewSignal(false)
	d := &pageDrag{c: c, down: true, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
	settle := &ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}
	moves := func() *ui.Transition {
		if d.dragging.Get() {
			return nil
		}
		return settle
	}
	stop := func() {} // cancels the timer set, as the sheet goes
	ui.OnCleanup(func() { stop() })
	ui.Watch(open.Get, func(now, _ bool) {
		if now {
			shown.Set(true)
			// From below the window, up.
			stop()
			stop = c.After(time.Millisecond, func() {
				if open.Peek() {
					up.Set(true)
				}
			})
		} else if shown.Peek() {
			up.Set(false)
			d.stop()
			stop()
			stop = c.After(sheetGoes, func() {
				if !open.Peek() {
					d.stop()
					shown.Set(false)
				}
			})
		}
	})
	height := func() float32 { return o.DetentsFunc()[0] }
	closes := func() { open.Set(false) }
	safe := c.SafeArea()
	ui.Show(shown, func() {
		ui.Overlay(func() {
			remoteArrows()
			var panel ui.Element
			back := ui.Box().Style(style.Dynamic(func() style.Attr {
				var in float32
				if up.Get() {
					in = 1
				}
				if h := ui.Untrack(panel.Bounds).H; h > 0 {
					in -= d.at.Get() / h
				}
				return style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.Background(style.RGBA(0, 0, 0, 0.4*max(0, min(in, 1)))), ui.Animate(moves()))
			})).Modal().OverlayShortcut(0, ui.KeyEscape, closes).OnClick(closes)
			back.Children(func() {
				panel = ui.Column().Style(style.Dynamic(func() style.Attr {
					rest := float32(100)
					if up.Get() {
						rest = 0
					}
					return style.Of(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(style.Percent(height()*100)),
						style.Background(o.Background), style.Radius(corners(d.at.Get())), style.Shadow(style.BoxShadow{Y: -2, Blur: 16, Color: style.RGBA(0, 0, 0, 0.18)}),
						style.Y(d.at.Get()), style.TranslatePercent(0, rest), style.Scale(1), ui.Animate(moves()))
				}), edge).Label(o.Label).OnClick(func() {}) // clicks in it stay in it
				d.landsOn(withRole(panel, ui.RoleDialog))
				panel.DragAxis(style.Vertical).OnPointer(func(ev ui.PointerEvent) {
					// A finger that comes down on it as it goes holds nothing:
					// it leaves the window before the finger lifts.
					if ev.Kind == ui.PointerPress && !up.Peek() {
						return
					}
					d.pointer(ev)
				})
				d.bounds = func() (float32, float32) { return 0, panel.Bounds().H }
				d.release = func(pos, velocity float32) {
					// One that went further across than down meant to turn the
					// page: over what scrolls, MyGo gives the pages a finger
					// that goes twice as far across alone.
					if h := panel.Bounds().H; h > 0 && abs32(d.across) <= pos && sheetCloses(pos, velocity, h) {
						up.Set(false)
						closes()
					}
				}
				panel.Children(func() {
					// Its color goes on a window down from its middle, past its
					// round corners: pulled up, it leaves no gap at the
					// window's foot.
					ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(style.Percent(50)),
						style.Background(o.Background), style.Dynamic(func() style.Attr { return style.Height(style.Percent(50 + 100/height())) }))
					ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Background(o.Background), style.Dynamic(func() style.Attr {
						var under float32
						if joined() {
							under = safe.Get().Top
						}
						return style.Of(style.Top(-under), style.Height(under), style.Opacity(1-corners(d.at.Get())/radius))
					}))
					ui.Box().Style(style.Width(36), style.Height(5), style.Radius(2.5), style.Background(style.Palette.TextMuted.Alpha(0.35)),
						style.AlignSelf(style.Center), style.NoShrink(true), style.Top(8))
					ui.Box().Style(style.Height(12), style.NoShrink(true))
					// Clear of the home bar, which it reaches down under.
					ui.Column().Style(style.Dynamic(func() style.Attr {
						return style.Of(style.Grow(1), style.Padding(0, 0, safe.Get().Bottom, 0))
					})).Children(content)
				})
			})
		})
	})
}

// sheetCloses is whether a finger that let go of a sheet h high, pos down
// from where it rests, at velocity down, closes it: by a throw, as one
// turns the sheet's pages (pageAfter), or once a quarter of it is gone. A
// throw back up keeps it.
func sheetCloses(pos, velocity, h float32) bool {
	switch {
	case velocity > pageFlingSpeed && pos > pageFlingDistance:
		return true
	case velocity < -pageFlingSpeed:
		return false
	}
	return pos > h/4
}
