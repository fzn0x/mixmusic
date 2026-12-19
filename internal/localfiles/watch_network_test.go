package localfiles

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The songs here are made up, as in index_test.go.

// networkScans are the scans of the folders on a network drive a Watcher
// asked for, and how many times it asked whether the network is gone.
type networkScans struct {
	mu      sync.Mutex
	scans   [][]string
	gone    atomic.Bool
	checked atomic.Int32
}

func (n *networkScans) scan(folders []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.scans = append(n.scans, slices.Clone(folders))
}

func (n *networkScans) offline() bool {
	n.checked.Add(1)
	return n.gone.Load()
}

// asked returns the scans asked for.
func (n *networkScans) asked() [][]string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.scans)
}

// waitChecks waits until the Watcher asked whether the network is gone
// more times than it had: each tick of its timer asks once.
func (n *networkScans) waitChecks(t *testing.T, more int32) {
	t.Helper()
	want := n.checked.Load() + more
	waitFor(t, "the timer's ticks", func() bool { return n.checked.Load() >= want }, func() any { return n.checked.Load() })
}

// TestWatchNetwork has the folders on a network drive, which can't be
// watched, scanned again on a timer (#925), but not those watched, and
// not while the network is gone.
func TestWatchNetwork(t *testing.T) {
	fastWatch(t, 50*time.Millisecond, time.Second)
	ti := newIndex(t)
	here, network := filepath.Join(ti.dir, "here"), filepath.Join(ti.dir, "network")
	ti.write(t, "here/1.mp3", "Slow Tide|Orin Vale", time.Hour)
	ti.write(t, "network/1.mp3", "Low Water|Ada Field", time.Hour)
	ti.scan(t, here, network)
	watch := func(folder string, tell Changes) (func(), error) {
		if folder == network {
			return nil, ErrNetworkDrive
		}
		return func() {}, nil
	}
	n := &networkScans{}
	w := NewWatcher(ti.Index, WatcherOptions{Watch: watch, RescanNetwork: n.scan, Offline: n.offline})
	t.Cleanup(w.Close)
	w.Set([]string{here, network})
	waitFor(t, "the folders watched", func() bool { return w.watching(here) && w.Unwatched(network) != "" },
		func() any { return w.Unwatched(network) })
	if !w.OnNetwork(network) || w.OnNetwork(here) || w.OnNetwork(filepath.Join(ti.dir, "other")) {
		t.Errorf("on a network drive: %v, %v", w.OnNetwork(network), w.OnNetwork(here))
	}
	w.Every(20 * time.Millisecond)
	waitFor(t, "a scan of the network drive", func() bool { return len(n.asked()) >= 2 }, func() any { return n.asked() })
	for _, folders := range n.asked() {
		if want := []string{network}; !reflect.DeepEqual(folders, want) {
			t.Fatalf("scanned %q, want %q", folders, want)
		}
	}

	// Not while the network is gone: once a tick saw it gone, none.
	n.gone.Store(true)
	n.waitChecks(t, 2)
	scans := len(n.asked())
	n.waitChecks(t, 3)
	if got := len(n.asked()); got != scans {
		t.Errorf("%d scans while the network is gone", got-scans)
	}
	n.gone.Store(false)
	waitFor(t, "a scan once the network is back", func() bool { return len(n.asked()) > scans }, func() any { return n.asked() })

	// Never once it's off.
	w.Every(0)
	checked := n.checked.Load()
	time.Sleep(300 * time.Millisecond)
	if got := n.checked.Load() - checked; got > 1 {
		t.Errorf("%d ticks once off", got)
	}
}

// TestWatchNetworkNone scans nothing on the timer while no folder is on a
// network drive.
func TestWatchNetworkNone(t *testing.T) {
	ti := newIndex(t)
	ti.write(t, "1.mp3", "Slow Tide|Orin Vale", time.Hour)
	ti.scan(t)
	n := &networkScans{}
	w := NewWatcher(ti.Index, WatcherOptions{Watch: newFakeWatch(ErrRemovableDrive).watch, RescanNetwork: n.scan, Offline: n.offline})
	t.Cleanup(w.Close)
	w.Set([]string{ti.dir})
	w.Every(20 * time.Millisecond)
	waitFor(t, "the folder unwatched", func() bool { return w.Unwatched(ti.dir) != "" }, func() any { return w.Unwatched(ti.dir) })
	time.Sleep(200 * time.Millisecond)
	if w.OnNetwork(ti.dir) || len(n.asked()) > 0 {
		t.Errorf("a folder on a removable drive: on a network drive %v, scans %q", w.OnNetwork(ti.dir), n.asked())
	}
}

// tried reports whether the watcher tried to watch folder.
func (w *Watcher) tried(folder string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.folders[folder] != nil
}

// TestWatchNetworkBack scans a folder on a network drive that wasn't there
// as the watch began, once it's back, though it can't be watched: no
// watch tells of it.
func TestWatchNetworkBack(t *testing.T) {
	fastWatch(t, 50*time.Millisecond, time.Second)
	ti := newIndex(t)
	ti.write(t, "1.mp3", "Slow Tide|Orin Vale", time.Hour)
	ti.scan(t)
	away := ti.dir + "-away"
	if err := os.Rename(ti.dir, away); err != nil {
		t.Fatal(err)
	}
	var rescans atomic.Int32
	w := NewWatcher(ti.Index, WatcherOptions{Watch: newFakeWatch(ErrNetworkDrive).watch, Rescan: func() { rescans.Add(1) }})
	t.Cleanup(w.Close)
	w.Set([]string{ti.dir})
	waitFor(t, "the watch tried", func() bool { return w.tried(ti.dir) }, func() any { return w.Unwatched(ti.dir) })
	if err := os.Rename(away, ti.dir); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a scan of the folder back", func() bool { return rescans.Load() > 0 && w.OnNetwork(ti.dir) },
		func() any { return []any{rescans.Load(), w.Unwatched(ti.dir)} })
}
