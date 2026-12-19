package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// unwatchedFolders tells, in Settings › Playback › Music on this computer,
// of each folder of music MixMusic can't watch for changes, as one on a
// network drive, and why: what changes in it shows after a rescan, or once
// MixMusic starts again, and in one on a network drive on a timer too
// (#925), as Rescan network folders, which shows then, sets. The others
// are watched, and show what changes in them within a few seconds.
func (s *shell) unwatchedFolders(c *ui.Context) {
	// The network shares are read on the timer too (#925).
	network := len(s.set.NetworkShares) > 0
	for _, folder := range s.set.MusicFolders {
		if why := s.svc.LocalFiles.Unwatched(folder); why != "" {
			on := s.svc.LocalFiles.OnNetworkDrive(folder)
			network = network || on
			s.hint(c, unwatchedLine(folder, why, on, s.set.NetworkRescan))
		}
	}
	if network {
		s.networkRescanRow(c)
	}
}

// unwatchedLine tells that MixMusic can't watch folder, and why: of one
// on a network drive, that it's read every minutes, unless that's 0.
func unwatchedLine(folder, why string, network bool, minutes int) string {
	if network && minutes > 0 {
		return locales.ComputerUnwatchedRescanned(folder, why, minutes)
	}
	return locales.ComputerUnwatched(folder, why)
}
