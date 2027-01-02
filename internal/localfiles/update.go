package localfiles

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// The watch of the folders (watch.go) tells which paths changed, and
// update reads only those again, as a scan would read them: a file new or
// changed, the files of a folder made or renamed to, and none of those
// that went. A scan and an update don't change the entries at once: each
// holds work.

// scanAlone scans the folders of some, of folders, or all of them while
// some is nil, while no update runs.
func (x *Index) scanAlone(ctx context.Context, folders, some []string) error {
	x.work.Lock()
	defer x.work.Unlock()
	return x.scan(ctx, folders, some)
}

// update reads again what changed at the paths of changed, each true when
// it was made, renamed or removed, so that a folder there is read whole,
// and false when it was only written: the file there, when it's new to the
// index or its size or time of change changed, the files a cue sheet there
// may be of, and the music files of a folder made or renamed to, but those
// of hidden folders and of folders left out, as a scan reads them. It
// drops the files that went, and those of a folder that went, but keeps
// those of a folder it can't read. Paths beyond the folders the last scan
// read are passed over, as are those in folders left out. It reports
// whether a folder of music itself changed, as when it was renamed or
// removed, its drive unplugged, or it came back, which only a scan tells
// of.
func (x *Index) update(ctx context.Context, changed map[string]bool) (rescan bool) {
	x.work.Lock()
	defer x.work.Unlock()
	if ctx.Err() != nil {
		return false
	}
	x.mu.Lock()
	old, oldCues, folders, left := x.entries, x.cues, slices.Clone(x.folders), x.leave.folders
	x.mu.Unlock()
	if len(folders) == 0 {
		return false // no scan yet: the first reads them
	}
	var (
		files []found
		// gone are the paths whose files went, with what was below
		// them; walked the folders read whole; and unread the files and
		// folders that couldn't be read, whose entries stay as they were.
		gone, walked, unread = map[string]bool{}, map[string]bool{}, map[string]bool{}
		// sheets are the folders whose cue sheets, or the files these may
		// be of, changed.
		sheets = map[string]*folderSheets{}
	)
	// sheetsOf takes in that the file at path changed: a cue sheet, one
	// that may be of such, or any in a folder that holds some.
	sheetsOf := func(path string) {
		dir := filepath.Dir(path)
		if _, ok := oldCues[dir]; ok || isCue(path) || sheeted(path) {
			sheets[dir] = nil
		}
	}
	for _, p := range slices.Sorted(maps.Keys(changed)) {
		if ctx.Err() != nil {
			return false
		}
		i := slices.IndexFunc(folders, func(f Folder) bool { return settings.SamePath(p, f.Path) || within(p, f.Path) })
		switch {
		case i < 0 || under(p, walked):
			continue // beyond the folders, or read with its folder
		case settings.SamePath(p, folders[i].Path):
			// The folder of music itself: renamed or removed, or only
			// written in, as its files tell.
			rescan = rescan || changed[p]
			continue
		case folders[i].Problem != "":
			rescan = true // back, as the last scan couldn't read it
			continue
		case hiddenIn(folders[i].Path, p), inFolder(p, left):
			continue
		}
		info, err := os.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if _, err := os.Stat(folders[i].Path); err != nil {
				rescan = true // the folder of music went, or its drive
				continue
			}
			gone[p] = true
			sheetsOf(p)
		case err != nil:
			unread[p] = true
		case info.Mode().IsRegular() && isCue(p):
			sheetsOf(p)
		case info.Mode().IsRegular() && Plays(p):
			files = append(files, found{path: p, info: info})
			sheetsOf(p)
		case info.IsDir() && !changed[p]:
			// Written in: its files tell what changed.
		case info.IsDir() && !strings.HasPrefix(info.Name(), "."):
			in, cues, failed := walkDir(ctx, p, left)
			files = append(files, in...)
			for _, f := range in {
				sheetsOf(f.path)
			}
			for _, c := range cues {
				sheetsOf(c)
			}
			for _, dir := range failed {
				unread[dir] = true
			}
			walked[p] = true
		default:
			// A hidden folder, a link, or a file of a kind the library
			// doesn't take: what the index held there goes.
			gone[p] = true
			sheetsOf(p)
		}
	}

	for dir := range sheets {
		sheets[dir] = x.sheetsIn(dir)
	}
	seen := map[string]bool{}
	var todo []found
	for _, f := range files {
		seen[f.path] = true
		if sheeted(f.path) {
			f.sheets = sheets[filepath.Dir(f.path)]
		}
		e, ok := old[f.path]
		if !ok || e.Size != f.info.Size() || e.Modified != f.info.ModTime().UnixNano() || !x.hasArt(e.Art) || resheeted(f.path, e, f.sheets) {
			todo = append(todo, f)
		}
	}
	// The files that didn't change, whose folder's cue sheets did.
	for path, e := range old {
		in, ok := sheets[filepath.Dir(path)]
		if !ok || seen[path] || under(path, gone) || under(path, walked) || under(path, unread) || !resheeted(path, e, in) {
			continue
		}
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			todo = append(todo, found{path: path, info: info, sheets: in})
		}
	}
	next := maps.Clone(old)
	dirty := false
	for path := range old {
		if seen[path] || under(path, unread) {
			continue
		}
		if under(path, gone) || under(path, walked) {
			delete(next, path)
			dirty = true
		}
	}
	read := x.readAll(ctx, todo)
	if ctx.Err() != nil {
		return false
	}
	stamp(read, old, x.now())
	for path, e := range read {
		next[path] = e
		dirty = true
	}
	cues := maps.Clone(oldCues)
	if cues == nil {
		cues = map[string]cueFolder{}
	}
	maps.DeleteFunc(cues, func(dir string, _ cueFolder) bool {
		in := filepath.Join(dir, "cue")
		return !under(in, unread) && (under(in, gone) || under(in, walked))
	})
	for dir, in := range sheets {
		if in != nil {
			cues[dir] = cueFolderOf(in, oldCues)
		} else if !under(dir, unread) {
			delete(cues, dir)
		}
	}
	if !dirty && sameCues(cues, oldCues) {
		return rescan
	}
	for i := range folders {
		folders[i].count(next, cues)
	}
	x.mu.Lock()
	x.entries, x.folders, x.cues = next, folders, cues
	for path := range read {
		delete(x.gone, path)
		delete(x.stats, path)
	}
	x.version++
	x.mu.Unlock()
	if err := x.save(); err != nil {
		log.Printf("mixmusic: keeping the index of the music on this computer: %v", err)
	}
	x.relink()
	x.changed()
	return rescan
}

// walkDir finds the music files of dir and of the folders in it, but
// hidden ones and those of left, the folders left out, by pathKey, as a
// scan does, the cue sheets there, and the folders in it and files it
// couldn't read, whose entries stay as they were: those gone as it came to
// them hold nothing.
func walkDir(ctx context.Context, dir string, left map[string]bool) (files []found, cues, unread []string) {
	_ = WalkRoot(dir, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch {
		case err != nil && errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			unread = append(unread, path)
			return nil // what else it holds
		case d.IsDir():
			if path != dir && (strings.HasPrefix(d.Name(), ".") || left[pathKey(path)]) {
				return filepath.SkipDir
			}
			return nil
		case d.Type().IsRegular() && isCue(path):
			cues = append(cues, path)
			return nil
		case !d.Type().IsRegular() || !Plays(path):
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				unread = append(unread, path)
			}
			return nil
		}
		files = append(files, found{path: path, info: info})
		return nil
	})
	return files, cues, unread
}

// under reports whether path, or a folder it's in, is one of set.
func under(path string, set map[string]bool) bool {
	if len(set) == 0 {
		return false
	}
	for {
		if set[path] {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

// hiddenIn reports whether path is in a hidden folder of root, one whose
// name starts with a dot, which a scan passes over.
func hiddenIn(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return slices.ContainsFunc(parts[:len(parts)-1], func(p string) bool { return strings.HasPrefix(p, ".") })
}
