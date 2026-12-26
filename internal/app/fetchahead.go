package app

// Fetching ahead (#550): Settings › Playback › Offline cache's Fetch
// ahead has the player ready the next track on the engine's other deck,
// as before, and the app fetch the tracks after it whole into the offline
// cache, one at a time, aheadGap apart, each with its lyrics kept in its
// record (lyricskept.go), so that they play without the network when
// their turn comes. Tracks that play without it already aren't fetched,
// nor live streams, nor those the settings pass over as made with AI or
// hide as explicit. One the cache holds at a lower quality than the settings
// ask for is fetched again, and so is one heard from such a copy, once it plays
// no more (betteraudio.go). A fetch the queue no longer needs stops; one that
// fails isn't tried again ahead, and the track loads at its turn. With
// the cache off, only the next track is readied. On a metered connection
// nothing is fetched ahead, the next track neither, unless Fetch ahead on
// metered connections allows it.

import (
	"cmp"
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
	// errHeldAhead is why a track isn't fetched ahead: the cache holds the
	// audio found already, as of one asked for in a language, or in a quality
	// as good, or its copy can't be replaced now.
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
	// started is the song asked to play last, when the cache holds a lower copy
	// of it, heard are those heard without their better audio, to fetch after
	// those ahead, and asked is what the streams were last asked for in
	// (betteraudio.go).
	started *startedLow
	heard   []toFetch
	asked   askedFor
	// changes counts what may leave more to fetch, and looked is the count
	// nextAhead last looked at.
	changes, looked int
}

// toFetch is a track to fetch into the cache: as the settings have it play, or
// of the audio key key.
type toFetch struct {
	track media.Track
	key   string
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
	a.lookAhead(f)
}

// lookAhead has what is there to fetch looked at, as it changed, by the fetches
// under way, or new ones. Its caller holds f.mu.
func (a *App) lookAhead(f *aheadFetches) {
	f.changes++
	if !f.running && len(f.want)+len(f.heard) > 0 {
		f.running = true
		go a.fetchInTurn()
	}
}

// fetchInTurn fetches the tracks wanted, one at a time, aheadGap apart, then
// the better audio of those heard from a lower copy, until none is left to
// fetch.
func (a *App) fetchInTurn() {
	f := &a.keptOffline.ahead
	var last time.Time
	for {
		next, ok := a.nextAhead()
		if !ok {
			if a.stopAhead() {
				return
			}
			continue
		}
		if wait := time.Until(last.Add(aheadGap)); wait > 0 {
			time.Sleep(wait)
		}
		t, ahead := next.track, next.key == ""
		f.mu.Lock()
		if ahead && !slices.ContainsFunc(f.want, func(w media.Track) bool { return w.ID == t.ID }) {
			f.mu.Unlock()
			continue // no longer wanted meanwhile
		}
		ctx, cancel := context.WithCancel(context.Background())
		if ahead {
			f.current, f.cancel = t.ID, cancel
		}
		asked := f.asked
		f.mu.Unlock()
		last = time.Now()
		err := a.fetchOneAhead(ctx, next)
		stopped := ctx.Err() != nil
		cancel()
		f.mu.Lock()
		f.current, f.cancel = "", nil
		// In another quality since, it's looked at again.
		if ahead && !stopped && f.asked == asked {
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

// nextAhead returns the first track wanted that still waits to be fetched: none
// tried, nor one that plays without the network already, unless from a lower
// copy. Else it takes the first heard from a lower copy that plays no more. It
// tells false when there's none.
func (a *App) nextAhead() (toFetch, bool) {
	f := &a.keptOffline.ahead
	f.mu.Lock()
	want, tried, heard := slices.Clone(f.want), maps.Clone(f.tried), slices.Clone(f.heard)
	f.looked = f.changes
	f.mu.Unlock()
	for _, t := range want {
		if !tried[t.ID] && (!a.playsOffline(t) || a.heldLow(t)) {
			return toFetch{track: t}, true
		}
	}
	for _, h := range heard {
		if a.mayReplace(h.key) && !a.proxy.Playing(stream.SignedOutPath(h.key)) && a.lowCopy(h.key) {
			f.mu.Lock()
			f.heard = slices.DeleteFunc(f.heard, func(g toFetch) bool { return g.key == h.key })
			f.mu.Unlock()
			return h, true
		}
	}
	return toFetch{}, false
}

// stopAhead ends the fetches, unless more came since nextAhead looked.
func (a *App) stopAhead() bool {
	f := &a.keptOffline.ahead
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = f.looked != f.changes
	return !f.running
}

// fetchOneAhead fetches the audio of next whole into the offline cache, and
// has its lyrics kept in its record: of its recording, for a Spotify
// track, which may take finding it.
func (a *App) fetchOneAhead(ctx context.Context, next toFetch) error {
	t, key := next.track, next.key
	if a.hidesExplicit(t) {
		return errPassedOver
	}
	video, _ := stream.SplitKey(key)
	if video == "" {
		video = a.keptVideo(t)
	}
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
	if want := a.audioLanguage(); key == "" && want != "" {
		var ok bool
		if key, ok = a.heldKey(video, want); !ok {
			key = stream.AudioKey(video, want)
		}
	}
	key = cmp.Or(key, video)
	if a.downloads.Snapshot().HasVideo(key) || a.cache.Has(key) && !a.lowCopy(key) {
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
	// hold already, as a video's original of no track in the language, or in
	// a quality as good and the format asked for. A copy in the language stays
	// when what is found isn't.
	at, replaces := key, false
	begin := func(s stream.Stream) (int64, error) {
		at = stream.AudioKey(video, s.Track)
		replaces = a.cache.Has(at)
		if at != key && a.cache.Has(key) || !a.cache.Gains(at, s.Quality, s.MimeType) || replaces && !a.mayReplace(at) {
			return 0, errHeldAhead
		}
		c := a.cache.BeginIn(at, s.MimeType, s.Size, s.Quality)
		if c == nil {
			return 0, errNoRoom
		}
		kept = c
		return 0, nil
	}
	// The copy it would replace may start to play meanwhile, or the connection
	// turn metered.
	write := func(p []byte) (int, error) {
		if replaces && !a.mayReplace(at) {
			return 0, errHeldAhead
		}
		return kept.Write(p)
	}
	_, err := a.proxy.Download(ctx, key, begin, writerTo(write), nil)
	if err != nil {
		if kept != nil {
			kept.Abort()
		}
		if errors.Is(err, errHeldAhead) {
			return nil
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
