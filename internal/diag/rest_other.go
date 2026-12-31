//go:build !windows

package diag

// trimWorkingSet does nothing where the system counts no working set to
// trim: Go's free pages, given back, are what leaves.
func trimWorkingSet() {}
