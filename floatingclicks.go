package main

import "github.com/egoist/mygo"

// letClicksThrough has the window of the floating lyrics let every click
// through to the windows under it while locked, or take them again
// (#607). MyGo makes it transparent to the mouse: layered and
// WS_EX_TRANSPARENT on Windows, ignoresMouseEvents on macOS, and an empty
// input shape on Linux, X11's SHAPE and Wayland's input region alike
// (#606). The lock alone goes through here, so a system that needs more
// adds it in this one place. Tests replace it.
var letClicksThrough = func(win *mygo.Window, locked bool) { win.SetIgnoreMouseEvents(locked) }
