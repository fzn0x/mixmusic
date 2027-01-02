package localfiles

// Own files (#680): the file of this computer the user chose to play for a
// track of YouTube Music or Spotify, in place of its stream. The choices
// are kept in local-copies.json beside the songs with copies, by the
// track's ID, with the file's path, size and time of change, which are
// checked before the file plays: a file that changed or is gone gives way
// to the stream. The track keeps its service ID, so what was liked, played
// and scrobbled of it stays with the service's track.

import (
	"cmp"
	"errors"
	"os"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// savedOwn is the file chosen for a track, by the track's ID, as it was
// when it was chosen.
type savedOwn struct {
	Track    string `json:"track"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

// OwnStatus tells whether the file chosen for a track can play.
type OwnStatus int

const (
	// OwnNone is for a track with no file chosen.
	OwnNone OwnStatus = iota
	// OwnReady is for a file that is there as it was chosen.
	OwnReady
	// OwnChanged is for a file whose size or time of change is not what
	// they were: it was written since, and may be another recording.
	OwnChanged
	// OwnGone is for a file that is not there, as when it moved or its
	// drive is unplugged.
	OwnGone
)

// OwnFile is the file chosen for a track, and whether it can play.
type OwnFile struct {
	Path   string
	Status OwnStatus
}

var (
	errOwnTrack = errors.New("only a track of a service can play a file of its own")
	// ErrNotOwnFile is the error of a file that isn't one of the music the
	// app knows: the windows word it in their language (#1401).
	ErrNotOwnFile = errors.New("it isn't a file of the music on this computer")
)

// ownable reports whether a track of id can have a file chosen for it: a
// track of a service, not one of this computer's files.
func ownable(id string) bool {
	source, _, err := media.ParseID(id)
	return err == nil && source != media.SourceFile
}

// Own returns the file chosen for the track of id, and whether it can
// play: its file's size and time of change are looked at now.
func (x *Index) Own(id string) OwnFile {
	x.mu.Lock()
	var o savedOwn
	found := false
	for _, s := range x.copies.state.saved.Own {
		if s.Track == id {
			o, found = s, true
			break
		}
	}
	x.mu.Unlock()
	if !found {
		return OwnFile{}
	}
	info, err := os.Stat(o.Path)
	switch {
	case err != nil || info.IsDir():
		return OwnFile{Path: o.Path, Status: OwnGone}
	case info.Size() != o.Size || info.ModTime().UnixNano() != o.Modified:
		return OwnFile{Path: o.Path, Status: OwnChanged}
	}
	return OwnFile{Path: o.Path, Status: OwnReady}
}

// SetOwn chooses the file of the track of fileID, a file of the index, or
// a song with copies, whose best copy that is there plays, for the track
// of id, of a service: it plays it wherever it shows, in place of its
// stream, from then on.
func (x *Index) SetOwn(id, fileID string) error {
	if !ownable(id) {
		return errOwnTrack
	}
	path, ok := x.FileOf(fileID)
	if !ok {
		return ErrNotOwnFile
	}
	x.mu.Lock()
	e, indexed := x.entries[path]
	x.mu.Unlock()
	info, err := os.Stat(path)
	if !indexed || e.Skipped != "" || len(e.Sheet) > 0 || err != nil || info.IsDir() {
		return ErrNotOwnFile
	}
	return x.keepOwn(func(own []savedOwn) []savedOwn {
		own = slices.DeleteFunc(own, func(s savedOwn) bool { return s.Track == id })
		return append(own, savedOwn{Track: id, Path: path, Size: info.Size(), Modified: info.ModTime().UnixNano()})
	})
}

// ClearOwn takes the file chosen for the track of id back: the track plays
// its stream again.
func (x *Index) ClearOwn(id string) error {
	return x.keepOwn(func(own []savedOwn) []savedOwn {
		return slices.DeleteFunc(own, func(s savedOwn) bool { return s.Track == id })
	})
}

// keepOwn changes the files chosen with change, and keeps them in the data
// folder.
func (x *Index) keepOwn(change func([]savedOwn) []savedOwn) error {
	c := &x.copies
	c.mu.Lock()
	defer c.mu.Unlock()
	x.mu.Lock()
	next := cloneLinks(c.state.saved)
	x.mu.Unlock()
	next.Own = change(next.Own)
	slices.SortFunc(next.Own, func(a, b savedOwn) int { return cmp.Compare(a.Track, b.Track) })
	if len(next.Own) == 0 {
		next.Own = nil
	}
	if err := c.file.Set(encodePaths(next)); err != nil {
		return err
	}
	x.mu.Lock()
	c.state.saved = next
	x.mu.Unlock()
	return nil
}
