//go:build !linux

package app

// lowerThreadPriority leaves the thread's priority as it is: Windows and
// macOS run a thread of lower priority only while those above it wait, and
// a busy computer would hold it back long enough for the Go runtime,
// which stops each thread now and then, to hold the whole app up with it.
// The measures pace themselves instead (fileloudness.go).
func lowerThreadPriority() {}
