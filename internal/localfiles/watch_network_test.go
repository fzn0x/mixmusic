package localfiles

import (
	"context"
	"io/fs"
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

// fastProbe has the look at a folder on a network drive before its timed
// scan wait at most d, and look as stat does, until the test's end: its
// watcher closes before they're set back, as it's made after.
func fastProbe(t *testing.T, d time.Duration, stat func(string) error) {
	t.Helper()
	f, s := probeFor, probeStat
	probeFor, probeStat = d, stat
	t.Cleanup(func() { probeFor, probeStat = f, s })
}

// receive waits for what ch sends, failing the test after ten seconds.
func receive(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s didn't happen", what)
	}
}

// TestWatchNetworkStuck scans no folder on a network drive that doesn't
// answer a look, as a server already gone quiet behind a hard NFS mount,
// and looks at it once until that look returns: the index's work stays
// free, so a change the watch of another folder tells lands meanwhile,
// and another folder on a network drive that answers is scanned, past
// probeFor. Close doesn't wait for the look.
func TestWatchNetworkStuck(t *testing.T) {
	fastWatch(t, 20*time.Millisecond, time.Second)
	ti := newIndex(t)
	here, network, other := filepath.Join(ti.dir, "here"), filepath.Join(ti.dir, "network"), filepath.Join(ti.dir, "other")
	ti.write(t, "here/1.mp3", "Slow Tide|Orin Vale", time.Hour)
	ti.write(t, "network/1.mp3", "Low Water|Ada Field", time.Hour)
	ti.write(t, "other/1.mp3", "High Water|Ada Field", time.Hour)
	ti.scan(t, here, network, other)
	stuck := make(chan struct{})
	var looks, otherLooks atomic.Int32
	fastProbe(t, 50*time.Millisecond, func(path string) error {
		switch path {
		case network:
			looks.Add(1)
			<-stuck
		case other:
			otherLooks.Add(1)
		}
		return nil
	})
	// A scan of the network drive would hold the index's work while its
	// walk doesn't return, as one of a server gone quiet does.
	ti.walk = func(root string, fn fs.WalkDirFunc) error {
		if root == network {
			<-stuck
		}
		return WalkRoot(root, fn)
	}
	var mu sync.Mutex
	var tellHere Changes
	watch := func(folder string, tell Changes) (func(), error) {
		if folder == network || folder == other {
			return nil, ErrNetworkDrive
		}
		mu.Lock()
		tellHere = tell
		mu.Unlock()
		return func() {}, nil
	}
	n := &networkScans{}
	folders := []string{here, network, other}
	// The first scan, and how many looks at the folder that answers came
	// before it.
	var first []string
	firstAfter := int32(-1)
	w := NewWatcher(ti.Index, WatcherOptions{Watch: watch, Offline: n.offline, RescanNetwork: func(some []string) {
		mu.Lock()
		if first == nil {
			first, firstAfter = some, otherLooks.Load()
		}
		mu.Unlock()
		n.scan(some)
		go ti.ScanSome(context.Background(), folders, some)
	}})
	t.Cleanup(w.Close)
	var once sync.Once
	unstick := func() { once.Do(func() { close(stuck) }) }
	t.Cleanup(unstick)
	w.Set(folders)
	waitFor(t, "the folders watched", func() bool { return w.watching(here) && w.OnNetwork(network) && w.OnNetwork(other) },
		func() any { return w.Unwatched(network) })
	// A tick longer than probeFor: the first tick looks at both, and its
	// scan, of the folder that answers, comes once probeFor passed.
	w.Every(150 * time.Millisecond)
	waitFor(t, "a look at the network drive", func() bool { return looks.Load() > 0 }, func() any { return n.checked.Load() })
	waitFor(t, "a scan of the folder that answers", func() bool { return len(n.asked()) > 0 }, func() any { return n.checked.Load() })
	mu.Lock()
	if want := []string{other}; !reflect.DeepEqual(first, want) || firstAfter != 1 {
		t.Errorf("the first scan: %q after %d looks at the folder that answers, want %q after 1", first, firstAfter, want)
	}
	mu.Unlock()
	// Some ticks pass while the look doesn't return.
	time.Sleep(400 * time.Millisecond)
	if got := looks.Load(); got != 1 {
		t.Errorf("a folder that doesn't answer was looked at %d times", got)
	}
	for _, some := range n.asked() {
		if want := []string{other}; !reflect.DeepEqual(some, want) {
			t.Errorf("scanned %q, want %q", some, want)
		}
	}
	added := ti.write(t, "here/2.mp3", "Spring Rain|Orin Vale", time.Hour)
	mu.Lock()
	tell := tellHere
	mu.Unlock()
	tell.Moved(added)
	waitFor(t, "the change of the folder watched", func() bool { return slices.Contains(heldTitles(ti.Index), "Spring Rain") },
		func() any { return heldTitles(ti.Index) })
	closed := make(chan struct{})
	go func() {
		w.Close()
		close(closed)
	}()
	receive(t, "the watcher's close, with a look under way", closed)
}

// TestWatchNetworkLate scans a folder on a network drive whose look
// answers after probeFor each time, as a server waking slowly after it
// idled between the ticks: once it answers, it's scanned then. One that
// answers late while the network is gone is owed its scan, which the
// timer turned off then drops.
func TestWatchNetworkLate(t *testing.T) {
	fastWatch(t, 50*time.Millisecond, time.Second)
	ti := newIndex(t)
	network := filepath.Join(ti.dir, "network")
	ti.write(t, "network/1.mp3", "Low Water|Ada Field", time.Hour)
	ti.scan(t, network)
	var started, returned atomic.Int32
	fastProbe(t, 30*time.Millisecond, func(string) error {
		started.Add(1)
		time.Sleep(90 * time.Millisecond)
		returned.Add(1)
		return nil
	})
	n := &networkScans{}
	w := NewWatcher(ti.Index, WatcherOptions{Watch: newFakeWatch(ErrNetworkDrive).watch, RescanNetwork: n.scan, Offline: n.offline})
	t.Cleanup(w.Close)
	w.Set([]string{network})
	waitFor(t, "the network drive unwatched", func() bool { return w.OnNetwork(network) }, func() any { return w.Unwatched(network) })
	w.Every(20 * time.Millisecond)
	waitFor(t, "a scan once the look answers", func() bool { return len(n.asked()) > 0 }, func() any { return n.checked.Load() })
	if got, want := n.asked()[0], []string{network}; !reflect.DeepEqual(got, want) {
		t.Errorf("scanned %q, want %q", got, want)
	}

	// The network goes while the next look is under way: it answers, and
	// no scan is asked for.
	waitFor(t, "the next look", func() bool { return started.Load() >= 2 && returned.Load() < started.Load() },
		func() any { return []int32{started.Load(), returned.Load()} })
	n.gone.Store(true)
	scans := len(n.asked())
	waitFor(t, "the late answer, owed", func() bool { return returned.Load() >= 2 && w.owes(network) },
		func() any { return []int32{started.Load(), returned.Load()} })
	// The timer turned off drops what's owed.
	w.Every(0)
	n.gone.Store(false)
	waitFor(t, "nothing owed", func() bool { return !w.owes(network) }, func() any { return n.asked() })
	if got := len(n.asked()); got != scans {
		t.Errorf("%d scans asked for while the network was gone, or once the timer was off", got-scans)
	}
}

// owes reports whether the watcher owes the folder at path a scan.
func (w *Watcher) owes(path string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.owed[path]
}

// TestWatchNetworkLateWhileScanning scans a folder on a network drive
// whose look answered late while the scan of another ran, which would
// drop its scan, once that scan ends.
func TestWatchNetworkLateWhileScanning(t *testing.T) {
	fastWatch(t, 50*time.Millisecond, time.Second)
	ti := newIndex(t)
	slow, fast := filepath.Join(ti.dir, "slow"), filepath.Join(ti.dir, "fast")
	ti.write(t, "slow/1.mp3", "Low Water|Ada Field", time.Hour)
	ti.write(t, "fast/1.mp3", "High Water|Ada Field", time.Hour)
	ti.scan(t, slow, fast)
	fastProbe(t, 30*time.Millisecond, func(path string) error {
		if path == slow {
			time.Sleep(90 * time.Millisecond)
		}
		return nil
	})
	// The scan of the folder that answers at once is under way as the
	// other answers.
	release := make(chan struct{})
	var once sync.Once
	t.Cleanup(func() { once.Do(func() { close(release) }) })
	var slowWalks atomic.Int32
	ti.walk = func(root string, fn fs.WalkDirFunc) error {
		switch root {
		case fast:
			<-release
		case slow:
			slowWalks.Add(1)
		}
		return WalkRoot(root, fn)
	}
	n := &networkScans{}
	folders := []string{slow, fast}
	w := NewWatcher(ti.Index, WatcherOptions{Watch: newFakeWatch(ErrNetworkDrive).watch, Offline: n.offline, RescanNetwork: func(some []string) {
		n.scan(some)
		go ti.ScanSome(context.Background(), folders, some)
	}})
	t.Cleanup(w.Close)
	w.Set(folders)
	waitFor(t, "the folders unwatched", func() bool { return w.OnNetwork(slow) && w.OnNetwork(fast) }, func() any { return w.Unwatched(slow) })
	w.Every(2 * time.Second)
	waitFor(t, "the late answer, owed a scan", func() bool { return w.owes(slow) }, func() any { return n.asked() })
	if got, want := n.asked(), [][]string{{fast}}; !reflect.DeepEqual(got, want) {
		t.Errorf("while the other scans: scans %q, want %q", got, want)
	}
	once.Do(func() { close(release) })
	waitFor(t, "the scan of the late folder", func() bool { return slowWalks.Load() > 0 }, func() any { return n.asked() })
	if got, want := n.asked(), [][]string{{fast}, {slow}}; !reflect.DeepEqual(got, want) || w.owes(slow) {
		t.Errorf("scans %q, want %q; still owed %v", got, want, w.owes(slow))
	}
}

// TestWatchNetworkLongScan lets a timed scan that takes longer than its
// timer end: the ticks meanwhile ask for no scan after it, and the next
// tick scans the folder again.
func TestWatchNetworkLongScan(t *testing.T) {
	ti, here, network := twoFolders(t)
	fastProbe(t, time.Second, func(string) error { return nil })
	walking, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var walks atomic.Int32
	ti.walk = func(root string, fn fs.WalkDirFunc) error {
		if root == network {
			walks.Add(1)
			once.Do(func() {
				close(walking)
				<-release
			})
		}
		return WalkRoot(root, fn)
	}
	asked := make(chan struct{}, 100)
	watch := func(folder string, tell Changes) (func(), error) {
		if folder == network {
			return nil, ErrNetworkDrive
		}
		return func() {}, nil
	}
	folders := []string{here, network}
	w := NewWatcher(ti.Index, WatcherOptions{Watch: watch, RescanNetwork: func(some []string) {
		// It returns at once while a scan runs.
		ti.ScanSome(context.Background(), folders, some)
		asked <- struct{}{}
	}})
	t.Cleanup(w.Close)
	var released sync.Once
	t.Cleanup(func() { released.Do(func() { close(release) }) })
	w.Set(folders)
	waitFor(t, "the network drive unwatched", func() bool { return w.OnNetwork(network) }, func() any { return w.Unwatched(network) })
	w.Every(200 * time.Millisecond)
	receive(t, "the timed scan", walking)
	// Two ticks pass while it scans.
	receive(t, "a tick while it scans", asked)
	receive(t, "another tick while it scans", asked)
	released.Do(func() { close(release) })
	// Right after a tick, the scan ends long before the next.
	waitFor(t, "the end of the scan", func() bool { return !ti.Status().Scanning }, func() any { return walks.Load() })
	if got := walks.Load(); got != 1 {
		t.Errorf("the network drive walked %d times by the scan's end, want 1", got)
	}
	waitFor(t, "the next timed scan", func() bool { return walks.Load() >= 2 }, func() any { return walks.Load() })
}
