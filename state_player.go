package main

// statePlayer is the shell's state of the player bar, now playing and the queue, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePlayer struct{}
