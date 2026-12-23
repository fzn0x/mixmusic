package main

// stateWindows is the shell's state of the mini, notch, floating and full-screen windows, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateWindows struct{}
