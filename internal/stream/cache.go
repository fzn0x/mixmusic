package stream

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CacheSnapshot is an immutable point-in-time view of which YouTube video IDs
// are stored in the offline audio cache or actively streaming into it.
type CacheSnapshot struct {
	version uint64
	cached  map[string]struct{}
	writing map[string]float64
}

// Version increases whenever cached or in-progress tracks change.
func (s *CacheSnapshot) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.version
}

// Any reports whether the cache holds or is currently writing any track.
func (s *CacheSnapshot) Any() bool {
	return s != nil && (len(s.cached) > 0 || len(s.writing) > 0)
}

// Has reports whether videoID has a completed cached audio file.
func (s *CacheSnapshot) Has(videoID string) bool {
	if s == nil || videoID == "" {
		return false
	}
	_, ok := s.cached[videoID]
	return ok
}

// Writing reports whether videoID is currently streaming into the cache, along
// with its fractional progress in [0, 1] (or -1 when unknown).
func (s *CacheSnapshot) Writing(videoID string) (progress float64, ok bool) {
	if s == nil || videoID == "" {
		return 0, false
	}
	p, ok := s.writing[videoID]
	return p, ok
}

type activeCapture struct {
	video    string
	progress float64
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
	protected  func(dir, name string) bool
	indexDirty bool
	dirGen     uint64
	indexed    map[string]struct{}
	active     map[*capture]activeCapture
	version    uint64
	snap       atomic.Pointer[CacheSnapshot]
	watchers   map[int]func()
	nextWatch  int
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
	return &Cache{dir: dir, rootDir: dir, limit: limit, indexDirty: true}
}

// Watch calls fn (from any goroutine) whenever a track starts or finishes
// caching, is promoted to downloads, pruned, cleared, or the cache folder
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
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.watchers, id)
		c.mu.Unlock()
	}
}

func (c *Cache) notify() {
	c.mu.Lock()
	if len(c.watchers) == 0 {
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

// publishLocked stores a new immutable CacheSnapshot when the disk index is
// clean, or drops snap so the next Snapshot() rebuilds lazily. Caller holds mu.
func (c *Cache) publishLocked() {
	c.version++
	if c.indexDirty {
		c.snap.Store(nil)
		return
	}
	cached := make(map[string]struct{}, len(c.indexed))
	for id := range c.indexed {
		cached[id] = struct{}{}
	}
	var writing map[string]float64
	if len(c.active) > 0 {
		writing = make(map[string]float64, len(c.active))
		for _, a := range c.active {
			if prev, exists := writing[a.video]; !exists || a.progress > prev {
				writing[a.video] = a.progress
			}
		}
	}
	c.snap.Store(&CacheSnapshot{version: c.version, cached: cached, writing: writing})
}

// Invalidate marks the on-disk index dirty and notifies watchers.
func (c *Cache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.indexDirty = true
	c.dirGen++
	c.publishLocked()
	c.mu.Unlock()
	c.notify()
}

// Snapshot returns an immutable view of cached and actively-caching video IDs
// without touching the filesystem on steady-state UI frames.
func (c *Cache) Snapshot() *CacheSnapshot {
	if c == nil {
		return nil
	}
	if s := c.snap.Load(); s != nil {
		return s
	}
	c.mu.Lock()
	gen := c.dirGen
	c.mu.Unlock()

	scanned := c.scanVideoIDs()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dirGen == gen {
		c.indexed = scanned
		c.indexDirty = false
		c.publishLocked()
		return c.snap.Load()
	}
	var writing map[string]float64
	if len(c.active) > 0 {
		writing = make(map[string]float64, len(c.active))
		for _, a := range c.active {
			if prev, exists := writing[a.video]; !exists || a.progress > prev {
				writing[a.video] = a.progress
			}
		}
	}
	return &CacheSnapshot{version: c.version, cached: scanned, writing: writing}
}

func (c *Cache) scanVideoIDs() map[string]struct{} {
	c.mu.Lock()
	dir, protected := c.dir, c.protected
	c.mu.Unlock()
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
		id, ok := cacheVideoID(name)
		if !ok {
			continue
		}
		if protected != nil && protected(dir, name) {
			continue
		}
		scanned[id] = struct{}{}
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
	c.dir = dir
	c.rootDir = rootDir
	c.mustExist = mustExist
	c.indexDirty = true
	c.dirGen++
	c.publishLocked()
	c.mu.Unlock()
	c.notify()
}

// SetProtected sets a predicate that reports whether a file name inside dir
// is owned externally (such as by Downloads) and must not be counted,
// pruned, cleared, or moved out.
func (c *Cache) SetProtected(fn func(dir, name string) bool) {
	c.mu.Lock()
	c.protected = fn
	c.indexDirty = true
	c.dirGen++
	c.publishLocked()
	c.mu.Unlock()
	c.notify()
}

func (c *Cache) isProtected(dir, name string) bool {
	c.mu.Lock()
	fn := c.protected
	c.mu.Unlock()
	return fn != nil && fn(dir, name)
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

// find returns the cached file of a video, if there is one.
func (c *Cache) find(videoID string) (string, string, bool) {
	dir := c.Folder()
	if dir == "" {
		return "", "", false
	}
	for mime, ext := range extensions {
		p := filepath.Join(dir, videoID+ext)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, mime, true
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
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return true, err
	}
	if os.Rename(path, dst) == nil {
		c.Invalidate()
		return true, nil
	}
	err := copyFile(path, dst)
	if err == nil {
		c.Invalidate()
	}
	return true, err
}

// copyFile copies src to dst, through a file beside dst that takes its
// name once whole.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // a no-op once renamed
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
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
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
	f, err := os.CreateTemp(dir, ".mixcache-"+videoID+"-*.tmp")
	if err != nil {
		return nil
	}
	cp := &capture{
		cache:      c,
		video:      canonicalVideoKey(videoID),
		f:          f,
		final:      filepath.Join(dir, videoID+ext),
		size:       size,
		lastNotify: time.Now(),
	}
	if ValidVideoID(cp.video) {
		progress := float64(0)
		if size <= 0 {
			progress = -1
		}
		c.mu.Lock()
		if c.active == nil {
			c.active = map[*capture]activeCapture{}
		}
		c.active[cp] = activeCapture{video: cp.video, progress: progress}
		c.publishLocked()
		c.mu.Unlock()
		c.notify()
	}
	return cp
}

// capture writes a stream into the cache as it is served. Its Write never
// fails, so that a full disk never interrupts playback.
type capture struct {
	cache      *Cache
	video      string
	f          *os.File
	final      string
	size       int64
	written    int64
	lastStep   int
	lastNotify time.Time
	failed     bool
	done       bool
}

func (c *capture) Write(p []byte) (int, error) {
	if !c.failed {
		n, err := c.f.Write(p)
		c.written += int64(n)
		c.failed = err != nil
		if !c.failed && c.size > 0 && ValidVideoID(c.video) {
			step := int(min(c.written*20/c.size, 20))
			if step > c.lastStep && time.Since(c.lastNotify) >= 200*time.Millisecond {
				c.lastStep = step
				c.lastNotify = time.Now()
				prog := min(float64(c.written)/float64(c.size), 1)
				c.cache.mu.Lock()
				if _, ok := c.cache.active[c]; ok {
					c.cache.active[c] = activeCapture{video: c.video, progress: prog}
					c.cache.publishLocked()
				}
				c.cache.mu.Unlock()
				c.cache.notify()
			}
		}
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
	err := c.f.Close()
	dir := filepath.Dir(c.final)
	kept := err == nil && !c.failed && c.written == c.size &&
		sameCachePath(c.cache.Folder(), dir) &&
		!c.cache.isProtected(dir, filepath.Base(c.final)) &&
		os.Rename(c.f.Name(), c.final) == nil
	if !kept {
		os.Remove(c.f.Name())
	}
	c.cache.mu.Lock()
	_, wasActive := c.cache.active[c]
	delete(c.cache.active, c)
	if kept && ValidVideoID(c.video) && sameCachePath(c.cache.dir, dir) {
		if !c.cache.indexDirty {
			if c.cache.indexed == nil {
				c.cache.indexed = map[string]struct{}{}
			}
			c.cache.indexed[c.video] = struct{}{}
		} else {
			c.cache.dirGen++
		}
	}
	if kept || wasActive {
		c.cache.publishLocked()
	}
	c.cache.mu.Unlock()
	if kept || wasActive {
		c.cache.notify()
	}
	if kept {
		c.cache.prune()
	}
}

// Abort drops a stream that did not arrive whole.
func (c *capture) Abort() {
	if c.done {
		return
	}
	c.done = true
	c.f.Close()
	os.Remove(c.f.Name())
	c.cache.mu.Lock()
	_, wasActive := c.cache.active[c]
	delete(c.cache.active, c)
	if wasActive {
		c.cache.publishLocked()
	}
	c.cache.mu.Unlock()
	if wasActive {
		c.cache.notify()
	}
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

// Usage returns the bytes and the number of tracks the cache holds.
func (c *Cache) Usage() (bytes int64, tracks int) {
	for _, f := range c.files() {
		bytes += f.size
		tracks++
	}
	return bytes, tracks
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

type cachedFile struct {
	path    string
	size    int64
	modTime time.Time
}

func canonicalVideoKey(stem string) string {
	if s, ok := strings.CutSuffix(stem, ".5.1"); ok {
		stem = s
	} else if s, ok := strings.CutSuffix(stem, ".aac"); ok {
		stem = s
	}
	if ValidKey(stem) {
		id, _, _ := strings.Cut(stem, ".")
		return id
	}
	return stem
}

// cacheVideoID extracts the canonical YouTube video ID from a cached audio file
// name (a valid video ID, optionally with an audio track, .5.1, or .aac suffix,
// and a known audio extension).
func cacheVideoID(name string) (string, bool) {
	stem := ""
	for _, ext := range extensions {
		if s, ok := strings.CutSuffix(name, ext); ok {
			stem = s
			break
		}
	}
	if stem == "" {
		return "", false
	}
	stem = canonicalVideoKey(stem)
	if !ValidVideoID(stem) {
		return "", false
	}
	return stem, true
}

// isCacheFile reports whether name has a cached audio file name: a valid
// audio key, a video's ID or that and an audio track's (optionally
// followed by .5.1 or .aac), or a TrackKey, and a known audio extension.
func isCacheFile(name string) bool {
	stem := ""
	for _, ext := range extensions {
		if s, ok := strings.CutSuffix(name, ext); ok {
			stem = s
			break
		}
	}
	if stem == "" {
		return false
	}
	if s, ok := strings.CutSuffix(stem, ".5.1"); ok {
		stem = s
	} else if s, ok := strings.CutSuffix(stem, ".aac"); ok {
		stem = s
	}
	return ValidKey(stem) || trackKeyRe.MatchString(stem)
}

// files lists the cached tracks, the least recently played first.
func (c *Cache) files() []cachedFile {
	c.mu.Lock()
	dir, protected := c.dir, c.protected
	c.mu.Unlock()
	if dir == "" {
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
