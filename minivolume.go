package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// miniVolumeLinger is how long the mini player's volume slider stays once
// nothing holds it: long enough for the pointer to cross from the button
// to it.
const miniVolumeLinger = 400 * time.Millisecond

// miniVolume is the mini player's volume, which has no room for the player
// bar's slider: a button that mutes and unmutes as the player bar's does,
// over which the wheel turns the volume, and a small slider above it. The
// slider shows while the pointer is over the button or it, while it is
// dragged, and while the keyboard's focus is on either, which Tab moves
// from the button to it; it goes a moment after. Escape or a press
// elsewhere that closes it keeps it closed until the pointer and the
// focus leave the button.
func (s *shell) miniVolume() {
	c := ui.Current()
	k := &s.lk
	b := s.wheelVolume(s.untippedIconButtonLive("mini-mute",
		func() string { name, _ := muteOf(s.play.Get()); return name },
		func() string { _, label := muteOf(s.play.Get()); return label }, never, 16))
	b.OnClick(func() {
		s.p.ToggleMute()
	})
	open := ui.NewSignal(false)
	// What holds the slider open: the pointer on the button or the slider,
	// a drag, and the keyboard's focus on either.
	onButton, onPanel, held, focus := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	b.OnHover(onButton.Set)
	hold := func() bool { return onButton.Get() || b.FocusVisible() || onPanel.Get() || held.Get() || focus.Get() }
	hush, focused := false, false
	var leave func()
	ui.Watch(hold, func(on, _ bool) {
		if leave != nil {
			leave()
			leave = nil
		}
		if on {
			if !hush {
				open.Set(true)
			}
			return
		}
		hush = false
		if open.Peek() {
			leave = c.After(miniVolumeLinger, func() {
				leave = nil
				open.Set(false)
			})
		}
	})
	ui.OnCleanup(func() {
		if leave != nil {
			leave()
		}
	})
	ui.Watch(open.Get, func(now, was bool) {
		if !was || now {
			return
		}
		// Closed by Escape or a press elsewhere, not by the pointer leaving.
		if hold() {
			hush = true
		}
		// Escape gives the focus back to the button. MyGo would give it to
		// what had it as the overlay opened, which it may take from a tip
		// that showed in the overlay's place before, as Tab passed by.
		if focused {
			focused = false
			b.Focus()
		}
	})
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panel.Style(style.MarginY(4), style.Padding(4, 10), style.Radius(k.radiusSm), style.Background(k.raised), style.BorderWidth(1), style.BorderColor(k.border),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -8, Color: style.RGBA(0, 0, 0, 0.45)}))
		s.wheelVolume(panel)
		panel.OnHover(onPanel.Set)
		panel.Children(func() {
			// The slider fills from the left in every language; the panel
			// opens at the button's end all the same.
			ui.Row().Direction(ui.LeftToRight).Children(func() {
				v := ui.NewSignal(volumeShown(s.play.Peek()))
				ui.Watch(func() float64 { return volumeShown(s.play.Get()) }, func(x, _ float64) { v.Set(x) })
				// A click leaves the focus where it was, as the player bar's
				// does: the slider closes once the pointer leaves it.
				slider := ui.Slider(v, 0, 1).Key("mini-volume").Style(style.Width(112)).KeepFocus().Label(locales.VolumeCurveGroup())
				slider.OnChange(func() {
					s.p.SetVolume(v.Peek())
				})
				slider.OnPress(held.Set)
				slider.OnFocus(func(in bool) {
					if open.Peek() {
						focused = in
					}
					focus.Set(in && slider.FocusVisible())
				})
				ui.OnCleanup(func() {
					held.Set(false)
					onPanel.Set(false)
					focus.Set(false)
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End})
}

// volumeShown is the volume the mini player's slider shows: none while
// muted.
func volumeShown(st player.State) float64 {
	if st.Muted {
		return 0
	}
	return st.Volume
}
