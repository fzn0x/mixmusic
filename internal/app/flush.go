package app

import (
	"log"
	"slices"

	"github.com/fzn0x/mixmusic/internal/audio/output"
)

// OnFlush has fn save at once what a window holds back, as MixMusic quits
// or the system suspends it, until cancel. It runs on the main thread. What
// ends something takes OnQuit: MixMusic goes on after a suspend.
func (a *App) OnFlush(fn func()) (cancel func()) {
	f := &fn
	a.mu.Lock()
	a.flushers = append(slices.Clone(a.flushers), f)
	a.mu.Unlock()
	return func() {
		a.mu.Lock()
		a.flushers = slices.DeleteFunc(slices.Clone(a.flushers), func(g *func()) bool { return g == f })
		a.mu.Unlock()
	}
}

// OnQuit has fn end what runs, as a cast or the plugins, as MixMusic quits,
// until cancel. It runs on the main thread, before anything is saved. It
// doesn't as the system suspends MixMusic: a computer that wakes, and a
// phone's app in the background, have it run on.
func (a *App) OnQuit(fn func()) (cancel func()) { return a.quits.add(fn) }

// Close waits for the likes and dislikes kept beside their callers, the
// covers of mixes tried again to remove, the records of the offline
// cache's tracks written beside the player, the
// downloads, the covers fetched beside the app's callers and the
// scrobblers' sends to stop, then saves at once what waits to be saved, as
// flush does. It is for an app whose folders go as it ends, as a test's
// do, once its player closed: MixMusic itself quits with flush, which
// waits on none of them.
func (a *App) Close() {
	a.marking.Wait()
	a.uncovering.Wait()
	a.keptOffline.noting.Wait()
	a.stopDownloadsWatch()
	a.stopCards()
	a.downloads.Close()
	a.cache.Close()
	a.closeLocalFiles()
	a.artStore.Close()
	a.stopScrobbling()
	a.stopMemory()
	a.stopLyricsTiming()
	a.closeSung()
	a.stopMixpoints()
	a.stopImport()
	a.stopOverlay()
	a.stopGenres()
	a.stopDiscovery()
	a.stopGivenBack()
	a.stopSoloist()
	a.flush()
}

// flush saves at once what waits a moment to be saved, as MixMusic quits:
// it gives a device the player has to itself back its rate, its format
// and its volume first (#659), as the player's output doesn't stop, stops
// following settings.json, ends what runs (OnQuit), saves (Save), and last
// makes the backup of each quit, when the settings ask for one.
func (a *App) flush() {
	output.Release()
	a.mu.Lock()
	stop := a.stopWatch
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
	a.quits.tell()
	a.Save()
	// Once all is saved, the backup of each quit, if the settings ask.
	a.backupAtQuit()
}

// Save saves at once what waits a moment to be saved: what the windows
// hold back, then the queue and the volume, the index of the downloads,
// where episodes were left,
// then settings.json where it holds no settings MixMusic can read: gone,
// or with a mistake, which is kept as settings.json.broken, so that the
// next start doesn't fall back to the settings of a new install. The
// windows go first, as the main window saves the settings it changed,
// whose volume may be older than the player's. It runs on the main thread
// as MixMusic quits, or as the system suspends it (lifecycle.go), and
// never waits on the player's goroutine, which may wait on the main
// thread itself.
func (a *App) Save() {
	a.mu.Lock()
	fns := a.flushers
	a.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
	if p := a.goPlayer.Load(); p != nil {
		p.Flush()
	}
	a.downloads.Flush()
	if err := a.positions.Flush(); err != nil {
		log.Printf("mixmusic: keeping where episodes were left: %v", err)
	}
	a.labels.save()
	a.parts.save()
	if err := a.settings.Flush(); err != nil {
		log.Printf("mixmusic: saving settings.json: %v", err)
	}
}
