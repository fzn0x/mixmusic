// Package phoneaccess goes along with a phone's screen reader, a native
// module of MixMusic's own: on Android, in kotlin/, it tells where in the
// window TalkBack goes, and has it go elsewhere (#1665), and on iPhones and
// iPads, in swift/, where VoiceOver goes (#1666).
//
// MyGo gives TalkBack the window's elements as one flat list, none of which
// scrolls, so that a swipe past the last one in view went on to the player
// bar. The Kotlin goes once MyGo's lists scroll for TalkBack themselves
// (egoist/mygo#4575).
//
// VoiceOver goes on to those past the edge, which nothing brought into view,
// and took the page for what a finger touched in it. The Swift leaves the
// scrolling by three fingers to MyGo from the release on that does it
// (egoist/mygo#4574). It goes once MyGo also scrolls to a row of a list on a
// page, and a touch finds what is on top.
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
	// Still is set where the window is to stay as it is: a finger is there, or
	// nothing scrolls the element, as a tab's. It is VoiceOver's alone.
	Still bool
	// Part is where the part of the window that holds the element shows it, as
	// the page, the side panel's list or a menu. It is of no size where that
	// isn't known, as with TalkBack.
	Part Box
}

// Box is a place in the window's view, in DIPs.
type Box struct{ X, Y, W, H float64 }

// Reader is the phone's screen reader, as TalkBack.
//
//mygo:mainthread
//mygo:native
type Reader interface {
	// Follow calls went from now on as the reader goes to an element of win,
	// and once a finger that explores the screen leaves it, on the element it
	// went to last; and turn as the reader, or another service such as Switch
	// Access, asks to scroll on, or back. From then on a touch of VoiceOver finds
	// what is on top.
	Follow(win *mygo.Window, went func(at Stop), turn func(back bool)) error
	// Land has the reader go to what is at x, y of win once what the window
	// scrolls just then is there. VoiceOver stays at what it was at, or goes to
	// what Follow's turn brought there, wherever x, y is.
	Land(win *mygo.Window, x, y float64) error
}
