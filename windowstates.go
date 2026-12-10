package main

// The windows' states (WindowOptions.StateKey) are kept in
// window-state.json in the data folder, as MyGo keeps them itself, but by
// a store of MixMusic's own (#605): while the main window's full-screen
// player shows, the window's full screen isn't kept, so that MixMusic
// quit from the player starts out of full screen, at the size and place
// it had before. A window quit in full screen otherwise starts in it.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/egoist/mygo"
)

// fullPlayerShows is set while the main window's full-screen player shows,
// and after the window closed with it showing.
var fullPlayerShows atomic.Bool

// windowStates keeps the states of the windows in the file at path, as
// MyGo's own store does.
type windowStates struct{ path string }

// windowStatesFile is the name of the file of the windows' states, MyGo's.
const windowStatesFile = "window-state.json"

// useWindowStates has MixMusic's store keep the windows' states, before the
// main window opens, with no full-screen player yet; MyGo's keeps them
// where the data folder can't be told. Phones keep none.
func useWindowStates() {
	fullPlayerShows.Store(false)
	if onPhone {
		return
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return
	}
	mygo.App.SetWindowStateStore(windowStates{filepath.Join(dir, windowStatesFile)})
}

// LoadWindowStates reads the states, none before a first save.
func (w windowStates) LoadWindowStates() (map[string]mygo.WindowState, error) {
	data, err := os.ReadFile(w.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, err // a damaged file is replaced by the next save
	}
	loadMiniSizes(states)
	return states, nil
}

// SaveWindowStates writes the states, the main window's out of full screen
// while its full-screen player shows, through a file beside it, which takes
// the place of the file once written.
func (w windowStates) SaveWindowStates(states map[string]mygo.WindowState) error {
	states = withMiniSizes(maps.Clone(states))
	if st, ok := states["main"]; ok && fullPlayerShows.Load() {
		st.FullScreen = false
		states["main"] = st
	}
	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(w.path+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(w.path+".tmp", w.path)
}
