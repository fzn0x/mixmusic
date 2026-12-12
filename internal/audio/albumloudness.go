package audio

// The loudness of a track's album, and a track's measured as it plays
// (#923). Even loudness brings each track to its level from its own
// loudness; a song of an album played in order, as the Cue's Album tells,
// plays at its album's, when its source tells that: the album comes to
// the level as a whole, and a quiet song stays quiet within it. A file on
// this computer whose loudness isn't known as it opens plays at its own
// level, and glides to its trim once SetMeasure tells it.

import "math"

// AlbumMeasured is a Measured source that knows how loud its album is too:
// the integrated loudness of its album played whole, in LKFS.
type AlbumMeasured interface {
	Measured
	AlbumLoudness() (lkfs float64, ok bool)
}

// loudness returns the loudness, in LKFS, the deck's track is brought to
// its level from: its album's, while it plays within its album and its
// album's is known, else its own; NaN when it's unknown.
func (d *deck) loudness() float64 {
	if d.album.Load() {
		if lkfs := math.Float64frombits(d.albumLKFS.Load()); !math.IsNaN(lkfs) {
			return lkfs
		}
	}
	return math.Float64frombits(d.lkfs.Load())
}

// measured takes in how loud the deck's source tells its track, and its
// album, are, as it opens: before any frame, so that the audio thread sees
// it with the first frames the ring gives it.
func (d *deck) measured(src Source) {
	m, ok := src.(Measured)
	if !ok {
		return
	}
	if lkfs, ok := m.Loudness(); ok {
		d.lkfs.Store(math.Float64bits(lkfs))
	}
	if a, ok := m.(AlbumMeasured); ok {
		if lkfs, ok := a.AlbumLoudness(); ok {
			d.albumLKFS.Store(math.Float64bits(lkfs))
		}
	}
}

// SetMeasure tells the engine how loud the track of url is, in LKFS, once
// measured after a deck opened it: lkfs of the track, album of its album,
// NaN for one not known. A deck that plays it glides to its new trim over
// a few seconds, as a song that follows another of its album does
// (albumGlide).
func (e *Engine) SetMeasure(url string, lkfs, album float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, d := range e.decks {
		if d == nil || d.url != url {
			continue
		}
		d.lkfs.Store(math.Float64bits(lkfs))
		d.albumLKFS.Store(math.Float64bits(album))
		d.late.Store(true)
	}
}
