package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// TestComputerNetworkRescan tells of a folder of music on a network drive
// that MixMusic reads it again every 15 minutes (#925), and has Rescan
// network folders set how often; off, the folder's line is as before.
func TestComputerNetworkRescan(t *testing.T) {
	s, music := watchedShell(t, func(string, localfiles.Changes) (func(), error) {
		return nil, localfiles.ErrNetworkDrive
	})
	st := s.svc.Preferences.Get()
	st.NetworkRescan = 15
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	line := func(minutes string) string {
		return "MixMusic can't watch " + music + " for changes: it's on a network drive. It reads what changed in it every " + minutes + " min, and when you rescan."
	}
	until(t, s, tt, "the folder read every 15 minutes", func() bool {
		return tt.HasText(line("15")) && tt.HasText("Rescan network folders") && tt.HasText("Every 15 min")
	})
	click(t, s, tt, "Every 15 min")
	click(t, s, tt, "Every 60 min")
	until(t, s, tt, "every hour, saved", func() bool { return s.svc.Preferences.Get().NetworkRescan == 60 && tt.HasText(line("60")) })

	st = s.svc.Preferences.Get()
	st.NetworkRescan = 0
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	off := "MixMusic can't watch " + music + " for changes: it's on a network drive. Rescan to see what changed in it."
	until(t, s, tt, "the folder read only on a rescan", func() bool { return tt.HasText(off) && tt.HasText("Rescan network folders") })

	// The search of the settings finds it.
	show(s, tt, "/settings/playback?q=nas")
	until(t, s, tt, "the setting, searched", func() bool { return tt.HasText("Rescan network folders") })
}

// TestComputerNetworkRescanHidden shows no Rescan network folders while no
// folder is on a network drive, as one on a removable drive.
func TestComputerNetworkRescanHidden(t *testing.T) {
	s, music := watchedShell(t, func(string, localfiles.Changes) (func(), error) {
		return nil, localfiles.ErrRemovableDrive
	})
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	want := "MixMusic can't watch " + music + " for changes: it's on a removable drive, which a watch would keep from being ejected. Rescan to see what changed in it."
	until(t, s, tt, "the folder unwatched", func() bool { return tt.HasText(want) })
	if tt.HasText("Rescan network folders") {
		t.Error("Rescan network folders shows without a folder on a network drive")
	}
}
