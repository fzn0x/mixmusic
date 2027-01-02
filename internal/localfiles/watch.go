package localfiles

// The watch of the folders of music: while MixMusic runs, the system tells
// of what changes in them, and the index reads only that again (update),
// once the changes settle, so that a folder copied in is read once, whole,
// and no scan reads the folders again. Each system tells with its own API:
// ReadDirectoryChangesW on Windows (watch_windows.go), FSEvents on macOS
// (watch_darwin.go) and inotify on Linux (watch_linux.go). A folder that
// can't be watched, as one on a network drive, whose changes made from
// other computers the system doesn't hear of, is read as MixMusic starts
// and when asked, as before, and Settings tells why; one on a network
// drive is read again on a timer too (#925), as is a network share, which
// no system watches (share.go).

import (
	"context"
	"errors"
	"log"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// Why a folder can't be watched, in the words Settings tells them in.
var (
	ErrNetworkDrive   = errors.New("it's on a network drive")
	ErrRemovableDrive = errors.New("it's on a removable drive, which a watch would keep from being ejected")
	ErrWatchLimit     = errors.New("the system's limit on watched folders is reached")
	ErrCantWatch      = errors.New("this system doesn't tell of changes to folders")
)

// Changes are what a watch of a folder of music tells, from goroutines of
// its own.
type Changes struct {
	// Changed tells that what the file at path holds changed: it was
	// written, or its time of change was set. A folder's changes are its
	// files'.
	Changed func(path string)
	// Moved tells that path, a file or a folder, was made, renamed to or
	// from, or removed: a folder there is read whole.
	Moved func(path string)
	// Lost tells that the watch lost track of what changed, as when too
	// much changed at once for the system to keep: the folders are
	// scanned.
	Lost func()
	// Ended tells that the watch stopped by itself, and why: as when the
	// folder went, its drive was unplugged, or the system's limit on
	// watched folders was reached as folders were added to it.
	Ended func(err error)
}

// A WatchFolder watches folder, a folder of music, and the folders in it,
// telling of their changes until stop, which tells nothing after it
// returns. It fails where the folder can't be watched: on a network drive
// (ErrNetworkDrive) or a removable one (ErrRemovableDrive), past the
// system's limit on watched folders (ErrWatchLimit), or on a system that
// doesn't tell of changes (ErrCantWatch).
type WatchFolder func(folder string, tell Changes) (stop func(), err error)

// settle is how long the watch waits once the changes stop before the
// index reads them, and longest how long it waits at most while they go
// on: a folder copied in, file after file, is read once. retryEvery is how
// often a folder that went, as on a drive unplugged, is looked for, to be
// watched again once it's back. maxChanges bounds the changes kept: past
// it, the folders are scanned instead.
var (
	settle     = time.Second
	longest    = 5 * time.Second
	retryEvery = 30 * time.Second
	maxChanges = 10000
)

// probeFor bounds how long the timer of the folders on a network drive
// waits for each to answer a look at it (probeStat) before it has them
// scanned: one that doesn't answer, as a server gone quiet behind a hard
// NFS mount or SMB's long wait to connect, isn't scanned, so that the
// scan, which holds the index's work, doesn't keep the watch's updates
// and the edits of tags waiting. Tests shorten it, and give their own
// probeStat.
var (
	probeFor  = 5 * time.Second
	probeStat = func(path string) error { _, err := os.Stat(path); return err }
)

// WatcherOptions are how a Watcher watches.
type WatcherOptions struct {
	// Watch watches a folder, as the system does when it's nil.
	Watch WatchFolder
	// Rescan scans the folders of music, as when a watch lost track of
	// what changed, or a folder went or came back.
	Rescan func()
	// RescanNetwork scans again the folders of music of folders, those on
	// a network drive, which can't be watched, as Every has them: it
	// starts the scan, and doesn't wait for it.
	RescanNetwork func(folders []string)
	// Offline tells whether the network is gone, as the system tells: the
	// folders on a network drive aren't scanned meanwhile.
	Offline func() bool
}

// Watcher watches the folders of music while MixMusic runs, and has the
// index read what changed in them. It is safe for concurrent use.
type Watcher struct {
	x      *Index
	watch  WatchFolder
	rescan func()
	ctx    context.Context
	cancel context.CancelFunc
	// rescanNetwork and offline are WatcherOptions' RescanNetwork and
	// Offline.
	rescanNetwork func(folders []string)
	offline       func() bool
	// kick wakes run: the folders to watch, or the changes, changed.
	// late tells it of a folder on a network drive whose look answered
	// after probeFor.
	kick chan struct{}
	late chan string
	wg   sync.WaitGroup

	mu sync.Mutex
	// want are the folders to watch, and folders those watched or
	// tried, by their paths.
	want    []string
	folders map[string]*watched
	// changes are the paths changed since the last update, each true
	// when it was made, renamed or removed; lost is set when a scan
	// must read them, between first and last, the times of the first
	// and the last change.
	changes     map[string]bool
	lost        bool
	first, last time.Time
	// updating is set while the index reads the changes, and check when
	// a folder of music may have gone.
	updating, check bool
	// every is how often the folders on a network drive are scanned
	// again: never while it's 0. probing are those whose look, before
	// such a scan, hasn't returned yet, and owed those whose look
	// answered late while a scan ran, which would drop theirs: they're
	// scanned once it ends (scanOwed).
	every   time.Duration
	probing map[string]bool
	owed    map[string]bool
}

// watched is a folder of music, as the watch has it.
type watched struct {
	// stop stops its watch, nil while it isn't watched: as it can't be,
	// as why tells, or while it isn't there, when it's looked for again.
	stop func()
	why  string
	// network is set when it can't be watched as it's on a network
	// drive, or is a network share, as share is then.
	network, share bool
	// ended is why its watch stopped by itself, until run takes it in.
	ended error
}

// NewWatcher watches nothing, until Set names the folders to watch.
func NewWatcher(x *Index, opts WatcherOptions) *Watcher {
	w := &Watcher{x: x, watch: opts.Watch, rescan: opts.Rescan, rescanNetwork: opts.RescanNetwork, offline: opts.Offline,
		kick: make(chan struct{}, 1), late: make(chan string, 16), folders: map[string]*watched{}, changes: map[string]bool{}, probing: map[string]bool{},
		owed: map[string]bool{}}
	if w.watch == nil {
		w.watch = watchFolder
	}
	if w.rescan == nil {
		w.rescan = func() {}
	}
	if w.rescanNetwork == nil {
		w.rescanNetwork = func([]string) {}
	}
	if w.offline == nil {
		w.offline = func() bool { return false }
	}
	w.ctx, w.cancel = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()
	return w
}

// Set watches folders, and no others.
func (w *Watcher) Set(folders []string) {
	w.mu.Lock()
	w.want = slices.Clone(folders)
	w.mu.Unlock()
	w.poke()
}

// Every has the folders on a network drive, whose changes the system
// doesn't tell, scanned again every d, while the network is there: never
// while d is 0.
func (w *Watcher) Every(d time.Duration) {
	w.mu.Lock()
	changed := w.every != d
	w.every = d
	w.mu.Unlock()
	if changed {
		w.poke()
	}
}

// OnNetwork reports whether folder can't be watched as it's on a network
// drive, which Every has scanned again.
func (w *Watcher) OnNetwork(folder string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for path, f := range w.folders {
		if settings.SamePath(path, folder) {
			return f.network
		}
	}
	return false
}

// Close stops the watches, and waits for an update under way.
func (w *Watcher) Close() {
	w.cancel()
	w.wg.Wait()
}

// Unwatched tells why MixMusic can't watch folder for changes, as when
// it's on a network drive: "" while it watches it, and while the folder
// isn't there, as its scan tells.
func (w *Watcher) Unwatched(folder string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	for path, f := range w.folders {
		if settings.SamePath(path, folder) {
			return f.why
		}
	}
	return ""
}

// poke wakes run.
func (w *Watcher) poke() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// run follows the folders to watch, and has the index read the changes
// once they settle, and the folders on a network drive scanned as Every
// has them, until Close.
func (w *Watcher) run() {
	defer w.wg.Done()
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	retry := time.NewTicker(retryEvery)
	defer retry.Stop()
	// network ticks as Every has the folders on a network drive scanned,
	// every: nil while it's 0.
	var network *time.Ticker
	var every time.Duration
	defer func() {
		if network != nil {
			network.Stop()
		}
	}()
	for {
		var tick <-chan time.Time
		if network != nil {
			tick = network.C
		}
		select {
		case <-w.ctx.Done():
			timer.Stop()
			w.stopAll()
			return
		case <-w.kick:
			w.follow()
		case <-timer.C:
			w.apply()
		case <-retry.C:
			w.lookAgain()
			w.scanOwed()
		case <-tick:
			w.scanNetwork()
		case path := <-w.late:
			w.scanLate(path)
		}
		if d := w.interval(); d != every {
			every = d
			if network != nil {
				network.Stop()
				network = nil
			}
			if d > 0 {
				network = time.NewTicker(d)
			}
		}
		if d, ok := w.due(); ok {
			timer.Reset(d)
		} else {
			timer.Stop()
		}
	}
}

// interval is how often the folders on a network drive are scanned, as
// Every has them.
func (w *Watcher) interval() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.every
}

// scanNetwork has the folders on a network drive scanned again, beside
// run, while the network is there: their changes, which no watch tells,
// show without a rescan. Only those that answer a look within probeFor
// are scanned, and one whose last look hasn't returned isn't looked at
// again.
func (w *Watcher) scanNetwork() {
	if w.offline() {
		return
	}
	w.mu.Lock()
	var folders []string
	for _, path := range w.want {
		if f := w.folders[path]; f != nil && f.network && !w.probing[path] {
			folders = append(folders, path)
			w.probing[path] = true
		}
	}
	w.mu.Unlock()
	if len(folders) == 0 {
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		if answered := w.probe(folders); len(answered) > 0 && w.ctx.Err() == nil {
			w.mu.Lock()
			for _, path := range answered {
				delete(w.owed, path)
			}
			w.mu.Unlock()
			w.rescanNetwork(answered)
		}
	}()
}

// probe looks at each of folders, which scanNetwork marked as probing,
// at once, and returns those that answered within probeFor, whether
// they're there or not: the scan tells of one that isn't. A look that
// doesn't return goes on alone, as the system may never end it, and keeps
// its folder from being looked at again until it does; one that returns
// late, there, has its folder scanned then (scanLate), as a server
// waking slowly would else never be scanned on the timer.
func (w *Watcher) probe(folders []string) []string {
	answers := make(chan string, len(folders))
	stat := probeStat
	// gaveUp is set, under w.mu, once probe stops waiting.
	gaveUp := false
	for _, path := range folders {
		look := stat
		if IsShare(path) {
			look = func(p string) error { return w.x.lookAt(w.ctx, p, false) }
		}
		go func() {
			err := look(path)
			w.mu.Lock()
			delete(w.probing, path)
			late := gaveUp
			if !late {
				answers <- path // it has room for each
			}
			w.mu.Unlock()
			if late && err == nil {
				select {
				case w.late <- path:
				default: // the next tick looks again
				}
			}
		}()
	}
	timeout := time.NewTimer(probeFor)
	defer timeout.Stop()
	stop := func() {
		w.mu.Lock()
		gaveUp = true
		w.mu.Unlock()
	}
	var answered []string
	for len(answered) < len(folders) {
		select {
		case path := <-answers:
			answered = append(answered, path)
		case <-timeout.C:
			stop()
			// With those that answered as it gave up.
			for {
				select {
				case path := <-answers:
					answered = append(answered, path)
				default:
					return answered
				}
			}
		case <-w.ctx.Done():
			stop()
			return nil
		}
	}
	return answered
}

// scanLate has scanned the folder on a network drive at path, whose look
// answered after probeFor: now, or once the scan that runs ends, as
// ScanSome drops a scan asked for meanwhile (scanOwed).
func (w *Watcher) scanLate(path string) {
	w.mu.Lock()
	w.owed[path] = true
	w.mu.Unlock()
	w.scanOwed()
}

// scanOwed has the folders owed a scan scanned, once the index scans
// none: while the timer is on, the network is there, and each is still
// one of the folders on a network drive. One that no longer is, or with
// the timer off, owes nothing.
func (w *Watcher) scanOwed() {
	w.mu.Lock()
	var folders []string
	for path := range w.owed {
		if f := w.folders[path]; w.every == 0 || f == nil || !f.network || !slices.Contains(w.want, path) {
			delete(w.owed, path)
			continue
		}
		folders = append(folders, path)
	}
	w.mu.Unlock()
	if len(folders) == 0 || w.ctx.Err() != nil || w.offline() || w.x.scanningNow() {
		return
	}
	w.mu.Lock()
	for _, path := range folders {
		delete(w.owed, path)
	}
	w.mu.Unlock()
	slices.Sort(folders)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.rescanNetwork(folders)
	}()
}

// due tells how long until the changes are read, false without any, or
// while an update reads those before.
func (w *Watcher) due() (time.Duration, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.updating || len(w.changes) == 0 && !w.lost {
		return 0, false
	}
	return max(min(time.Until(w.last.Add(settle)), time.Until(w.first.Add(longest))), 0), true
}

// apply has the index read the changes that settled, beside run: a scan
// when the watch lost track, or one of the folders changed itself.
func (w *Watcher) apply() {
	if d, ok := w.due(); !ok || d > 0 {
		return
	}
	w.mu.Lock()
	changes, lost := w.changes, w.lost
	w.changes, w.lost, w.first, w.last = map[string]bool{}, false, time.Time{}, time.Time{}
	w.updating = true
	w.mu.Unlock()
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		rescan := lost || w.x.update(w.ctx, changes)
		if rescan && w.ctx.Err() == nil {
			w.rescan()
		}
		w.mu.Lock()
		w.updating = false
		w.check = w.check || rescan
		w.mu.Unlock()
		w.poke()
	}()
}

// follow watches the folders Set named: it stops the watches of those no
// longer named, takes in those that ended, and those of folders that went,
// and starts those of the folders new to it.
func (w *Watcher) follow() {
	w.mu.Lock()
	var stops []func()
	var open, look []string
	for path, f := range w.folders {
		switch {
		case !slices.Contains(w.want, path):
			delete(w.folders, path)
		case f.ended != nil:
			// What it lost meanwhile, a scan reads; a folder that went is
			// looked for again, and one past the limit stays unwatched.
			if errors.Is(f.ended, ErrWatchLimit) {
				f.why = whyUnwatched(f.ended)
			}
			f.ended = nil
		case w.check && f.stop != nil:
			look = append(look, path)
			continue
		default:
			continue
		}
		if f.stop != nil {
			stops = append(stops, f.stop)
			f.stop = nil
		}
	}
	w.check = false
	for _, path := range w.want {
		if _, ok := w.folders[path]; !ok {
			open = append(open, path)
		}
	}
	w.mu.Unlock()
	for _, stop := range stops {
		stop()
	}
	// A folder of music that went, or was renamed, is watched again once
	// it's back.
	for _, path := range look {
		if _, err := os.Stat(path); err == nil {
			continue
		}
		w.mu.Lock()
		f := w.folders[path]
		var stop func()
		if f != nil {
			stop, f.stop = f.stop, nil
		}
		w.mu.Unlock()
		if stop != nil {
			stop()
		}
	}
	for _, path := range open {
		w.open(path)
	}
	if len(stops) > 0 || len(open) > 0 {
		w.x.changed()
	}
}

// open watches the folder at path, unless it isn't there, and reports
// whether it does.
func (w *Watcher) open(path string) bool {
	f := &watched{}
	w.mu.Lock()
	old := w.folders[path]
	w.folders[path] = f
	w.mu.Unlock()
	if old != nil && old.stop != nil {
		old.stop()
	}
	if IsShare(path) {
		// A network share, which no system watches: it's scanned on the
		// timer of the folders on a network drive.
		w.mu.Lock()
		f.network, f.share = true, true
		w.mu.Unlock()
		return false
	}
	if _, err := os.Stat(path); err != nil {
		return false
	}
	stop, err := w.watch(path, w.changesOf(path, f))
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil {
		f.why, f.network = whyUnwatched(err), errors.Is(err, ErrNetworkDrive)
		log.Printf("mixmusic: watching %s for changes: %v", path, err)
		return false
	}
	f.stop = stop
	return true
}

// lookAgain watches the folders that weren't there, or whose watch
// stopped as they went, once they're back, and has them scanned: those
// that can't be watched too, as on a network drive, whose return no watch
// tells of.
func (w *Watcher) lookAgain() {
	w.mu.Lock()
	var back []string
	for path, f := range w.folders {
		if f.stop == nil && f.why == "" && f.ended == nil && !f.share {
			back = append(back, path)
		}
	}
	w.mu.Unlock()
	came := false
	for _, path := range back {
		if _, err := os.Stat(path); err == nil {
			w.open(path)
			came = true
		}
	}
	if came {
		w.x.changed()
		w.rescan()
	}
}

// stopAll stops every watch, as the Watcher closes.
func (w *Watcher) stopAll() {
	w.mu.Lock()
	var stops []func()
	for path, f := range w.folders {
		if f.stop != nil {
			stops = append(stops, f.stop)
		}
		delete(w.folders, path)
	}
	w.mu.Unlock()
	for _, stop := range stops {
		stop()
	}
}

// changesOf is what the watch of the folder at path, as f has it, tells
// the Watcher.
func (w *Watcher) changesOf(path string, f *watched) Changes {
	return Changes{
		Changed: func(p string) { w.note(p, false) },
		Moved:   func(p string) { w.note(p, true) },
		Lost:    w.lose,
		Ended: func(err error) {
			w.mu.Lock()
			if w.folders[path] == f {
				f.ended = err
			}
			w.mu.Unlock()
			w.lose()
		},
	}
}

// note takes in that path changed: moved when it was made, renamed or
// removed. A file of a kind the library doesn't take, only written, as a
// log or a download's part, changes nothing, but a cue sheet does.
func (w *Watcher) note(path string, moved bool) {
	if !moved && !Plays(path) && !isCue(path) {
		return
	}
	w.mu.Lock()
	switch {
	case w.lost:
	case len(w.changes) >= maxChanges:
		w.lost, w.changes = true, map[string]bool{}
	default:
		w.changes[path] = w.changes[path] || moved
	}
	w.noted()
	w.mu.Unlock()
	w.poke()
}

// lose takes in that a watch lost track of what changed: the folders are
// scanned once the changes settle.
func (w *Watcher) lose() {
	w.mu.Lock()
	w.lost, w.changes = true, map[string]bool{}
	w.noted()
	w.mu.Unlock()
	w.poke()
}

// noted keeps the time of a change; w.mu is held.
func (w *Watcher) noted() {
	now := time.Now()
	if w.first.IsZero() {
		w.first = now
	}
	w.last = now
}

// WhyUnwatchable is why a folder isn't watched, as Watcher.Unwatched says
// it in English, when the system doesn't tell which of ErrNetworkDrive,
// ErrRemovableDrive, ErrWatchLimit or ErrCantWatch; it says those by the
// error's words, which start with theirs.
const WhyUnwatchable = "the system can't watch it"

// whyUnwatched words why a folder can't be watched, as Settings tells it.
func whyUnwatched(err error) string {
	for _, known := range []error{ErrNetworkDrive, ErrRemovableDrive, ErrWatchLimit, ErrCantWatch} {
		if errors.Is(err, known) {
			return err.Error()
		}
	}
	return WhyUnwatchable
}
