package main

// statePhone is the shell's state of the phone's and the tablet's shell, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePhone struct {
	// read is how the window goes along with a phone's screen reader
	// (readalong.go).
	read readState
}
