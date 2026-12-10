package app

import (
	"os"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/spotify"
)

// TestTreeOf takes the processes a process started, at any depth, and no
// others: WebView2's browser and its audio process count as MixMusic's.
func TestTreeOf(t *testing.T) {
	procs := []proc{
		{pid: 10, parent: 1, name: "mixmusic.exe"},
		{pid: 11, parent: 10, name: "msedgewebview2.exe"},
		{pid: 12, parent: 11, name: "msedgewebview2.exe"},
		{pid: 20, parent: 1, name: "chrome.exe"},
		{pid: 21, parent: 20, name: "chrome.exe"},
		{pid: 30, parent: 1, name: "Spotify.exe"},
		{pid: 31, parent: 30, name: "Spotify.exe"},
		{pid: 0, parent: 0, name: "System Idle"},
	}
	got := treeOf(procs, 10)
	for pid, want := range map[uint32]bool{10: true, 11: true, 12: true, 20: false, 21: false, 30: false, 1: false, 0: false} {
		if got[pid] != want {
			t.Errorf("process %d in the tree: %v, want %v", pid, got[pid], want)
		}
	}
	both := treeOf(procs, 10, 30)
	if !both[31] || !both[12] || both[20] {
		t.Errorf("two roots: %v", both)
	}
	if only := treeOf(nil, 7); len(only) != 1 || !only[7] {
		t.Errorf("with no process list: %v", only)
	}
}

// TestIsThisComputer takes a Spotify Connect device as this computer's
// when it is a computer of this one's name.
func TestIsThisComputer(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Skip(err)
	}
	if !isThisComputer(spotify.Device{Type: "Computer", Name: host}) {
		t.Error("a computer of this name isn't this one")
	}
	if isThisComputer(spotify.Device{Type: "Speaker", Name: host}) || isThisComputer(spotify.Device{Type: "Computer", Name: host + "-other"}) {
		t.Error("another device is this computer")
	}
	if short, ok := strings.CutSuffix(host, ".local"); ok && !isThisComputer(spotify.Device{Type: "Computer", Name: short}) {
		t.Errorf("%q, without .local, isn't this computer", short)
	}
	if name := sharingName(); name != "" && !isThisComputer(spotify.Device{Type: "Computer", Name: name}) {
		t.Errorf("the name Sharing gives this computer, %q, isn't this computer", name)
	}
	if isThisComputer(spotify.Device{Type: "Computer", Name: ""}) {
		t.Error("a computer of no name is this one")
	}
}

// TestOwnApps leaves out the Spotify app by name only while Spotify
// Connect plays on it.
func TestOwnApps(t *testing.T) {
	a := &App{}
	if got := a.ownApps(); got != nil {
		t.Errorf("with Spotify Connect elsewhere: %v", got)
	}
	a.connectHere.Store(true)
	if got := a.ownApps(); len(got) != 1 || got[0] != spotifyApp {
		t.Errorf("with Spotify Connect on this computer: %v", got)
	}
}
