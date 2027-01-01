package app

// The music video of a song (#686). A song of YouTube Music, a track whose
// recording is audio, may have an official music video, whose picture the
// now playing page shows, muted, over the song's own sound: the sound never
// changes, and the picture follows the song's clock, moved by where the
// song starts in the video and at the speed the video plays it, which the
// timing of lyrics measures (lyricsvideo.go).
//
// The video is found by YouTube Music's own pairing or a search
// (youtube.Client.VideoOf), both of its app API, which Google doesn't
// document: where that fails, changes or holds no video, the song keeps
// its cover with no error. Nothing is measured while the setting is off, and
// nothing looked up, but as the switch between the song and its video shows
// (LookUpOther, #1861). What was found, and that a song has no video,
// is kept in song-videos.json in the cache folder, so that a song isn't
// looked up at every play.

import (
	"cmp"
	"context"
	"errors"
	"log"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// ErrNoSongVideo is returned for a song whose picture doesn't show: the
// setting is off, the song has no official music video, or it isn't timed
// to the song yet. The cover stays.
var ErrNoSongVideo = errors.New("the song has no music video picture to show")

// SongVideo is the picture of a song's music video.
type SongVideo struct {
	// Video is the official music video, whose picture Player.Video finds.
	Video media.Track
	// Shift and Speed place the song in the video, as align.Result has
	// them: the song's time t is the video's Shift + t × Speed.
	Shift time.Duration
	Speed float64
	// Hidden is set while the user chose the cover for this song.
	Hidden bool
}

// At returns the time of the video that plays as the song is at t.
func (v SongVideo) At(t time.Duration) time.Duration {
	return v.Shift + time.Duration(float64(t)*v.Speed)
}

// These are the times of the pairs kept, which tests shorten some.
var (
	// pairedFor is how long a video found is kept, and unpairedFor that a
	// song has none.
	pairedFor   = 180 * 24 * time.Hour
	unpairedFor = 7 * 24 * time.Hour
	// pairHold is how long a song whose lookup failed is left alone.
	pairHold = 10 * time.Minute
)

// pairsKept is how many songs the file keeps at most, the latest.
const pairsKept = 1000

// pairsRule is how pairs are looked for now, counted up by each change that
// finds more, or better: what a rule before found, that there is none or a
// pair, is looked up again rather than kept (#1855; 2, titles in two scripts and
// videos listed as episodes, #1875; 3, the video nearest the song's length of
// both searches, the title alone, and artists by their pages, #1892, which
// takes a music video over the live clip found before). The user's choice of
// the cover stays.
const pairsRule = 3

// PairsRule is pairsRule, for the tests of the windows, which write the files
// that keep the pairs.
const PairsRule = pairsRule

// keptPair is a song's music video, or a music video's song (videosong.go), as
// the file keeps it.
type keptPair struct {
	// At is when it was looked up, in Unix seconds.
	At int64 `json:"at"`
	// Video is the music video, nil for a song that has none, and Song the
	// song, nil for a video that has none.
	Video *media.Track `json:"video,omitempty"`
	Song  *media.Track `json:"song,omitempty"`
	// Hidden is the user's choice of the cover for this song.
	Hidden bool `json:"hidden,omitempty"`
	// Rule is the pairsRule that found the pair, or that there is none.
	Rule int `json:"rule,omitempty"`
}

// fresh reports whether k is trusted as it is: young enough, and of the rule
// of now. A video's song is, of any rule, which no change has made better: it
// is the song the user came from, at times (OtherOf).
func (k keptPair) fresh(now time.Time) bool {
	return k.young(now) && (k.Song != nil || k.Rule >= pairsRule)
}

// young reports whether the file keeps k: one of an older rule too, with the
// user's choice of the cover, until its song is looked up again (#1892).
func (k keptPair) young(now time.Time) bool {
	age := now.Sub(time.Unix(k.At, 0))
	if k.Video != nil || k.Song != nil {
		return age < pairedFor
	}
	return age < unpairedFor
}

// pairs holds the pairs found one way: the videos of songs, or the songs of
// videos, in a file of the cache folder.
type pairs struct {
	// find looks one up, which tests set: YouTube Music's.
	find func(ctx context.Context, t media.Track) (media.Track, error)

	mu     sync.Mutex
	loaded bool
	file   *store.File[map[string]keptPair]
	kept   map[string]keptPair
	held   map[string]time.Time
	// asking holds a channel for each track looked up now, closed as the
	// lookup ends: another caller waits for it rather than ask again.
	asking map[string]chan struct{}
}

// songHasVideo reports whether t is a song whose music video may show: of
// YouTube Music, a recording of audio, not live.
func songHasVideo(t media.Track) bool {
	source, id, err := media.ParseID(t.ID)
	return err == nil && source == media.SourceYouTube && stream.ValidVideoID(id) &&
		!t.MusicVideo() && !t.IsEpisode()
}

// SongVideo returns the music video of song, timed to it, for its picture
// to show: ErrNoSongVideo while the setting is off, the song has none, or
// the measurement of where the song starts in it isn't done, which the
// windows are told of (OnLyricsTimed, with the song's ID) as it ends.
func (p *Player) SongVideo(ctx context.Context, song media.Track) (SongVideo, error) {
	a := p.a
	switch {
	case !a.settings.Get().SongVideos, !songHasVideo(song):
		return SongVideo{}, ErrNoSongVideo
	case a.online != nil && a.online.Offline():
		return SongVideo{}, player.ErrOffline
	}
	pair, err := a.pairOf(ctx, song)
	if err != nil {
		return SongVideo{}, err
	}
	if pair.Video == nil {
		return SongVideo{}, ErrNoSongVideo
	}
	k, state := a.timingFor(ctx, song.ID, *pair.Video, song)
	if state != timingFound {
		return SongVideo{}, ErrNoSongVideo
	}
	return SongVideo{Video: *pair.Video, Shift: k.shift(), Speed: k.speed(), Hidden: pair.Hidden}, nil
}

// SetSongVideoHidden keeps the user's choice of the cover, or of the
// picture, for a song.
func (p *Player) SetSongVideoHidden(songID string, hidden bool) {
	p.a.songVideos.hide(p.a.pairsFile(songVideosFile), songID, nil, hidden)
}

// ChooseSongCover keeps the user's choice of the cover for a song that takes
// the place of video, its official music video, as it plays (#1856): the
// song's video may not have been looked up yet. A nil video is one that is
// being looked up.
func (p *Player) ChooseSongCover(songID string, video *media.Track) {
	p.a.songVideos.hide(p.a.pairsFile(songVideosFile), songID, video, true)
}

// hide keeps the choice of the cover for the song id, or of the picture. Where
// no video is kept for the song, it is video, unless that is nil: the lookup
// under way then takes the choice with what it finds.
func (sv *pairs) hide(path, id string, video *media.Track, hidden bool) {
	sv.mu.Lock()
	sv.load(path)
	now := time.Now()
	k := sv.kept[id]
	if video != nil && (k.Video == nil || !k.young(now)) {
		k = keptPair{At: now.Unix(), Video: video, Rule: pairsRule}
	}
	k.Hidden = hidden
	sv.kept[id] = k
	if !k.young(now) {
		sv.mu.Unlock()
		return
	}
	save := sv.latest(now)
	file := sv.file
	sv.mu.Unlock()
	savePairs(file, save)
}

// pairOf returns the pair kept for song, or looks its video up and keeps
// what it found.
func (a *App) pairOf(ctx context.Context, song media.Track) (keptPair, error) {
	return a.songVideos.of(ctx, a.pairsFile(songVideosFile), song, a.youtube.VideoOf, func(k *keptPair, video *media.Track) { k.Video = video })
}

// of returns the pair kept for t, or looks it up with find and keeps what it
// found, as set puts it in the pair. A lookup that fails keeps nothing, and t
// is left alone for pairHold.
func (sv *pairs) of(ctx context.Context, path string, t media.Track, find func(context.Context, media.Track) (media.Track, error), set func(*keptPair, *media.Track)) (keptPair, error) {
	sv.mu.Lock()
	sv.load(path)
	for {
		now := time.Now()
		if k, ok := sv.kept[t.ID]; ok && k.fresh(now) {
			sv.mu.Unlock()
			return k, nil
		}
		if until, ok := sv.held[t.ID]; ok && now.Before(until) {
			sv.mu.Unlock()
			return keptPair{}, ErrNoSongVideo
		}
		wait, asking := sv.asking[t.ID]
		if !asking {
			break
		}
		// Looked up already, as by the picture and the switch at once: its
		// answer is this one's.
		sv.mu.Unlock()
		pairWaits()
		select {
		case <-wait:
		case <-ctx.Done():
			return keptPair{}, ctx.Err()
		}
		sv.mu.Lock()
	}
	if sv.asking == nil {
		sv.asking = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	sv.asking[t.ID] = done
	defer func() {
		sv.mu.Lock()
		delete(sv.asking, t.ID)
		sv.mu.Unlock()
		close(done)
	}()
	if sv.find != nil {
		find = sv.find
	}
	prev := sv.kept[t.ID]
	sv.mu.Unlock()

	found, err := find(ctx, t)
	sv.mu.Lock()
	now := time.Now()
	if k, ok := sv.kept[t.ID]; ok {
		prev = k // the user may have chosen the cover meanwhile
	}
	k := keptPair{At: now.Unix(), Hidden: prev.Hidden}
	switch {
	case err == nil:
		set(&k, &found)
		k.Rule = pairsRule
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		sv.mu.Unlock()
		return keptPair{}, err
	case errors.Is(err, youtube.ErrNotFound):
		k.Rule = pairsRule
	default:
		maps.DeleteFunc(sv.held, func(_ string, until time.Time) bool { return now.After(until) })
		sv.held[t.ID] = now.Add(pairHold)
		sv.mu.Unlock()
		log.Printf("mixmusic: looking up the song or the music video of %s: %v", t.ID, err)
		return keptPair{}, ErrNoSongVideo
	}
	sv.kept[t.ID] = k
	save := sv.latest(now)
	file := sv.file
	sv.mu.Unlock()
	savePairs(file, save)
	return k, nil
}

// known returns the pair kept for the track id, unless it is to be looked up
// again. It also reports a lookup that failed a moment ago as known, of nothing.
func (sv *pairs) known(path, id string) (keptPair, bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.load(path)
	now := time.Now()
	if k, ok := sv.kept[id]; ok && k.fresh(now) {
		return k, true
	}
	until, held := sv.held[id]
	return keptPair{}, held && now.Before(until)
}

// fresh returns the pair kept for the track id, as it is trusted now: not a
// lookup that failed a moment ago, which known reports. Before the file was
// read, as by a lookup beside the main thread, nothing is known: the windows
// ask as they draw, and read no file.
func (sv *pairs) fresh(id string) (keptPair, bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if !sv.loaded {
		return keptPair{}, false
	}
	k, ok := sv.kept[id]
	return k, ok && k.fresh(time.Now())
}

// keep keeps k as the pair of the track id.
func (sv *pairs) keep(path, id string, k keptPair) {
	sv.mu.Lock()
	sv.load(path)
	sv.kept[id] = k
	save := sv.latest(time.Now())
	file := sv.file
	sv.mu.Unlock()
	savePairs(file, save)
}

// again has the track id looked up at once though its lookup failed a moment
// ago.
func (sv *pairs) again(id string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	delete(sv.held, id)
}

// pairWaits runs as a lookup waits for another of the same track: tests wait
// for it.
var pairWaits = func() {}

// songVideosFile keeps the videos of songs, in the cache folder.
const songVideosFile = "song-videos.json"

// pairsFile is the path of the file of pairs called name, "" in a test's app,
// which keeps them in memory.
func (a *App) pairsFile(name string) string {
	if a.opts.CacheDir == "" {
		return ""
	}
	return filepath.Join(a.opts.CacheDir, name)
}

// load reads the pairs kept at path, once. Its caller holds sv.mu.
func (sv *pairs) load(path string) {
	if sv.loaded {
		return
	}
	sv.loaded = true
	sv.kept, sv.held = map[string]keptPair{}, map[string]time.Time{}
	if path == "" {
		return
	}
	f, err := store.Open(path, map[string]keptPair{})
	if err != nil {
		log.Printf("mixmusic: reading %s: %v", filepath.Base(path), err)
		return
	}
	sv.file = f
	maps.Copy(sv.kept, f.Get())
}

// savePairs writes what latest returned, when there is a file.
func savePairs(f *store.File[map[string]keptPair], kept map[string]keptPair) {
	if f == nil {
		return
	}
	if err := f.Set(kept); err != nil {
		log.Printf("mixmusic: keeping the songs and their music videos: %v", err)
	}
}

// latest returns the pairs to keep: the fresh ones, pairsKept of them at
// most, the latest. Its caller holds sv.mu.
func (sv *pairs) latest(now time.Time) map[string]keptPair {
	maps.DeleteFunc(sv.kept, func(_ string, k keptPair) bool { return !k.young(now) })
	keys := slices.Collect(maps.Keys(sv.kept))
	slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(sv.kept[b].At, sv.kept[a].At) })
	for _, k := range keys[min(len(keys), pairsKept):] {
		delete(sv.kept, k)
	}
	return maps.Clone(sv.kept)
}
