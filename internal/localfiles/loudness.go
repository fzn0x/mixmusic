package localfiles

// How loud each file is (#923), for Even loudness to bring it to its
// level as it does YouTube Music's tracks: as its ReplayGain or R128 tags
// tell, which a scan reads into its entry, else as MixMusic measured it.
// The measures are kept in local-loudness.json, beside the index, each
// with the size and the time of change its file had then, so that only a
// file that changed is measured again. Like the index, they are made of
// the files themselves, which a backup doesn't carry: on another
// computer, the files are measured again. An album's loudness is its
// files' tags', or, where all of its files were measured, the loudness
// of their blocks together, as if the album played whole.

import (
	"cmp"
	"log"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/loudness"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tags"
)

// Where a file's loudness comes from.
const (
	// FromReplayGain is its ReplayGain tags, and FromR128 its R128 tags,
	// as an Opus file holds them.
	FromReplayGain = "replaygain"
	FromR128       = "r128"
	// FromMeasure is MixMusic's own measure of its audio.
	FromMeasure = "measure"
)

// Gain is how loud a file's tags tell its audio is, in LUFS, of its track
// and of its album, with their peaks, where 1 is full scale.
type Gain struct {
	// Kind is the tags it comes from: FromReplayGain or FromR128.
	Kind string `json:"kind"`
	// Track and Album are nil when the tags don't tell them.
	Track     *float64 `json:"track,omitempty"`
	TrackPeak float64  `json:"trackPeak,omitempty"`
	Album     *float64 `json:"album,omitempty"`
	AlbumPeak float64  `json:"albumPeak,omitempty"`
}

// gainOf is the gain of a file's tags, nil for none.
func gainOf(g *tags.Gain) *Gain {
	if g == nil {
		return nil
	}
	out := &Gain{Kind: FromReplayGain}
	if g.Kind == tags.R128 {
		out.Kind = FromR128
	}
	if g.HasTrack {
		v := g.Track
		out.Track, out.TrackPeak = &v, g.TrackPeak
	}
	if g.HasAlbum {
		v := g.Album
		out.Album, out.AlbumPeak = &v, g.AlbumPeak
	}
	return out
}

// Measure is what MixMusic measured of a file's audio (internal/loudness).
type Measure struct {
	// LUFS is its integrated loudness, and Peak its true peak, where 1 is
	// full scale.
	LUFS float64 `json:"lufs,omitempty"`
	Peak float64 `json:"peak,omitempty"`
	// Silent is set for audio that has no loudness: silent, or shorter
	// than a block of 400 ms.
	Silent bool `json:"silent,omitempty"`
	// Blocks is the histogram of the loudness of its blocks, encoded, of
	// which its album's is measured.
	Blocks string `json:"blocks,omitempty"`
}

// Loudness is how loud a file is, as the index knows it.
type Loudness struct {
	// From is where its loudness comes from: FromReplayGain, FromR128 or
	// FromMeasure.
	From string
	// Track is its integrated loudness, in LUFS, and Peak its peak, where
	// 1 is full scale: 0 when its tags tell none.
	Track, Peak float64
	// Album is its album's loudness, played whole, and AlbumPeak its
	// album's peak, when HasAlbum.
	Album, AlbumPeak float64
	HasAlbum         bool
}

// savedLoudness is what local-loudness.json holds.
type savedLoudness struct {
	Version int            `json:"version"`
	Files   []savedMeasure `json:"files"`
}

// loudnessVersion is the version of local-loudness.json.
const loudnessVersion = 1

// savedMeasure is the measure of a file, while it has the size and the
// time of change it had then.
type savedMeasure struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Measure
}

// saveMeasuresEvery is how often the measures taken are saved, at most,
// while they come: Flush saves them at the end.
const saveMeasuresEvery = 30 * time.Second

// measures are the measures of the files, by their paths: kept in file,
// saved last at saved, and dirty when some aren't saved yet.
type measures struct {
	mu     sync.Mutex
	file   *store.File[savedLoudness]
	byPath map[string]savedMeasure
	saved  time.Time
	dirty  bool
}

// openMeasures opens the measures kept beside the index at path.
func (x *Index) openMeasures(path string) error {
	f, err := store.Open(filepath.Join(filepath.Dir(path), "local-loudness.json"), savedLoudness{Version: loudnessVersion})
	if err != nil {
		return err
	}
	x.measures.file = f
	x.measures.byPath = map[string]savedMeasure{}
	if s := f.Get(); s.Version == loudnessVersion {
		for _, m := range s.Files {
			if m.Path = store.DecodePath(m.Path); filepath.IsAbs(m.Path) {
				x.measures.byPath[m.Path] = m
			}
		}
	}
	return nil
}

// measureOf returns the measure of the file of e, while it's the file it
// was of.
func (x *Index) measureOf(e Entry) (Measure, bool) {
	x.measures.mu.Lock()
	defer x.measures.mu.Unlock()
	m, ok := x.measures.byPath[e.Path]
	if !ok || m.Size != e.Size || m.Modified != e.Modified {
		return Measure{}, false
	}
	return m.Measure, true
}

// HasMeasure reports whether MixMusic measured the file at path as it is
// now in the index, silent or not.
func (x *Index) HasMeasure(path string) bool {
	e, ok := x.Entry(path)
	if !ok {
		return false
	}
	_, ok = x.measureOf(e)
	return ok
}

// Loudness returns how loud the file at path is, when the index knows: as
// its tags tell, else as MixMusic measured it, with its album's loudness
// when known. A file measured silent has none.
func (x *Index) Loudness(path string) (Loudness, bool) {
	path = filepath.Clean(path)
	x.mu.Lock()
	e, ok := x.entries[path]
	var mates []Entry
	if ok && e.Album != "" && (e.Gain == nil || e.Gain.Album == nil) {
		for _, p := range x.albumFilesLocked()[e.albumKey()] {
			mates = append(mates, x.entries[p])
		}
	}
	x.mu.Unlock()
	if !ok || e.Skipped != "" {
		return Loudness{}, false
	}
	var l Loudness
	switch g := e.Gain; {
	case g != nil && g.Track != nil:
		l = Loudness{From: g.Kind, Track: *g.Track, Peak: g.TrackPeak}
	case g != nil && g.Album != nil:
		// A file whose tags tell only its album's loudness is as loud as
		// its album.
		l = Loudness{From: g.Kind, Track: *g.Album, Peak: g.AlbumPeak}
	default:
		m, ok := x.measureOf(e)
		if !ok || m.Silent {
			return Loudness{}, false
		}
		l = Loudness{From: FromMeasure, Track: m.LUFS, Peak: m.Peak}
	}
	l.Album, l.AlbumPeak, l.HasAlbum = x.albumLoudness(e, mates)
	return l, true
}

// albumFiles are the paths of the files of each album, by its key, as of
// a version of the entries.
type albumFiles struct {
	version uint64
	byKey   map[string][]string
}

// albumFilesLocked returns the paths of the files of each album the
// entries hold, by its key, worked out again once they changed: the
// caller holds mu.
func (x *Index) albumFilesLocked() map[string][]string {
	if x.albumFiles.byKey != nil && x.albumFiles.version == x.version {
		return x.albumFiles.byKey
	}
	byKey := map[string][]string{}
	for p, e := range x.entries {
		if e.Skipped == "" && e.Album != "" {
			k := e.albumKey()
			byKey[k] = append(byKey[k], p)
		}
	}
	x.albumFiles = albumFiles{version: x.version, byKey: byKey}
	return byKey
}

// albumLoudness returns the loudness of the album of e, whose files are
// mates, e's own among them, and its peak: as e's tags tell, else, when
// MixMusic measured every one of them, as their blocks together measure.
func (x *Index) albumLoudness(e Entry, mates []Entry) (lufs, peak float64, ok bool) {
	if e.Gain != nil && e.Gain.Album != nil {
		return *e.Gain.Album, e.Gain.AlbumPeak, true
	}
	if len(mates) == 0 {
		return 0, 0, false
	}
	var hs []loudness.Histogram
	for _, o := range mates {
		if o.Gain != nil {
			return 0, 0, false
		}
		m, ok := x.measureOf(o)
		if !ok {
			return 0, 0, false
		}
		if m.Silent {
			continue
		}
		h, err := loudness.DecodeHistogram(m.Blocks)
		if err != nil {
			return 0, 0, false
		}
		hs = append(hs, h)
		peak = max(peak, m.Peak)
	}
	lufs, ok = loudness.Album(hs...)
	return lufs, peak, ok
}

// Unmeasured returns the paths of the files of the index whose loudness
// it doesn't know: whose tags tell none, and which MixMusic didn't
// measure as they are. They come an album at a time, in its order, so
// that its loudness is known as soon as can be.
func (x *Index) Unmeasured() []string {
	x.mu.Lock()
	var todo []Entry
	for _, e := range x.entries {
		// A file of a network share isn't fetched whole to be measured:
		// its tags tell its loudness, or nothing does.
		if e.Skipped == "" && e.Gain == nil && !IsShare(e.Path) {
			todo = append(todo, e)
		}
	}
	x.mu.Unlock()
	todo = slices.DeleteFunc(todo, func(e Entry) bool {
		_, ok := x.measureOf(e)
		return ok
	})
	keys := make(map[string]string, len(todo))
	for _, e := range todo {
		keys[e.Path] = e.albumKey()
	}
	slices.SortFunc(todo, func(a, b Entry) int {
		return cmp.Or(strings.Compare(keys[a.Path], keys[b.Path]), cmp.Compare(a.Disc, b.Disc), cmp.Compare(a.Track, b.Track),
			strings.Compare(a.Path, b.Path))
	})
	paths := make([]string, len(todo))
	for i, e := range todo {
		paths[i] = e.Path
	}
	return paths
}

// KeepMeasure keeps the measure of the file at path, which had size and
// time of change modified as it was measured, while it's the file the
// index holds there. The measures are saved now and then, and by Flush.
// It reports whether it kept it.
func (x *Index) KeepMeasure(path string, size, modified int64, m Measure) bool {
	path = filepath.Clean(path)
	e, ok := x.Entry(path)
	if !ok || e.Size != size || e.Modified != modified || e.Skipped != "" {
		return false
	}
	m.LUFS = math.Round(m.LUFS*1000) / 1000
	m.Peak = math.Round(m.Peak*1e6) / 1e6
	s := &x.measures
	s.mu.Lock()
	s.byPath[path] = savedMeasure{Path: path, Size: size, Modified: modified, Measure: m}
	s.dirty = true
	due := time.Since(s.saved) >= saveMeasuresEvery
	s.mu.Unlock()
	if due {
		x.FlushMeasures()
	}
	return true
}

// FlushMeasures saves the measures taken since they were saved last, of
// the files the index holds as they were measured: those of files gone,
// or changed since, go.
func (x *Index) FlushMeasures() {
	s := &x.measures
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return
	}
	x.mu.Lock()
	for p, m := range s.byPath {
		if e, ok := x.entries[p]; !ok || e.Size != m.Size || e.Modified != m.Modified {
			delete(s.byPath, p)
		}
	}
	x.mu.Unlock()
	out := savedLoudness{Version: loudnessVersion, Files: make([]savedMeasure, 0, len(s.byPath))}
	for _, m := range s.byPath {
		m.Path = store.EncodePath(m.Path)
		out.Files = append(out.Files, m)
	}
	slices.SortFunc(out.Files, func(a, b savedMeasure) int { return strings.Compare(a.Path, b.Path) })
	s.saved, s.dirty = time.Now(), false
	if err := s.file.Set(out); err != nil {
		log.Printf("mixmusic: keeping the loudness of the music on this computer: %v", err)
	}
}
