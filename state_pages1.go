package main

// statePages1 is the shell's state of Home, Explore, Search and the Library, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePages1 struct{}
