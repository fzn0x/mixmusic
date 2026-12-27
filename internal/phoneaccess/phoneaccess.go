// Package phoneaccess goes along with a phone's screen reader, a native
// module of MixMusic's own (#1665): on Android, in kotlin/, it tells where in
// the window TalkBack goes, and has it go elsewhere.
//
// MyGo gives TalkBack the window's elements as one flat list, none of which
// scrolls, so that a swipe past the last one in view went on to the player
// bar. The module goes once MyGo's lists scroll for TalkBack themselves
// (egoist/mygo#4575).
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phoneaccess_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phoneaccess

import "github.com/egoist/mygo"

// Stop is an element that the screen reader went to, in DIPs of the window's
// view.
type Stop struct {
	X, Y, W, H float64
	// Holds is set for one that only holds others, as a list or a named part
	// of a page, which the reader goes to before what it holds.
	Holds bool
}

// Reader is the phone's screen reader, as TalkBack.
//
//mygo:mainthread
//mygo:native
type Reader interface {
	// Follow calls went from now on as the reader goes to an element of win,
	// and once a finger that explores the screen leaves it, on the element it
	// went to last; and turn as the reader, or another service such as Switch
	// Access, asks to scroll on, or back.
	Follow(win *mygo.Window, went func(at Stop), turn func(back bool)) error
	// Land has the reader go to what is at x, y of win once what the window
	// scrolls just then is there.
	Land(win *mygo.Window, x, y float64) error
}
