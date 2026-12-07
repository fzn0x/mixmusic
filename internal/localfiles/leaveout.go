package localfiles

// What the library leaves out of the music of its folders (#645): folders
// in them, which a scan and the watch pass over, the tracks shorter than a
// length, as voice memos and sound effects, and files the user hid one by
// one. The last two stay in the index, which knows their lengths without
// reading them again: only the views leave them out.

import (
	"io/fs"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// LeaveOut is what the library leaves out of the music of its folders.
type LeaveOut struct {
	// Folders are folders in the music folders whose files the library
	// doesn't hold: a scan and the watch pass over them.
	Folders []string
	// Shorter leaves out the tracks that play for less: 0 leaves none out.
	Shorter time.Duration
	// Files are files the library leaves out one by one, as Hide from
	// library leaves one.
	Files []string
}

// LeftOut is a folder a scan passed over, as the settings leave it out,
// and how many music files it holds.
type LeftOut struct {
	Path   string
	Tracks int
}

// leaveOut is LeaveOut as the index looks things up in it: its folders and
// files by pathKey, and its shortest length in milliseconds.
type leaveOut struct {
	folders map[string]bool
	files   map[string]bool
	shorter int
}

// pathKey is what a path is looked up by among those left out: cleaned,
// and regardless of case where the disks mostly don't tell case apart, as
// settings.SamePath compares paths.
func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

// keys is the set of paths by pathKey.
func keys(paths []string) map[string]bool {
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p != "" {
			set[pathKey(p)] = true
		}
	}
	return set
}

// SetLeaveOut has the library leave out what lo names, from now on. It
// reports whether the folders it leaves out changed, which a scan of the
// music folders takes in: their files go from the index, or come back.
func (x *Index) SetLeaveOut(lo LeaveOut) (folders bool) {
	next := leaveOut{folders: keys(lo.Folders), files: keys(lo.Files), shorter: int(max(lo.Shorter, 0) / time.Millisecond)}
	x.mu.Lock()
	old := x.leave
	same := maps.Equal(old.folders, next.folders) && maps.Equal(old.files, next.files) && old.shorter == next.shorter
	if !same {
		x.leave = next
		x.version++
	}
	x.mu.Unlock()
	if !same {
		x.changed()
	}
	return !maps.Equal(old.folders, next.folders)
}

// leftOutFolders are the folders the library leaves out, by pathKey, while
// the lock isn't held.
func (x *Index) leftOutFolders() map[string]bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.leave.folders
}

// inFolder reports whether path is in a folder left out of set, or is one.
func inFolder(path string, set map[string]bool) bool {
	return len(set) > 0 && under(pathKey(path), set)
}

// why tells whether the views leave e out, and how: as a file of a folder
// left out, or one hidden, or, of the others, as a track too short.
func (lo leaveOut) why(e Entry) (out, short bool) {
	switch {
	case inFolder(e.Path, lo.folders), lo.files[pathKey(e.Path)]:
		return true, false
	case lo.shorter > 0 && e.DurationMs > 0 && e.DurationMs < lo.shorter:
		return true, true
	}
	return false, false
}

// Short counts the tracks the library leaves out as shorter than
// LeaveOut.Shorter: those of the folders it holds, but those hidden.
func (x *Index) Short() int { return x.view().short }

// countMusic counts the music files of dir and of the folders in it, but
// hidden ones, as a scan would find them, without reading them.
func countMusic(walk func(string, fs.WalkDirFunc) error, dir string) int {
	n := 0
	_ = walk(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
		case d.Type().IsRegular() && Plays(path):
			n++
		}
		return nil
	})
	return n
}

// sortLeftOut orders the folders left out of a music folder by their
// paths.
func sortLeftOut(lo []LeftOut) {
	slices.SortFunc(lo, func(a, b LeftOut) int { return strings.Compare(a.Path, b.Path) })
}
