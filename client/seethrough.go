package main

// The see-through sidebar of the Glass layout (#1716): where the system has a
// material for it, the desktop and the windows behind MixMusic's show through
// the rail, blurred, from the window's top to its foot, as they do in the
// system's own apps. The ground then lies behind the rest of the window alone,
// and the player bar starts beside the rail. Elsewhere, as on Linux, before
// Windows 11 22H2, and on Windows until the next start after the layout was
// chosen, the rail is a pane over the ground.

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// railMargin is the room around the rail where it is a pane.
const railMargin = 8

// windowMaterial is what is behind a window of the Glass layout, or not, on
// goos.
func windowMaterial(goos string, glass bool) mygo.Vibrancy {
	switch {
	case !glass:
		return mygo.VibrancyNone
	case goos == "windows":
		return mygo.VibrancyAcrylic
	case goos == "darwin":
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}

// materialShows tells whether the system shows a material behind the window. It
// is a variable for tests, whose windows have none.
var materialShows = func(c *ui.Context) bool { return c.Vibrancy().Get() }

// seeThrough tells whether the rail shows what is behind the window: not while
// the computer asks for less transparency, or saves its battery, nor in a window
// that leaves the player bar, which is beside it then, less than the room its
// buttons need. A binding follows it.
func (s *shell) seeThrough() bool {
	s.prefs.Get()
	c := ui.Current()
	return s.main && s.lk.glass && s.underBars() && !s.set.Background.Shows() && !c.Preferences().ReduceTransparency && !s.saving() && c.Size().Get().Width-s.railWidth() >= tabletWidth && materialShows(c)
}

// railSide is the room the rail takes from the window's left and right, where
// it is see-through: none else.
func (s *shell) railSide() (left, right float32) {
	if !s.seeThrough() {
		return 0, 0
	}
	if s.prefs.Get().SwapSides != (lineWay() == ui.RightToLeft) {
		return 0, s.railWidth()
	}
	return s.railWidth(), 0
}

// beside is r, the window's box, without the see-through rail, while it shows.
func (s *shell) beside(r ui.Rect) ui.Rect {
	if s.full.open {
		return r
	}
	side := ui.Untrack(func() [2]float32 { l, r := s.railSide(); return [2]float32{l, r} })
	r.X, r.W = r.X+side[0], r.W-side[0]-side[1]
	return r
}

// railGlass gives rail, the sidebar, its place in the Glass layout: see-through
// from the window's top to its foot, or a pane over the ground.
func (s *shell) railGlass(rail ui.Element) {
	k := &s.lk
	tint, line := k.bg.Alpha(0.3), style.RGBA(255, 255, 255, 0.07)
	if !k.dark {
		tint, line = style.RGBA(255, 255, 255, 0.35), style.RGBA(0, 0, 0, 0.08)
	}
	rail.Style(style.Dynamic(func() style.Attr {
		// Its edge towards the pages has the line, and its other one the room.
		start, end := float32(0), float32(1)
		if s.prefs.Get().SwapSides {
			start, end = end, start
		}
		if s.seeThrough() {
			return style.Of(style.Background(tint), style.BorderWidth(style.Pad(0, end, 0, start).Logical()), style.BorderColor(line))
		}
		return style.Of(style.Margin(style.Pad(railMargin, railMargin*start, s.footRoom()+railMargin, railMargin*end).Logical()), style.Radius(22), glassRim(k.dark))
	}))
}
