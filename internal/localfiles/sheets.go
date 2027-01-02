package localfiles

// Albums kept as one file with a cue sheet (#1926): a FLAC or WAV file
// with a .cue file beside it that names it, or a FLAC file with a
// CUESHEET tag, shows as the tracks the sheet lists. The index keeps one
// entry for the file, with the sheet's tracks in it, and the views show
// each as a track of its own, under an ID of the file's path and the
// track's number in the sheet.
//
// A sheet that names a file that isn't there, or that doesn't fit its
// file, leaves the file one track: the folder's row in Settings counts
// it, with why. The files of a network share play whole.

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/cuesheet"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
)

// SheetTrack is a track of the sheet of a file.
type SheetTrack struct {
	// Number is its number in the sheet, which its ID names.
	Number  int      `json:"n"`
	Title   string   `json:"title,omitempty"`
	Artists []string `json:"artists,omitempty"`
	// From and To are where it starts and ends in the file: a To of 0 is
	// the file's end.
	From cuesheet.Frames `json:"from,omitempty"`
	To   cuesheet.Frames `json:"to,omitempty"`
}

// The reasons a sheet was skipped.
const (
	// SheetNoFile is of a sheet that names no file that's there.
	SheetNoFile = "no file"
	// SheetBroken is of one that can't be read, or that doesn't fit its
	// file, as its times run past the file's end.
	SheetBroken = "broken"
)

// SkippedSheet is a sheet that left its file one track, and why. Path is
// the .cue file's, or the FLAC file's whose tag holds the sheet.
type SkippedSheet struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

const (
	// noSheets is the Cue of a file whose folder holds no .cue file that
	// lists its tracks. One that the index read before it read sheets has
	// none at all.
	noSheets = "-"
	// maxSheets bounds the sheets read of a folder.
	maxSheets = 1000
)

// isCue reports whether a file's name is a cue sheet's: not that of the
// file macOS writes beside one on a drive of another kind, as
// "._Album.cue".
func isCue(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".cue") && !strings.HasPrefix(filepath.Base(path), "._")
}

// sheeted reports whether the file at path can show as the tracks of a
// sheet: a FLAC or WAV file of the computer.
func sheeted(path string) bool {
	if IsShare(path) {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac", ".wav", ".wave":
		return true
	}
	return false
}

// cueFile is a .cue file of a folder.
type cueFile struct {
	name           string
	size, modified int64
}

// folderSheets are the .cue files of a folder, and the files in it they
// may be of, by their names: music those that can show as the tracks of a
// sheet, and others those that play whole. The sheets are read when first
// asked for what they say.
type folderSheets struct {
	dir           string
	cues          []cueFile
	music, others []string
	// marked tells the folder as it is, and known the marks of its files,
	// as an earlier reading of it as it is found them: nil for none.
	marked string
	known  map[string]string

	once sync.Once
	// claims are the sheets that list tracks of each file, by its name,
	// the likeliest first, marks what tells these (markOf), and lost the
	// sheets that are of no file. unsure is set when what was read may
	// differ though marked doesn't: a sheet couldn't be read, or names a
	// file that isn't of the library's kinds, which marked tells nothing
	// of.
	claims map[string][]sheetClaim
	marks  map[string]string
	lost   []SkippedSheet
	unsure bool
}

// sheetClaim is a sheet, cue at path, that lists the tracks of a file:
// rank tells how it names it, 0 by its name.
type sheetClaim struct {
	cue   cueFile
	path  string
	rank  int
	sheet cuesheet.Sheet
	file  cuesheet.File
}

// markOf tells the sheets that list the tracks of the file of name in the
// folder, as they are: a file whose mark differs is read again. f may be
// nil, of a folder without any.
func (f *folderSheets) markOf(name string) string {
	if f == nil {
		return noSheets
	}
	if f.known != nil {
		return cmp.Or(f.known[name], noSheets)
	}
	return f.markRead(name)
}

// markRead is markOf as the sheets read, for the entry of a file that
// takes its tracks of them: a sheet that couldn't be read then, which an
// earlier reading knows, leaves the file to read again.
func (f *folderSheets) markRead(name string) string {
	if f == nil {
		return noSheets
	}
	f.read()
	return cmp.Or(f.marks[name], noSheets)
}

// seed has f know what old, the folder as it was last read, told of its
// files, when nothing in it changed since.
func (f *folderSheets) seed(old cueFolder) {
	if old.mark == f.marked && !old.unsure {
		f.known = old.marks
	}
}

// add takes in the file of name, one that plays.
func (f *folderSheets) add(name string) {
	if sheeted(name) {
		f.music = append(f.music, name)
	} else {
		f.others = append(f.others, name)
	}
}

// seal orders the files of f, once it has them all, and marks the folder.
func (f *folderSheets) seal() {
	h := sha256.New()
	slices.SortFunc(f.cues, func(a, b cueFile) int { return strings.Compare(a.name, b.name) })
	for _, c := range f.cues {
		fmt.Fprintf(h, "%q %d %d\n", c.name, c.size, c.modified)
	}
	slices.Sort(f.music)
	slices.Sort(f.others)
	for _, name := range slices.Concat(f.music, f.others) {
		fmt.Fprintf(h, "%q\n", name)
	}
	f.marked = shortSum(h)
}

// shortSum is a short text that tells what h was given.
func shortSum(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil)[:8]) }

// sheetsIn finds the .cue files of dir, and the files they may be of: nil
// for a folder without any.
func (x *Index) sheetsIn(dir string) *folderSheets {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	f := &folderSheets{dir: dir}
	for _, d := range entries {
		switch {
		case !d.Type().IsRegular():
		case isCue(d.Name()):
			if info, err := d.Info(); err == nil {
				f.cues = append(f.cues, cueFile{d.Name(), info.Size(), info.ModTime().UnixNano()})
			}
		case Plays(d.Name()):
			f.add(d.Name())
		}
	}
	if len(f.cues) == 0 {
		return nil
	}
	f.seal()
	x.mu.Lock()
	defer x.mu.Unlock()
	f.seed(x.cues[dir])
	return f
}

// nameKey is a file's name as a sheet may write it: in either case, and
// in any of Unicode's forms, as macOS keeps names decomposed.
func nameKey(name string) string { return strings.ToLower(norm.NFC.String(name)) }

// stemKey is nameKey without the extension.
func stemKey(name string) string { return nameKey(strings.TrimSuffix(name, filepath.Ext(name))) }

// find returns the file of the folder a sheet names as name: of that
// name, else, as rippers write the sheet before they compress the file,
// of that name but for its extension.
func (f *folderSheets) find(name string) (file string, rank int, ok bool) {
	if name == "" {
		return "", 0, false
	}
	if i := slices.IndexFunc(f.music, func(m string) bool { return nameKey(m) == nameKey(name) }); i >= 0 {
		return f.music[i], 0, true
	}
	if i := slices.IndexFunc(f.music, func(m string) bool { return stemKey(m) == stemKey(name) }); i >= 0 {
		return f.music[i], 1, true
	}
	return "", 0, false
}

// plays reports whether the folder holds a file, of a kind that plays
// whole, of name, or of that name but for its extension, as one
// converted since.
func (f *folderSheets) plays(name string) bool {
	stem := stemKey(name)
	return stem != "" && slices.ContainsFunc(f.others, func(o string) bool { return stemKey(o) == stem || nameKey(o) == stem })
}

// read reads the sheets, once.
func (f *folderSheets) read() {
	f.once.Do(func() {
		f.claims, f.marks = map[string][]sheetClaim{}, map[string]string{}
		for _, c := range f.cues[:min(len(f.cues), maxSheets)] {
			path := filepath.Join(f.dir, c.name)
			s, err := readSheet(path, func(name string) bool { _, _, ok := f.find(name); return ok })
			if err != nil {
				f.lost, f.unsure = append(f.lost, SkippedSheet{path, SheetBroken}), true
				continue
			}
			found := false
			for _, sf := range s.Files {
				file, rank, ok := f.find(sf.Name)
				if !ok && len(s.Files) == 1 {
					// Renamed since, with its sheet: "Album.cue", or
					// "Album.flac.cue", of "Album.flac".
					stem := strings.TrimSuffix(c.name, filepath.Ext(c.name))
					i := slices.IndexFunc(f.music, func(m string) bool {
						return nameKey(m) == nameKey(stem) || stemKey(m) == nameKey(stem)
					})
					if ok = i >= 0; ok {
						file, rank = f.music[i], 2
					}
				}
				if !ok {
					// A file of a kind that plays whole, or that
					// MixMusic doesn't play, is there all the same.
					if f.plays(sf.Name) || len(s.Files) == 1 && f.plays(c.name) {
						found = true
						continue
					}
					f.unsure = true
					if info, err := os.Stat(filepath.Join(f.dir, sf.Name)); sf.Name != "" && err == nil && !info.IsDir() {
						found = true
					}
					continue
				}
				found = true
				if songs(sf) > 1 {
					f.claims[file] = append(f.claims[file], sheetClaim{c, path, rank, s, sf})
				}
			}
			if !found {
				f.lost = append(f.lost, SkippedSheet{path, SheetNoFile})
			}
		}
		for file, claims := range f.claims {
			// Of those that name it alike, the one named as the file is.
			slices.SortStableFunc(claims, func(a, b sheetClaim) int {
				own := func(c sheetClaim) int {
					if stemKey(filepath.Base(c.path)) == stemKey(file) {
						return 0
					}
					return 1
				}
				return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(own(a), own(b)))
			})
			h := sha256.New()
			for _, c := range claims {
				// What it says too, as the files there tell the encoding
				// it's read in.
				fmt.Fprintf(h, "%q %d %d %q %q %q %+v\n", c.cue.name, c.cue.size, c.cue.modified, c.sheet.Title, c.sheet.Performer, c.sheet.Genre, c.file)
			}
			f.marks[file] = shortSum(h)
		}
	})
}

// openSheet opens a .cue file; a seam for the tests, which have it fail.
var openSheet = os.Open

// readSheet reads the .cue file at path.
func readSheet(path string, there func(string) bool) (cuesheet.Sheet, error) {
	f, err := openSheet(path)
	if err != nil {
		return cuesheet.Sheet{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, cuesheet.MaxSize+1))
	if err != nil {
		return cuesheet.Sheet{}, err
	}
	return cuesheet.Parse(data, there)
}

// songs counts the tracks of audio of a file of a sheet: one of a single
// track is that track whole, as its own tags tell.
func songs(f cuesheet.File) int {
	n := 0
	for _, t := range f.Tracks {
		if !t.Data {
			n++
		}
	}
	return n
}

// readSheets has e, a file its tags were read of, show as the tracks of
// its sheet: of the .cue files of its folder that list its tracks, the
// likeliest that fits it, else of tag, the sheet in its tags.
func (e *Entry) readSheets(sheets *folderSheets, tag string) {
	if sheets != nil {
		sheets.read()
		claims := sheets.claims[filepath.Base(e.Path)]
		for _, c := range claims {
			if e.takeSheet(c.sheet, c.file) {
				return
			}
		}
		if len(claims) > 0 {
			e.BadSheet = &SkippedSheet{claims[0].path, SheetBroken}
		}
	}
	if tag == "" {
		return
	}
	s, err := cuesheet.ParseText(tag)
	// A file split from an album may keep the album's sheet, of the files
	// it was split into: it's no sheet of this one.
	files := slices.DeleteFunc(slices.Clone(s.Files), func(f cuesheet.File) bool { return songs(f) < 2 })
	if err == nil && (len(files) == 0 || len(files) == 1 && e.takeSheet(s, files[0])) {
		return
	}
	if e.BadSheet == nil {
		e.BadSheet = &SkippedSheet{e.Path, SheetBroken}
	}
}

// takeSheet takes in the tracks that s, a sheet, lists of the file of e, as
// f, and what it tells of their album, over the file's tags: false when
// its times don't fit the file.
func (e *Entry) takeSheet(s cuesheet.Sheet, f cuesheet.File) bool {
	length := time.Duration(e.DurationMs) * time.Millisecond
	by := e.Artists
	if s.Performer != "" {
		by = []string{s.Performer}
	}
	var tracks []SheetTrack
	for _, t := range f.Tracks {
		past := length > 0 && t.Start.Duration() >= length
		if past && !t.Data {
			return false
		}
		if n := len(tracks); n > 0 && tracks[n-1].To == 0 && !past {
			tracks[n-1].To = t.Start
		}
		if t.Data {
			continue
		}
		st := SheetTrack{Number: t.Number, Title: t.Title, Artists: by, From: t.Start}
		if t.Performer != "" {
			st.Artists = []string{t.Performer}
		}
		tracks = append(tracks, st)
	}
	e.Sheet, e.Genre = tracks, s.Genre
	if len(e.AlbumArtists) == 0 || s.Performer != "" {
		e.AlbumArtists = by
	}
	switch {
	case s.Title != "":
		e.Album = s.Title
	case e.Album == "":
		e.Album = stem(e.Path)
	}
	if s.Year > 0 {
		e.Year = s.Year
	}
	if s.Disc > 0 {
		e.Disc = s.Disc
	}
	return true
}

// stem is the name of the file at path without its extension.
func stem(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// parts are the tracks e shows as, each an entry of its own: those of its
// sheet, else e itself.
func (e Entry) parts() []Entry {
	if len(e.Sheet) == 0 {
		return []Entry{e}
	}
	out := make([]Entry, len(e.Sheet))
	for i, t := range e.Sheet {
		p := e
		p.Sheet, p.Part, p.Track, p.first = nil, t.Number, t.Number, e.Sheet[0].Number
		p.Title, p.Artists = t.Title, t.Artists
		if p.Title == "" {
			p.Title = fmt.Sprintf("%s %02d", stem(e.Path), t.Number)
		}
		from, to := t.From.Duration(), t.To.Duration()
		if t.To == 0 {
			to = time.Duration(e.DurationMs) * time.Millisecond
		}
		p.DurationMs = int(max(0, to-from) / time.Millisecond)
		out[i] = p
	}
	return out
}

// tracks counts the tracks e shows as, 0 for one MixMusic can't play.
func (e Entry) tracks() int {
	if e.Skipped != "" {
		return 0
	}
	return max(1, len(e.Sheet))
}

// TracksOf returns the tracks the index would have of e: those of its
// sheet, or the file's one.
func TracksOf(e Entry) []media.Track {
	parts := e.parts()
	out := make([]media.Track, len(parts))
	for i, p := range parts {
		out[i] = p.track()
	}
	return out
}

// aheadOfSheets marks those of entries, files of their own, that come
// before the tracks of sheets in their group, as an album's disc: all of
// the group's, where one has the number of a track of a sheet, as with the
// songs of an album kept both ways, or of a disc that doesn't tell its
// number.
func aheadOfSheets(entries []Entry, group func(Entry) string) {
	type place struct {
		group  string
		number int
	}
	parts, both := map[place]bool{}, map[string]bool{}
	for _, e := range entries {
		if e.Part > 0 {
			parts[place{group(e), e.Part}] = true
		}
	}
	if len(parts) == 0 {
		return
	}
	for _, e := range entries {
		if g := group(e); e.Part == 0 && parts[place{g, e.Track}] {
			both[g] = true
		}
	}
	for i, e := range entries {
		entries[i].ahead = e.Part == 0 && both[group(e)]
	}
}

// sheetOrder orders the tracks of an album, or of a folder, so that those
// of a file's sheet follow one another: each file where its first track's
// number, as number reads it, has it, and those that start alike, as the
// discs of an album whose sheets don't tell their numbers, by their paths.
// The files of their own that aheadOfSheets marked come before.
func sheetOrder(a, b Entry, number func(int) int) int {
	of := func(e Entry) (int, string) {
		switch {
		case e.ahead:
			return math.MinInt, ""
		case e.Part == 0:
			return number(e.Track), ""
		}
		return number(e.first), e.Path
	}
	firstA, pathA := of(a)
	firstB, pathB := of(b)
	return cmp.Or(cmp.Compare(firstA, firstB), media.CompareText(pathA, pathB))
}

// The native part of the ID of a track of a sheet is "cue:<number>:<path>",
// the path in base64, as a file's own track's: no other ID of a file
// starts so (id.go).
const partPrefix = "cue:"

// PartID returns the ID of the track of number n of the sheet of the file
// at path.
func PartID(path string, n int) string {
	return media.ID(media.SourceFile, partPrefix+strconv.Itoa(n)+":"+b64.EncodeToString([]byte(filepath.Clean(path))))
}

// PartOf returns the path of the file of the ID of a track of a sheet, and
// its number in the sheet: false for another ID.
func PartOf(id string) (path string, n int, ok bool) {
	source, native, err := media.ParseID(id)
	if err != nil || source != media.SourceFile {
		return "", 0, false
	}
	rest, ok := strings.CutPrefix(native, partPrefix)
	if !ok {
		return "", 0, false
	}
	number, key, _ := strings.Cut(rest, ":")
	n, err = strconv.Atoi(number)
	if err != nil || n < 1 {
		return "", 0, false
	}
	b, err := b64.DecodeString(key)
	if err != nil || !filepath.IsAbs(string(b)) {
		return "", 0, false
	}
	return string(b), n, true
}

// HolderOf returns the path of the file on this computer that holds the
// audio of the track of id: its own file, or the album a track of a cue
// sheet is a part of.
func HolderOf(id string) (string, bool) {
	if p, _, ok := PartOf(id); ok {
		return p, true
	}
	return PathOf(id)
}

// IsPart reports whether an ID is of a track of a sheet, which is a part
// of its file: what reads, changes or sends a track's whole file isn't
// for it.
func IsPart(id string) bool { _, _, ok := PartOf(id); return ok }

// Part is where a track of a sheet plays: from From to To in the file at
// Path, a To of 0 being the file's end.
type Part struct {
	Path     string
	From, To time.Duration
}

// part is the part of the file of e that the track of number n plays.
func (e Entry) part(n int) (Part, bool) {
	for _, t := range e.Sheet {
		if t.Number == n {
			return Part{Path: e.Path, From: t.From.Duration(), To: t.To.Duration()}, true
		}
	}
	return Part{}, false
}

// Part returns where the track of a sheet plays, by its ID: false when its
// sheet lists it no longer. Of a file the index doesn't hold, as one
// opened, or whose folder was removed, the sheet is as EntryOf reads it.
func (x *Index) Part(id string) (Part, bool) {
	path, n, ok := PartOf(id)
	if !ok {
		return Part{}, false
	}
	e, _ := x.EntryOf(path)
	return e.part(n)
}

// EntryOf returns the entry of the file at path: of one the index doesn't
// hold, as it reads now, or read when it was last opened, while it's as it
// was: the player asks for a track of a sheet as it plays. It is false for
// a file that's gone, or can't play.
func (x *Index) EntryOf(path string) (Entry, bool) {
	if e, ok := x.Entry(path); ok {
		return e, e.Skipped == ""
	}
	x.mu.Lock()
	e, ok := x.opened[path]
	x.mu.Unlock()
	if ok {
		if info, err := os.Stat(path); err == nil && e.Size == info.Size() && e.Modified == info.ModTime().UnixNano() {
			return e, true
		}
	}
	e, err := x.ReadFile(path)
	return e, err == nil
}

// maxOpened bounds the entries kept of files opened.
const maxOpened = 32

// keepOpened keeps e, just read of a file the index doesn't hold, for
// EntryOf, when it shows as the tracks of a sheet.
func (x *Index) keepOpened(e Entry) {
	x.mu.Lock()
	defer x.mu.Unlock()
	delete(x.opened, e.Path)
	if len(e.Sheet) == 0 {
		return
	}
	if x.opened == nil || len(x.opened) >= maxOpened {
		x.opened = map[string]Entry{}
	}
	x.opened[e.Path] = e
}

// PartTrack returns the track of a sheet, by its ID, as Part finds it.
func (x *Index) PartTrack(id string) (media.Track, bool) {
	path, n, ok := PartOf(id)
	if !ok {
		return media.Track{}, false
	}
	e, _ := x.EntryOf(path)
	for _, p := range e.parts() {
		if p.Part == n {
			return p.track(), true
		}
	}
	return media.Track{}, false
}

// cueFolder is what the sheets of a folder told when they were last read:
// the marks of the files they list the tracks of, by their names, and the
// sheets that are of no file there. mark is the folder's then, and unsure
// tells that it may have changed though its mark didn't (folderSheets).
type cueFolder struct {
	mark   string
	marks  map[string]string
	lost   []SkippedSheet
	unsure bool
}

// savedSheets is a cueFolder as the index file keeps it.
type savedSheets struct {
	Dir    string            `json:"dir"`
	Mark   string            `json:"mark"`
	Marks  map[string]string `json:"marks,omitempty"`
	Lost   []SkippedSheet    `json:"lost,omitempty"`
	Unsure bool              `json:"unsure,omitempty"`
}

// cueFolderOf is the cueFolder of f: old, as the index has it, while the
// folder is as it was, and no file had its sheets read again.
func cueFolderOf(f *folderSheets, old map[string]cueFolder) cueFolder {
	if o, ok := old[f.dir]; ok && o.mark == f.marked && !o.unsure && f.marks == nil {
		return o
	}
	f.read()
	return cueFolder{mark: f.marked, marks: f.marks, lost: f.lost, unsure: f.unsure}
}

// sameCues reports whether a and b tell the same.
func sameCues(a, b map[string]cueFolder) bool {
	if len(a) != len(b) {
		return false
	}
	for dir, f := range a {
		if o, ok := b[dir]; !ok || o.mark != f.mark || o.unsure != f.unsure || !slices.Equal(o.lost, f.lost) || !maps.Equal(o.marks, f.marks) {
			return false
		}
	}
	return true
}

// encodeSheets and decodeSheets turn what the sheets told to and from what
// the index file keeps, the paths as it keeps those of the entries.
func encodeSheets(cues map[string]cueFolder) []savedSheets {
	out := make([]savedSheets, 0, len(cues))
	for dir, f := range cues {
		s := savedSheets{Dir: store.EncodePath(dir), Mark: f.mark, Marks: make(map[string]string, len(f.marks)), Unsure: f.unsure}
		for name, mark := range f.marks {
			s.Marks[store.EncodePath(name)] = mark
		}
		for _, l := range f.lost {
			s.Lost = append(s.Lost, SkippedSheet{store.EncodePath(l.Path), l.Why})
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b savedSheets) int { return strings.Compare(a.Dir, b.Dir) })
	return out
}

func decodeSheets(saved []savedSheets) map[string]cueFolder {
	out := make(map[string]cueFolder, len(saved))
	for _, s := range saved {
		f := cueFolder{mark: s.Mark, marks: make(map[string]string, len(s.Marks)), unsure: s.Unsure}
		for name, mark := range s.Marks {
			f.marks[store.DecodePath(name)] = mark
		}
		for _, l := range s.Lost {
			f.lost = append(f.lost, SkippedSheet{store.DecodePath(l.Path), l.Why})
		}
		out[store.DecodePath(s.Dir)] = f
	}
	return out
}

// count tells, in f, the tracks and the skipped files of entries in its
// folder, and the sheets skipped there, of cues and of the files.
func (f *Folder) count(entries map[string]Entry, cues map[string]cueFolder) {
	f.Tracks, f.Skipped, f.Sheets = 0, 0, nil
	for path, e := range entries {
		if !within(path, f.Path) {
			continue
		}
		if e.Skipped != "" {
			f.Skipped++
		}
		f.Tracks += e.tracks()
		if e.BadSheet != nil && !slices.Contains(f.Sheets, *e.BadSheet) {
			f.Sheets = append(f.Sheets, *e.BadSheet)
		}
	}
	for _, c := range cues {
		for _, l := range c.lost {
			if within(l.Path, f.Path) {
				f.Sheets = append(f.Sheets, l)
			}
		}
	}
	slices.SortFunc(f.Sheets, func(a, b SkippedSheet) int { return strings.Compare(a.Path, b.Path) })
}

// sheetsFor returns the cue sheets of the folder of the file at path, nil
// for none, as of a file that can't show as their tracks. Those of the
// folder asked for last are kept as they were read, while it's as it was,
// for the files of one folder read one after the other.
func (x *Index) sheetsFor(path string) *folderSheets {
	if !sheeted(path) {
		return nil
	}
	f := x.sheetsIn(filepath.Dir(path))
	if f == nil {
		return nil
	}
	x.mu.Lock()
	last := x.lastSheets
	x.mu.Unlock()
	if last != nil && last.dir == f.dir && last.marked == f.marked {
		if last.read(); !last.unsure {
			return last
		}
	}
	x.mu.Lock()
	x.lastSheets = f
	x.mu.Unlock()
	return f
}

// resheeted reports whether e, the entry of the file at path, was read
// with other cue sheets than those of its folder now, sheets: the file is
// read again. One read before the index knew of sheets is, when it may
// hold one in its tags.
func resheeted(path string, e Entry, sheets *folderSheets) bool {
	if !sheeted(path) || e.Skipped != "" {
		return false
	}
	now := sheets.markOf(filepath.Base(path))
	if e.Cue == "" && now == noSheets {
		return strings.EqualFold(filepath.Ext(path), ".flac")
	}
	return e.Cue != now
}
