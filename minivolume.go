package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// miniVolumeLinger is how long the mini player's volume slider stays once
// nothing holds it: long enough for the pointer to cross from the button
// to it.
const miniVolumeLinger = 400 * time.Millisecond

// miniVolumeState is what the mini player's volume keeps from frame to
// frame: whether its slider shows, and when it goes once nothing holds it;
// hush is set when Escape or a press elsewhere closed it, which keeps it
// closed until the pointer and the focus leave the button; inSlider is set
// when the pointer is over the slider, or it is dragged or has the
// keyboard's focus.
type miniVolumeState struct {
	open, hush, inSlider bool
	until                time.Time
}

// miniVolume is the mini player's volume, which has no room for the player
// bar's slider: a button that mutes and unmutes as the player bar's does,
// over which the wheel turns the volume, and a small slider above it. The
// slider shows while the pointer is over the button or it, while it is
// dragged, and while the keyboard's focus is on either, which Tab moves
// from the button to it; it goes a moment after.
func (s *shell) miniVolume() {
	c := ui.Current()
	k := &s.lk
	name, label := muteOf(s.st)
	b := s.wheelVolume(s.untippedIconButton("mini-mute", name, label, false, 16))
	b.OnClick(func() {
		s.p.ToggleMute()
	})
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(b, "slider", func() miniVolumeState { return miniVolumeState{} })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hold := b.Hovered() || b.FocusVisible() || st.inSlider
	switch {
	case !hold:
		st.hush = false
		if !st.open {
			break
		}
		now := c.Now()
		if st.until.IsZero() {
			st.until = now.Add(miniVolumeLinger)
		}
		if left := st.until.Sub(now); left > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(left)
		} else {
			st.open = false
		}
	case !st.hush:
		st.open, st.until = true, time.Time{}
	}
	open, focused := st.open, false
	st.inSlider = false
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.open in a *ui.Signal and pass it
	ui.PopoverBase(b, &st.open, func(panel ui.Element) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MarginY is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		panel.AttachTo(b, style.AnchorTopEnd, style.AnchorBottomEnd).MarginY(4).Padding(4, 10).Radius(k.radiusSm).
			Background(k.raised).Border(1, k.border).Shadow(0, 8, 24, -8, style.RGBA(0, 0, 0, 0.45))
		s.wheelVolume(panel)
		panel.Children(func() {
			// The slider fills from the left in every language; the panel
			// opens at the button's end all the same.
			ui.Row().Direction(ui.LeftToRight).Children(func() {
				v := s.st.Volume
				if s.st.Muted {
					v = 0
				}
				// A click leaves the focus where it was, as the player bar's
				// does: the slider closes once the pointer leaves it.
				// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
				slider := ui.Slider(&v, 0, 1).Key("mini-volume").Style(style.Width(112)).KeepFocus().Label(locales.VolumeCurveGroup())
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if slider.Changed() {
					s.p.SetVolume(v)
				}
				// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
				_, _, held := slider.Dragged()
				focused = slider.Focused()
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				st.inSlider = panel.Hovered() || held || slider.FocusVisible()
			})
		})
	})
	if open && !st.open {
		st.hush = true
		// Escape gives the focus back to the button. MyGo would give it to
		// what had it as the overlay opened, which it may take from a tip
		// that showed in the overlay's place before, as Tab passed by.
		if focused {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			b.Focus()
		}
	}
}
