package diag

import "runtime/debug"

// Rest hands back the memory the process holds but doesn't use: Go's heap
// is collected and its free pages go back to the system, and, with trim
// set, on Windows every page leaves the working set, Task Manager's number,
// until it is read again. A page read again comes back from the system's
// own lists, without the disk, while the computer has the memory for it:
// what goes on running reads back its own pages at once, and the rest
// wait there. It takes a collection of the heap and a moment of the
// system's.
func Rest(trim bool) {
	debug.FreeOSMemory()
	if trim {
		trimWorkingSet()
	}
}
