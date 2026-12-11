package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// Writing ReplayGain tags (#923): a folder's menu writes MixMusic's
// measures into the files of the folder whose tags tell no loudness, as
// ReplayGain's tags, an Opus file's as R128's, so that other players and
// devices level them too. A file whose tags tell its loudness keeps them.
// Those not measured yet are measured first, at once; an album whose
// files were all measured gets its album's gain too.

// LoudnessTagsWanted counts the files of the folder of id, and of the
// folders in it, whose tags tell no loudness, which WriteLoudnessTags
// writes the tags of loudness into.
func (l *LocalFiles) LoudnessTagsWanted(id string) int { return len(l.loudnessPaths(id)) }

// loudnessPaths are the files of the folder of id, and of the folders in
// it, whose tags tell no loudness.
func (l *LocalFiles) loudnessPaths(id string) []string {
	x := l.a.localFiles
	page, ok := x.Folder(id)
	if !ok {
		return nil
	}
	var ids []string
	for _, t := range page.All {
		ids = append(ids, t.ID)
	}
	var paths []string
	for _, tid := range l.a.copyIDs(ids) {
		p, ok := localfiles.PathOf(tid)
		if !ok || !inFolder(p, page.Path) || slices.Contains(paths, p) {
			continue
		}
		if e, ok := x.Entry(p); ok && e.Skipped == "" && e.Gain == nil {
			paths = append(paths, p)
		}
	}
	return paths
}

// inFolder reports whether path is in the folder dir, or below it.
func inFolder(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// WriteLoudnessTags writes the tags of loudness of the files of the folder
// of id, and of the folders in it, whose tags tell none: MixMusic's
// measures of them, which it takes first of those it didn't measure yet,
// telling progress how many it wrote so far. The library reads them
// again. It returns how many files it changed, and why the first that
// failed did, by its name; the others are written all the same.
func (l *LocalFiles) WriteLoudnessTags(id string, progress func(done int)) (int, error) {
	x := l.a.localFiles
	paths := l.loudnessPaths(id)
	for _, p := range paths {
		if !x.HasMeasure(p) {
			l.a.measureOne(context.Background(), p, false)
		}
	}
	x.FlushMeasures()
	gains := map[string]*tagwrite.Gain{}
	var todo []string
	for _, p := range paths {
		ld, ok := x.Loudness(p)
		if !ok || ld.From != localfiles.FromMeasure {
			continue // silent, or of tags since
		}
		gains[p] = &tagwrite.Gain{Track: ld.Track, TrackPeak: ld.Peak, Album: ld.Album, AlbumPeak: ld.AlbumPeak, HasAlbum: ld.HasAlbum}
		todo = append(todo, p)
	}
	return l.write(todo, func(p string) (tagwrite.Tags, tagwrite.Fields) {
		return tagwrite.Tags{Loudness: gains[p]}, tagwrite.Loudness
	}, progress)
}
