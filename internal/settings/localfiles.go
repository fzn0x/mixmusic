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
	// NetworkShares are the folders of music on a server the library
	// holds, read over the network (#925), each of an ID of its own.
	NetworkShares []NetworkShare `json:"networkShares"`
	// LeftOutFolders are folders in the music folders that the library
	// leaves out, as one of samples (#645), or, on a phone, folders of its
	// storage, as Recordings (#1585): absolute paths, each once, none in
	// another.
	LeftOutFolders []string `json:"leftOutFolders"`
	// NetworkRescan is how often, in minutes, the music folders on a
	// network drive, which can't be watched for changes, are scanned
	// again, one of NetworkRescanChoices (#925): 0 never.
	NetworkRescan int `json:"networkRescan"`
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

// NetworkRescanChoices are the minutes NetworkRescan takes: Off, then
// every 5, 15 or 60 minutes.
var NetworkRescanChoices = []int{0, 5, 15, 60}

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
	l.NetworkShares = []NetworkShare{}
	l.LeftOutFolders = []string{}
	l.HiddenFiles = []string{}
	l.NetworkRescan = 15
	l.OwnFiles = true
	return l
}

// clean is l with each folder cleaned and once, but relative ones, which
// would follow the working directory; each network share once, of an
// address and a kind it can read; each folder left out once, none in
// another, and the files hidden once; the length skipped one of the
// choices, the one below it of another, and so the minutes between the
// scans of the folders on a network drive.
func (l LocalFiles) clean() LocalFiles {
	l.MusicFolders = cleanPaths(l.MusicFolders, -1)
	l.NetworkShares = cleanShares(l.NetworkShares)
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
	l.NetworkRescan = choiceBelow(NetworkRescanChoices, l.NetworkRescan)
	return l
}

// choiceBelow is v when it's one of choices, which go up, else the one
// below it: the first below them all.
func choiceBelow(choices []int, v int) int {
	out := choices[0]
	for _, c := range choices {
		if c <= v {
			out = c
		}
	}
	return out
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
