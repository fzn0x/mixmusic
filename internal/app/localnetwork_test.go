package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// TestLocalNetworkRescan scans a folder of music on a network drive again
// on its timer (#925): a file added to it shows without a rescan, though
// no watch tells of it, but not while the network is gone, nor once the
// setting is off.
func TestLocalNetworkRescan(t *testing.T) {
	minute := rescanMinute
	rescanMinute = 10 * time.Millisecond
	t.Cleanup(func() { rescanMinute = minute })
	a, music := localApp(t)
	a.opts.WatchMusic = newTestWatch(localfiles.ErrNetworkDrive).watch
	l := &LocalFiles{a}
	st := a.settings.Get()
	st.NetworkRescan = 5
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.startLocalFiles()
	saw := func() any { return localTitles(a) }
	waitLocal(t, "the scan at the start", func() bool { return len(localTitles(a)) == 2 && l.OnNetworkDrive(music) }, saw)
	flacData, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(music, "Shore", name+".flac"), flacData, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	add("03 Gulls at Noon")
	waitLocal(t, "the file added, on the timer", func() bool { return slices.Contains(localTitles(a), "03 Gulls at Noon") }, saw)
	// settled waits out a tick that was under way, and its scan.
	settled := func() {
		t.Helper()
		time.Sleep(3 * networkRescanEvery(a.settings.Get()))
		waitLocal(t, "the end of the scan", func() bool { return !l.Status().Scanning }, func() any { return l.Status() })
	}

	// Not while the network is gone.
	a.localScans.offline.Store(true)
	settled()
	add("04 Spring Rain")
	if waitUntil(300*time.Millisecond, func() bool { return slices.Contains(localTitles(a), "04 Spring Rain") }) {
		t.Error("a file added shows while the network is gone")
	}
	a.localScans.offline.Store(false)
	waitLocal(t, "the file added, once the network is back", func() bool { return slices.Contains(localTitles(a), "04 Spring Rain") }, saw)

	// Nor once it's off.
	st = a.settings.Get()
	every := networkRescanEvery(st)
	st.NetworkRescan = 0
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.apply(a.settings.Get())
	time.Sleep(3 * every)
	waitLocal(t, "the end of the scan", func() bool { return !l.Status().Scanning }, func() any { return l.Status() })
	add("05 High Water")
	if waitUntil(300*time.Millisecond, func() bool { return slices.Contains(localTitles(a), "05 High Water") }) {
		t.Error("a file added shows once the timer is off")
	}
	if l.OnNetworkDrive(filepath.Dir(music)) {
		t.Error("another folder is on a network drive")
	}
}
