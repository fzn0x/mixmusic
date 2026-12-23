package main

// stateDialogs is the shell's state of the dialogs of backups, exports, imports and tags, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateDialogs struct{}
