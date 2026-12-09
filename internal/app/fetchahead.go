package app

// Fetching ahead (#550): Settings › Playback › Offline cache's Fetch
// ahead has the player ready the next track on the engine's other deck,
// as before, and the app fetch the tracks after it whole into the offline
// cache, one at a time, aheadGap apart, each with its lyrics kept in its
// record (lyricskept.go), so that they play without the network when
// their turn comes. Tracks that play without it already aren't fetched,
// nor live streams, nor those the settings pass over as made with AI or
// hide as explicit. A fetch the queue no longer needs stops; one that
// fails isn't tried again ahead, and the track loads at its turn. With
// the cache off, only the next track is readied. On a metered connection
// nothing is fetched ahead, the next track neither, unless Fetch ahead on
// metered connections allows it.

import (
	"context"
	"errors"
	"io"
	"log"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// aheadGap is how long a fetch ahead waits after the one before.
var aheadGap = 3 * time.Second

var (
	// errNoRoom is why a track isn't fetched ahead: the cache can't take
	// it, as off, moving or too small.
	errNoRoom = errors.New("the offline cache can't take it")
	// errPassedOver is why a track isn't fetched ahead: the settings pass
	// it over, as made with AI, or hide it, as explicit.
	errPassedOver = errors.New("the settings pass it over")
	// errHeldAhead is why a track asked for in a language isn't fetched
	// ahead: the cache holds the track found in it already.
	errHeldAhead = errors.New("the offline cache holds it already")
)

// aheadFetches are the tracks to fetch ahead, and the fetch under way.
type aheadFetches struct {
	mu      sync.Mutex
	want    []media.Track
	current string
	cancel  context.CancelFunc
	// tried are the tracks whose fetch ended, by ID, while they're wanted:
	// they aren't fetched again ahead, and one that failed loads at its
	// turn.
	tried   map[string]bool
	running bool
}

var _ player.FetchesAhead = playerServices{}

// Ahead is how many tracks after the current one the player readies or
// has fetched: none on a metered connection, unless the settings allow
// it, the next one alone with the cache off, else Fetch ahead's.
func (s playerServices) Ahead() int {
	set := s.Settings()
	switch {
	case s.a.metered.Load() && !set.FetchAheadOnMetered:
		return 0
	case set.CacheSizeMB == 0:
		return 1
	}
	return set.FetchAhead
}

// FetchAhead has tracks fetched whole into the offline cache, in turn: a
// fetch of a track no longer among them stops.
func (s playerServices) FetchAhead(tracks []media.Track) { s.a.fetchAhead(tracks) }

// fetchAhead takes in the tracks to fetch ahead now.
func (a *App) fetchAhead(tracks []media.Track) {
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	f.want = tracks
	wanted := func(id string) bool {
		return slices.ContainsFunc(tracks, func(t media.Track) bool { return t.ID == id })
	}
	for id := range f.tried {
		if !wanted(id) {
			delete(f.tried, id)
		}
	}
	if f.current != "" && !wanted(f.current) {
		f.cancel()
	}
	if !f.running && len(tracks) > 0 {
		f.running = true
		go a.fetchInTurn()
	}
}

// fetchInTurn fetches the tracks wanted, one at a time, aheadGap apart,
// until none is left to fetch.
func (a *App) fetchInTurn() {
	f := &a.keptOffline.ahead
	var last time.Time
	for {
		t, ok := a.nextAhead()
		if !ok {
			return
		}
		if wait := time.Until(last.Add(aheadGap)); wait > 0 {
			time.Sleep(wait)
		}
		f.mu.Lock()
		if !slices.ContainsFunc(f.want, func(w media.Track) bool { return w.ID == t.ID }) {
			f.mu.Unlock()
			continue // no longer wanted meanwhile
		}
		ctx, cancel := context.WithCancel(context.Background())
		f.current, f.cancel = t.ID, cancel
		f.mu.Unlock()
		last = time.Now()
		err := a.fetchOneAhead(ctx, t)
		stopped := ctx.Err() != nil
		cancel()
		f.mu.Lock()
		f.current, f.cancel = "", nil
		if !stopped {
			if f.tried == nil {
				f.tried = map[string]bool{}
			}
			f.tried[t.ID] = true
		}
		f.mu.Unlock()
		if err != nil && !stopped && !errors.Is(err, errPassedOver) && !errors.Is(err, errNoRoom) {
			log.Printf("mixmusic: fetching %s ahead: %v", t.ID, err)
		}
	}
}

// nextAhead returns the first track wanted that still waits to be fetched:
// none tried, nor one that plays without the network already. It tells false,
// and the fetches stop, once there's none.
func (a *App) nextAhead() (media.Track, bool) {
	f := &a.keptOffline.ahead
	for {
		f.mu.Lock()
		want, tried := slices.Clone(f.want), maps.Clone(f.tried)
		f.mu.Unlock()
		for _, t := range want {
			if !tried[t.ID] && !a.playsOffline(t) {
				return t, true
			}
		}
		f.mu.Lock()
		// Others may have come meanwhile: they're looked at.
		if slices.EqualFunc(want, f.want, func(x, y media.Track) bool { return x.ID == y.ID }) {
			f.running = false
			f.mu.Unlock()
			return media.Track{}, false
		}
		f.mu.Unlock()
	}
}

// fetchOneAhead fetches the audio of t whole into the offline cache, and
// has its lyrics kept in its record: of its recording, for a Spotify
// track, which may take finding it.
func (a *App) fetchOneAhead(ctx context.Context, t media.Track) error {
	if a.hidesExplicit(t) {
		return errPassedOver
	}
	video := a.keptVideo(t)
	if video == "" && t.Source == media.SourceSpotify && a.matcher != nil {
		yt, err := a.matcher.Match(ctx, t)
		if err != nil {
			return err
		}
		_, video, _ = media.ParseID(yt.ID)
	}
	if !stream.ValidVideoID(video) {
		return errPassedOver
	}
	// In the settings' Audio language: the track held or found of it, else
	// the one the stream found in it is of (#663).
	key := video
	if want := a.audioLanguage(); want != "" {
		var ok bool
		if key, ok = a.heldKey(video, want); !ok {
			key = stream.AudioKey(video, want)
		}
	}
	if a.downloads.Snapshot().HasVideo(key) || a.cache.Has(key) {
		return nil
	}
	if a.resolver.Live(key) {
		return stream.ErrLive
	}
	if s := a.settings.Get(); s.SkipAI {
		if l := (playerServices{a}).Label(ctx, t, false); l == player.LabelAI {
			return errPassedOver
		}
	}
	a.recordCached(video, t)
	var kept interface {
		io.Writer
		Commit()
		Abort()
	}
	// The cache keeps it by the audio key of the track found, which it may
	// hold already, as a video's original of no track in the language.
	at := key
	begin := func(s stream.Stream) (int64, error) {
		if at = stream.AudioKey(video, s.Track); at != key && a.cache.Has(at) {
			return 0, errHeldAhead
		}
		c := a.cache.Begin(at, s.MimeType, s.Size)
		if c == nil {
			return 0, errNoRoom
		}
		kept = c
		return 0, nil
	}
	_, err := a.proxy.Download(ctx, key, begin, writerTo(func(p []byte) (int, error) { return kept.Write(p) }), nil)
	if errors.Is(err, errHeldAhead) {
		return nil
	}
	if err != nil {
		if kept != nil {
			kept.Abort()
		}
		if errors.Is(err, stream.ErrLive) {
			a.downloads.SetLive(video, true)
		}
		return err
	}
	kept.Commit()
	if !a.cache.Has(at) {
		return errNoRoom // the cache moved, or filled, meanwhile
	}
	a.keepLyricsOf(t, video)
	return nil
}

// writerTo is a function as an io.Writer.
type writerTo func(p []byte) (int, error)

func (w writerTo) Write(p []byte) (int, error) { return w(p) }
