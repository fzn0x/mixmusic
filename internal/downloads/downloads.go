// Package downloads keeps the tracks the user chooses to play without the
// network, apart from the offline cache, which keeps what played lately
// and drops it as it fills: a folder of their audio and covers, with an
// index of what it holds. Two workers download what waits, in the order
// it was asked for, going on where a download stopped, after a restart
// too, and check each file before keeping it. Downloads wait while the
// network is gone, on a metered connection unless allowed, while YouTube
// turns requests down, and on a full disk.
package downloads

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// Fetcher downloads the audio of videos: *stream.Proxy.
type Fetcher interface {
	Download(ctx context.Context, videoID string, resume func(s stream.Stream) (int64, error), w io.Writer, progress func(done, size int64)) (stream.Stream, error)
}

// Matcher finds the recording of a Spotify track on YouTube Music:
// *match.Matcher.
type Matcher interface {
	Match(ctx context.Context, t media.Track) (media.Track, error)
}

// Cache is the offline cache, which hands over the tracks it holds:
// *stream.Cache.
type Cache interface {
	Find(videoID string) (path, mime string, ok bool)
	Take(videoID, dst string) (bool, error)
}

// Network tells whether the network answers: *online.Watch.
type Network interface {
	Check(ctx context.Context) bool
	Wait(ctx context.Context) error
}

// Options are what a Manager downloads with. Each may be nil, but Fetcher.
type Options struct {
	Fetcher Fetcher
	Matcher Matcher
	Cache   Cache
	Network Network
	// Art returns the bytes of a cover, as its host sent them.
	Art func(ctx context.Context, url string) ([]byte, error)
	// Avoid are folders the downloads never move into, as the cache's.
	Avoid []string
	// AvoidFunc returns dynamic folders the downloads never move into.
	AvoidFunc func() []string
	// Exists is set for a folder the user chose, which Open doesn't make
	// when it's missing: it waits for it, as for a drive plugged in again.
	Exists bool
	// Default is the folder the downloads are in unless the user chose
	// another, which Status.Chosen tells them from.
	Default string
	// Pending, when set, is a file on this device that keeps the tracks
	// asked for while the folder is away, as on an SD card taken out,
	// until it's back: a restart meanwhile loses none of them (#1440).
	Pending string
	// Hides reports whether the settings hide t, as explicit: a track they
	// hide doesn't download, nor a Spotify track whose recording they hide
	// (#583).
	Hides func(t media.Track) bool
	// Done, when set, is told of each track whose download is done, as it
	// was asked for, and the video whose audio plays it, beside the
	// workers: the app keeps its lyrics then (lyrics.go).
	Done func(t media.Track, video string)
	// Playing, when set, reports whether a song plays from the audio of a
	// video, by its audio key: the file it plays from stays until the next
	// start as another takes its place (again.go).
	Playing func(audio string) bool
	// Language, when set, is the settings' Audio language, which a track
	// downloads in as it is added (#663): an audio track's language, or ""
	// for a video's original audio.
	Language func() string
	// AAC, when set, tells whether the settings ask for AAC (#1622), as the
	// Fetcher then gives: a copy in Opus of the Cache's isn't taken, but at
	// data saver, which has no AAC.
	AAC func() bool
}

// These are the times the manager keeps; tests shorten them.
var (
	// retryWaits are the waits before each try again of a download that
	// failed for a reason that may pass: once they ran out, it failed.
	retryWaits = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute}
	// throttleFor is how long downloads wait once YouTube turned one down.
	throttleFor = 15 * time.Minute
	// diskFullFor is how long downloads wait on a full disk before trying
	// again; failingFor how long after failingAfter failures in a row.
	diskFullFor  = 10 * time.Minute
	failingFor   = 10 * time.Minute
	failingAfter = 5
	// startGap spaces out the downloads asking YouTube for their streams,
	// so that a batch of hundreds doesn't look like a bot to it, nor take
	// the streams playback needs.
	startGap = 3 * time.Second
	// saveAfter is how long the index waits to be written after a change.
	saveAfter = 2 * time.Second
	// tellEvery is how often watchers are told of progress, at most.
	tellEvery = 250 * time.Millisecond
	// busyWait is how long a track waits whose audio another worker
	// downloads.
	busyWait = 2 * time.Second
)

// workers is how many tracks download at once.
const workers = 2

// BigCount and BigBytes are how many tracks, or bytes, a download takes
// before MixMusic asks first, or, for a download that starts on its own,
// leaves it to the page that asks.
const (
	BigCount = 100
	BigBytes = 1 << 30
)

// The holds, which keep downloads from starting; those of holdCancels stop
// the downloads under way too, whose parts stay.
const (
	holdPaused    = "paused"
	holdOffline   = "offline"
	holdMetered   = "metered"
	holdThrottled = "throttled"
	holdDisk      = "disk"
	holdFolder    = "folder"
	holdFailing   = "failing"
	holdMoving    = "moving"
)

// holdOrder is the order in which holds tell why downloads wait: the first
// that holds.
var holdOrder = []string{holdFolder, holdMoving, holdPaused, holdOffline, holdMetered, holdDisk, holdThrottled, holdFailing}

// The holds as Status.HoldKind tells them, for the windows to say why
// the downloads wait in their language, with Status.HoldArgs.
const (
	// HoldPaused: the user paused them.
	HoldPaused = holdPaused
	// HoldOffline: they wait for the network.
	HoldOffline = holdOffline
	// HoldMetered: they wait for a connection that isn't metered.
	HoldMetered = holdMetered
	// HoldThrottled: YouTube turns requests down for a while.
	HoldThrottled = holdThrottled
	// HoldDisk: the disk is full.
	HoldDisk = holdDisk
	// HoldFolder: the folder can't be reached, of HoldArgs' first; with a
	// second, the error why its index can't be read, and a third, its
	// words without the paths it names, for a phone, which shows none.
	HoldFolder = holdFolder
	// HoldFailing: downloads kept failing, for the Reason of HoldArgs'
	// first, and the words of its second.
	HoldFailing = holdFailing
	// HoldMoving: they move to the folder of HoldArgs' first.
	HoldMoving = holdMoving
)

func holdCancels(kind string) bool {
	return kind == holdPaused || kind == holdOffline || kind == holdFolder || kind == holdMoving || kind == holdMetered
}

// hold keeps downloads from starting, until until, if set: why tells it
// in English, for the logs and the tests, and args are what the windows
// need to tell it in their language, as Status.HoldArgs.
type hold struct {
	why   string
	args  []string
	until time.Time
}

// Manager keeps the downloads of a folder. Its methods are safe for
// concurrent use, and those of a nil Manager tell that it holds nothing.
type Manager struct {
	opts Options

	mu  sync.Mutex
	dir string
	idx *index
	// restoring is set while a backup's tracks are added, which keep
	// the time they were first asked for (AddRestored).
	restoring bool
	// err is why the folder can't be used, or nil.
	err error
	// away is set while the folder's storage is away, as SetAway tells,
	// and unsaved is the index it held then, which changed since it was
	// last written: written once the folder is back (away.go).
	away    bool
	unsaved *index
	// aways counts the calls of SetAway(true), for BackAfter (away.go).
	aways uint64
	// serving are the files Serve has open, which close once the folder
	// goes (away.go).
	serving []*os.File
	holds   map[string]hold
	jobs    map[string]*job // the downloads under way, by track ID
	// busy are the videos being downloaded, by ID.
	busy map[string]bool
	// tries counts the tries of each track since it last downloaded, and
	// nextAt is when it may try again.
	tries  map[string]int
	nextAt map[string]time.Time
	// failing counts the failures in a row, of any track.
	failing int
	// batchDone counts the tracks done since the queue was last empty.
	batchDone int
	// kick is closed, and replaced, to have the workers look again.
	kick chan struct{}
	// startAt is when the next download may ask YouTube for its stream.
	startAt time.Time
	// saveTimer writes the index a moment after a change.
	saveTimer *time.Timer
	dirty     bool
	started   bool
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup

	snap atomic.Pointer[Snapshot]
	seq  uint64 // the snapshots' versions

	watchMu  sync.Mutex
	watchers []*func()
	toldAt   time.Time
	telling  bool
	// replaced are the files that others took the place of as songs played
	// from them, by the audio key (replace).
	replaced map[string][]*file
}

// Open opens the downloads kept in dir, making it when it doesn't exist,
// unless opts.Exists. A folder that can't be used, as on a drive
// unplugged, holds the downloads, and Status tells why; tracks stream as
// before meanwhile.
func Open(dir string, opts Options) *Manager {
	m := &Manager{opts: opts, dir: dir, holds: map[string]hold{}, jobs: map[string]*job{}, busy: map[string]bool{},
		tries: map[string]int{}, nextAt: map[string]time.Time{}, kick: make(chan struct{})}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.idx = newIndex()
	var err error
	if opts.Exists {
		// A drive unplugged leaves its folder's name behind it: on macOS,
		// /Volumes/<name>, which making it again would put on the startup
		// disk.
		var info os.FileInfo
		if info, err = os.Stat(dir); err == nil && !info.IsDir() {
			err = errors.New("not a folder")
		}
	} else {
		err = os.MkdirAll(dir, 0o755)
	}
	pending := readPending(opts.Pending)
	if err != nil {
		m.err = err
		m.holds[holdFolder] = hold{why: "The folder of your downloads can't be reached: " + dir, args: []string{dir}}
	} else if idx, _, err := readIndex(dir); err != nil {
		m.err = err
		m.holds[holdFolder] = hold{why: "The downloads in " + dir + " can't be read: " + err.Error(), args: unreadableArgs(dir, err)}
	} else {
		m.idx = idx
		if pending != nil {
			// Asked for while the folder was away, before a restart.
			m.idx, m.dirty = joined(idx, pending), true
			pending = nil
		}
		if m.idx.Paused {
			m.holds[holdPaused] = hold{why: "Paused"}
		}
	}
	m.mu.Lock()
	if pending != nil {
		// The folder is away still: what was asked for meanwhile waits.
		m.idx = pending
		if pending.Paused {
			m.holds[holdPaused] = hold{why: "Paused"}
		}
	}
	m.writeNow()
	m.publish()
	m.mu.Unlock()
	return m
}

// Start starts the workers, once the folder was checked: files that went
// missing download again, and what couldn't be deleted before goes.
func (m *Manager) Start() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.mu.Unlock()
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.check()
		for range workers {
			m.wg.Add(1)
			go func() {
				defer m.wg.Done()
				m.work()
			}()
		}
	}()
}

// Close stops the downloads under way, which go on from their parts at the
// next start, and writes the index.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.cancel()
	m.wg.Wait()
	m.Flush()
}

// Flush writes the index now, if it changed.
func (m *Manager) Flush() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writeNow()
}

// check deletes what couldn't be deleted before, and the parts no track
// waits for, and has the tracks whose files went missing download again.
func (m *Manager) check() {
	m.mu.Lock()
	if m.err != nil {
		m.mu.Unlock()
		return
	}
	dir := m.dir
	// One a download took the name of since stays.
	var pending []string
	tried := map[string]bool{}
	for _, p := range m.idx.Pending {
		tried[p] = true
		if !m.idx.uses(p) {
			pending = append(pending, p)
		}
	}
	files := map[string]string{}
	for video, f := range m.idx.Files {
		files[video] = f.Path
	}
	m.mu.Unlock()

	var left []string
	for _, p := range pending {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil && !errors.Is(err, os.ErrNotExist) {
			left = append(left, p)
		}
	}
	var gone []string
	for video, p := range files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); errors.Is(err, os.ErrNotExist) {
			gone = append(gone, video)
		}
	}
	var parts []string
	if entries, err := os.ReadDir(filepath.Join(dir, "audio")); err == nil {
		for _, e := range entries {
			name := e.Name()
			if video, ok := strings.CutSuffix(strings.TrimPrefix(name, "."), ".part"); ok && strings.HasPrefix(name, ".") {
				parts = append(parts, video)
			}
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dir != dir {
		return // moved meanwhile
	}
	// What failed to go meanwhile stays to go.
	for _, p := range m.idx.Pending {
		if !tried[p] {
			left = append(left, p)
		}
	}
	m.idx.Pending = left
	for _, video := range parts {
		if !m.busy[video] && !m.wanted(video) {
			os.Remove(m.partPath(video))
		}
	}
	for _, video := range gone {
		m.missing(video, files[video])
	}
	if len(gone) > 0 || len(left) != len(tried) {
		m.changed()
	}
}

// missing has the tracks of video download again, as the file at path went,
// unless another took its place meanwhile. Its caller holds mu.
func (m *Manager) missing(video, path string) {
	if f := m.idx.Files[video]; f == nil || f.Path != path {
		return
	}
	log.Printf("mixmusic: the download of %s went missing; downloading it again", video)
	delete(m.idx.Files, video)
	for id, e := range m.idx.Tracks {
		if e.video() != video || e.Again == "" {
			continue
		}
		if e.Failed == "" {
			e.Quality = e.Again // it waited to come in it
		}
		// Why it didn't come in another quality keeps nothing now.
		e.Again, e.Failed, e.Reason = "", "", ""
		delete(m.tries, id)
		delete(m.nextAt, id)
	}
}

// Folder returns the folder the downloads are in.
func (m *Manager) Folder() string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dir
}

// OwnsAudioFile reports whether name (a file inside the downloads audio
// directory) belongs to an active or completed download and must be
// protected when the cache shares the same folder. While the folder is
// held, its index unknown, as on an SD card ejected or one whose index a
// later MixMusic wrote, every file may be a download: each is (#1440).
func (m *Manager) OwnsAudioFile(name string) bool {
	if m == nil || name == "" {
		return false
	}
	m.mu.Lock()
	held := m.err != nil
	m.mu.Unlock()
	if held {
		return true
	}
	vid := audioVideoStem(name)
	if vid == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy[vid] {
		return true
	}
	is := func(p string) bool { return sameFileName(filepath.Base(filepath.FromSlash(p)), name) }
	if f := m.idx.Files[vid]; f != nil && is(f.Path) {
		return true
	}
	// A song may still play from one that is to go.
	return slices.ContainsFunc(m.idx.Pending, is)
}

// audioVideoStem is the video that a file named name holds the audio of, by
// its audio key, as nameFor names it, or "".
func audioVideoStem(name string) string {
	for _, ext := range []string{".webm", ".m4a"} {
		if stem, ok := strings.CutSuffix(name, ext); ok {
			if i := strings.LastIndexByte(stem, '.'); i >= 0 {
				if _, err := strconv.Atoi(stem[i+1:]); err == nil {
					return stem[:i]
				}
			}
			return stem
		}
	}
	return ""
}

func sameFileName(a, b string) bool {
	if os.PathSeparator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Watch has fn told, from any goroutine, when what the downloads hold or
// do changes, and of their progress a few times a second, until cancel.
func (m *Manager) Watch(fn func()) (cancel func()) {
	if m == nil {
		return func() {}
	}
	f := &fn
	m.watchMu.Lock()
	m.watchers = append(slices.Clone(m.watchers), f)
	m.watchMu.Unlock()
	return func() {
		m.watchMu.Lock()
		m.watchers = slices.DeleteFunc(slices.Clone(m.watchers), func(g *func()) bool { return g == f })
		m.watchMu.Unlock()
	}
}

// tell tells the watchers at once.
func (m *Manager) tell() {
	m.watchMu.Lock()
	m.toldAt = time.Now()
	fns := m.watchers
	m.watchMu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// tellSoon tells the watchers, tellEvery at most, beside its caller, which
// may hold mu: a watcher may ask the manager what changed.
func (m *Manager) tellSoon() {
	m.watchMu.Lock()
	if m.telling {
		m.watchMu.Unlock()
		return
	}
	wait := max(tellEvery-time.Since(m.toldAt), 0)
	m.telling = true
	m.watchMu.Unlock()
	time.AfterFunc(wait, func() {
		m.watchMu.Lock()
		m.telling = false
		m.watchMu.Unlock()
		m.tell()
	})
}

// changed takes in a change of the index: it is written soon, the
// snapshot made again, and the watchers told. Its caller holds mu.
func (m *Manager) changed() {
	m.dirty = true
	if m.saveTimer == nil && (m.err == nil || m.opts.Pending != "") {
		m.saveTimer = time.AfterFunc(saveAfter, func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.saveTimer = nil
			m.writeNow()
		})
	}
	m.publish()
}

// writeNow writes the index, if it changed: while the folder is away, to
// Options.Pending, as what was asked for meanwhile. Its caller holds mu.
func (m *Manager) writeNow() {
	if !m.dirty {
		return
	}
	if m.err != nil {
		m.writePending()
		return
	}
	if err := m.idx.write(m.dir); err != nil {
		log.Printf("mixmusic: keeping the index of the downloads: %v", err)
		return
	}
	m.dirty = false
	m.dropPending()
}

// writePending keeps the index of the tracks asked for while the folder is
// away on this device, or deletes it once it holds nothing. Its caller
// holds mu.
func (m *Manager) writePending() {
	if m.opts.Pending == "" {
		return
	}
	x := m.idx
	if len(x.Tracks) == 0 && len(x.Collections) == 0 && !x.PausedSet {
		m.dropPending()
		m.dirty = false
		return
	}
	if err := x.writeFile(m.opts.Pending); err != nil {
		log.Printf("mixmusic: keeping the downloads asked for while their folder is away: %v", err)
		return
	}
	m.dirty = false
}

// dropPending deletes the index of what was asked for while the folder was
// away, which the folder's own holds now.
func (m *Manager) dropPending() {
	if m.opts.Pending == "" {
		return
	}
	if err := os.Remove(m.opts.Pending); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("mixmusic: deleting the downloads asked for while their folder was away: %v", err)
	}
}

// wake has the workers look for a download again. Its caller holds mu.
func (m *Manager) wake() {
	close(m.kick)
	m.kick = make(chan struct{})
}

// Add downloads tracks on their own, in quality: "best", "normal" or
// "saver". It returns how many it added; those it holds already stay as
// they are, but those that failed, which it tries again.
func (m *Manager) Add(tracks []media.Track, quality string) int {
	return m.add(tracks, quality, false)
}

// AddRestored is Add for the tracks of a backup's list of downloads, which
// say when they were first asked for (media.Track.Added): they keep that
// time, rather than the time of the restore (#1249).
func (m *Manager) AddRestored(tracks []media.Track, quality string) int {
	return m.add(tracks, quality, true)
}

func (m *Manager) add(tracks []media.Track, quality string, restored bool) int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.restoring = restored
	defer func() { m.restoring = false }()
	n := 0
	for _, t := range tracks {
		if m.pin(t, pinTrack, quality) {
			n++
		}
	}
	m.wake()
	m.changed()
	return n
}

// pin keeps t for pin, adding it in quality when it's new, and tells
// whether it was. A track that failed is tried again. A new track of a
// video found live is refused: a live stream has no file to keep. Its
// caller holds mu.
func (m *Manager) pin(t media.Track, pin, quality string) bool {
	if t.ID == "" {
		return false
	}
	if e, ok := m.idx.Tracks[t.ID]; ok {
		if !e.pinned(pin) {
			e.Pins = append(e.Pins, pin)
		}
		if e.Failed != "" {
			e.Failed, e.Reason = "", ""
			delete(m.tries, t.ID)
			delete(m.nextAt, t.ID)
		}
		return false
	}
	if m.idx.Live[videoOf(t)] {
		return false
	}
	m.idx.Seq++
	e := &entry{Track: t, Quality: cmp.Or(quality, "best"), Pins: []string{pin}, Seq: m.idx.Seq, Added: time.Now()}
	if m.restoring && t.Added > 0 {
		e.Added = time.UnixMilli(t.Added)
	}
	if m.opts.Language != nil {
		if lang := m.opts.Language(); stream.ValidTrack(lang) {
			e.Language = lang
		}
	}
	m.idx.Tracks[t.ID] = e
	return true
}

// AddCollection downloads the tracks of an album, a playlist, a mix or the
// liked songs, as c. A collection downloaded before takes the tracks it
// holds now, but a live stream, which it leaves out, and keeps those it no
// longer holds that are downloaded with it, until its download is
// removed. It returns how many tracks it added.
func (m *Manager) AddCollection(c Collection, tracks []media.Track, quality string) int {
	return m.collect(c, tracks, quality, false, false)
}

// AddCollectionRestored is AddCollection for a backup's list of downloads,
// as AddRestored is of Add.
func (m *Manager) AddCollectionRestored(c Collection, tracks []media.Track, quality string) int {
	return m.collect(c, tracks, quality, false, true)
}

// SyncCollection downloads the tracks added to c, a collection downloaded
// before, since: those of tracks, the tracks it holds now, that its
// download never held. The others stay as they are: one that failed isn't
// tried again, one whose download was removed isn't downloaded again, and
// one it no longer holds stays downloaded with it, as AddCollection keeps
// it. A collection not downloaded stays so. It returns how many tracks it
// added.
func (m *Manager) SyncCollection(c Collection, tracks []media.Track, quality string) int {
	return m.collect(c, tracks, quality, true, false)
}

// collect takes in tracks, those of the collection c, as AddCollection,
// or, when added, as SyncCollection.
func (m *Manager) collect(c Collection, tracks []media.Track, quality string, added, restored bool) int {
	if m == nil || c.ID == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.restoring = restored
	defer func() { m.restoring = false }()
	old, held := m.idx.Collections[c.ID]
	var had map[string]bool
	switch {
	case held:
		c.Added, c.Art = old.Added, old.Art
		had = make(map[string]bool, len(old.Tracks))
		for _, id := range old.Tracks {
			had[id] = true
		}
	case added:
		return 0
	default:
		c.Added = time.Now()
	}
	c.Tracks = make([]string, 0, len(tracks))
	listed := make(map[string]bool, len(tracks))
	n := 0
	for _, t := range tracks {
		if t.ID == "" {
			continue
		}
		// A track it held stays listed, whatever became of its download, so
		// that it isn't taken for one added.
		if !added || !had[t.ID] {
			if m.pin(t, c.ID, quality) {
				n++
			}
			if _, ok := m.idx.Tracks[t.ID]; !ok {
				continue
			}
		}
		listed[t.ID] = true
		c.Tracks = append(c.Tracks, t.ID)
	}
	// The tracks it no longer holds that are downloaded with it stay, after
	// the others: its download's removal removes them.
	if held {
		for _, id := range old.Tracks {
			if e, ok := m.idx.Tracks[id]; ok && !listed[id] && e.pinned(c.ID) {
				listed[id] = true
				c.Tracks = append(c.Tracks, id)
			}
		}
	}
	if c.Total <= len(c.Tracks) {
		c.Total = 0
	}
	m.idx.Collections[c.ID] = &c
	m.wake()
	m.changed()
	return n
}

// Remove removes the downloads of tracks, whatever keeps them: their
// downloads under way stop, and the files no other track plays go.
func (m *Manager) Remove(trackIDs ...string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range trackIDs {
		m.drop(id)
	}
	m.changed()
}

// Cancel stops the download of tracks, and removes them: as Remove.
func (m *Manager) Cancel(trackIDs ...string) { m.Remove(trackIDs...) }

// CancelAll stops every download under way or waiting, and removes them;
// what downloaded stays, as it is.
func (m *Manager) CancelAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.idx.Tracks {
		if !m.done(e) {
			m.drop(id)
		} else if m.renews(e) {
			m.keepAsIs(id, e)
		}
	}
	m.changed()
}

// RemoveCollection removes the download of a collection: its tracks no
// other download keeps go.
func (m *Manager) RemoveCollection(id string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.idx.Collections[id]
	if !ok {
		return
	}
	delete(m.idx.Collections, id)
	for _, tid := range c.Tracks {
		if e, ok := m.idx.Tracks[tid]; ok {
			e.unpin(id)
			if len(e.Pins) == 0 {
				m.drop(tid)
			}
		}
	}
	m.dropArt(c.Art)
	m.changed()
}

// RemoveAll removes every download.
func (m *Manager) RemoveAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id := range m.idx.Tracks {
		m.drop(id)
	}
	for id, c := range m.idx.Collections {
		delete(m.idx.Collections, id)
		m.dropArt(c.Art)
	}
	m.changed()
}

// drop removes the track id, stopping its download, and deletes the files
// no other track needs. Its caller holds mu.
func (m *Manager) drop(id string) {
	e, ok := m.idx.Tracks[id]
	if !ok {
		return
	}
	delete(m.idx.Tracks, id)
	delete(m.tries, id)
	delete(m.nextAt, id)
	if j := m.jobs[id]; j != nil {
		j.cancel(errRemoved)
	}
	// A folder that went keeps its files: its index, read again once it's
	// back, has the tracks it holds (away.go).
	if m.err != nil {
		return
	}
	m.tidy(e.video())
	m.dropArt(e.Art)
}

// needed reports whether a track keeps the audio of video. Its caller
// holds mu.
func (m *Manager) needed(video string) bool {
	for _, e := range m.idx.Tracks {
		if e.video() == video {
			return true
		}
	}
	return false
}

// wanted reports whether a track waits for a file of video, its first or
// another. Its caller holds mu.
func (m *Manager) wanted(video string) bool {
	for _, e := range m.idx.Tracks {
		if e.video() == video && (e.Again != "" || !m.done(e)) {
			return true
		}
	}
	return false
}

// dropVideo deletes the audio of video, the files another took the place of
// among it, and its part. Its caller holds mu.
func (m *Manager) dropVideo(video string) {
	if f, ok := m.idx.Files[video]; ok {
		delete(m.idx.Files, video)
		m.remove(f.Path)
		m.remove(lyricsOf(video))
		m.remove(detailsOf(video))
	}
	for _, f := range m.replaced[video] {
		m.idx.Pending = slices.DeleteFunc(m.idx.Pending, func(p string) bool { return p == f.Path })
		m.remove(f.Path)
	}
	delete(m.replaced, video)
	delete(m.idx.Parts, video)
	os.Remove(m.partPath(video))
}

// dropArt deletes a cover kept, unless a track or a collection keeps it.
// Its caller holds mu.
func (m *Manager) dropArt(p string) {
	if p == "" {
		return
	}
	for _, e := range m.idx.Tracks {
		if e.Art == p {
			return
		}
	}
	for _, c := range m.idx.Collections {
		if c.Art == p {
			return
		}
	}
	for u, q := range m.idx.Art {
		if q == p {
			delete(m.idx.Art, u)
		}
	}
	m.remove(p)
}

// remove deletes a file of the folder, or keeps it to delete at the next
// start when it can't, as one open on Windows. Its caller holds mu.
func (m *Manager) remove(p string) {
	if err := os.Remove(filepath.Join(m.dir, filepath.FromSlash(p))); err != nil && !errors.Is(err, os.ErrNotExist) {
		m.idx.Pending = append(m.idx.Pending, p)
	}
}

// Retry tries the download of a track that failed again.
func (m *Manager) Retry(id string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.idx.Tracks[id]; ok {
		e.Failed, e.Reason = "", ""
		delete(m.tries, id)
		delete(m.nextAt, id)
	}
	m.wake()
	m.changed()
}

// RetryFailed tries every download that failed again, at once, and those
// that wait to: what kept them all waiting, as YouTube turning requests
// down, may have passed.
func (m *Manager) RetryFailed() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.idx.Tracks {
		e.Failed, e.Reason = "", ""
		delete(m.tries, id)
		delete(m.nextAt, id)
	}
	for _, kind := range []string{holdThrottled, holdDisk, holdFailing} {
		delete(m.holds, kind)
	}
	m.failing = 0
	m.wake()
	m.changed()
}

// Rematch drops the recording found for a Spotify track, and its audio
// when no other track plays it, and downloads the track again, as its new
// match: the old one was wrong.
func (m *Manager) Rematch(id string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.idx.Tracks[id]
	if !ok || e.Recording == nil {
		return
	}
	video := e.video()
	e.Recording, e.Failed, e.Reason = nil, "", ""
	if j := m.jobs[id]; j != nil {
		j.cancel(errHeld)
	}
	m.tidy(video)
	m.wake()
	m.changed()
}

// SetLive tells whether a video is live, as its broadcast goes on, as
// playback finds out. A live stream has no file to keep: the tracks of one
// waiting to download are left out, of their collections too, and refused
// until it plays as a video again.
func (m *Manager) SetLive(video string, live bool) {
	if m == nil || video == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.idx.Live[video] == live {
		return
	}
	if live {
		m.leaveOut(video)
	} else {
		delete(m.idx.Live, video)
	}
	m.changed()
}

// leaveOut keeps video as live, and leaves the tracks waiting for its
// audio out of the downloads, and of their collections. Its caller holds
// mu, and takes in the change.
func (m *Manager) leaveOut(video string) {
	if video == "" {
		return // the tracks of no video known
	}
	m.idx.Live[video] = true
	for id, e := range m.idx.Tracks {
		if e.videoID() != video || m.done(e) {
			continue
		}
		log.Printf("mixmusic: %s is a live stream, which doesn't download; leaving it out", id)
		m.drop(id)
		for _, c := range m.idx.Collections {
			// A snapshot shares the collection's tracks.
			if i := slices.Index(c.Tracks, id); i >= 0 {
				c.Tracks = slices.Delete(slices.Clone(c.Tracks), i, i+1)
			}
		}
	}
}

// SetPaused pauses the downloads, the user's way: those under way stop,
// and go on from where they were once resumed.
func (m *Manager) SetPaused(paused bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.idx.Paused = paused
	// Chosen while the folder is away, it stands once the folder is back.
	m.idx.PausedSet = m.err != nil
	m.setHold(holdPaused, paused, "Paused", time.Time{})
	m.changed()
}

// SetMetered tells whether the connection is metered, and whether the user
// lets downloads go on over one: they wait otherwise.
func (m *Manager) SetMetered(metered, allowed bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setHold(holdMetered, metered && !allowed, "Waiting for a connection that isn't metered, as Settings › Playback asks", time.Time{})
	m.publish()
}

// setHold holds or releases the downloads for kind, until until when it's
// set, for why with args; a hold that stops downloads under way stops
// them. Its caller holds mu, and publishes.
func (m *Manager) setHold(kind string, on bool, why string, until time.Time, args ...string) {
	if !on {
		if _, ok := m.holds[kind]; ok {
			delete(m.holds, kind)
			m.wake()
		}
		return
	}
	m.holds[kind] = hold{why: why, args: args, until: until}
	if holdCancels(kind) {
		for _, j := range m.jobs {
			j.cancel(errHeld)
		}
	}
}

// held returns why the downloads wait, or "" when they don't, and until
// when, if known; holds that ran out go. Its caller holds mu.
func (m *Manager) held() (string, time.Time) {
	_, h := m.holding()
	return h.why, h.until
}

// holding returns the hold that keeps the downloads waiting, and its
// kind, or "" when none does; holds that ran out go. Its caller holds mu.
func (m *Manager) holding() (string, hold) {
	now := time.Now()
	for _, kind := range holdOrder {
		h, ok := m.holds[kind]
		if !ok {
			continue
		}
		if !h.until.IsZero() && !now.Before(h.until) {
			delete(m.holds, kind)
			if kind == holdFailing {
				m.failing = 0
			}
			continue
		}
		return kind, h
	}
	return "", hold{}
}

// done reports whether the audio of e is downloaded. Its caller holds mu.
func (m *Manager) done(e *entry) bool {
	v := e.video()
	return v != "" && m.idx.Files[v] != nil
}

// partPath is where the audio of video downloads to.
func (m *Manager) partPath(video string) string {
	return filepath.Join(m.dir, "audio", "."+video+".part")
}

// Serve answers r with the downloaded audio of a video, and reports
// whether it had it: as stream.Store, for the proxy. A file gone missing,
// as on a drive unplugged, streams instead.
func (m *Manager) Serve(w http.ResponseWriter, r *http.Request, videoID string) bool {
	if m == nil {
		return false
	}
	path, ok := m.Snapshot().files[videoID]
	return ok && m.serve(w, r, path)
}

// ServeReplaced is Serve of the file of size bytes that the audio of a video
// played from before another took its place, for a song that started with it: as
// stream.Replaced.
func (m *Manager) ServeReplaced(w http.ResponseWriter, r *http.Request, videoID string, size int64) bool {
	if m == nil {
		return false
	}
	path := ""
	m.mu.Lock()
	for _, f := range m.replaced[videoID] {
		if f.Bytes == size {
			path = filepath.Join(m.dir, filepath.FromSlash(f.Path))
		}
	}
	m.mu.Unlock()
	return path != "" && m.serve(w, r, path)
}

// serve answers r with the audio of the file at path, and reports whether it's
// there.
func (m *Manager) serve(w http.ResponseWriter, r *http.Request, path string) bool {
	f, err := store.OpenShared(path)
	if err != nil {
		return false
	}
	defer f.Close()
	// Kept open until it's served, or the folder goes (SetAway).
	done := m.openServed(f)
	if done == nil {
		return false
	}
	defer done()
	mime := "audio/webm"
	if strings.HasSuffix(path, ".m4a") {
		mime = "audio/mp4"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, f)
	return true
}

// File returns the file the downloaded audio of a video is in, as
// stream.Filed: for Automix to measure it (#551).
func (m *Manager) File(videoID string) (string, bool) {
	if m == nil {
		return "", false
	}
	path, ok := m.Snapshot().files[videoID]
	return path, ok
}

// Estimate is about how many bytes the audio of tracks takes, downloaded
// in quality: YouTube's streams take about 17,000 bytes a second at Normal,
// 33,000 at the best, which an account with Premium gets, and 6,500 at data
// saver, a track of no known length 3.5 MB, 6.8 or 1.3.
func Estimate(tracks []media.Track, quality string) int64 {
	rate, unknown := int64(17000), int64(3_500_000)
	switch quality {
	case best:
		rate, unknown = 33000, 6_800_000
	case saver:
		rate, unknown = 6500, 1_300_000
	}
	var n int64
	for _, t := range tracks {
		if t.DurationMs > 0 {
			n += int64(t.DurationMs) * rate / 1000
		} else {
			n += unknown
		}
	}
	return n
}

var (
	// errRemoved stops a download whose track was removed, and errHeld one
	// that waits, which goes on from its part.
	errRemoved = errors.New("downloads: removed")
	errHeld    = errors.New("downloads: waiting")
	// errKept stops the download of a track that keeps the file it has
	// (KeepAsIs).
	errKept = errors.New("downloads: kept as it is")
)
