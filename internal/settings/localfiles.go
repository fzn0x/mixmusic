package settings

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// LocalFiles is the music kept on this computer that the library holds,
// of Settings › Playback › Music on this computer.
type LocalFiles struct {
	// MusicFolders are the folders whose music files the library holds,
	// absolute paths, each once.
	MusicFolders []string `json:"musicFolders"`
	// LeftOutFolders are folders in the music folders that the library
	// leaves out, as one of samples (#645): absolute paths, each once,
	// none in another.
	LeftOutFolders []string `json:"leftOutFolders"`
	// SkipShorter leaves out of the library the tracks shorter than this
	// many seconds, one of SkipShorterChoices: 0 leaves none out.
	SkipShorter int `json:"skipShorter"`
	// HiddenFiles are files of the music folders the library leaves out
	// one by one, with Hide from library: absolute paths, each once.
	HiddenFiles []string `json:"hiddenFiles"`
	// OwnFiles plays a file of this computer in place of the stream of a
	// YouTube Music or Spotify track that fails, or that waits for the
	// network, when exactly one file is that song (#680): Use my own files
	// when a stream fails. It is on at first, as the match is strict.
	OwnFiles bool `json:"ownFiles"`
}

// SkipShorterChoices are the lengths, in seconds, that SkipShorter takes:
// Off, then 15 seconds to 3 minutes, every 15.
var SkipShorterChoices = []int{0, 15, 30, 45, 60, 75, 90, 105, 120, 135, 150, 165, 180}

// These bound the folders and the files left out, well past what a hand
// picks.
const (
	maxLeftOutFolders = 500
	maxHiddenFiles    = 5000
)

// defaultLocalFiles is the music of a new install: none.
func defaultLocalFiles() LocalFiles {
	var l LocalFiles
	l.MusicFolders = []string{}
	l.LeftOutFolders = []string{}
	l.HiddenFiles = []string{}
	l.OwnFiles = true
	return l
}

// clean is l with each folder cleaned and once, but relative ones, which
// would follow the working directory; each folder left out once, none in
// another, and the files hidden once; and the length skipped one of the
// choices, the one below it of another.
func (l LocalFiles) clean() LocalFiles {
	l.MusicFolders = cleanPaths(l.MusicFolders, -1)
	left := []string{}
	for _, f := range cleanPaths(l.LeftOutFolders, -1) {
		// One in another left out is left out already.
		if !slices.ContainsFunc(l.LeftOutFolders, func(g string) bool { return Inside(f, CleanPath(g)) }) && len(left) < maxLeftOutFolders {
			left = append(left, f)
		}
	}
	l.LeftOutFolders = left
	l.HiddenFiles = cleanPaths(l.HiddenFiles, maxHiddenFiles)
	l.SkipShorter = min(max(l.SkipShorter, 0), SkipShorterChoices[len(SkipShorterChoices)-1])
	l.SkipShorter -= l.SkipShorter % 15
	return l
}

// cleanPaths is paths cleaned, each once, without those that aren't
// absolute, at most limit of them, or all when limit is negative.
func cleanPaths(paths []string, limit int) []string {
	out := []string{}
	for _, p := range paths {
		p = CleanPath(p)
		if p == "" || !filepath.IsAbs(p) || len(out) == limit {
			continue
		}
		p = filepath.Clean(p)
		if !slices.ContainsFunc(out, func(q string) bool { return SamePath(p, q) }) {
			out = append(out, p)
		}
	}
	return out
}

// Inside reports whether path is in the folder dir, or below it, as their
// names tell, regardless of case where SamePath compares so.
func Inside(path, dir string) bool {
	if dir == "" || !filepath.IsAbs(dir) {
		return false
	}
	path, dir = filepath.Clean(path), filepath.Clean(dir)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		path, dir = strings.ToLower(path), strings.ToLower(dir)
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// SamePath reports whether two paths name the same file, as their names
// tell: regardless of case on Windows and macOS, whose disks mostly don't
// tell case apart.
func SamePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
