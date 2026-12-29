//go:build (!darwin && !(windows && (amd64 || arm64))) || ios

package main

import "github.com/egoist/mygo"

// keepKeyboardAway does nothing here. On Linux, MyGo makes the floating
// lyrics, frameless, on top and out of the taskbar, a surface of the layer
// shell under Wayland, which takes the keyboard only when clicked; under
// X11 the window manager may give it the keyboard at a click.
func keepKeyboardAway(*mygo.Window) {}
