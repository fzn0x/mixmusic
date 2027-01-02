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
	var in []string
	for _, tid := range l.a.copyIDs(ids) {
		if p, ok := localfiles.HolderOf(tid); ok && inFolder(p, page.Path) {
			in = append(in, p)
		}
	}
	return l.untagged(in)
}

// albumLoudnessPaths are the files of the album of id, an album of the
// music on this computer, whose tags tell no loudness.
func (l *LocalFiles) albumLoudnessPaths(id string) []string {
	a, ok := l.a.localFiles.Album(id)
	if !ok {
		return nil
	}
	var in []string
	for _, t := range a.Tracks {
		if p, ok := localfiles.HolderOf(t.ID); ok {
			in = append(in, p)
		}
	}
	return l.untagged(in)
}

// untagged are the files of in, each once, that the index has and whose
// tags tell no loudness.
func (l *LocalFiles) untagged(in []string) []string {
	var paths []string
	for _, p := range in {
		if slices.Contains(paths, p) {
			continue
		}
		if e, ok := l.a.localFiles.Entry(p); ok && e.Skipped == "" && e.Gain == nil {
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
	return l.writeLoudness(l.loudnessPaths(id), progress)
}

// LoudnessTagsWantedOfAlbum counts the files of the album of id, an album
// of the music on this computer, whose tags tell no loudness, which
// WriteAlbumLoudnessTags writes the tags of loudness into.
func (l *LocalFiles) LoudnessTagsWantedOfAlbum(id string) int {
	return len(l.albumLoudnessPaths(id))
}

// WriteAlbumLoudnessTags writes the tags of loudness of the files of the
// album of id whose tags tell none, as WriteLoudnessTags does for a
// folder's: the album's gain is the album's measure.
func (l *LocalFiles) WriteAlbumLoudnessTags(id string, progress func(done int)) (int, error) {
	return l.writeLoudness(l.albumLoudnessPaths(id), progress)
}

// writeLoudness writes the tags of loudness into paths.
func (l *LocalFiles) writeLoudness(paths []string, progress func(done int)) (int, error) {
	x := l.a.localFiles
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
