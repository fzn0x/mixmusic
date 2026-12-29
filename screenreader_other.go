//go:build !windows && (!darwin || ios)

package main

// systemReaderRuns is whether a screen reader runs, once something reads the
// window: on Linux little else does, and the desktop tells only of an Orca that
// its own settings started.
func systemReaderRuns() bool { return true }
