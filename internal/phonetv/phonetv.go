// Package phonetv is MixMusic on Android TV and Google TV (#1013), a native
// module of MixMusic's own, in kotlin/, which only the TV build takes
// (tv.go, the build tag tv): its manifest (kotlin/src/main) shows MixMusic
// on the TV's home screen, with its banner, and asks for no touchscreen;
// Screen tells whether the device is a TV; Remote has its remote press and
// move the focus (#1014).
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phonetv_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phonetv

// Screen is the device's screen, as Android tells it.
//
//mygo:native
type Screen interface {
	// Television tells whether the device is a TV: Android's UI mode is
	// UI_MODE_TYPE_TELEVISION.
	Television() (bool, error)
}

// Remote is a TV's remote (#1014), in MixMusic's window: MyGo takes no
// key of a remote's OK, and moves the focus by Tab.
//
//mygo:mainthread
//mygo:native
type Remote interface {
	// Start has the remote's OK, and a game pad's A, press as Enter does,
	// from now on.
	Start() error
	// Tab presses Tab, or Shift+Tab when back.
	Tab(back bool) error
}
