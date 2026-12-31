//go:build !windows

package diag

// trimWorkingSet does nothing where no call trims what the system counts:
// Go's free pages, given back, are what leaves.
func trimWorkingSet() {}
