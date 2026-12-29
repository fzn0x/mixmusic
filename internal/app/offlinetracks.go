package app

// The tracks of the offline cache (#550): the cache keeps the audio of the
// tracks played, by video ID, or a key of a music server's track
// (stream.TrackKey), and the app records beside it what Library ›
// Downloads' In the offline cache lists of each, its title, artists,
// album, cover and length, as the track it played as, and its lyrics once
// they loaded, in a file of its own by that name in the cache folder's
// "offline-tracks". A track is recorded as it is readied to play, or to
// be fetched ahead: a track cached before gets its record as it plays
// again. A record whose audio the cache no longer holds goes as the list
// is read, once recordGrace passed, as the audio of a track that plays
// comes after its record.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/lyrics"
)

// recordGrace is how long a record waits for its audio to be cached
// before it goes.
const recordGrace = time.Hour

// offlineState is what the app keeps of what plays without the network:
// the records of the cache's tracks, the lookups of lyrics kept, and the
// tracks fetched ahead into the cache (fetchahead.go).
type offlineState struct {
	records offlineRecords
	keeper  lyricsKeeper
	ahead   aheadFetches
	// noting counts the records noteCached writes beside the player,
	// which Close waits for.
	noting sync.WaitGroup
}

// cachedRecord is what the app records of a track of the cache.
type cachedRecord struct {
	// Track is the track as it played, or was fetched ahead: a Spotify
	// track as Spotify's.
	Track media.Track `json:"track"`
	// Lyrics are its lyrics, once they loaded, and NoLyrics is set once
	// the sources were asked and had none.
	Lyrics   *lyrics.Lyrics `json:"lyrics,omitempty"`
	NoLyrics bool           `json:"noLyrics,omitempty"`
	// ToTime is as keptFile's.
	ToTime bool `json:"toTime,omitempty"`
	// Recorded is when it was written.
	Recorded time.Time `json:"recorded"`
}

// offlineRecords are the records of the cache's tracks, of the files that
// keep them, which reading the list reads once each.
type offlineRecords struct {
	mu sync.Mutex
	// read are the records read, by video ID, with the time their file
	// was written.
	read map[string]readRecord
}

type readRecord struct {
	at time.Time
	r  cachedRecord
}

// recordsDir is the folder of the records, "" for none, as in tests.
func (a *App) recordsDir() string {
	if a.opts.CacheDir == "" {
		return ""
	}
	return filepath.Join(a.opts.CacheDir, "offline-tracks")
}

// record returns the record of a video, if there is one.
func (a *App) record(video string) (cachedRecord, bool) {
	dir := a.recordsDir()
	if dir == "" {
		return cachedRecord{}, false
	}
	path := filepath.Join(dir, video+".json")
	info, err := os.Stat(path)
	if err != nil {
		return cachedRecord{}, false
	}
	o := &a.keptOffline.records
	o.mu.Lock()
	if got, ok := o.read[video]; ok && got.at.Equal(info.ModTime()) {
		o.mu.Unlock()
		return got.r, true
	}
	o.mu.Unlock()
	data, err := os.ReadFile(path)
	var r cachedRecord
	if err != nil || json.Unmarshal(data, &r) != nil || r.Track.ID == "" {
		return cachedRecord{}, false
	}
	o.mu.Lock()
	if o.read == nil {
		o.read = map[string]readRecord{}
	}
	o.read[video] = readRecord{info.ModTime(), r}
	o.mu.Unlock()
	return r, true
}

// writeRecord writes the record of a video.
func (a *App) writeRecord(video string, r cachedRecord) {
	dir := a.recordsDir()
	if dir == "" {
		return
	}
	r.Recorded = time.Now()
	data, err := json.Marshal(r)
	if err != nil {
		return
	}
	store.WriteFile(filepath.Join(dir, video+".json"), data)
}

// recordCached records t, which plays from the audio of video, for the
// list of the cache's tracks, unless its record holds it already: its
// lyrics stay.
func (a *App) recordCached(video string, t media.Track) {
	if a.recordsDir() == "" || a.settings == nil || a.settings.Get().CacheSizeMB == 0 {
		return
	}
	r, ok := a.record(video)
	if ok && r.Track.ID == t.ID && sameLook(r.Track, t) {
		return
	}
	if !ok || r.Track.ID != t.ID {
		r = cachedRecord{}
	}
	r.Track = t
	a.writeRecord(video, r)
}

// sameLook reports whether a and b, one track, look the same in a list:
// their title, artists, album, cover and length.
func sameLook(a, b media.Track) bool {
	return a.Title == b.Title && slices.Equal(a.Artists, b.Artists) && a.DurationMs == b.DurationMs &&
		(a.Album == nil) == (b.Album == nil) && (a.Album == nil || *a.Album == *b.Album) && slices.Equal(a.Artwork, b.Artwork)
}

// noteCached records a track readied to play from the audio of src, as
// Prepare found it, for the list of the cache's tracks, beside the
// player: a stream of YouTube that isn't live, of a track that isn't an
// episode, or a track of the user's music server, or of a plugin's source
// that plays its audio, by the name the cache keeps its audio by.
func (a *App) noteCached(t media.Track, src PlaybackSource, err error) {
	if err != nil || src.Mode != PlaybackStream || src.Live || src.File || src.NoCache || t.IsEpisode() || t.Source == media.SourceFile {
		return
	}
	if t.Source == media.SourceServer {
		if key := a.cachedKey(t); key != "" {
			a.recordBeside(key, t)
		}
		return
	}
	if source, native, perr := media.ParseID(src.Track.ID); perr == nil && source.FromPlugin() {
		if !a.pluginNoCache(source, native) {
			a.recordBeside(pluginCacheKey(source, native), t)
		}
		return
	}
	source, video, perr := media.ParseID(src.Track.ID)
	if perr != nil || source != media.SourceYouTube {
		return
	}
	a.recordBeside(video, t)
}

// recordBeside records t by the name the cache keeps its audio by, beside
// the caller, for Close to wait for.
func (a *App) recordBeside(name string, t media.Track) {
	a.keptOffline.noting.Go(func() { a.recordCached(name, t) })
}

// cachedKey is the name the offline cache keeps the audio of t, a track of
// the user's music server, by: of the copy that plays it, or else at the quality
// the settings stream it at. It is "" while signed out.
func (a *App) cachedKey(t media.Track) string {
	c := a.serverConnection()
	_, native, err := media.ParseID(t.ID)
	if c == nil || err != nil {
		return ""
	}
	q := a.serverQuality()
	if _, key, ok := a.serverCached(c, native, q, a.serverAnyCopy(c)); ok {
		return key
	}
	return serverCacheKey(c, native, q)
}

// cachedTrack is a track of the cache, and when it last played.
type cachedTrack struct {
	track  media.Track
	played time.Time
}

// cachedTracks returns the tracks the offline cache holds, apart from
// those the downloads hold, the last played first, as their records tell
// them: a track cached before MixMusic kept records shows once it played
// again, and one kept in several qualities, as a music server's, shows once. The
// records of audio the cache no longer holds go.
func (a *App) cachedTracks() []media.Track {
	dir := a.recordsDir()
	if dir == "" || a.cache == nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	snap := a.downloads.Snapshot()
	var found []cachedTrack
	for _, e := range entries {
		video, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() || strings.HasPrefix(video, ".") {
			continue
		}
		path, _, held := a.cache.Find(video)
		if !held {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > recordGrace {
				os.Remove(filepath.Join(dir, e.Name()))
				a.keptOffline.records.forget(video)
			}
			continue
		}
		if snap.HasVideo(video) {
			continue
		}
		r, ok := a.record(video)
		if !ok {
			continue
		}
		if r.Track.Source.FromPlugin() {
			if _, native, err := media.ParseID(r.Track.ID); err == nil && a.pluginNoCache(r.Track.Source, native) {
				continue
			}
		}
		var played time.Time
		if info, err := os.Stat(path); err == nil {
			played = info.ModTime()
		}
		found = append(found, cachedTrack{r.Track, played})
	}
	slices.SortStableFunc(found, func(x, y cachedTrack) int { return y.played.Compare(x.played) })
	tracks, listed := make([]media.Track, 0, len(found)), map[string]bool{}
	for _, f := range found {
		if !listed[f.track.ID] {
			listed[f.track.ID] = true
			tracks = append(tracks, f.track)
		}
	}
	return tracks
}

// deleteRecord removes the offline-tracks record for key and drops its memo.
func (a *App) deleteRecord(key string) {
	dir := a.recordsDir()
	if dir == "" || key == "" {
		return
	}
	os.Remove(filepath.Join(dir, key+".json"))
	a.keptOffline.records.forget(key)
}

// forget drops what was read of the record of a video.
func (o *offlineRecords) forget(video string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.read, video)
}

// Cached returns the tracks the offline cache holds, apart from those
// downloaded, the last played first, for Library › Downloads' In the
// offline cache. It reads the cache's folder: beside the main thread.
func (d *Downloads) Cached() []media.Track { return d.a.cachedTracks() }
