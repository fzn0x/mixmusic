package main

// stateCoreB is the shell's state of the window's chrome and shared lists (core-B), which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateCoreB struct{}
