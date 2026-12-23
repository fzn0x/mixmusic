package main

// stateSettings is the shell's state of Settings and the accounts, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateSettings struct{}
