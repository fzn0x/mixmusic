package localfiles

// The folders of the music (#645): Library › On this computer › Folders
// lists each folder that holds tracks, and a folder's page the folders in
// it and its tracks, as the files are kept, however well they're tagged.
// They're made of the paths the index keeps, with no new version of it.
// A folder's name is no album's title: a track's album stays its tags',
// so nothing new of it reaches Last.fm, Discord or the lyrics' lookups.

import (
	"cmp"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// A folder's ID names its path, as a track's does: "file:folder:<path>",
// in base64.
const folderPrefix = "folder:"

// FolderID returns the ID of the folder at path.
func FolderID(path string) string {
	return media.ID(media.SourceFile, folderPrefix+b64.EncodeToString([]byte(filepath.Clean(path))))
}

// IsFolder reports whether an ID is a folder's.
func IsFolder(id string) bool { _, ok := keyOf(id, folderPrefix); return ok }

// TrackFolder is a folder of the music folders that holds tracks, or
// holds folders that do.
type TrackFolder struct {
	ID, Path string
	// Name is the folder's name, and Under its path under the music
	// folder it's in, with its name: "" for a music folder itself.
	Name, Under string
	// Tracks counts its tracks, with those of the folders in it, which
	// its Play plays.
	Tracks int
	// Artwork is the cover of its first track that has one.
	Artwork []media.Image
}

// FolderPage is a folder as its page shows it.
type FolderPage struct {
	TrackFolder
	// Folders are the folders in it that hold tracks, or folders that do,
	// in the order of their names.
	Folders []TrackFolder
	// Own are its own tracks, in the order of their discs, their numbers
	// and their files' names.
	Own []media.Track
	// All are the tracks it plays: those of each folder in it, in their
	// order, then its own, as the page lists them.
	All []media.Track
}

// folderNode is a folder of the tree the tracks make.
type folderNode struct {
	TrackFolder
	children []*folderNode
	tracks   []media.Track
}

// folderTree is the folders the tracks of a view are in, and those the
// folders are in, up to their music folders.
type folderTree struct {
	byID map[string]*folderNode
	// shelf are those that hold tracks of their own, in the order of
	// their music folders, then of their paths.
	shelf []TrackFolder
}

// folderTree returns the tree of the folders of the tracks the library
// shows, made the first time it's asked for of a version of the index.
func (x *Index) folderTree() *folderTree {
	v := x.view()
	v.foldersOnce.Do(func() { v.folders = buildFolders(v.shown, v.roots, v.names) })
	return v.folders
}

// Folders returns the folders that hold tracks of their own, in the order
// of their music folders, then of their paths, so that a folder's folders
// come after it.
func (x *Index) Folders() []TrackFolder { return x.folderTree().shelf }

// Folder returns the page of the folder of id: false for one that holds no
// track the library shows, nor any folder that does.
func (x *Index) Folder(id string) (FolderPage, bool) {
	n, ok := x.folderTree().byID[id]
	if !ok {
		return FolderPage{}, false
	}
	p := FolderPage{TrackFolder: n.TrackFolder, Own: n.tracks}
	for _, c := range n.children {
		p.Folders = append(p.Folders, c.TrackFolder)
	}
	var all func(n *folderNode)
	all = func(n *folderNode) {
		for _, c := range n.children {
			all(c)
		}
		p.All = append(p.All, n.tracks...)
	}
	all(n)
	return p, true
}

// buildFolders makes the tree of the folders of entries, those the
// library shows, up to roots, the music folders, named by their names, or
// as names names a share's folder. A file of no music folder, as of one
// removed before a scan took it in, counts its own folder as its music
// folder.
func buildFolders(entries []Entry, roots []string, names map[string]string) *folderTree {
	t := &folderTree{byID: map[string]*folderNode{}}
	byPath := map[string]*folderNode{}
	var tops []*folderNode
	var node func(path, root string) *folderNode
	node = func(path, root string) *folderNode {
		if n, ok := byPath[path]; ok {
			return n
		}
		n := &folderNode{TrackFolder: TrackFolder{ID: FolderID(path), Path: path, Name: filepath.Base(path)}}
		if name := names[path]; name != "" {
			n.Name = name
		}
		byPath[path] = n
		t.byID[n.ID] = n
		if !within(path, root) {
			tops = append(tops, n)
			return n
		}
		n.Under, _ = filepath.Rel(root, path)
		parent := node(filepath.Dir(path), root)
		parent.children = append(parent.children, n)
		return n
	}
	sorted := slices.Clone(entries)
	aheadOfSheets(sorted, func(e Entry) string { return strconv.Itoa(max(e.Disc, 1)) + " " + filepath.Dir(e.Path) })
	slices.SortFunc(sorted, compareInFolder)
	for _, e := range sorted {
		dir := filepath.Dir(e.Path)
		root := dir
		if i := slices.IndexFunc(roots, func(r string) bool { return within(e.Path, r) }); i >= 0 {
			root = roots[i]
		}
		n := node(dir, root)
		n.tracks = append(n.tracks, e.track())
	}
	// The music folders in the order of the settings, those of no music
	// folder last.
	rank := func(n *folderNode) int {
		if i := slices.IndexFunc(roots, func(r string) bool { return settings.SamePath(r, n.Path) }); i >= 0 {
			return i
		}
		return len(roots)
	}
	slices.SortStableFunc(tops, func(a, b *folderNode) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), media.CompareText(a.Path, b.Path))
	})
	var fill func(n *folderNode)
	fill = func(n *folderNode) {
		slices.SortFunc(n.children, func(a, b *folderNode) int {
			return cmp.Or(media.CompareText(a.Name, b.Name), strings.Compare(a.Name, b.Name))
		})
		n.Tracks = len(n.tracks)
		for _, tr := range n.tracks {
			if len(tr.Artwork) > 0 {
				n.Artwork = tr.Artwork
				break
			}
		}
		if len(n.tracks) > 0 {
			t.shelf = append(t.shelf, n.TrackFolder)
		}
		at := len(t.shelf) - 1
		for _, c := range n.children {
			fill(c)
			n.Tracks += c.Tracks
			if len(n.Artwork) == 0 {
				n.Artwork = c.Artwork
			}
		}
		// The count and the cover of the folders in it are known now.
		if len(n.tracks) > 0 {
			t.shelf[at] = n.TrackFolder
		}
	}
	for _, n := range tops {
		fill(n)
	}
	return t
}

// compareInFolder orders the files of a folder by their discs, a file
// that names none on the first, then by their numbers, those that name
// none after those that do, then by their names, with their numbers by
// value: "9" before "10". The tracks of a cue sheet follow one another
// (sheetOrder).
func compareInFolder(a, b Entry) int {
	number := func(n int) int {
		if n > 0 {
			return n
		}
		return math.MaxInt
	}
	return cmp.Or(cmp.Compare(max(a.Disc, 1), max(b.Disc, 1)), sheetOrder(a, b, number), cmp.Compare(number(a.Track), number(b.Track)),
		media.CompareText(filepath.Base(a.Path), filepath.Base(b.Path)), strings.Compare(a.Path, b.Path))
}
