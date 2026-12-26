package stream

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
)

// CacheSnapshot is an immutable point-in-time view of the exact keys stored in
// the offline audio cache.
type CacheSnapshot struct {
	version uint64
	cached  map[string]struct{}
	tracks  map[string][]string
}

// Version increases whenever the set of cached keys changes.
func (s *CacheSnapshot) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.version
}

// Any reports whether the cache holds any track.
func (s *CacheSnapshot) Any() bool {
	return s != nil && len(s.cached) > 0
}

// Has reports whether key has a completed cached audio file.
func (s *CacheSnapshot) Has(key string) bool {
	if s == nil || key == "" {
		return false
	}
	_, ok := s.cached[key]
	return ok
}

// FindTrack returns the audio key of the cached non-original audio track of
// videoID that best answers want (a track ID or language), matching
// Cache.FindTrack without touching the filesystem.
func (s *CacheSnapshot) FindTrack(videoID, want string) (string, bool) {
	if s == nil || want == "" || !ValidVideoID(videoID) {
		return "", false
	}
	if exact := AudioKey(videoID, want); s.Has(exact) {
		return exact, true
	}
	best, rank := "", 0
	for _, track := range s.tracks[videoID] {
		if r := trackMatch(want, track); r > rank || r == rank && r > 0 && track < best {
			best, rank = track, r
		}
	}
	if rank == 0 {
		return "", false
	}
	return AudioKey(videoID, best), true
}

// Unlimited is the cache byte limit that keeps every cached track without
// eviction.
const Unlimited int64 = -1

// Cache keeps the audio of tracks played to their end on disk, up to a
// size, so that playing them again needs no network. The tracks played
// least recently go first.
type Cache struct {
	mu         sync.Mutex
	dir        string
	rootDir    string
	mustExist  bool
	moving     bool
	limit      int64
	format     Format // the one asked for, which stands before the other
	protected  func(dir, name string) bool
	indexDirty bool
	dirGen     uint64
	scanning   bool
	scanDone   chan struct{}
	closed     bool
	indexed    map[string]struct{}
	version    uint64
	started    atomic.Bool
	snap       atomic.Pointer[CacheSnapshot]
	watchers   map[int]func()
	nextWatch  int
	// away is the folder whose storage is away, as SetAway tells, and
	// open the files the cache serves and writes (cache_away.go).
	away string
	open map[*os.File]struct{}
}

// extensions maps content types to the extensions cached files get, which
// tell the content type back when they are served. YouTube's audio is
// WebM, MP4 or MP3; FLAC, Ogg and WAV come of a music server's tracks.
var extensions = map[string]string{
	"audio/webm": ".webm",
	"audio/mp4":  ".m4a",
	"audio/mpeg": ".mp3",
	"audio/flac": ".flac",
	"audio/ogg":  ".ogg",
	"audio/wav":  ".wav",
}

// trackKeyRe matches the name the audio of a track of another source than
// YouTube is cached by (TrackKey).
var trackKeyRe = regexp.MustCompile(`^[a-z]{2,8}-[0-9a-f]{32}$`)

// TrackKey is the name the audio of a track of another source than YouTube
// is cached by, in place of a video's ID: prefix, as the source's prefix of
// IDs, and a hash of what tells the track, as its server and its ID there,
// so that the name tells nothing of them.
func TrackKey(prefix, track string) string {
	sum := sha256.Sum256([]byte(track))
	return prefix + "-" + hex.EncodeToString(sum[:16])
}

// NewCache returns a cache in dir of at most limit bytes; 0 caches nothing,
// and Unlimited keeps every track.
func NewCache(dir string, limit int64) *Cache {
	c := &Cache{dir: dir, rootDir: dir, limit: limit, indexDirty: true}
	c.snap.Store(&CacheSnapshot{})
	return c
}

// Close stops scheduling background snapshot scans and waits for any active
// scan to finish.
func (c *Cache) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	done := c.scanDone
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Watch calls fn (from any goroutine) whenever the set of cached tracks
// changes, until cancel is called.
func (c *Cache) Watch(fn func()) (cancel func()) {
	if c == nil || fn == nil {
		return func() {}
	}
	c.mu.Lock()
	if c.watchers == nil {
		c.watchers = map[int]func(){}
	}
	id := c.nextWatch
	c.nextWatch++
	c.watchers[id] = fn
	c.started.Store(true)
	if c.indexDirty {
		c.scheduleScanLocked()
	}
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.watchers, id)
		c.mu.Unlock()
	}
}

func (c *Cache) notify() {
	c.mu.Lock()
	if c.closed || len(c.watchers) == 0 {
		c.mu.Unlock()
		return
	}
	fns := make([]func(), 0, len(c.watchers))
	for _, fn := range c.watchers {
		fns = append(fns, fn)
	}
	c.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// publishLocked stores a new immutable CacheSnapshot from c.indexed.
// Caller holds mu.
func (c *Cache) publishLocked() {
	c.version++
	cached := maps.Clone(c.indexed)
	var tracks map[string][]string
	for key := range cached {
		if !ValidKey(key) {
			continue
		}
		videoID, track := SplitKey(key)
		if track == "" {
			continue
		}
		if tracks == nil {
			tracks = map[string][]string{}
		}
		tracks[videoID] = append(tracks[videoID], track)
	}
	for _, list := range tracks {
		slices.Sort(list)
	}
	c.snap.Store(&CacheSnapshot{version: c.version, cached: cached, tracks: tracks})
}

func (c *Cache) invalidateLocked() {
	c.indexDirty = true
	c.dirGen++
	if c.started.Load() {
		c.scheduleScanLocked()
	}
}

func (c *Cache) scheduleScanLocked() {
	if c.scanning || c.closed {
		return
	}
	done := make(chan struct{})
	c.scanning = true
	c.scanDone = done
	go func() {
		if c.runScan(done) {
			c.notify()
		}
	}()
}

func (c *Cache) runScan(done chan struct{}) bool {
	defer close(done)
	for {
		c.mu.Lock()
		if c.closed || !c.indexDirty {
			c.scanning = false
			c.scanDone = nil
			c.mu.Unlock()
			return false
		}
		gen := c.dirGen
		dir := c.dir
		protected := c.protected
		away := c.away != "" && underRoot(dir, c.away)
		c.mu.Unlock()

		// A folder whose storage goes holds nothing for now: it isn't
		// read as Android unmounts it (SetAway).
		scanned := map[string]struct{}{}
		if !away {
			scanned = scanCacheKeys(dir, protected)
		}

		c.mu.Lock()
		if c.closed {
			c.scanning = false
			c.scanDone = nil
			c.mu.Unlock()
			return false
		}
		if c.dirGen != gen {
			// Another invalidation arrived while scanning; rescan before exiting.
			c.mu.Unlock()
			continue
		}
		changed := !maps.Equal(c.indexed, scanned)
		c.indexed = scanned
		c.indexDirty = false
		if changed {
			c.publishLocked()
		}
		c.scanning = false
		c.scanDone = nil
		c.mu.Unlock()
		return changed
	}
}

// Invalidate marks the on-disk index dirty and schedules a coalesced
// background rebuild when the cache is observed. Watchers are notified once
// the rebuild finds a changed set of cached keys.
func (c *Cache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.invalidateLocked()
	c.mu.Unlock()
}

// Snapshot returns the last built immutable view of cached keys without
// touching the filesystem. On the first call it starts a background scan if
// the index is dirty, keeping the previous snapshot available until it finishes.
func (c *Cache) Snapshot() *CacheSnapshot {
	if c == nil {
		return nil
	}
	if !c.started.Load() {
		c.mu.Lock()
		if !c.started.Load() {
			c.started.Store(true)
			if c.indexDirty {
				c.scheduleScanLocked()
			}
		}
		c.mu.Unlock()
	}
	if s := c.snap.Load(); s != nil {
		return s
	}
	return &CacheSnapshot{}
}

func scanCacheKeys(dir string, protected func(dir, name string) bool) map[string]struct{} {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	scanned := make(map[string]struct{})
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !e.Type().IsRegular() {
			continue
		}
		key, ok := cacheKey(name)
		if !ok {
			continue
		}
		if protected != nil && protected(dir, name) {
			continue
		}
		scanned[key] = struct{}{}
	}
	return scanned
}

// Folder returns the directory currently holding cached audio.
func (c *Cache) Folder() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dir
}

// SetDir switches the directory where cached audio is kept. When mustExist
// is set, Begin refuses to create rootDir if it is missing.
func (c *Cache) SetDir(dir, rootDir string, mustExist bool) {
	if rootDir == "" {
		rootDir = dir
	}
	c.mu.Lock()
	changed := c.dir != dir
	c.dir = dir
	c.rootDir = rootDir
	c.mustExist = mustExist
	if changed {
		c.invalidateLocked()
	}
	c.mu.Unlock()
}

// SetProtected sets a predicate that reports whether a file name inside dir
// is owned externally (such as by Downloads) and must not be counted,
// pruned, cleared, or moved out.
func (c *Cache) SetProtected(fn func(dir, name string) bool) {
	c.mu.Lock()
	c.protected = fn
	c.invalidateLocked()
	c.mu.Unlock()
}

// ownedElsewhere reports whether a file of the audio of key in dir is owned
// externally (SetProtected).
func (c *Cache) ownedElsewhere(dir, key string) bool {
	c.mu.Lock()
	fn := c.protected
	c.mu.Unlock()
	return fn != nil && slices.ContainsFunc(namesOf(key), func(n keptAs) bool { return fn(dir, n.name) })
}

// BeginExternalMove marks the cache as moving under an external coordinator
// (such as Downloads moving a shared directory). It returns false if a move
// is already in progress.
func (c *Cache) BeginExternalMove() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.moving {
		return false
	}
	c.moving = true
	return true
}

// EndExternalMove completes an external move. If dir is non-empty, the
// cache's location is updated to it and pruned to the current limit.
func (c *Cache) EndExternalMove(dir, rootDir string, mustExist bool) {
	c.mu.Lock()
	if dir != "" {
		if rootDir == "" {
			rootDir = dir
		}
		c.dir = dir
		c.rootDir = rootDir
		c.mustExist = mustExist
	}
	c.moving = false
	c.mu.Unlock()
	if dir != "" {
		c.prune()
		c.Invalidate()
	}
}

// Problem returns a plain description if the configured cache root folder
// must exist and cannot be reached, or "" otherwise.
func (c *Cache) Problem() string {
	if u := c.Unreachable(); u != "" {
		return "The folder of the offline cache can't be reached: " + u
	}
	return ""
}

// Unreachable returns the configured cache root folder when it must exist
// and cannot be reached, or "" otherwise.
func (c *Cache) Unreachable() string {
	c.mu.Lock()
	rootDir := c.rootDir
	mustExist := c.mustExist
	c.mu.Unlock()
	if !mustExist || rootDir == "" {
		return ""
	}
	if info, err := os.Stat(rootDir); err != nil || !info.IsDir() {
		return rootDir
	}
	return ""
}

// SetLimit changes the size of the cache, removing what no longer fits.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	c.limit = limit
	c.mu.Unlock()
	c.prune()
}

func (c *Cache) limitBytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limit
}

// find returns the cached file of a video, if there is one: the best of
// them, while more than one is there.
func (c *Cache) find(videoID string) (string, string, bool) {
	dir := c.Folder()
	if dir == "" || c.awayAt(dir) {
		return "", "", false
	}
	for _, n := range c.searched(videoID) {
		p := filepath.Join(dir, n.name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, n.mime, true
		}
	}
	return "", "", false
}

// Has reports whether the cache holds the audio of a video, which then
// plays without the network.
func (c *Cache) Has(videoID string) bool {
	_, _, ok := c.find(videoID)
	return ok
}

// Find returns the cached file of a video, and its content type, if the
// cache holds one.
func (c *Cache) Find(videoID string) (path, mime string, ok bool) { return c.find(videoID) }

// Take moves the cached audio of a video to dst, out of the cache, and
// reports whether the cache held it: a download of a track the cache holds
// costs no network. If the file is already at dst (as when sharing a folder
// with downloads), it stays in place. A file it can't move, as on another
// volume, or open on Windows, it copies, leaving the cached one to the
// cache.
func (c *Cache) Take(videoID, dst string) (bool, error) {
	path, _, ok := c.find(videoID)
	if !ok {
		return false, nil
	}
	if sameCachePath(path, dst) {
		c.Invalidate()
		return true, nil
	}
	// The downloads on a card that ejects take nothing (SetAway).
	if c.awayAt(dst) {
		return true, errAway
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return true, err
	}
	if os.Rename(path, dst) == nil {
		c.Invalidate()
		return true, nil
	}
	err := c.copyFile(path, dst)
	if err == nil {
		c.Invalidate()
	}
	return true, err
}

// errAway is why the cache copies nothing to or from a folder whose
// storage is away (SetAway).
var errAway = errors.New("stream: the storage of the folder is away")

// copyFile copies src to dst, through a file beside dst that takes its
// name once whole. Both close once the storage either is on goes
// (SetAway), as the downloads' SD card that ejects.
func (c *Cache) copyFile(src, dst string) error {
	in, err := store.OpenShared(src)
	if err != nil {
		return err
	}
	defer in.Close()
	forgetIn := c.keepOpen(in)
	if forgetIn == nil {
		return errAway
	}
	defer forgetIn()
	out, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // a no-op once renamed
	forgetOut := c.keepOpen(out)
	if forgetOut == nil {
		out.Close()
		return errAway
	}
	defer forgetOut()
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), dst)
}

// Serve answers r with the cached audio of a video, and reports whether it
// had it.
func (c *Cache) Serve(w http.ResponseWriter, r *http.Request, videoID string) bool {
	path, mime, ok := c.find(videoID)
	if !ok {
		return false
	}
	f, err := store.OpenShared(path)
	if err != nil {
		return false
	}
	defer f.Close()
	// Kept open until it's served, or its folder goes (SetAway).
	forget := c.keepOpen(f)
	if forget == nil {
		return false
	}
	defer forget()
	now := time.Now()
	os.Chtimes(path, now, now) // played again: the last to go
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, f)
	return true
}

// Begin starts keeping the audio of a video as it streams, or returns nil
// when the cache is off, moving, unreachable, or cannot take it. It takes
// no long audio (Long), as a podcast's episode of hours, which would fill
// the share of many songs: a download keeps it.
func (c *Cache) Begin(videoID, mime string, size int64) *capture {
	return c.BeginIn(videoID, mime, size, "")
}

// BeginIn is Begin of the stereo audio of a video, found in the quality q,
// which the copy's name tells. It takes the place of the copies there are once
// it came whole, but of one that stands before it (standing).
func (c *Cache) BeginIn(videoID, mime string, size int64, q Quality) *capture {
	c.mu.Lock()
	dir, rootDir, mustExist, limit, moving := c.dir, c.rootDir, c.mustExist, c.limit, c.moving
	c.mu.Unlock()

	base, _, _ := strings.Cut(mime, ";")
	ext, known := extensions[strings.TrimSpace(base)]
	if moving || dir == "" || limit == 0 || !known || size <= 0 || (limit > 0 && size > limit) || Long(size) {
		return nil
	}
	if mustExist {
		if info, err := os.Stat(rootDir); err != nil || !info.IsDir() {
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	if c.awayAt(dir) {
		return nil
	}
	f, err := os.CreateTemp(dir, ".mixcache-"+videoID+"-*.tmp")
	if err != nil {
		return nil
	}
	// Kept open until it's kept or dropped, or its folder goes (SetAway),
	// which closes it: the writes that follow fail, and it's dropped.
	forget := c.keepOpen(f)
	if forget == nil {
		f.Close()
		os.Remove(f.Name())
		return nil
	}
	name := videoID + ext
	if q != "" {
		name = videoID + "." + string(q) + ext
	}
	return &capture{cache: c, key: videoID, quality: q, mime: mime, f: f, forget: forget, final: filepath.Join(dir, name), size: size}
}

// capture writes a stream into the cache as it is served. Its Write never
// fails, so that a full disk never interrupts playback.
type capture struct {
	cache   *Cache
	key     string
	quality Quality
	mime    string
	f       *os.File
	forget  func()
	final   string
	size    int64
	written int64
	failed  bool
	done    bool
}

func (c *capture) Write(p []byte) (int, error) {
	if !c.failed {
		n, err := c.f.Write(p)
		c.written += int64(n)
		c.failed = err != nil
	}
	return len(p), nil
}

// Commit keeps the stream if it arrived whole and the cache still owns its
// destination.
func (c *capture) Commit() {
	if c.done {
		return
	}
	c.done = true
	c.forget()
	err := c.f.Close()
	dir := filepath.Dir(c.final)
	if err != nil || c.failed || c.written != c.size ||
		!sameCachePath(c.cache.Folder(), dir) ||
		c.cache.ownedElsewhere(dir, c.key) ||
		c.quality != "" && c.cache.standingOf(c.key) > c.cache.standing(c.quality, c.mime) ||
		os.Rename(c.f.Name(), c.final) != nil {
		os.Remove(c.f.Name())
		return
	}
	// The copies it takes the place of go: one that plays stays open.
	for _, n := range namesOf(c.key) {
		if p := filepath.Join(dir, n.name); p != c.final {
			os.Remove(p)
		}
	}
	changed := false
	if validCacheKey(c.key) {
		c.cache.mu.Lock()
		if sameCachePath(c.cache.dir, dir) {
			if !c.cache.indexDirty {
				if c.cache.indexed == nil {
					c.cache.indexed = map[string]struct{}{}
				}
				if _, exists := c.cache.indexed[c.key]; !exists {
					c.cache.indexed[c.key] = struct{}{}
					c.cache.publishLocked()
					changed = true
				}
			} else {
				c.cache.invalidateLocked()
			}
		}
		c.cache.mu.Unlock()
	}
	if changed {
		c.cache.notify()
	}
	c.cache.prune()
}

// Abort drops a stream that did not arrive whole.
func (c *capture) Abort() {
	if c.done {
		return
	}
	c.done = true
	c.forget()
	c.f.Close()
	os.Remove(c.f.Name())
}

// Put keeps data, the whole audio of the track cached by key, of the
// content type mime, as a stream that came whole is kept, and reports
// whether the cache took it.
func (c *Cache) Put(key, mime string, data []byte) bool {
	w := c.Begin(key, mime, int64(len(data)))
	if w == nil {
		return false
	}
	w.Write(data)
	w.Commit()
	return c.Has(key)
}

// Usage returns the bytes and the number of tracks the cache holds: a track
// counts once, while a copy a better one took the place of can't go yet.
func (c *Cache) Usage() (bytes int64, tracks int) {
	keys := map[string]bool{}
	for _, f := range c.files() {
		bytes += f.size
		key, _ := cacheKey(filepath.Base(f.path))
		keys[key] = true
	}
	return bytes, len(keys)
}

// Clear removes every cached track.
func (c *Cache) Clear() error {
	var errs []error
	files := c.files()
	for _, f := range files {
		errs = append(errs, os.Remove(f.path))
	}
	if len(files) > 0 {
		c.Invalidate()
	}
	return errors.Join(errs...)
}

// Remove deletes any cached audio files for key that are not protected by an
// external owner, and invalidates the snapshot when a file is removed.
func (c *Cache) Remove(key string) {
	if key == "" {
		return
	}
	c.mu.Lock()
	dir, protected := c.dir, c.protected
	c.mu.Unlock()
	if dir == "" {
		return
	}
	removed := false
	for _, n := range namesOf(key) {
		if protected != nil && protected(dir, n.name) {
			continue
		}
		if os.Remove(filepath.Join(dir, n.name)) == nil {
			removed = true
		}
	}
	if removed {
		c.Invalidate()
	}
}

type cachedFile struct {
	path    string
	size    int64
	modTime time.Time
}

// validCacheKey reports whether key is a valid cached audio stem: a valid
// audio key (a video's ID, or that and an audio track's, optionally followed
// by .5.1 or .aac), or a TrackKey.
func validCacheKey(key string) bool {
	if trackKeyRe.MatchString(key) {
		return true
	}
	if s, ok := strings.CutSuffix(key, ".5.1"); ok {
		key = s
	} else if s, ok := strings.CutSuffix(key, ".aac"); ok {
		key = s
	}
	return ValidKey(key)
}

// cacheKey strips a known audio file extension from name and returns its exact
// cache key (preserving any audio track, .5.1, or .aac suffix) when valid,
// without the quality it tells.
func cacheKey(name string) (string, bool) {
	for _, ext := range extensions {
		if stem, ok := strings.CutSuffix(name, ext); ok {
			if stem, _ = cutQuality(stem); validCacheKey(stem) {
				return stem, true
			}
			return "", false
		}
	}
	return "", false
}

// isCacheFile reports whether name has a cached audio file name: a valid
// audio key, a video's ID or that and an audio track's (optionally
// followed by .5.1, .aac or a quality), or a TrackKey, and a known audio
// extension.
func isCacheFile(name string) bool {
	_, ok := cacheKey(name)
	return ok
}

// files lists the cached tracks, the least recently played first.
func (c *Cache) files() []cachedFile {
	c.mu.Lock()
	dir, protected := c.dir, c.protected
	c.mu.Unlock()
	if dir == "" || c.awayAt(dir) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []cachedFile
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !isCacheFile(name) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if protected != nil && protected(dir, name) {
			continue
		}
		files = append(files, cachedFile{filepath.Join(dir, name), info.Size(), info.ModTime()})
	}
	slices.SortFunc(files, func(a, b cachedFile) int { return a.modTime.Compare(b.modTime) })
	return files
}

// prune removes the least recently played tracks until the cache fits its
// limit.
func (c *Cache) prune() {
	limit := c.limitBytes()
	if limit < 0 {
		return
	}
	files := c.files()
	var total int64
	for _, f := range files {
		total += f.size
	}
	removed := false
	for _, f := range files {
		if total <= limit {
			break
		}
		if err := os.Remove(f.path); err == nil || errors.Is(err, fs.ErrNotExist) {
			total -= f.size
			if err == nil {
				removed = true
			}
		}
	}
	if removed {
		c.Invalidate()
	}
}
