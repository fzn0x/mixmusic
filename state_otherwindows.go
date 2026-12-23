package main

// This file isn't state_windows.go: Go builds a file of that name for
// Windows alone.

import (
	"github.com/egoist/mygo/ui"
)

// stateWindows is the shell's state of the mini, notch, floating and full-screen windows, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateWindows struct {
	// miniN backs miniTick.
	miniN *ui.Signal[int]
	// miniMoving is the frame loop that moves the mini player's window while
	// its panel opens or closes (moveMini).
	miniMoving *ui.FrameLoop
	// miniSettling cancels the wait for the window's size to rest
	// (settleMini).
	miniSettling func()
	// fullN and screenN back fullSig and screenSig.
	fullN, screenN *ui.Signal[bool]
	// fullColN, fullHoldN back fullColumnSig and fullHoldSig.
	fullColN, fullHoldN *ui.Signal[int]
}

// fullColumnSig is what the full-screen player's column shows
// (s.full.column, for the handlers).
func (s *shell) fullColumnSig() *ui.Signal[int] {
	if s.fullColN == nil {
		s.fullColN = ui.NewSignal(int(s.full.column))
	}
	return s.fullColN
}

// fullHoldSig counts the controls the full-screen player keeps shown by
// the keyboard's focus (fullHold).
func (s *shell) fullHoldSig() *ui.Signal[int] {
	if s.fullHoldN == nil {
		s.fullHoldN = ui.NewSignal(0)
	}
	return s.fullHoldN
}

// miniTick counts the changes of the mini player's plain state (s.mini)
// that its parts show: the panel, the window's move, the shape, the video
// window. The frame of the mini player follows it (miniFrame).
func (s *shell) miniTick() *ui.Signal[int] {
	if s.miniN == nil {
		s.miniN = ui.NewSignal(0)
	}
	return s.miniN
}

// miniChanged tells the mini player's parts that its plain state changed:
// on the main thread, as a handler runs.
func (s *shell) miniChanged() {
	t := s.miniTick()
	t.Set(t.Peek() + 1)
}

// fullSig is whether the full-screen player is open, which the main
// window's parts follow (fullplayer.go): s.full.open, for the handlers.
func (s *shell) fullSig() *ui.Signal[bool] {
	if s.fullN == nil {
		s.fullN = ui.NewSignal(s.full.open)
	}
	return s.fullN
}

// screenSig is whether the main window is in full screen: s.screen.on, for
// the parts that follow it (fullscreen.go).
func (s *shell) screenSig() *ui.Signal[bool] {
	if s.screenN == nil {
		s.screenN = ui.NewSignal(s.screen.on)
	}
	return s.screenN
}
