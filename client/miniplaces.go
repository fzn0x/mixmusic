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

// The mini player's video window (#685) keeps its own size and place, apart
// from the player's: the window's own state, under "mini", is that of the
// mode it closed in, and the other mode's is kept beside it, as the
// player's, under "mini-place", and the video window's, under
// "mini-video". The sizes are at 100%, as the shapes' are.
const (
	miniPlaceKey = "mini-place"
	miniVideoKey = "mini-video"
)

// miniPlaces are the places the player and its video window were left at,
// by the key they are kept under.
var miniPlaces struct {
	sync.Mutex
	by map[string]mygo.WindowState
}

// keepMiniPlace remembers that the window under key was left at r, a
// content of the screen's DIPs, at the zoom z.
func keepMiniPlace(key string, r mygo.Rectangle, z float64) {
	if z <= 0 {
		z = 1
	}
	miniPlaces.Lock()
	defer miniPlaces.Unlock()
	if miniPlaces.by == nil {
		miniPlaces.by = map[string]mygo.WindowState{}
	}
	miniPlaces.by[key] = mygo.WindowState{X: r.X, Y: r.Y, Width: int(math.Round(float64(r.Width) / z)), Height: int(math.Round(float64(r.Height) / z))}
}

// keptMiniPlace is the place the window under key was left at, its size at
// the zoom z, and whether it was left anywhere.
func keptMiniPlace(key string, z float64) (mygo.Rectangle, bool) {
	if z <= 0 {
		z = 1
	}
	miniPlaces.Lock()
	defer miniPlaces.Unlock()
	st, ok := miniPlaces.by[key]
	if !ok {
		return mygo.Rectangle{}, false
	}
	return mygo.Rectangle{X: st.X, Y: st.Y, Width: int(math.Round(float64(st.Width) * z)), Height: int(math.Round(float64(st.Height) * z))}, true
}

// loadMiniSizes takes the sizes the shapes kept, and the places of the
// player and its video window, from the states read.
func loadMiniSizes(states map[string]mygo.WindowState) {
	miniPlaces.Lock()
	for _, key := range []string{miniPlaceKey, miniVideoKey} {
		st, ok := states[key]
		if !ok || st.Width <= 0 || st.Height <= 0 {
			continue
		}
		if miniPlaces.by == nil {
			miniPlaces.by = map[string]mygo.WindowState{}
		}
		// What this run kept is newer.
		if _, kept := miniPlaces.by[key]; !kept {
			miniPlaces.by[key] = st
		}
	}
	miniPlaces.Unlock()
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

// withMiniSizes is the states with the sizes of the shapes in them, and the
// places of the player and its video window. With no states, as "Reset
// settings" saves, they go too.
func withMiniSizes(states map[string]mygo.WindowState) map[string]mygo.WindowState {
	miniPlaces.Lock()
	if len(states) == 0 {
		miniPlaces.by = nil
	}
	for key, st := range miniPlaces.by {
		states[key] = st
	}
	miniPlaces.Unlock()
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
