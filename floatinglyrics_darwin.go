//go:build darwin && !ios

package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// keepKeyboardAway has a click on the floating lyrics leave the keyboard
// in the app it is in: their window, MyGo's nonactivating panel, becomes
// the key window only for a control that needs the keys, which none of
// theirs does. And it has the view MyGo draws in hear the pointer
// whichever app is active, for the toolbar that shows under it, as the
// player around the notch does (notch_darwin.go). Main thread.
func keepKeyboardAway(w *mygo.Window) {
	ns := objc.ID(w.NativeHandle())
	if ns == 0 {
		return
	}
	withPool(func() {
		ns.Send(sel("setBecomesKeyOnlyIfNeeded:"), true)
		trackAlways(ns)
	})
}
