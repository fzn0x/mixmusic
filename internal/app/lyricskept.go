package app

// Lyrics kept offline (#550): the lyrics of each downloaded song are kept
// beside its audio in the downloads folder, as the downloads' LyricsFile
// names it, and those of a track of the offline cache in its record
// (offlinetracks.go): synced, word by word, and with the line that credits
// their source, as they came. They're read before the network, so that
// they show offline, after a restart too.
//
// A song's lyrics are looked up as its download is done, and those of the
// songs downloaded before, once, in the background; those of a track
// fetched ahead as it's fetched. The lookups ask the sources a song that
// plays asks, with the same details, one at a time, keepGap apart. One
// that fails fails nothing: the lyrics are kept the next time they load
// online, as they are for every track downloaded or cached. Songs whose
// sources had no lyrics are marked so, and aren't looked up again in the
// background.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

var (
	// keepGap is how long the lookups of lyrics to keep wait after the one
	// before.
	keepGap = 3 * time.Second
	// fillAfter is how long after the start the lyrics of the songs
	// downloaded before are looked up.
	fillAfter = 30 * time.Second
	// keepWait bounds a lookup.
	keepWait = time.Minute
)

// keptFile is what the file of a download's lyrics holds: the lyrics, or
// None once the sources had none, and the track they're of.
type keptFile struct {
	Track  string         `json:"track"`
	Lyrics *lyrics.Lyrics `json:"lyrics,omitempty"`
	None   bool           `json:"none,omitempty"`
	// ToTime is set of a music video's lyrics that were still to be timed
	// to it (lyricsvideo.go), which are looked up again.
	ToTime bool `json:"toTime,omitempty"`
}

// keptVideo is the video whose audio plays t, as the downloads, YouTube
// Music or the recording found before tell it, or of a track of the
// user's music server, or of a plugin's source that plays its audio, the
// name the offline cache keeps its audio by (cachedKey, pluginCacheKey):
// "" when unknown.
func (a *App) keptVideo(t media.Track) string {
	if t.Source == media.SourceServer {
		return a.cachedKey(t)
	}
	if _, native, err := media.ParseID(t.ID); err == nil && t.Source.FromPlugin() && !a.playsRecording(t) {
		return pluginCacheKey(t.Source, native)
	}
	if k, ok := a.downloads.Lookup(t.ID); ok {
		return k.Video
	}
	if source, id, err := media.ParseID(t.ID); err == nil && source == media.SourceYouTube {
		return id
	}
	if (t.Source == media.SourceSpotify || t.Source.FromPlugin()) && a.matcher != nil {
		if yt, ok := a.matcher.Matched(t); ok {
			if _, id, err := media.ParseID(yt.ID); err == nil {
				return id
			}
		}
	}
	return ""
}

// readKept reads the file of a download's lyrics at path.
func readKept(path string) (keptFile, bool) {
	data, err := os.ReadFile(path)
	var f keptFile
	if err != nil || json.Unmarshal(data, &f) != nil {
		return keptFile{}, false
	}
	return f, true
}

// keptLyrics returns the lyrics kept of t: those beside its download,
// else those of its record in the cache.
func (a *App) keptLyrics(t media.Track) (lyrics.Lyrics, bool) {
	l, _, ok := a.keptToTime(t)
	return l, ok
}

// keptToTime is keptLyrics that tells whether they are a music video's that
// were still to be timed to it. Files of before ToTime tell by their note.
func (a *App) keptToTime(t media.Track) (l lyrics.Lyrics, toTime, ok bool) {
	video := a.keptVideo(t)
	if video == "" {
		return lyrics.Lyrics{}, false, false
	}
	if path, ok := a.downloads.Snapshot().LyricsFile(video); ok {
		if f, ok := readKept(path); ok && f.Lyrics != nil {
			return *f.Lyrics, f.ToTime || t.Video && f.Lyrics.Note == timingNote(), true
		}
	}
	if r, ok := a.record(video); ok && r.Lyrics != nil {
		return *r.Lyrics, r.ToTime || t.Video && r.Lyrics.Note == timingNote(), true
	}
	return lyrics.Lyrics{}, false, false
}

// keepLyrics keeps l, t's lyrics, as found: nil when its sources had none.
// They go beside its download, else in its record in the cache, when the
// downloads or the cache hold its audio, or a record of it is there, and
// it tells whether they were kept.
func (a *App) keepLyrics(t media.Track, video string, l *lyrics.Lyrics) bool {
	if video == "" {
		return false
	}
	toTime := l != nil && t.Video && (l.Note == timingNote() || a.timingHeld(t.ID))
	if path, ok := a.downloads.Snapshot().LyricsFile(video); ok {
		if was, ok := readKept(path); ok && (l == nil || was.ToTime == toTime) && sameKept(was, t, l) {
			return true
		}
		data, err := json.Marshal(keptFile{Track: t.ID, Lyrics: l, None: l == nil, ToTime: toTime})
		if err != nil {
			return false
		}
		// The downloads write them, so that a download removed as they
		// load doesn't leave them behind.
		held, err := a.downloads.WriteLyrics(video, data)
		if err != nil {
			log.Printf("mixmusic: keeping the lyrics of %s: %v", t.ID, err)
			return false
		}
		return held
	}
	r, ok := a.record(video)
	if !ok {
		if a.cache == nil || !a.cache.Has(video) {
			return false
		}
		r = cachedRecord{Track: t}
	}
	if l == nil && (r.NoLyrics || r.Lyrics != nil) {
		return true // lyrics found before stay
	}
	if l != nil && r.Lyrics != nil && r.ToTime == toTime && sameLyrics(*r.Lyrics, *l) {
		return true
	}
	r.Lyrics, r.NoLyrics, r.ToTime = l, l == nil, toTime
	a.writeRecord(video, r)
	return true
}

// sameKept reports whether the file of a download's lyrics holds l
// already, as nil marks lyrics its sources didn't have: lyrics found
// before stay then.
func sameKept(was keptFile, t media.Track, l *lyrics.Lyrics) bool {
	if l == nil {
		return was.None || was.Lyrics != nil
	}
	return was.Track == t.ID && was.Lyrics != nil && sameLyrics(*was.Lyrics, *l)
}

// sameLyrics reports whether a and b are the same lyrics.
func sameLyrics(a, b lyrics.Lyrics) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(x) == string(y)
}

// keepLoaded keeps the lyrics l of t that loaded online, beside the
// caller, when the downloads or the cache hold its audio.
func (a *App) keepLoaded(t media.Track, l lyrics.Lyrics) {
	go func() {
		video := a.keptVideo(t)
		if video == "" {
			return
		}
		if _, ok := a.downloads.Snapshot().LyricsFile(video); !ok {
			if _, ok := a.record(video); !ok {
				return
			}
		}
		a.keepLyrics(t, video, &l)
	}()
}

// keptOrOnline returns the lyrics kept of track, before the network's
// (onlineLyrics), which are kept as they load. A music video's that were
// still to be timed to it are looked up again, to show timed. They stand in
// where that fails, or finds only plain lyrics elsewhere, as their source is
// out of reach, and offline they show at once.
func (c *Catalog) keptOrOnline(ctx context.Context, track media.Track, asked *lyricsAsked) (lyrics.Lyrics, error) {
	kept, toTime, ok := c.a.keptToTime(track)
	if ok && (!toTime || c.a.offline()) {
		return kept, nil
	}
	seen := c.a.timingSeen(ctx, track)
	l, err := c.onlineLyrics(ctx, track, asked)
	if ok && (err != nil || !l.Synced && l.Source != kept.Source) {
		return kept, nil
	}
	if err == nil {
		c.a.keepSettled(track, l, seen)
	}
	return l, err
}

// keepSettled is keepLoaded for lyrics looked up since the timing's version
// was seen, but a music video's that change as it is timed (lyricsStay),
// which would show at its song's times from then on.
func (a *App) keepSettled(t media.Track, l lyrics.Lyrics, seen int64) {
	if !t.Video || a.lyricsStay(t.ID, seen) {
		a.keepLoaded(t, l)
	}
}

// keptPick returns l, the lyrics the listener picked for track, looked up
// since the timing's version was seen, which are kept as they load, or,
// when they couldn't load, as offline, those kept of it.
func (c *Catalog) keptPick(track media.Track, l lyrics.Lyrics, err error, seen int64) (lyrics.Lyrics, error) {
	if err == nil {
		c.a.keepSettled(track, l, seen)
		return l, nil
	}
	if !errors.Is(err, lyrics.ErrNotFound) {
		if kept, ok := c.a.keptLyrics(track); ok {
			return kept, nil
		}
	}
	return l, err
}

// lyricsKeeper looks up the lyrics to keep, one at a time.
type lyricsKeeper struct {
	mu      sync.Mutex
	queue   []keepJob
	queued  map[string]bool
	running bool
	last    time.Time
}

// keepJob is the lookup of t's lyrics, which plays from the audio of
// video.
type keepJob struct {
	t     media.Track
	video string
}

// keepLyricsOf has t's lyrics looked up in turn, to keep, unless they are
// already: the downloads' file of them, or the record of the cache, holds
// them, or tells the sources had none.
func (a *App) keepLyricsOf(t media.Track, video string) {
	if video == "" || a.lyrics == nil {
		return
	}
	k := &a.keptOffline.keeper
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.queued[video] {
		return
	}
	if k.queued == nil {
		k.queued = map[string]bool{}
	}
	k.queued[video] = true
	k.queue = append(k.queue, keepJob{t, video})
	if !k.running {
		k.running = true
		go a.keepLyricsInTurn()
	}
}

// keepLyricsInTurn looks up the lyrics of the jobs queued, keepGap apart,
// until none is left.
func (a *App) keepLyricsInTurn() {
	k := &a.keptOffline.keeper
	for {
		k.mu.Lock()
		if len(k.queue) == 0 {
			k.running = false
			k.mu.Unlock()
			return
		}
		j := k.queue[0]
		k.queue = k.queue[1:]
		wait := time.Until(k.last.Add(keepGap))
		k.mu.Unlock()
		if a.lyricsKept(j.video) {
			k.done(j.video)
			continue
		}
		if wait > 0 {
			time.Sleep(wait)
		}
		k.mu.Lock()
		k.last = time.Now()
		k.mu.Unlock()
		a.lookUpToKeep(j)
		k.done(j.video)
	}
}

// done takes a job of video off what's queued.
func (k *lyricsKeeper) done(video string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.queued, video)
}

// lyricsKept reports whether the lyrics of video are kept, or known to be
// none, beside its download or in its record.
func (a *App) lyricsKept(video string) bool {
	if path, ok := a.downloads.Snapshot().LyricsFile(video); ok {
		f, ok := readKept(path)
		return ok && (f.Lyrics != nil || f.None)
	}
	r, ok := a.record(video)
	return ok && (r.Lyrics != nil || r.NoLyrics)
}

// lookUpToKeep looks up the lyrics of j's track as a song that plays
// looks them up, and keeps them, or that its sources had none. Offline,
// or when the lookup fails, nothing is kept.
func (a *App) lookUpToKeep(j keepJob) {
	if a.offline() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), keepWait)
	defer cancel()
	c := &Catalog{a}
	l, ok, err := c.pickedLyrics(ctx, j.t)
	if !ok {
		l, err = c.onlineLyrics(ctx, j.t, c.askedOf(j.t, a.settings.Get().Lyrics))
	}
	switch {
	case err == nil:
		a.keepLyrics(j.t, j.video, &l)
	case errors.Is(err, lyrics.ErrNotFound):
		a.keepLyrics(j.t, j.video, nil)
	}
}

// downloadDone takes in the download of t done, which plays from the
// audio of video: lyrics the cache kept of it go beside it, else they're
// looked up.
func (a *App) downloadDone(t media.Track, video string) {
	if t.IsEpisode() {
		// An episode has details to keep, not lyrics (episodedownloads.go).
		go a.keepDetailsOf(t)
		return
	}
	if a.lyricsKept(video) {
		return
	}
	if r, ok := a.record(video); ok && r.Lyrics != nil && !r.ToTime && a.keepLyrics(t, video, r.Lyrics) {
		return
	}
	a.keepLyricsOf(t, video)
}

// fillDownloadsLyrics looks up, a while after the start, the lyrics of the
// songs downloaded before that have none kept, nor a word that their
// sources had none.
func (a *App) fillDownloadsLyrics() {
	time.AfterFunc(fillAfter, func() {
		snap := a.downloads.Snapshot()
		// The tracks as they were asked for: a Spotify track as Spotify's.
		for _, t := range snap.Tracks() {
			if k, ok := snap.Lookup(t.ID); ok && k.Video != "" && !t.IsEpisode() && !a.lyricsKept(k.Video) {
				a.keepLyricsOf(t, k.Video)
			}
		}
	})
}
