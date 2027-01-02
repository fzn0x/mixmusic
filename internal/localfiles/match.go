package localfiles

// The file of this computer that is a track of a service (#680): its
// songs' tags, as remote handover and copies of one song read them. It
// tells which file to offer the user for a track, and which one plays by
// itself when the track's stream fails.

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// ownWarnMs and ownWarnPercent are how far a chosen file's length may
	// differ from the track's before it is shown with a warning: 2 s or
	// 1% of the track's, whichever is larger.
	ownWarnMs      = 2000
	ownWarnPercent = 1
	// matchMinMs, matchMaxMs and matchPercent are how far a file's length
	// may differ from a track's to be its match: 0.5% of the track's,
	// but at least 0.5 s and at most 2 s.
	matchMinMs   = 500
	matchMaxMs   = 2000
	matchPercent = 0.5
)

// LengthDiffers reports whether the length of a file, in milliseconds,
// differs from a track's by more than 2 s or 1%, whichever is larger. A
// length either doesn't know can't be told to differ.
func LengthDiffers(trackMs, fileMs int) bool {
	if trackMs <= 0 || fileMs <= 0 {
		return false
	}
	limit := max(ownWarnMs, trackMs*ownWarnPercent/100)
	return abs(trackMs-fileMs) > limit
}

// matchWithin is how far, in milliseconds, a file's length may be from
// the length of a track of trackMs to match it.
func matchWithin(trackMs int) int {
	return min(max(int(float64(trackMs)*matchPercent/100), matchMinMs), matchMaxMs)
}

// Match returns the one file of the index that is the song of t, a track
// of a service: of the same title and artists, a length within 0.5% (at
// least 0.5 s, at most 2 s), and the same album when both name one. It is
// false when no file matches, or when more than one does: copies of one
// song count as one, of those that match, its best that is there.
func (x *Index) Match(t media.Track) (string, bool) {
	if t.DurationMs <= 0 || t.Source == media.SourceFile {
		return "", false
	}
	var artists []string
	for _, a := range t.Artists {
		artists = append(artists, a.Name)
	}
	key := titleKey(t.Title, artists)
	if key == "" {
		return "", false
	}
	album := ""
	if t.Album != nil {
		album = squash(fold(t.Album.Name))
	}
	within := matchWithin(t.DurationMs)
	x.mu.Lock()
	matched := map[string][]string{} // the matching files, by their song's ID, or their own
	for p, e := range x.entries {
		// A file of a network share plays only from the share, not in
		// place of a stream, which fails as the network does; and one of a
		// cue sheet is a whole album.
		if e.Skipped != "" || IsShare(p) || len(e.Sheet) > 0 || e.DurationMs <= 0 || abs(e.DurationMs-t.DurationMs) > within || matchKey(e) != key {
			continue
		}
		if have := squash(fold(e.Album)); album != "" && have != "" && have != album {
			continue
		}
		id := TrackID(p)
		if s := x.copies.state.ofPath[p]; s != nil {
			id = s.id
		}
		matched[id] = append(matched[id], p)
	}
	if len(matched) != 1 {
		x.mu.Unlock()
		return "", false
	}
	var files []string // the matching files, best first
	for id, paths := range matched {
		files = paths
		if s := x.copies.state.songs[id]; s != nil {
			files = slices.DeleteFunc(slices.Clone(s.copies), func(p string) bool { return !slices.Contains(paths, p) })
		}
	}
	x.mu.Unlock()
	for _, p := range files {
		if !x.Missing(TrackID(p)) {
			return p, true
		}
	}
	return "", false
}
