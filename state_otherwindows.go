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
	// glassToasts is whether the window's toasts are the Glass layout's
	// (computerToasts).
	glassToasts bool
	// topBlurs is whether the glass under the top bar blurs the pages, as its
	// last frame painted (topGlass).
	topBlurs *ui.Signal[bool]
	// keyed is whether the window's last input was a key, not a press, while
	// pages run under the bars (pageKeys), and frames counts its frames then.
	keyed  bool
	frames int
	// focused is what of a page had the focus last (keepsClear), and focusLeft
	// how many frames on it comes out from under the bars, 0 for not at all
	// (clearsFocus).
	focused   ui.Element
	focusLeft int
	// clearNext is what each frame calls until it brought another part of the
	// page out from under them (scrollTo), if any.
	clearNext func() bool
	// draggedOn is whether a row is dragged (dragged).
	draggedOn *ui.Signal[bool]
	// overInner is where the scroller of its own in the page that the pointer
	// is over is scrolled to, nil for none (keysScroll).
	overInner *ui.Signal[*ui.ScrollState]
	// focusIn reports whether something in the window has the focus.
	focusIn func() bool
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
