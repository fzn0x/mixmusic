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
	// remotesWere is what remotesListed told last.
	remotesWere string
	// roomsWere is whether roomsShown told so last.
	roomsWere bool
	// remoteSeek, remoteVol and remoteCodeIn are the remote page's seek
	// bar (in seconds), its volume and the code typed there: they outlive
	// the page's parts made again.
	remoteSeek, remoteVol *ui.Signal[float64]
	remoteCodeIn          *ui.Signal[string]
	// remoteHolds backs remoteHeld.
	remoteHolds *ui.Signal[int]
	// remoteAddr is the phone's box of an address.
	remoteAddr *ui.Signal[string]
	// roomsN backs roomsVer; roomCode, roomLink, roomAddr and roomAddrCode
	// are what the rooms' pages hold typed.
	roomsN                                        *ui.Signal[int]
	roomCode, roomLink, roomAddr, roomAddrCodeSig *ui.Signal[string]
	// installID backs installAsk.
	installID *ui.Signal[string]
	// statsPick and recapPickSig back statsPicked and recapPicked.
	statsPick, recapPickSig *ui.Signal[int]
	// statsTable and tasteOpen are whether the stats' table of days and the
	// taste's list are open.
	statsTableSig, tasteOpenSig *ui.Signal[bool]
}

// statsTableOpen is whether the table of the days of the stats' chart is
// open.
func (s *shell) statsTableOpen() *ui.Signal[bool] {
	if s.statsTableSig == nil {
		s.statsTableSig = ui.NewSignal(false)
	}
	return s.statsTableSig
}

// tasteListOpen is whether the list of the taste map's genres is open.
func (s *shell) tasteListOpen() *ui.Signal[bool] {
	if s.tasteOpenSig == nil {
		s.tasteOpenSig = ui.NewSignal(false)
	}
	return s.tasteOpenSig
}

// statsPicked is the pivot of the Stats page the user chose, by its place.
func (s *shell) statsPicked() *ui.Signal[int] {
	if s.statsPick == nil {
		s.statsPick = ui.NewSignal(0)
	}
	return s.statsPick
}

// recapPicked is the year of the recap on the stats, by its place in
// recapYears.
func (s *shell) recapPicked() *ui.Signal[int] {
	if s.recapPickSig == nil {
		s.recapPickSig = ui.NewSignal(0)
	}
	return s.recapPickSig
}

// roomsVer counts what rooms told (the room's page follows it):
// followRooms calls roomsChanged as the app tells.
func (s *shell) roomsVer() *ui.Signal[int] {
	if s.roomsN == nil {
		s.roomsN = ui.NewSignal(0)
	}
	return s.roomsN
}

// roomsChanged counts a change of rooms, on the main thread.
func (s *shell) roomsChanged() { s.roomsVer().Set(s.roomsVer().Peek() + 1) }

// roomText is the signal of what the rooms' page holds typed, made as
// first asked for in *at.
func roomText(at **ui.Signal[string]) *ui.Signal[string] {
	if *at == nil {
		*at = ui.NewSignal("")
	}
	return *at
}

// roomCodeText is the code of a room typed, roomLinkText the invite link
// pasted, roomAddrText the address of a room joined at an address, and
// roomAddrCodeText its code.
func (s *shell) roomCodeText() *ui.Signal[string]     { return roomText(&s.roomCode) }
func (s *shell) roomLinkText() *ui.Signal[string]     { return roomText(&s.roomLink) }
func (s *shell) roomAddrText() *ui.Signal[string]     { return roomText(&s.roomAddr) }
func (s *shell) roomAddrCodeText() *ui.Signal[string] { return roomText(&s.roomAddrCodeSig) }

// installAsk is the ID of the plugin whose install the Marketplace asks to
// confirm, "" for none: pluginToInstall is its entry.
func (s *shell) installAsk() *ui.Signal[string] {
	if s.installID == nil {
		s.installID = ui.NewSignal("")
	}
	return s.installID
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

// remoteHeld is how many of the remote page's sliders a finger or the mouse
// holds: the page stays as it is meanwhile (remotePage).
func (s *shell) remoteHeld() *ui.Signal[int] {
	if s.remoteHolds == nil {
		s.remoteHolds = ui.NewSignal(0)
	}
	return s.remoteHolds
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
