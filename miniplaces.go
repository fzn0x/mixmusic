package main

import (
	"math"
	"sync"

	"github.com/egoist/mygo"
)

// What the windows' states keep of the mini player's shapes (#608): the
// window's own state, under "mini", is the shape it has, as it was before
// the shapes; each shape also keeps the size it was last given, under
// "mini-strip", "mini-bar" and "mini-card" in the same file, which the
// window takes as another shape is picked: a window picked into a shape
// stays where it is, at the size that shape had. The sizes are at 100%, so
// that a change of the zoom between them leaves them right.

// miniSizes are the sizes the shapes were given, in the order they were
// kept, by the shape's name.
var miniSizes struct {
	sync.Mutex
	by map[string][2]float32
}

// miniSizeKey is the key of the window states under which a shape keeps
// its size.
func miniSizeKey(shape string) string { return "mini-" + cleanShape(shape) }

// keepMiniSize remembers that a shape was given a player w wide and h
// high, at 100%.
func keepMiniSize(shape string, w, h float32) {
	miniSizes.Lock()
	defer miniSizes.Unlock()
	if miniSizes.by == nil {
		miniSizes.by = map[string][2]float32{}
	}
	miniSizes.by[cleanShape(shape)] = [2]float32{w, h}
}

// keptMiniSize is the size a shape was given last, at 100%, and whether it
// was given one.
func keptMiniSize(shape string) (w, h float32, ok bool) {
	miniSizes.Lock()
	defer miniSizes.Unlock()
	size, ok := miniSizes.by[cleanShape(shape)]
	return size[0], size[1], ok
}

// loadMiniSizes takes the sizes the shapes kept from the states read.
func loadMiniSizes(states map[string]mygo.WindowState) {
	miniSizes.Lock()
	defer miniSizes.Unlock()
	for _, shape := range []string{"strip", "bar", "card"} {
		st, ok := states[miniSizeKey(shape)]
		if !ok || st.Width <= 0 || st.Height <= 0 {
			continue
		}
		if miniSizes.by == nil {
			miniSizes.by = map[string][2]float32{}
		}
		// What this run kept is newer.
		if _, kept := miniSizes.by[shape]; !kept {
			miniSizes.by[shape] = [2]float32{float32(st.Width), float32(st.Height)}
		}
	}
}

// withMiniSizes is the states with the sizes of the shapes in them. With no
// states, as "Reset settings" saves, the sizes go too.
func withMiniSizes(states map[string]mygo.WindowState) map[string]mygo.WindowState {
	miniSizes.Lock()
	defer miniSizes.Unlock()
	if len(states) == 0 {
		miniSizes.by = nil
		return states
	}
	for shape, size := range miniSizes.by {
		states[miniSizeKey(shape)] = mygo.WindowState{Width: int(math.Round(float64(size[0]))), Height: int(math.Round(float64(size[1])))}
	}
	return states
}
