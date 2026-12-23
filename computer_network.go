package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// networkRescanRow is Rescan network folders (#925): how often the folders
// of music on a network drive, which MixMusic can't watch, are read again,
// Off or every 5, 15 or 60 minutes, while the network is there.
func (s *shell) networkRescanRow() {
	choices := settings.NetworkRescanChoices
	labels := make([]string, len(choices))
	for i, minutes := range choices {
		labels[i] = locales.ComputerNetworkRescanEvery(minutes)
		if minutes == 0 {
			labels[i] = locales.ComputerNetworkRescanOff()
		}
	}
	s.row(locales.ComputerNetworkRescan(), locales.ComputerNetworkRescanAbout(), func() {
		chosen := labels[max(slices.Index(choices, s.set.NetworkRescan), 0)]
		pick := ui.NewSignal(chosen)
		s.selectOf(pick, labels).Key("computer-network-rescan").Style(style.Width(160)).Label(locales.ComputerNetworkRescan()).OnChange(func() {
			if i := slices.Index(labels, pick.Peek()); i >= 0 {
				s.set.NetworkRescan = choices[i]
				s.save()
				s.touch()
			}
		})
	}, "network", "nas", "smb", "nfs", "share", "timer", "rescan")
}
