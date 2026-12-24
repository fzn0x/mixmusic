package main

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// slide is how a slider goes: from lo to hi, by step or, with none,
// smoothly. Its value is under the middle of its knob, which stays pad in
// from its ends; up has it stand, lo at its foot.
type slide struct {
	lo, hi, step float64
	pad          float32
	up           bool
}

// at is the value where a finger is, along of a slider long from its
// start, as MyGo's sliders have it.
func (o slide) at(along, long float32) float64 {
	f := float64(min(max((along-o.pad)/max(long-2*o.pad, 1), 0), 1))
	v := o.lo + f*(o.hi-o.lo)
	if o.step > 0 {
		v = o.lo + math.Round((v-o.lo)/o.step)*o.step
		if v > o.hi+o.step*1e-9 {
			v -= o.step
		}
		// Steps of a tenth add up to a little beside it.
		v = math.Round(v*1e6) / 1e6
	}
	return min(v, o.hi)
}

// sliderPad is the pad of ui.Slider and ui.StepSlider: half their knob.
const sliderPad = 10

// slider is ui.Slider, and stepSlider ui.StepSlider, which a finger drags
// until it lifts (fingerKeeps). around styles the box around one on a phone
// or a tablet, as with style.Grow where the slider grows.
func (s *shell) slider(v *ui.Signal[float64], lo, hi float64, around ...style.Attr) ui.Element {
	return s.fingerKeeps(v, slide{lo: lo, hi: hi, pad: sliderPad}, nil, func() ui.Element { return ui.Slider(v, lo, hi) }, around...)
}

func (s *shell) stepSlider(v *ui.Signal[float64], lo, hi, step float64, around ...style.Attr) ui.Element {
	return s.fingerKeeps(v, slide{lo: lo, hi: hi, step: step, pad: sliderPad}, nil, func() ui.Element { return ui.StepSlider(v, lo, hi, step) }, around...)
}

// fingerKeeps returns the slider of v that build makes, which goes as o
// says, and has a finger that drags it keep it until it lifts. held, if
// any, hears a press begin, and end, let go of or not.
//
// At each move MyGo asks anew which way a finger went from where it landed.
// One that comes back past there a little higher or lower goes down the
// page, so the page took it, and the slider went back to where the finger
// landed (#1575). So once a finger went along the slider, the box around it
// takes the finger where it goes the other way, and sets the slider as the
// slider does, as the player's seek bar has it (holdSeek). A finger that
// goes down the page at first scrolls it as before.
func (s *shell) fingerKeeps(v *ui.Signal[float64], o slide, held func(down bool), build func() ui.Element, around ...style.Attr) ui.Element {
	hold := func(down bool) {
		if held != nil {
			held(down)
		}
	}
	if !onPhone {
		sl := build()
		if held == nil {
			return sl
		}
		sl.OnPointer(func(ev ui.PointerEvent) {
			switch {
			case ev.Kind == ui.PointerPress && ev.Button == 0:
				hold(true)
			case ev.Kind == ui.PointerRelease, ev.Kind == ui.PointerCancel:
				hold(false)
			}
		})
		return sl
	}
	c := ui.Current()
	along, across := style.Horizontal, style.Vertical
	if o.up {
		along, across = across, along
	}
	rtl := !o.up && lineWay() == ui.RightToLeft
	var sl ui.Element
	box := ui.Row().Style(style.MinWidth(0)).Style(around...)
	box.Children(func() { sl = build() })
	// down is that a finger holds the slider, from where it landed; slid
	// that it went along it; and passing that the slider or the box lost
	// it, for the other to take.
	var (
		down, slid, passing bool
		from                ui.Point
	)
	// The settings wait with their save, which makes the slider again,
	// while the box has the finger too.
	saves := s.slideHold()
	end := func() {
		if !down {
			return
		}
		down, slid, passing = false, false, false
		box.DragAxis(along)
		saves(false)
		hold(false)
	}
	// The other one takes the finger at once, or the press ended.
	passed := func() {
		passing = true
		c.Post(func() {
			if passing {
				end()
			}
		})
	}
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			switch {
			case ev.Button != 0:
			case passing:
				passing = false
			default:
				down, from = true, ev.Window
				saves(true)
				hold(true)
			}
		case ui.PointerMove:
			x, y := ev.Window.X-from.X, ev.Window.Y-from.Y
			if o.up {
				x, y = y, x
			}
			if down && !slid && x*x+y*y >= touchSlop*touchSlop && abs32(x) > abs32(y) {
				slid = true
				box.DragAxis(across)
			}
		case ui.PointerRelease:
			end()
		case ui.PointerCancel:
			if slid {
				passed()
			} else {
				end()
			}
		}
	})
	box.DragAxis(along).OnPointer(func(ev ui.PointerEvent) {
		if !slid {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			passing = false
		case ui.PointerMove:
			b := sl.LayoutBounds()
			to := o.at(ev.X, b.W)
			switch {
			case o.up:
				to = o.at(b.H-ev.Y, b.H)
			case rtl:
				to = o.at(b.W-ev.X, b.W)
			}
			if v.Peek() != to {
				v.Set(to)
				sl.SetChanged()
			}
		case ui.PointerRelease:
			end()
		case ui.PointerCancel:
			passed()
		}
	})
	return sl
}
