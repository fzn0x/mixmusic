package main

import (
	"github.com/egoist/mygo/ui"
)

// statePages1 is the shell's state of Home, Explore, Search and the Library, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePages1 struct {
	// homePivotSig, homeEditSig and homeResetSig back homePivot,
	// homeEditing and homeResetting.
	homePivotSig *ui.Signal[int]
	homeEditSig  *ui.Signal[bool]
	homeResetSig *ui.Signal[bool]
}

// signalOf makes *p, a signal of v, as it is first asked for.
func signalOf[T comparable](p **ui.Signal[T], v T) *ui.Signal[T] {
	if *p == nil {
		*p = ui.NewSignal(v)
	}
	return *p
}

// homePivot is the pivot of Home chosen, as its index among the pivots
// shown (home.go).
func (s *shell) homePivot() *ui.Signal[int] { return signalOf(&s.homePivotSig, 0) }

// homeEditing is whether Home shows as the user edits it (homeedit.go).
func (s *shell) homeEditing() *ui.Signal[bool] { return signalOf(&s.homeEditSig, false) }

// homeResetting is whether Edit home asks to reset Home.
func (s *shell) homeResetting() *ui.Signal[bool] { return signalOf(&s.homeResetSig, false) }
