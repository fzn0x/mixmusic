package main

// The memory and the battery of a phone (#907). Phones end an app that
// keeps too much memory: as the system runs short, the windows let go of
// what they can make again (freeMemory), and MyGo of its own caches after
// them. Desktops never say so. Phones draw no blur of what shows under a
// panel, nor glow (phoneEffects), which cost the GPU about three times a
// frame without them, and a large blur 130 MB (#764). The visualizer
// pauses with the screen off by itself: it asks the engine for its bars
// as a frame paints, and no frame paints while the screen is off.

import (
	"github.com/egoist/mygo"
)

// onMemoryWarning has fn run on the main thread as the system runs short of
// memory; tests replace it.
var onMemoryWarning = func(fn func()) (off func()) { return mygo.App.OnMemoryWarning(fn) }

// watchMemory has the windows let go of what they can make again as the
// system runs short of memory, until the shell stops.
func (s *shell) watchMemory() {
	s.stop = append(s.stop, onMemoryWarning(func() { s.update(s.freeMemory) }))
}

// freeMemory lets go of what the windows can make again: the artwork the
// last frame didn't show, and the GIFs of the covers it didn't build. What
// shows stays, and what showed before loads again from the disk as it
// shows again.
func (s *shell) freeMemory() {
	s.art.trim()
	s.moving.trim()
}

// trim lets go of the GIFs the last frame didn't build, but those that
// decode.
func (m *movingCovers) trim() {
	for url, g := range m.m {
		if !g.loading && g.built.Before(m.frameAt) {
			delete(m.m, url)
		}
	}
}

// phoneEffects are fx as a phone, a tablet or a TV draws them: no blur of what
// shows under the dialogs and panels, which show their colour instead,
// nor the glow of the titles (#907). Nor what gives the titles other
// widths, as a theme there changes the colours alone (themeFaces).
func phoneEffects(fx effects) effects {
	fx.blur, fx.glow = 0, 0
	fx.italic, fx.prompt = false, false
	return fx
}
