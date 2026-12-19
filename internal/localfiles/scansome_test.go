package localfiles

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// The songs here are made up, as in index_test.go.

// twoFolders is a test index of two folders of music, each of a song,
// scanned: one on this computer, and one on a network drive, as the
// watch tells it.
func twoFolders(t *testing.T) (ti *testIndex, here, network string) {
	t.Helper()
	ti = newIndex(t)
	here, network = filepath.Join(ti.dir, "here"), filepath.Join(ti.dir, "network")
	ti.write(t, "here/1.mp3", "Slow Tide|Orin Vale", time.Hour)
	ti.write(t, "network/1.mp3", "Low Water|Ada Field", time.Hour)
	ti.scan(t, here, network)
	return ti, here, network
}

// TestScanSome reads again only the folders asked for (#925): what
// changed in the others shows at the next scan of them all, and their
// files aren't looked at.
func TestScanSome(t *testing.T) {
	ti, here, network := twoFolders(t)
	ti.write(t, "here/2.mp3", "Spring Rain|Orin Vale", time.Hour)
	if err := os.Remove(filepath.Join(here, "1.mp3")); err != nil {
		t.Fatal(err)
	}
	ti.write(t, "network/2.mp3", "High Water|Ada Field", time.Hour)
	ti.write(t, "network/1.mp3", "Low Water (live)|Ada Field", time.Hour)
	var walked []string
	ti.walk = func(root string, fn fs.WalkDirFunc) error {
		walked = append(walked, root)
		return WalkRoot(root, fn)
	}
	before := ti.reads.Load()
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if n := ti.reads.Load() - before; n != 2 {
		t.Errorf("read %d files, want the 2 of the network drive that changed", n)
	}
	if want := []string{network}; !reflect.DeepEqual(walked, want) {
		t.Errorf("walked %q, want %q", walked, want)
	}
	if got, want := heldTitles(ti.Index), []string{"High Water", "Low Water (live)", "Slow Tide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks %q, want %q", got, want)
	}
	st := ti.Status()
	if len(st.Folders) != 2 || st.Folders[0].Path != here || st.Folders[0].Tracks != 1 || st.Folders[1].Tracks != 2 {
		t.Errorf("status %+v", st.Folders)
	}
	// A scan of them all reads the rest.
	ti.walk = nil
	ti.scan(t, here, network)
	if got, want := heldTitles(ti.Index), []string{"High Water", "Low Water (live)", "Spring Rain"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after a scan of them all, tracks %q, want %q", got, want)
	}
}

// TestScanSomeKeeps keeps of the folders passed over what the last scan
// found: why one can't be read, and the files the player found gone.
func TestScanSomeKeeps(t *testing.T) {
	ti, here, network := twoFolders(t)
	gone := TrackID(filepath.Join(here, "1.mp3"))
	ti.Gone(gone)
	away := here + "-away"
	if err := os.Rename(here, away); err != nil {
		t.Fatal(err)
	}
	ti.scan(t, here, network)
	if err := os.Rename(away, here); err != nil {
		t.Fatal(err)
	}
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if f := ti.Status().Folders[0]; !strings.HasPrefix(f.Problem, "It isn't there") || f.Tracks != 1 {
		t.Errorf("the folder passed over: %+v", f)
	}
	if !ti.Missing(gone) {
		t.Error("the folder passed over has its tracks back")
	}
	ti.scan(t, here, network)
	ti.Gone(gone)
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if !ti.Missing(gone) {
		t.Error("a file the player found gone, in a folder passed over, isn't missing")
	}
	// A scan of the folder reads it.
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{here}); err != nil {
		t.Fatal(err)
	}
	if ti.Missing(gone) {
		t.Error("a file of the folder scanned is still missing")
	}
}

// TestScanSomeNew reads a folder the last scan didn't, and drops those no
// longer named, whatever folders it's asked for.
func TestScanSomeNew(t *testing.T) {
	ti, here, network := twoFolders(t)
	more := filepath.Join(ti.dir, "more")
	ti.write(t, "more/1.mp3", "Spring Rain|Orin Vale", time.Hour)
	if err := ti.ScanSome(context.Background(), []string{here, more}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if got, want := heldTitles(ti.Index), []string{"Slow Tide", "Spring Rain"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks %q, want %q", got, want)
	}
	// None asked for reads none.
	before := ti.reads.Load()
	ti.write(t, "more/2.mp3", "High Water|Ada Field", time.Hour)
	if err := ti.ScanSome(context.Background(), []string{here, more}, nil); err != nil || ti.reads.Load() != before {
		t.Errorf("a scan of none: %v, read %d files", err, ti.reads.Load()-before)
	}
}

// TestScanSomeWhileScanning drops a scan of some folders asked for while
// a scan runs: the scans on a timer would else follow each other without
// end when one takes longer than the timer. One of them all asked for
// meanwhile runs after it, and reads every folder.
func TestScanSomeWhileScanning(t *testing.T) {
	for _, all := range []bool{false, true} {
		ti, here, network := twoFolders(t)
		// The first scan waits once it walked the network drive, so that
		// what's written then is new to it.
		walked, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		var mu sync.Mutex
		walks := 0
		ti.walk = func(root string, fn fs.WalkDirFunc) error {
			err := WalkRoot(root, fn)
			if root == network {
				mu.Lock()
				walks++
				mu.Unlock()
				once.Do(func() {
					close(walked)
					<-release
				})
			}
			return err
		}
		folders := []string{here, network}
		done := make(chan error, 1)
		go func() { done <- ti.ScanSome(context.Background(), folders, []string{network}) }()
		<-walked
		ti.write(t, "network/2.mp3", "High Water|Ada Field", time.Hour)
		ti.write(t, "here/2.mp3", "Spring Rain|Orin Vale", time.Hour)
		if err := ti.ScanSome(context.Background(), folders, []string{network}); err != nil {
			t.Fatal(err)
		}
		if err := ti.ScanSome(context.Background(), folders, []string{here}); err != nil {
			t.Fatal(err)
		}
		if all {
			if err := ti.Scan(context.Background(), folders); err != nil {
				t.Fatal(err)
			}
		}
		close(release)
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("the scans didn't end")
		}
		want, wantWalks := []string{"Low Water", "Slow Tide"}, 1
		if all {
			want, wantWalks = []string{"High Water", "Low Water", "Slow Tide", "Spring Rain"}, 2
		}
		mu.Lock()
		got := walks
		mu.Unlock()
		if titles := heldTitles(ti.Index); !reflect.DeepEqual(titles, want) || got != wantWalks || ti.Status().Scanning {
			t.Errorf("all %v: tracks %q, want %q; the network drive walked %d times, want %d; scanning %v",
				all, titles, want, got, wantWalks, ti.Status().Scanning)
		}
	}
}

// TestScanSomeStill bumps no version, so no view is built again, and
// writes no index file, when the folders scanned didn't change: a timed scan of those on a
// network drive mostly finds nothing.
func TestScanSomeStill(t *testing.T) {
	ti, here, network := twoFolders(t)
	file := filepath.Join(filepath.Dir(ti.dir), "local-files.json")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	v := ti.Version()
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); ti.Version() != v || err == nil {
		t.Errorf("a scan of nothing changed: version %d, was %d; the index file written: %v", ti.Version(), v, err == nil)
	}
	ti.write(t, "network/2.mp3", "High Water|Ada Field", time.Hour)
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); ti.Version() == v || err != nil {
		t.Errorf("a scan of a file added: version %d, was %d; the index file: %v", ti.Version(), v, err)
	}
	// A file found gone, of the folder scanned, is there again.
	id := TrackID(filepath.Join(network, "2.mp3"))
	ti.Gone(id)
	v = ti.Version()
	if err := ti.ScanSome(context.Background(), []string{here, network}, []string{network}); err != nil {
		t.Fatal(err)
	}
	if ti.Missing(id) || ti.Version() == v {
		t.Errorf("a file found gone, scanned: missing %v, version %d, was %d", ti.Missing(id), ti.Version(), v)
	}
}
