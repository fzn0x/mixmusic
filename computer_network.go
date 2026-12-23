package main

import (
	"slices"

	"github.com/egoist/mygo/style"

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
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(160)).Label(locales.ComputerNetworkRescan()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.NetworkRescan = choices[i]
				s.save()
			}
		}
	}, "network", "nas", "smb", "nfs", "share", "timer", "rescan")
}
