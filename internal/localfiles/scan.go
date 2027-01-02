package localfiles

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// workers is how many files a scan reads at once.
const workers = 4

// Scan reads the folders, and the files in them, into the index: those
// new to it, and those whose size or time of change changed, which their
// tags and their audio are read of again. It drops the files that are
// gone, and those of folders no longer named, but keeps the files of a
// folder it can't read, as on a drive unplugged, or one in a folder that
// MixMusic isn't allowed to read, until a scan reads it. A scan asked for
// while one runs runs after it, of the folders asked for last.
func (x *Index) Scan(ctx context.Context, folders []string) error {
	return x.scanSome(ctx, folders, nil)
}

// scanningNow reports whether a scan runs.
func (x *Index) scanningNow() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.scanning
}

// ScannedLast reports whether the last scan was of folders, and none runs.
func (x *Index) ScannedLast(folders []string) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return !x.scanning && slices.EqualFunc(x.folders, folders, func(f Folder, path string) bool { return f.Path == path })
}

// ScanSome scans the folders of some again, of folders, the folders of
// music, as Scan does: the others, and their files, stay as the last scan
// found them, unread, so that a rescan of the folders on a network drive
// (#925) wakes no disk of the computer's. A folder of folders that the
// last scan didn't read is read too. One asked for while a scan runs is
// dropped: the scans on a timer would else follow each other without end
// when one takes longer than the timer, and a scan of them all reads
// those folders too.
func (x *Index) ScanSome(ctx context.Context, folders, some []string) error {
	if len(some) == 0 {
		return nil
	}
	return x.scanSome(ctx, folders, slices.Clone(some))
}

// scanSome scans the folders of some, of folders, or all of them while
// some is nil.
func (x *Index) scanSome(ctx context.Context, folders, some []string) error {
	x.mu.Lock()
	if x.scanning {
		if some == nil {
			x.again, x.next = true, folders
		}
		x.mu.Unlock()
		return nil
	}
	x.scanning, x.read, x.found = true, 0, 0
	x.mu.Unlock()
	x.changed()
	for {
		err := x.scanAlone(ctx, folders, some)
		x.mu.Lock()
		again := x.again && ctx.Err() == nil
		// What runs after is a scan of them all.
		folders, some, x.again, x.next = x.next, nil, false, nil
		if !again {
			x.scanning = false
		}
		x.mu.Unlock()
		x.changed()
		if !again {
			return err
		}
	}
}

// found is a file a scan found, the music folder it's in, of the folders
// scanned, what the folder it's in told of it, and the cue sheets there,
// nil for none.
type found struct {
	path   string
	root   int
	info   fs.FileInfo
	sheets *folderSheets
}

func (x *Index) scan(ctx context.Context, folders, some []string) error {
	var files []found
	// sheets are the folders that hold cue sheets, by their paths.
	sheets := map[string]*folderSheets{}
	left := x.leftOutFolders()
	status := make([]Folder, len(folders))
	why := make([]error, len(folders))
	// same is the earlier folder a folder is the same as, reached by
	// another path: it isn't walked again, and counts what that one does.
	same := map[int]int{}
	// passed are the folders not of some, which stay as the last scan
	// found them.
	passed := x.passedOver(folders, some)
	for i, root := range folders {
		status[i].Path = root
		if last, ok := passed[i]; ok {
			status[i] = last
			status[i].Path = root
			continue
		}
		if err := x.lookAt(ctx, root, some == nil); err != nil {
			status[i].Problem = problemAt(root, err)
			continue
		}
		if j := slices.IndexFunc(folders[:i], func(o string) bool { return !IsShare(o) && !IsShare(root) && sameFolder(o, root) }); j >= 0 && status[j].Problem == "" {
			same[i] = j
			continue
		}
		w, err := x.walkFolder(ctx, i, root, left)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			status[i].Problem = problemAt(root, err)
			x.mu.Lock()
			x.found -= len(w.files)
			x.mu.Unlock()
			continue
		}
		files = append(files, w.files...)
		maps.Copy(sheets, w.sheets)
		status[i].Unread, why[i] = w.unread, w.why
		status[i].LeftOut = w.leftOut
	}
	x.changed()

	// The files read again: those new or changed, a file of a share by
	// its ETag too, those whose cover the cache lost, and those whose cue
	// sheets changed.
	x.mu.Lock()
	old, oldCues := x.entries, x.cues
	x.mu.Unlock()
	for dir, f := range sheets {
		f.seed(oldCues[dir])
	}
	var todo []found
	for _, f := range files {
		e, ok := old[f.path]
		if !ok || e.Size != f.info.Size() || e.Modified != f.info.ModTime().UnixNano() || e.ETag != etagOf(f.info) || !x.hasArt(e.Art) ||
			resheeted(f.path, e, f.sheets) {
			todo = append(todo, f)
		}
	}
	read := x.readAll(ctx, todo)
	x.mu.Lock()
	x.shareCovers = nil
	x.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	stamp(read, old, x.now())
	// A drive unplugged while the scan read it, or a share that stopped
	// answering, isn't there at its end: what the scan found of it
	// doesn't count.
	for i := range status {
		if _, ok := passed[i]; ok || status[i].Problem != "" {
			continue
		}
		if err := x.lookAt(ctx, status[i].Path, some == nil); err != nil {
			status[i].Problem, status[i].Unread = problemAt(status[i].Path, err), nil
		}
	}
	seen := map[string]bool{}
	next := map[string]Entry{}
	for _, f := range files {
		if status[f.root].Problem != "" {
			continue
		}
		seen[f.path] = true
		if e, ok := read[f.path]; ok {
			next[f.path] = e
		} else if e, ok := old[f.path]; ok {
			next[f.path] = e
		}
	}
	// The files of folders that can't be read stay, as they were: they
	// aren't gone until a scan reads their folder. So do those of the
	// folders passed over.
	for path, e := range old {
		if !seen[path] && (kept(path, status) || stays(path, status, passed)) {
			next[path] = e
		}
	}
	// So does what their cue sheets told.
	cues := map[string]cueFolder{}
	for dir, c := range oldCues {
		if in := filepath.Join(dir, "cue"); kept(in, status) || stays(in, status, passed) {
			cues[dir] = c
		}
	}
	for dir, f := range sheets {
		if !kept(filepath.Join(dir, "cue"), status) {
			cues[dir] = cueFolderOf(f, oldCues)
		}
	}
	for i, f := range status {
		if len(f.Unread) > 0 {
			log.Printf("mixmusic: scanning the music on this computer: %d of the folders in %s can't be read, as %v", len(f.Unread), f.Path, why[i])
		}
	}
	for i := range status {
		if _, dup := same[i]; dup {
			continue
		}
		if _, ok := passed[i]; ok {
			continue // counted as the last scan found it
		}
		status[i].count(next, cues)
	}
	for i, j := range same {
		status[i].Tracks, status[i].Skipped, status[i].LeftOut = status[j].Tracks, status[j].Skipped, status[j].LeftOut
		status[i].Sheets = status[j].Sheets
	}
	x.mu.Lock()
	// The files found missing stay so, but those the scan read.
	gone := map[string]bool{}
	for path := range x.gone {
		if stays(path, status, passed) {
			gone[path] = true
		}
	}
	// A scan of some folders that found nothing changed, as most timed
	// scans of those on a network drive do, bumps no version, so no view
	// is built again, and writes no index file.
	still := some != nil && len(read) == 0 && len(next) == len(old) && len(gone) == len(x.gone) &&
		reflect.DeepEqual(status, x.folders) && sameCues(cues, x.cues)
	x.entries, x.folders, x.cues = next, status, cues
	x.keepRefusedLocked(status)
	x.gone, x.stats = gone, map[string]stat{}
	if !still {
		x.version++
	}
	x.mu.Unlock()
	if still {
		return nil
	}
	if err := x.save(); err != nil {
		log.Printf("mixmusic: keeping the index of the music on this computer: %v", err)
	}
	x.relink()
	return nil
}

// walked is what a scan found in a music folder: its music files, the
// folders in it that it couldn't read, of the first of which why tells
// why, and those it passed over, as the settings leave them out. sheets
// are those of its folders that hold cue sheets, by their paths.
type walked struct {
	files   []found
	sheets  map[string]*folderSheets
	unread  []string
	why     error
	leftOut []LeftOut
}

// walkFolder finds the music files of root, the folder scanned i, and of
// the folders in it, but hidden ones and those of left, the folders left
// out, by pathKey, whose music files it only counts. A folder in it that
// can't be read, as one MixMusic isn't allowed to, or one that holds a
// file that can't be looked at, is unread; one that's gone holds nothing.
// err is why root itself can't be read.
func (x *Index) walkFolder(ctx context.Context, i int, root string, left map[string]bool) (w walked, err error) {
	walk := x.walk
	switch {
	case IsShare(root):
		walk = func(root string, fn fs.WalkDirFunc) error { return x.walkShare(ctx, root, fn) }
	case walk == nil:
		walk = WalkRoot
	}
	unread := map[string]bool{}
	failed := func(dir string, err error) {
		if !unread[dir] {
			unread[dir] = true
			w.unread = append(w.unread, dir)
		}
		if w.why == nil {
			w.why = err
		}
	}
	cues := map[string][]cueFile{}
	var rootErr error
	err = walk(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch {
		case err != nil && path == root:
			rootErr = err
			return nil
		case err != nil && errors.Is(err, fs.ErrNotExist):
			return nil // gone as the scan came to it
		case err != nil:
			failed(path, err)
			return nil // what else it holds
		case d.IsDir():
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if path != root && left[pathKey(path)] {
				w.leftOut = append(w.leftOut, LeftOut{Path: path, Tracks: countMusic(walk, path)})
				return filepath.SkipDir
			}
			return nil
		case !d.Type().IsRegular() || !Plays(path) && !isCue(path):
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				failed(filepath.Dir(path), err)
			}
			return nil
		}
		if isCue(path) {
			dir := filepath.Dir(path)
			cues[dir] = append(cues[dir], cueFile{filepath.Base(path), info.Size(), info.ModTime().UnixNano()})
			return nil
		}
		w.files = append(w.files, found{path: path, root: i, info: info})
		x.mu.Lock()
		x.found++
		x.mu.Unlock()
		return nil
	})
	if err == nil {
		err = rootErr
	}
	slices.Sort(w.unread)
	sortLeftOut(w.leftOut)
	if !IsShare(root) {
		w.sheets = withSheets(w.files, cues)
	}
	return w, err
}

// withSheets gives each of files the cue sheets of its folder, of cues,
// the .cue files of the folders by their paths, and returns them.
func withSheets(files []found, cues map[string][]cueFile) map[string]*folderSheets {
	sheets := make(map[string]*folderSheets, len(cues))
	for dir, in := range cues {
		sheets[dir] = &folderSheets{dir: dir, cues: in}
	}
	if len(sheets) == 0 {
		return sheets
	}
	for i, f := range files {
		if s := sheets[filepath.Dir(f.path)]; s != nil {
			s.add(filepath.Base(f.path))
			files[i].sheets = s
		}
	}
	for _, s := range sheets {
		s.seal()
	}
	return sheets
}

// kept reports whether the entry of a file a scan didn't find stays, as it
// was: one in a music folder that can't be read, or in a folder in one
// that the scan couldn't read.
func kept(path string, status []Folder) bool {
	for _, f := range status {
		if !within(path, f.Path) {
			continue
		}
		if f.Problem != "" || slices.ContainsFunc(f.Unread, func(dir string) bool { return within(path, dir) }) {
			return true
		}
	}
	return false
}

// passedOver are the folders of folders, by their places, that a scan of
// those of some passes over, with what the last scan found of each: none
// while some is nil, as a scan of them all reads them all, and none the
// last scan didn't read.
func (x *Index) passedOver(folders, some []string) map[int]Folder {
	if some == nil {
		return nil
	}
	x.mu.Lock()
	last := slices.Clone(x.folders)
	x.mu.Unlock()
	passed := map[int]Folder{}
	for i, root := range folders {
		if slices.ContainsFunc(some, func(s string) bool { return settings.SamePath(s, root) }) {
			continue
		}
		if j := slices.IndexFunc(last, func(f Folder) bool { return settings.SamePath(f.Path, root) }); j >= 0 {
			passed[i] = last[j]
		}
	}
	return passed
}

// stays reports whether the entry of a file a scan didn't find stays, as
// it was, for it's in a folder the scan passed over, and in none it read.
func stays(path string, status []Folder, passed map[int]Folder) bool {
	in := false
	for i, f := range status {
		if !within(path, f.Path) {
			continue
		}
		if _, ok := passed[i]; !ok {
			return false
		}
		in = true
	}
	return in
}

// readAll reads the files, a few at a time.
func (x *Index) readAll(ctx context.Context, files []found) map[string]Entry {
	out := make(map[string]Entry, len(files))
	var mu sync.Mutex
	work := make(chan found)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range work {
				e, ok := x.readAny(ctx, f)
				mu.Lock()
				if ok {
					out[f.path] = e
				}
				mu.Unlock()
				x.mu.Lock()
				x.read++
				n := x.read
				x.mu.Unlock()
				if n%50 == 0 {
					x.changed()
				}
			}
		}()
	}
	for _, f := range files {
		select {
		case work <- f:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(work)
	wg.Wait()
	return out
}

// readAny reads the file f, of the computer or of a share: false when a
// share failed as it was read, which leaves the file as it was.
func (x *Index) readAny(ctx context.Context, f found) (Entry, bool) {
	if IsShare(f.path) {
		return x.readShareFile(ctx, f.path, f.info)
	}
	return x.readFile(f.path, f.info, f.sheets), true
}

// within reports whether path is in the folder root, or below it.
func within(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	return !settings.SamePath(filepath.Join(root, rel), root)
}

// The problems of a folder, as FolderStatus.Problem says them in English;
// the windows word each in their language.
const (
	ProblemMissing    = "It isn't there: is its drive plugged in?"
	ProblemDenied     = "MixMusic isn't allowed to read it"
	ProblemUnreadable = "It can't be read"
)

// problemOf words why a folder can't be read.
func problemOf(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ProblemMissing
	case errors.Is(err, fs.ErrPermission):
		return ProblemDenied
	}
	return ProblemUnreadable
}
