package main

import (
	"github.com/egoist/mygo/ui"
)

// statePages2 is the shell's state of Stats, podcasts, downloads, remote and the rooms, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePages2 struct {
	// remoteN backs remoteVer.
	remoteN *ui.Signal[int]
	// remoteSeek, remoteVol and remoteCodeIn are the remote page's seek
	// bar (in seconds), its volume and the code typed there: they outlive
	// the page's parts made again.
	remoteSeek, remoteVol *ui.Signal[float64]
	remoteCodeIn          *ui.Signal[string]
	// remoteAddr is the phone's box of an address.
	remoteAddr *ui.Signal[string]
}

// remoteSeekSig is the remote page's seek bar's value, in seconds.
func (s *shell) remoteSeekSig() *ui.Signal[float64] {
	if s.remoteSeek == nil {
		s.remoteSeek = ui.NewSignal(0.0)
	}
	return s.remoteSeek
}

// remoteVolSig is the remote page's volume, from 0 to 1.
func (s *shell) remoteVolSig() *ui.Signal[float64] {
	if s.remoteVol == nil {
		s.remoteVol = ui.NewSignal(0.0)
	}
	return s.remoteVol
}

// remoteCodeText is the code typed on the remote page.
func (s *shell) remoteCodeText() *ui.Signal[string] {
	if s.remoteCodeIn == nil {
		s.remoteCodeIn = ui.NewSignal("")
	}
	return s.remoteCodeIn
}

// remoteAddrText is the address typed on the phone's Remote control page.
func (s *shell) remoteAddrText() *ui.Signal[string] {
	if s.remoteAddr == nil {
		s.remoteAddr = ui.NewSignal("")
	}
	return s.remoteAddr
}

// remoteVer counts what remote control told (the dialogs of the pairing
// codes and of the asks follow it): followRemote calls remoteChanged as
// the app tells.
func (s *shell) remoteVer() *ui.Signal[int] {
	if s.remoteN == nil {
		s.remoteN = ui.NewSignal(0)
	}
	return s.remoteN
}

// remoteChanged counts a change of remote control, on the main thread.
func (s *shell) remoteChanged() { s.remoteVer().Set(s.remoteVer().Peek() + 1) }
