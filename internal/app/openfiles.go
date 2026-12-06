package app

// Music files opened with MixMusic (#645): from the file manager's Open
// with, which mygo.config.ts's fileAssociations offer MixMusic in, dropped
// on its Dock icon, or given on its command line, this start's or a second
// one's, which MyGo hands the MixMusic that runs. They play as Open music
// files plays the files it asks for, as one queue, and the library keeps
// none of them. The file manager hands the files of one Open with over one
// by one: those that come within openWait of each other play together.

import (
	"cmp"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
)

// openWait is how long MixMusic waits, after a file opened with it, for
// the next of the same Open with.
var openWait = 500 * time.Millisecond

// openedFiles gathers the files opened with MixMusic, and keeps those the
// main window hasn't taken yet.
type openedFiles struct {
	mu    sync.Mutex
	paths []string
	timer *time.Timer
	// waiting are the files gathered while no window took them, as while
	// MixMusic starts, or its window is closed to the tray; play plays
	// them, while the main window is open.
	waiting [][]string
	play    *func(paths []string)
}

// OpenFile plays a file the system opened MixMusic with, with those that
// come within openWait of it, and shows the main window. Register it with
// mygo.App.OnOpenFile before the app runs, so that it gets the files
// MixMusic starts with too.
func (a *App) OpenFile(path string) {
	// The files MixMusic starts with come before Start opened the
	// window, which they wait for.
	mygo.App.WhenReady(func() {
		a.gather(path, func(paths []string) {
			mygo.RunOnMain(func() {
				a.takeOpened(paths)
				a.showMain()
			})
		})
	})
}

// gather keeps path among the files opened, and has done take them once
// openWait passed without another, from a goroutine of its own: at most
// maxOpened of them, in the order of their names.
func (a *App) gather(path string, done func(paths []string)) {
	o := &a.opened
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.paths) < maxOpened && !slices.Contains(o.paths, path) {
		o.paths = append(o.paths, path)
	}
	if o.timer != nil {
		o.timer.Stop()
	}
	o.timer = time.AfterFunc(openWait, func() {
		o.mu.Lock()
		paths := o.paths
		o.paths, o.timer = nil, nil
		o.mu.Unlock()
		if len(paths) > 0 {
			done(byName(paths))
		}
	})
}

// byName orders paths by their files' names, with their numbers by value,
// "2" before "10", then by their folders.
func byName(paths []string) []string {
	slices.SortStableFunc(paths, func(a, b string) int {
		return cmp.Or(media.CompareText(filepath.Base(a), filepath.Base(b)), media.CompareText(a, b))
	})
	return paths
}

// takeOpened has the main window play paths, or keeps them until it opens.
func (a *App) takeOpened(paths []string) {
	o := &a.opened
	o.mu.Lock()
	play := o.play
	if play == nil {
		o.waiting = append(o.waiting, paths)
	}
	o.mu.Unlock()
	if play != nil {
		(*play)(paths)
	}
}

// OnOpenFiles has fn play the files opened with MixMusic, in the order of
// their names, until cancel: those of one Open with at once, from any
// goroutine. It plays those that came while no window took them first.
func (a *App) OnOpenFiles(fn func(paths []string)) (cancel func()) {
	p := &fn
	o := &a.opened
	o.mu.Lock()
	o.play = p
	waiting := o.waiting
	o.waiting = nil
	o.mu.Unlock()
	for _, paths := range waiting {
		fn(paths)
	}
	return func() {
		o.mu.Lock()
		if o.play == p {
			o.play = nil
		}
		o.mu.Unlock()
	}
}
