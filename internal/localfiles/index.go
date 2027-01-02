// Package localfiles keeps the index of the music on the user's computer:
// the files of the folders the settings name, with what their tags tell,
// which MixMusic plays from the files themselves. The index is kept in
// the data folder (local-files.json), and each scan reads only the files
// whose size or time of change changed since the scan before; the covers
// the files hold are kept in a folder of the cache, never beside the
// music. Nothing of it leaves the computer.
package localfiles

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tags"
)

// version is the version of the index file: one of another is read again
// from the files. 2 reads the lengths of VBR MP3s from their frame counts
// (#370), which the files indexed before held wrong. 3 reads the content
// advisory that marks a track explicit (#427), which they didn't keep. 4
// reads the tags of loudness, ReplayGain's and R128's (#923).
const version = 4

// Entry is a file of the index: where it is, its size and time of change,
// which tell a scan whether it changed, and what its tags tell. A file of
// a network share (share.go) has a path of its own, "share:<id>/<path>".
type Entry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Modified is the file's time of change, in nanoseconds since 1970.
	Modified int64 `json:"modified"`
	// ETag tells the versions of a file of a share apart, as its server
	// tells them, with its size and time of change: "" of a file of the
	// computer.
	ETag         string   `json:"etag,omitempty"`
	Title        string   `json:"title,omitempty"`
	Artists      []string `json:"artists,omitempty"`
	Album        string   `json:"album,omitempty"`
	AlbumArtists []string `json:"albumArtists,omitempty"`
	Track        int      `json:"track,omitempty"`
	Disc         int      `json:"disc,omitempty"`
	Year         int      `json:"year,omitempty"`
	DurationMs   int      `json:"durationMs,omitempty"`
	// Explicit is set for a file its tags' content advisory marks explicit.
	Explicit bool `json:"explicit,omitempty"`
	// Gain is how loud its ReplayGain or R128 tags tell it is (#923): nil
	// when they tell nothing (loudness.go).
	Gain *Gain `json:"gain,omitempty"`
	// Added is when a scan first saw the file, in nanoseconds since 1970,
	// which Songs sorts by (#645): 0 for a file indexed before the index
	// kept it, which sorts by its time of change.
	Added int64 `json:"added,omitempty"`
	// Art is the file of the cover in the folder of covers, "" without
	// one.
	Art string `json:"art,omitempty"`
	// Skipped is why MixMusic can't play the file, "" when it can.
	Skipped string `json:"skipped,omitempty"`
	// Sheet are the tracks its cue sheet lists, which it shows as in place
	// of its own (#1926, sheets.go), and Genre the sheet's: none for a file
	// without a sheet. Cue marks the .cue files that list its tracks as
	// they were when it was read, and BadSheet is a sheet that doesn't fit
	// it.
	Sheet    []SheetTrack  `json:"sheet,omitempty"`
	Genre    string        `json:"genre,omitempty"`
	Cue      string        `json:"cue,omitempty"`
	BadSheet *SkippedSheet `json:"badSheet,omitempty"`
	// Part is, of a track of the sheet, its number there, and first that
	// of the file's first track: the views make an entry of each. 0 of a
	// file, of which ahead tells its place among them (aheadOfSheets).
	Part  int `json:"-"`
	first int
	ahead bool
}

// saved is what the index file holds.
type saved struct {
	Version int     `json:"version"`
	Files   []Entry `json:"files"`
	// Sheets are the folders that hold cue sheets (sheets.go).
	Sheets []savedSheets `json:"sheets,omitempty"`
}

// Folder is a folder of the index, as the last scan found it.
type Folder struct {
	Path string
	// Tracks counts the tracks MixMusic plays, and Skipped the files it
	// can't.
	Tracks, Skipped int
	// Sheets are the cue sheets in it that left their files one track.
	Sheets []SkippedSheet
	// Unread are the folders in it that the scan couldn't read, as one
	// MixMusic isn't allowed to: their tracks stay as the scan before
	// found them, until a scan reads them.
	Unread []string
	// LeftOut are the folders in it that the settings leave out, which
	// the scan passed over, with how many music files each holds (#645).
	LeftOut []LeftOut
	// Problem is why the folder can't be read, as when it is on a drive
	// that isn't there: "" when it can. Its tracks stay meanwhile.
	Problem string
}

// Status is what the index holds and does.
type Status struct {
	Folders []Folder
	// Scanning is set while a scan runs, which has read Read files of
	// Found so far.
	Scanning    bool
	Read, Found int
	// Tracks counts the tracks MixMusic plays, of every folder.
	Tracks int
}

// Index is the index of the music on the computer. It is safe for
// concurrent use.
type Index struct {
	file *store.File[saved]
	art  string
	// probe and readTags read a file, as audio.Probe and tags.Read do,
	// and walk a folder, as filepath.WalkDir does when it's nil; tests
	// give their own.
	probe    func(io.ReadSeeker) (time.Duration, error)
	readTags func(io.ReadSeeker) (tags.Tags, error)
	walk     func(string, fs.WalkDirFunc) error
	now      func() time.Time

	mu      sync.Mutex
	entries map[string]Entry // by path
	folders []Folder
	// cues are the folders that hold cue sheets, by their paths, and
	// lastSheets the one read last (sheets.go).
	cues       map[string]cueFolder
	lastSheets *folderSheets
	// opened are the files with a cue sheet read last that no folder of
	// the index holds, by their paths (keepOpened).
	opened map[string]Entry
	// scanning is set while a scan runs; again when one more was asked for
	// meanwhile, to the folders of next.
	scanning    bool
	again       bool
	next        []string
	read, found int
	// work is held by a scan, and by an update of what the watch of the
	// folders told changed, so that one changes the entries at a time.
	work sync.Mutex
	// gone are the files found missing since the last scan, as playing them
	// did, and stats what the files beyond the index looked like lately.
	gone  map[string]bool
	stats map[string]stat
	// leave is what the library leaves out of the folders (leaveout.go).
	leave leaveOut
	// version counts the changes to the entries, which views is of.
	version uint64
	views   *views
	watch   []*func()
	// copies are the songs with copies of the entries (songs.go).
	copies copyLinks
	// measures are how loud MixMusic measured the files, and albumFiles
	// the files of each album, which an album's measure is of
	// (loudness.go).
	measures   measures
	albumFiles albumFiles
	// shares are the network shares the index reads, by their IDs, and
	// shareCovers what may be the covers of the folders of theirs a scan
	// listed, by their paths, until it ends (share.go).
	shares      map[string]ShareFolder
	shareCovers map[string][]RemoteFile
	// refused are the shares whose folders refused the sign-in at the
	// last scan, as they were given then, which lookAt doesn't ask again.
	refused map[string]Share
}

// stat is whether a file was there, and when it was looked at.
type stat struct {
	there bool
	at    time.Time
}

// Open opens the index kept at path, whose covers are kept in the folder
// art. probe tells how long a file plays, or why it can't, as audio.Probe
// does.
func Open(path, art string, probe func(io.ReadSeeker) (time.Duration, error)) (*Index, error) {
	f, err := store.Open(path, saved{Version: version})
	if err != nil {
		return nil, err
	}
	x := &Index{file: f, art: art, probe: probe, readTags: tags.Read, now: time.Now,
		entries: map[string]Entry{}, gone: map[string]bool{}, stats: map[string]stat{}}
	if s := f.Get(); s.Version == version {
		for _, e := range s.Files {
			// A path that isn't UTF-8 is kept in base64, as save keeps it.
			if e.Path = store.DecodePath(e.Path); filepath.IsAbs(e.Path) || IsShare(e.Path) {
				if e.BadSheet != nil {
					e.BadSheet.Path = store.DecodePath(e.BadSheet.Path)
				}
				x.entries[e.Path] = e
			}
		}
		x.cues = decodeSheets(s.Sheets)
	}
	if err := x.openLinks(path); err != nil {
		return nil, err
	}
	if err := x.openMeasures(path); err != nil {
		return nil, err
	}
	return x, nil
}

// Watch calls fn after each change to what the index holds or does, until
// the returned function is called.
func (x *Index) Watch(fn func()) (stop func()) {
	x.mu.Lock()
	defer x.mu.Unlock()
	p := &fn
	x.watch = append(x.watch, p)
	return func() {
		x.mu.Lock()
		defer x.mu.Unlock()
		x.watch = slices.DeleteFunc(x.watch, func(q *func()) bool { return q == p })
	}
}

// changed calls the watchers, outside the lock.
func (x *Index) changed() {
	x.mu.Lock()
	fns := slices.Clone(x.watch)
	x.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// Status returns what the index holds and does.
func (x *Index) Status() Status {
	x.mu.Lock()
	defer x.mu.Unlock()
	st := Status{Folders: slices.Clone(x.folders), Scanning: x.scanning, Read: x.read, Found: x.found}
	for _, e := range x.entries {
		st.Tracks += e.tracks()
	}
	return st
}

// Version counts the changes to what the index holds, which a window's
// views are of.
func (x *Index) Version() uint64 {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.version
}

// Entry returns the entry of the file at path.
func (x *Index) Entry(path string) (Entry, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	e, ok := x.entries[filepath.Clean(path)]
	return e, ok
}

// Missing reports whether the file of a local track isn't there: one the
// last scan found that playing found gone since, or, beyond the index, as
// of a mix, or in a folder the last scan couldn't read, one that isn't
// there when looked at, at most every 30 seconds; and of a song with
// copies, while none of its copies is there. A track of a cue sheet is
// missing with its file, and once the sheet lists it no longer.
func (x *Index) Missing(id string) bool {
	if IsSong(id) {
		// A song with copies, while none of its files is there.
		_, ok := x.FileOf(id)
		return !ok
	}
	if p, ok := SharePathOf(id); ok {
		x.mu.Lock()
		defer x.mu.Unlock()
		return x.shareMissingLocked(p)
	}
	path, ok := PathOf(id)
	sheetPath, n, part := PartOf(id)
	if part {
		path = sheetPath
	} else if !ok {
		return false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.gone[path] {
		return true
	}
	if e, ok := x.entries[path]; ok && e.Skipped == "" {
		// A track its file's sheet lists no longer.
		if _, listed := e.part(n); part && !listed {
			return true
		}
		// The files of a folder that can't be read stay in the index:
		// those of a music folder that can't be read at all, as on a
		// drive unplugged, are missing meanwhile, and those of a folder
		// in one, as one MixMusic isn't allowed to read, are looked at.
		unread := false
		for _, f := range x.folders {
			if f.Problem != "" && within(path, f.Path) {
				return true
			}
			unread = unread || slices.ContainsFunc(f.Unread, func(dir string) bool { return within(path, dir) })
		}
		if !unread {
			return false
		}
	}
	now := x.now()
	if s, ok := x.stats[path]; ok && now.Sub(s.at) < 30*time.Second {
		return !s.there
	}
	_, err := os.Stat(path)
	x.stats[path] = stat{there: err == nil, at: now}
	return err != nil
}

// Gone takes in that the file of a local track was found missing, as it
// was to play: it shows so until a scan, or Found, finds it.
func (x *Index) Gone(id string) {
	path, ok := filePathOf(id)
	if !ok {
		return
	}
	x.mu.Lock()
	changed := !x.gone[path]
	x.gone[path] = true
	if changed {
		x.version++
	}
	x.mu.Unlock()
	if changed {
		x.changed()
	}
}

// Found takes in that the file of a local track is there, as it played.
func (x *Index) Found(id string) {
	path, ok := filePathOf(id)
	if !ok {
		return
	}
	x.mu.Lock()
	changed := x.gone[path]
	delete(x.gone, path)
	delete(x.stats, path)
	if changed {
		x.version++
	}
	x.mu.Unlock()
	if changed {
		x.changed()
	}
}

// save keeps the entries in the index file, each path as text: one that
// isn't UTF-8, which the file can't hold as text, in base64.
func (x *Index) save() error {
	x.mu.Lock()
	s := saved{Version: version, Files: make([]Entry, 0, len(x.entries))}
	for _, e := range x.entries {
		e.Path = store.EncodePath(e.Path)
		if b := e.BadSheet; b != nil {
			e.BadSheet = &SkippedSheet{store.EncodePath(b.Path), b.Why}
		}
		s.Files = append(s.Files, e)
	}
	s.Sheets = encodeSheets(x.cues)
	x.mu.Unlock()
	slices.SortFunc(s.Files, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	return x.file.Set(s)
}
