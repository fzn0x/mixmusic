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
	// most, unless nil, tells hi as it is now, of a slider whose end moves.
	most func() float64
	// press, unless nil, is told as a press on the slider begins, before
	// it sets the value, and as it ends: let go of, or not, as the page
	// took the finger, or the slider went.
	press func(down, letGo bool)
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
	return s.fingerKeeps(v, slide{lo: lo, hi: hi, pad: sliderPad}, func() ui.Element { return ui.Slider(v, lo, hi) }, around...)
}

func (s *shell) stepSlider(v *ui.Signal[float64], lo, hi, step float64, around ...style.Attr) ui.Element {
	return s.fingerKeeps(v, slide{lo: lo, hi: hi, step: step, pad: sliderPad}, func() ui.Element { return ui.StepSlider(v, lo, hi, step) }, around...)
}

// fingerKeeps returns the slider of v that build makes, which goes as o
// says, and has a finger that drags it keep it until it lifts.
//
// At each move MyGo asks anew which way a finger went from where it landed.
// One that comes back past there a little higher or lower goes down the
// page, so the page took it, and the slider went back to where the finger
// landed (#1575). So once a finger went along the slider, the box around it
// takes the finger where it goes the other way, and sets the slider as the
// slider does, as the player's seek bar has it (holdSeek). A finger that
// goes down the page at first scrolls it as before.
func (s *shell) fingerKeeps(v *ui.Signal[float64], o slide, build func() ui.Element, around ...style.Attr) ui.Element {
	if !onPhone {
		sl := s.keepsClear(build())
		if o.press != nil {
			s.tellPress(sl, o.press)
		}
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
	box.Children(func() { sl = remoteLeaves(build(), o.up) })
	// down is that a finger, or mouse that a mouse, holds the slider, from
	// where it landed; slid that it went along it; and passing that the
	// slider or the box lost it, for the other to take.
	var (
		down, mouse, slid, passing bool
		from                       ui.Point
	)
	// away is that the system took the finger, and kept the value it had.
	away, kept := false, 0.0
	// The settings wait with their save, which makes the slider again,
	// while the box has the finger too.
	saves := s.slideHold()
	tell := func(down, letGo bool) {
		if o.press != nil {
			o.press(down, letGo)
		}
	}
	end := func(letGo bool) {
		if !down {
			return
		}
		down, slid, passing = false, false, false
		box.DragAxis(along)
		tell(false, letGo)
		saves(false)
	}
	s.pressGone(&down, o.press)
	// Another button of the mouse elsewhere has its release (tellPress). A
	// second finger takes nothing from the first.
	sl.OnPressOutside(func() {
		if mouse {
			end(false)
		}
	})
	// The other one takes the finger at once, or the press ended.
	passed := func() {
		passing = true
		c.Post(func() {
			if passing {
				end(false)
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
				if !down {
					tell(true, false)
				}
				down, mouse, from = true, ev.Pointer == ui.PointerMouse, ev.Window
				away = false
				saves(true)
			}
		case ui.PointerMove:
			if fingerAway(ev) {
				// The slider hears of it after this, and goes to its end.
				away, kept = true, v.Peek()
				return
			}
			away = false
			s.slideMoved()
			x, y := ev.Window.X-from.X, ev.Window.Y-from.Y
			if o.up {
				x, y = y, x
			}
			if down && !slid && x*x+y*y >= touchSlop*touchSlop && abs32(x) > abs32(y) {
				slid = true
				box.DragAxis(across)
			}
		case ui.PointerRelease:
			end(true)
		case ui.PointerCancel:
			if away {
				away = false
				if v.Peek() != kept {
					v.Set(kept)
					sl.SetChanged()
				}
			}
			if slid {
				passed()
			} else {
				end(false)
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
			if fingerAway(ev) {
				return
			}
			s.slideMoved()
			b := sl.LayoutBounds()
			if o.most != nil {
				o.hi = o.most()
			}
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
			end(true)
		case ui.PointerCancel:
			passed()
		}
	})
	return sl
}

// fingerAway reports whether move ev is no finger's, but the one MyGo makes as
// the system takes the finger away, for a second one, a call or a gesture of
// its own: to the window's corner, right before the cancel. A slider went to
// its end by it, and that was saved.
func fingerAway(ev ui.PointerEvent) bool {
	return ev.Window.X <= 0 && ev.Window.Y <= 0
}

// tellPress tells press of the presses of the pointer on slider sl, on a
// computer (slide.press). The rows wait to be made again while it is held,
// as the settings' sliders have them (slideHold).
//
// Another button that goes down elsewhere meanwhile takes the pointer from
// the slider, which hears no release then: the press ends there, not let
// go of. Where nothing took the pointer, the slider's next move goes on.
func (s *shell) tellPress(sl ui.Element, press func(down, letGo bool)) {
	hold := s.slideHold()
	down := false
	begin := func() {
		if !down {
			down = true
			hold(true)
			press(true, false)
		}
	}
	end := func(letGo bool) {
		if down {
			down = false
			press(false, letGo)
			hold(false)
		}
	}
	s.pressGone(&down, press)
	sl.OnPressOutside(func() { end(false) })
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress, ui.PointerMove:
			// Only a press has moves.
			if ev.Button == 0 {
				begin()
				s.slideMoved()
			}
		case ui.PointerRelease:
			end(true)
		case ui.PointerCancel:
			end(false)
		}
	})
}

// pressGone tells press that the press on a slider that goes while it is
// held, as down says, ended, not let go of: a slider gone tells no release.
// It comes after what removed the slider, as slideHold's save does.
func (s *shell) pressGone(down *bool, press func(down, letGo bool)) {
	if press == nil {
		return
	}
	ui.OnCleanup(func() {
		s.update(func() {
			if *down {
				*down = false
				press(false, false)
			}
		})
	})
}
