package main

import "runtime"

// The mini player on iPad (#913): a window of the system's own, beside
// MixMusic's and other apps', in Split View, Slide Over or Stage Manager
// (ios.multipleWindows in mygo.config.ts, WindowOptions.OwnScene). A
// phone has none, as it would cover the screen, and Android's tablets show
// one window of MixMusic's, splitting the screen with other apps by
// themselves.

// deviceOS is the system MixMusic runs on, which tests set.
var deviceOS = runtime.GOOS

// miniScene reports whether the mini player opens in a window of the
// system's own: on an iPad, iOS on a screen as wide as a tablet's at its
// narrowest, whatever MixMusic's own window takes of it.
func miniScene() bool {
	if deviceOS != "ios" {
		return false
	}
	w, h, ok := screenSize()
	return ok && min(w, h) >= phoneWidth
}

// hasMini reports whether this device shows the mini player: a computer,
// or an iPad.
func hasMini() bool { return !onPhone || miniScene() }
