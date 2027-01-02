//go:build !(windows && (amd64 || arm64))

package output

// TakesExclusive reports whether the device id takes a stereo stream at
// rate to itself: here it isn't known, and it doesn't.
func TakesExclusive(id string, rate int) bool { return false }
