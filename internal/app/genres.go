package app

// The genres of the stats (#544): the genres MusicBrainz gives each artist
// played, at most two, of the genres the stats count (internal/genres).
// Each artist is looked up once, by name, as a search finds them with
// confidence, and what is found is kept in artist-genres.json in the
// cache folder; an artist MusicBrainz didn't know is asked again after
// genresAgain. The lookups run in the background, one at a time, at most
// one request a second, never while the network is gone, and a minute
// after one failed, for the most played artists of the span shown first;
// the stats rank the genres of the artists known meanwhile.

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/genres"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/musicbrainz"
	"github.com/fzn0x/mixmusic/internal/store"
)

const (
	// genresPerArtist is how many genres an artist counts in at most.
	genresPerArtist = 2
	// genresTop is how many genres the stats rank.
	genresTop = 5
	// genresLooked is how many of the most played artists of a span are
	// looked up: those after them count little.
	genresLooked = 100
	// genreWait bounds the lookup of one artist.
	genreWait = 30 * time.Second
)

// genresRetry is how long the lookups wait after one failed, as while
// MusicBrainz turns requests away; tests change it.
var genresRetry = time.Minute

// genresAgain is how long an artist MusicBrainz didn't know waits to be
// asked again; tests change it.
var genresAgain = 90 * 24 * time.Hour

// artistGenres is what was found of an artist's genres.
type artistGenres struct {
	Name string `json:"name"`
	// MBID is the artist's MusicBrainz ID, "" when no artist was found
	// with confidence.
	MBID string `json:"mbid,omitempty"`
	// Genres are the artist's genres the stats count, the most voted
	// first, as MusicBrainz names them.
	Genres []string  `json:"genres"`
	Asked  time.Time `json:"asked"`
}

// GenrePlays is a genre, as the stats show it, and the plays of the songs
// of its artists.
type GenrePlays struct {
	Genre string `json:"genre"`
	Plays int    `json:"plays"`
}

// genreBook keeps the genres of the artists played, by their names folded,
// in artist-genres.json in the cache folder, which it opens at its first
// use, and looks up those it doesn't know. Its methods are safe for
// concurrent use.
type genreBook struct {
	once sync.Once
	file *store.File[map[string]artistGenres]

	mu sync.Mutex
	// queue holds the names of the artists to look up, the first first,
	// and queued them all; running is set while a lookup runs, and closed
	// once the app closed.
	queue   []string
	queued  map[string]bool
	running bool
	closed  bool
	// retry is when the lookups go on after one failed.
	retry  time.Time
	done   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc

	// find and lookup ask MusicBrainz, and now tells the time: App's,
	// unless tests set them. A test binary asks nothing unless its test
	// set them.
	find   func(ctx context.Context, name string) (string, error)
	lookup func(ctx context.Context, mbid string) ([]musicbrainz.Genre, error)
	now    func() time.Time
}

// foldName is the key of an artist's name in the book.
func foldName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// open returns the file of genres, nil when it can't be read, or an app
// without a cache folder has none.
func (b *genreBook) open(a *App) *store.File[map[string]artistGenres] {
	b.once.Do(func() {
		b.ctx, b.cancel = context.WithCancel(context.Background())
		if b.now == nil {
			b.now = time.Now
		}
		if b.find == nil && b.lookup == nil && !testing.Testing() {
			c := &musicbrainz.Client{UserAgent: a.userAgent()}
			b.find, b.lookup = c.FindArtist, c.ArtistGenres
		}
		if a.opts.CacheDir == "" {
			return
		}
		f, err := store.Open(filepath.Join(a.opts.CacheDir, "artist-genres.json"), map[string]artistGenres{})
		if err != nil {
			log.Printf("mixmusic: opening the genres of the artists played: %v", err)
			return
		}
		b.file = f
	})
	return b.file
}

// TopGenres returns the genres the artists of a span played most, the
// most first, at most five, of the artists whose genres are known, and
// whether lookups of the others still wait; it has the most played of
// those not known looked up, in the background.
func (c *Collection) TopGenres(artists []library.ArtistPlays) ([]GenrePlays, bool) {
	a := c.a
	b := &a.genres
	f := b.open(a)
	if f == nil {
		return nil, false
	}
	known := f.Get()
	now := b.now()
	plays := map[string]int{}
	var due []string
	for i, ap := range artists {
		if ap.Artist.ID == "" && ap.Artist.Name == localfiles.UnknownArtist {
			continue // a file that names no artist
		}
		e, ok := known[foldName(ap.Artist.Name)]
		if genresDue(e, ok, now) {
			if i < genresLooked {
				due = append(due, ap.Artist.Name)
			}
		}
		for _, g := range e.Genres {
			plays[g] += ap.Plays
		}
	}
	out := make([]GenrePlays, 0, len(plays))
	for g, n := range plays {
		out = append(out, GenrePlays{Genre: g, Plays: n})
	}
	slices.SortFunc(out, func(x, y GenrePlays) int {
		if x.Plays != y.Plays {
			return y.Plays - x.Plays
		}
		return strings.Compare(x.Genre, y.Genre)
	})
	for i := range out {
		out[i].Genre = genres.Display(out[i].Genre)
	}
	waits := b.ask(a, due)
	return out[:min(len(out), genresTop)], waits
}

// genresDue reports whether the genres of an artist, e, which the file
// holds when ok, are to be looked up at now: they're not known, or none
// was found a while ago.
func genresDue(e artistGenres, ok bool, now time.Time) bool {
	return !ok || e.MBID == "" && now.Sub(e.Asked) >= genresAgain
}

// ask has the artists of names looked up, those not queued yet after those
// queued, unless the network is gone, and reports whether lookups run. An
// artist whose lookup ended since the names were chosen, from the genres
// known before, isn't asked again: run keeps an artist's genres before it
// takes it off queued.
func (b *genreBook) ask(a *App, names []string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.find == nil || b.lookup == nil {
		return false
	}
	if b.queued == nil {
		b.queued = map[string]bool{}
	}
	var known map[string]artistGenres
	if b.file != nil {
		known = b.file.Get()
	}
	now := b.now()
	for _, n := range names {
		if b.queued[foldName(n)] {
			continue
		}
		if e, ok := known[foldName(n)]; !genresDue(e, ok, now) {
			continue
		}
		b.queued[foldName(n)] = true
		b.queue = append(b.queue, n)
	}
	if len(b.queue) > 0 && !b.running && !a.offline() && !b.now().Before(b.retry) {
		b.running = true
		b.done = make(chan struct{})
		go b.run(a, b.done)
	}
	return b.running
}

// run looks up the artists queued, one at a time, until none is left,
// the network goes, or the app closes.
func (b *genreBook) run(a *App, done chan struct{}) {
	defer close(done)
	for {
		b.mu.Lock()
		if b.closed || len(b.queue) == 0 || a.offline() {
			b.running = false
			b.mu.Unlock()
			return
		}
		name := b.queue[0]
		b.queue = b.queue[1:]
		b.mu.Unlock()
		e, err := b.lookUp(name)
		if err == nil {
			// Kept before the artist leaves queued, so that ask sees
			// them known (ask).
			if err := b.file.Update(func(m *map[string]artistGenres) error { (*m)[foldName(name)] = e; return nil }); err != nil {
				log.Printf("mixmusic: keeping the genres of an artist: %v", err)
			}
		}
		b.mu.Lock()
		// One that failed is queued again at the next look.
		delete(b.queued, foldName(name))
		b.mu.Unlock()
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Printf("mixmusic: looking up the genres of an artist on MusicBrainz: %v", err)
			}
			// MusicBrainz may be busy, or gone: the lookups wait a while.
			b.mu.Lock()
			b.retry, b.running = b.now().Add(genresRetry), false
			b.mu.Unlock()
			return
		}
	}
}

// lookUp asks MusicBrainz for the genres of the artist named name.
func (b *genreBook) lookUp(name string) (artistGenres, error) {
	ctx, cancel := context.WithTimeout(b.ctx, genreWait)
	defer cancel()
	e := artistGenres{Name: name, Genres: []string{}, Asked: b.now()}
	mbid, err := b.find(ctx, name)
	if err != nil || mbid == "" {
		return e, err
	}
	found, err := b.lookup(ctx, mbid)
	if err != nil {
		return e, err
	}
	names := make([]string, len(found))
	for i, g := range found {
		names[i] = g.Name
	}
	e.MBID, e.Genres = mbid, genres.Pick(names, genresPerArtist)
	return e, nil
}

// stopGenres stops the lookups as the app closes, and waits for the one
// under way.
func (a *App) stopGenres() {
	b := &a.genres
	b.mu.Lock()
	b.closed = true
	done, cancel := b.done, b.cancel
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}
