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

// TestWindowStatesMiniShapes keeps the size of each shape of the mini
// player beside its window's own state, reads them back after a restart,
// and drops them with the states when the settings reset (#608).
func TestWindowStatesMiniShapes(t *testing.T) {
	t.Cleanup(func() { miniSizes.Lock(); miniSizes.by = nil; miniSizes.Unlock() })
	miniSizes.Lock()
	miniSizes.by = nil
	miniSizes.Unlock()
	path := filepath.Join(t.TempDir(), windowStatesFile)
	store := windowStates{path}
	keepMiniSize("strip", 300, 60)
	keepMiniSize("card", 240, 380.4)
	states := map[string]mygo.WindowState{"mini": {X: 5, Y: 6, Width: 300, Height: 60}}
	if err := store.SaveWindowStates(states); err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 {
		t.Error("the save changed MyGo's own states")
	}
	// A new run: the sizes come from the file.
	miniSizes.Lock()
	miniSizes.by = nil
	miniSizes.Unlock()
	got, err := store.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if got["mini"] != states["mini"] || got["mini-strip"].Width != 300 || got["mini-card"].Height != 380 {
		t.Errorf("the store kept %+v", got)
	}
	if w, h, ok := keptMiniSize("card"); !ok || w != 240 || h != 380 {
		t.Errorf("the card's size after a restart is %v, %v, %v", w, h, ok)
	}
	if _, _, ok := keptMiniSize("bar"); ok {
		t.Error("the bar has a size nobody gave it")
	}
	// A later size of this run wins over the file's.
	keepMiniSize("card", 200, 200)
	loadMiniSizes(got)
	if w, _, _ := keptMiniSize("card"); w != 200 {
		t.Errorf("a size read from the file took the place of this run's: %v", w)
	}
	// "Reset settings" saves no states, and no size either.
	if err := store.SaveWindowStates(map[string]mygo.WindowState{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.LoadWindowStates(); len(got) != 0 {
		t.Errorf("a reset left %+v", got)
	}
}
