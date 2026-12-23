package main

import "github.com/egoist/mygo/ui"

// batteryFrames is the most frames a second that what keeps moving on
// battery asks for: the visualizer, and the drawings of plugins that
// animate (#675).
const batteryFrames = 15

// saving tells whether the effects ease off: the computer runs on battery
// and Lighter on battery is on in Settings › Appearance. MixMusic's
// app follows the power (internal/app/power.go) and tells the windows when
// it changes, which read it again.
func (s *shell) saving() bool {
	if s.saves == nil { // a shell of no window
		return s.savesNow()
	}
	return s.saves.Get()
}

// savesNow is whether effects ease off, as the settings and the power are
// now: refresh reads it, as either changes.
func (s *shell) savesNow() bool { return s.set.LighterOnBattery && s.svc.System.OnBattery() }

// still tells whether what moves on its own holds still: while the
// computer asks for less motion, or while saving. What moves only as it is
// touched, as springs and pull to refresh, follows Reduced motion alone.
func (s *shell) still() bool {
	c := ui.Current()
	return c.Preferences().ReduceMotion || s.saving()
}

// animate asks for the next frame of a drawing that keeps moving: at every
// frame of the display, or while saving at most batteryFrames a second.
func (s *shell) animate(p *ui.Painter) {
	if s.saving() {
		askFrames(p, batteryFrames)
		return
	}
	askFrames(p, 0)
}

// askFrames asks p for the next frame, at fps frames a second at most, or
// at every frame of the display for 0. It is a variable for tests, which
// can't see the rate of a window's frames.
var askFrames = func(p *ui.Painter, fps float32) {
	if fps > 0 {
		p.AnimationFrameRate(fps)
		return
	}
	p.AnimationFrame()
}
