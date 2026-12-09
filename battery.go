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
	return s.set.LighterOnBattery && s.svc.System.OnBattery()
}

// still tells whether what moves on its own holds still: while the
// computer asks for less motion, or while saving. What moves only as it is
// touched, as springs and pull to refresh, follows Reduced motion alone.
func (s *shell) still(c *ui.Context) bool {
	return c.Preferences().ReduceMotion || s.saving()
}

// animate asks for the next frame of a drawing that keeps moving: at every
// frame of the display, or while saving at most batteryFrames a second.
func (s *shell) animate(p *ui.Painter) {
	if s.saving() {
		p.AnimationFrameRate(batteryFrames)
		return
	}
	p.AnimationFrame()
}
