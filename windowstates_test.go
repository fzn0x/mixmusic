package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// TestWindowStatesFullPlayer keeps the windows' states as MyGo does, but
// the main window's full screen while its full-screen player shows.
func TestWindowStatesFullPlayer(t *testing.T) {
	t.Cleanup(func() { fullPlayerShows.Store(false) })
	path := filepath.Join(t.TempDir(), windowStatesFile)
	store := windowStates{path}
	if states, err := store.LoadWindowStates(); err != nil || states != nil {
		t.Fatalf("before a save, the store has %v, %v", states, err)
	}
	states := map[string]mygo.WindowState{
		"main": {X: 10, Y: 20, Width: 1280, Height: 820, FullScreen: true},
		"mini": {X: 5, Y: 6, Width: 300, Height: 120},
	}
	for _, shows := range []bool{false, true} {
		fullPlayerShows.Store(shows)
		if err := store.SaveWindowStates(states); err != nil {
			t.Fatal(err)
		}
		got, err := store.LoadWindowStates()
		if err != nil {
			t.Fatal(err)
		}
		if got["main"].FullScreen == shows || got["main"].Width != 1280 || got["mini"] != states["mini"] {
			t.Errorf("with the player showing %v, the store kept %+v", shows, got)
		}
	}
	if !states["main"].FullScreen {
		t.Error("the save changed MyGo's own states")
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadWindowStates(); err == nil {
		t.Error("a damaged file reads")
	}
}
