package app

import "runtime"

// onPhone tells whether MixMusic runs on a phone or a tablet here. Tests
// set it to try what phones show.
var onPhone = phoneOS(runtime.GOOS)

// OnPhone tells whether MixMusic runs on a phone or a tablet, for the
// windows to leave out what belongs to computers (docs/architecture/phones.md).
func OnPhone() bool { return onPhone }

// phoneOS tells whether goos is the system of a phone or a tablet: iOS,
// which Go names iPadOS too, or Android.
func phoneOS(goos string) bool { return goos == "ios" || goos == "android" }
