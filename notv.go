//go:build !tv

package main

// tvBuild tells that this is the TV build (tv.go, #1013): it isn't.
const tvBuild = false

// television tells whether the device is a TV: only the TV build asks.
// Tests set it.
var television = func() bool { return false }
