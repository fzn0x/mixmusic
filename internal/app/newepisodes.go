package app

// New episodes (#647): the episodes that came out since MixMusic first
// checked their show, of the shows the user follows in MixMusic and those
// they saved on YouTube Music and Spotify, for Library › Podcasts. MixMusic
// checks each show's first page at start, every newEpisodesEvery while it
// runs, and as Library › Podcasts opens newEpisodesStale after the last
// check: one show at a time, as its page reads, waiting longer each time a
// service answers 429 or 503. A show's first check only records what is
// out, so that following a show never floods the list; a show that fails
// is read again at the next check. What it found is kept in
// newepisodes.json in the data folder.

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// These time the checks; tests change them.
var (
	// newEpisodesFirst is how long after start the first check waits, and
	// newEpisodesEvery how long after it each other one does.
	newEpisodesFirst = 20 * time.Second
	newEpisodesEvery = 6 * time.Hour
	// newEpisodeWait bounds the reading of one show, and newEpisodesBusy
	// is the first wait after a service answered 429 or 503, which
	// doubles each time.
	newEpisodeWait  = 30 * time.Second
	newEpisodesBusy = 30 * time.Second
)

// NewEpisodesStale is how long after the last check Library › Podcasts
// checks again as it opens.
const NewEpisodesStale = 30 * time.Minute

const (
	// newEpisodesKept is how many new episodes the file keeps, the latest
	// found, of which those not played show.
	newEpisodesKept = 100
	// seenPerShow is how many episode IDs of a show the file keeps, the
	// latest seen.
	seenPerShow = 500
	// busyTries is how many times a show is read while its service answers
	// 429 or 503, before the check leaves the service's shows to the next.
	busyTries = 3
)

// checkedShow is what the checks found of a show.
type checkedShow struct {
	Show media.Ref `json:"show"`
	// Seen are the IDs of the episodes its first page listed, the newest
	// first, as of its checks.
	Seen []string `json:"seen"`
	// First is when MixMusic first checked it, and Checked when it last
	// did.
	First   time.Time `json:"first"`
	Checked time.Time `json:"checked"`
}

// newEpisode is an episode a check found new, when it did.
type newEpisode struct {
	Track media.Track `json:"track"`
	Found time.Time   `json:"found"`
}

// newEpisodesFile is newepisodes.json.
type newEpisodesFile struct {
	Shows map[string]checkedShow `json:"shows"`
	// New are the episodes found new, the latest found first.
	New []newEpisode `json:"new"`
}

// episodeChecks checks the shows for new episodes, one check at a time.
// Its methods are safe for concurrent use.
type episodeChecks struct {
	once sync.Once
	file *store.File[newEpisodesFile]
	// running is set while a check runs; started is when the last one
	// started, in Unix nanoseconds.
	running atomic.Bool
	started atomic.Int64
	// read reads a show's first page, wait waits after a busy answer, and
	// now tells the time: App's, unless tests set them.
	read func(ctx context.Context, id string) (media.Podcast, error)
	wait func(ctx context.Context, d time.Duration) error
	now  func() time.Time
	// tell tells of a show's new episodes, as a notification.
	tell func(show media.Ref, found []media.Track)
}

// open returns the file of new episodes, nil when it can't be read, or an
// app has no data folder.
func (b *episodeChecks) open(a *App) *store.File[newEpisodesFile] {
	b.once.Do(func() {
		if b.read == nil {
			b.read = a.opts.ReadShow
		}
		if b.read == nil {
			b.read = (&Catalog{a}).Podcast
		}
		if b.wait == nil {
			b.wait = sleepCtx
		}
		if b.now == nil {
			b.now = time.Now
		}
		if b.tell == nil {
			b.tell = a.tellNewEpisodes
		}
		if a.opts.DataDir == "" {
			return
		}
		f, err := store.Open(filepath.Join(a.opts.DataDir, "newepisodes.json"), newEpisodesFile{Shows: map[string]checkedShow{}, New: []newEpisode{}})
		if err != nil {
			log.Printf("mixmusic: opening the new episodes: %v", err)
			return
		}
		b.file = f
	})
	return b.file
}

// sleepCtx waits d, or until ctx ends.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// watchNewEpisodes checks the shows newEpisodesFirst after start, then
// every newEpisodesEvery, unless Library › Podcasts had one checked
// meanwhile, less than NewEpisodesStale before.
func (a *App) watchNewEpisodes() {
	go func() {
		wait := newEpisodesFirst
		for {
			time.Sleep(wait)
			wait = newEpisodesEvery
			if a.newEpisodes.due(a, NewEpisodesStale) {
				a.newEpisodes.check(context.Background(), a)
			}
		}
	}()
}

// CheckNewEpisodes checks the shows for new episodes beside the caller,
// unless a check runs, or one started less than stale ago: Library ›
// Podcasts asks as it shows.
func (c *Collection) CheckNewEpisodes(stale time.Duration) {
	if c.a.newEpisodes.due(c.a, stale) {
		go c.a.newEpisodes.check(context.Background(), c.a)
	}
}

// due reports whether a check is due: none runs, and the last started
// stale ago or more, or none did.
func (b *episodeChecks) due(a *App, stale time.Duration) bool {
	b.open(a)
	started := b.started.Load()
	return !b.running.Load() && (started == 0 || b.now().Sub(time.Unix(0, started)) >= stale)
}

// NewEpisodes returns the new episodes the user hasn't played, the newest
// first: those that came out since MixMusic first checked their show.
func (c *Collection) NewEpisodes() []media.Track {
	f := c.a.newEpisodes.open(c.a)
	if f == nil {
		return []media.Track{}
	}
	news := slices.Clone(f.Get().New)
	slices.SortStableFunc(news, func(x, y newEpisode) int {
		return cmp.Or(cmp.Compare(newDay(y), newDay(x)), y.Found.Compare(x.Found))
	})
	out := []media.Track{}
	for _, n := range news {
		if !c.a.newEpisodes.played(c.a, n.Track) {
			out = append(out, n.Track)
		}
	}
	return out
}

// NewEpisodesVersion changes as the new episodes do: what was made of
// them holds until it changes, and until where episodes were left does.
func (c *Collection) NewEpisodesVersion() uint64 {
	f := c.a.newEpisodes.open(c.a)
	if f == nil {
		return 0
	}
	return f.Version()
}

// played reports whether the user heard an episode to its end, as
// MixMusic kept it, or as its service told when it was found.
func (b *episodeChecks) played(a *App, t media.Track) bool {
	if pos, ok := a.positions.Get(t.ID); ok {
		return pos.Played
	}
	return t.Episode != nil && t.Episode.Played
}

// newDay is the day an episode came out, as its service tells, or else
// the day it was found, for the newest first.
func newDay(n newEpisode) string {
	if n.Track.Episode != nil && n.Track.Episode.Released != "" {
		return n.Track.Episode.Released
	}
	return n.Found.Format(time.DateOnly)
}

// forget forgets what the checks found of a show the user stopped
// following.
func (b *episodeChecks) forget(a *App, id string) {
	f := b.open(a)
	if f == nil {
		return
	}
	err := f.Update(func(d *newEpisodesFile) error {
		delete(d.Shows, id)
		d.New = slices.DeleteFunc(d.New, func(n newEpisode) bool { return n.Track.Episode == nil || n.Track.Episode.Show.ID == id })
		return nil
	})
	if err != nil {
		log.Printf("mixmusic: forgetting a show's new episodes: %v", err)
	}
}

// check reads the first page of each show the user follows, unless a
// check runs, and keeps what came out since the show's first check. The
// shows of a service that answers 429 or 503 busyTries times wait for the
// next check, as does a show that fails.
func (b *episodeChecks) check(ctx context.Context, a *App) {
	f := b.open(a)
	if f == nil || !b.running.CompareAndSwap(false, true) {
		return
	}
	defer b.running.Store(false)
	b.started.Store(b.now().UnixNano())
	shows, lost := a.followedShows(ctx)
	if b.prune(f, shows, lost) {
		notify()
	}
	busy := map[media.Source]bool{}
	for _, p := range shows {
		if ctx.Err() != nil {
			return
		}
		if busy[p.Source] || p.Source == media.SourceSpotify && !a.spotify.SignedIn() {
			continue
		}
		page, err := b.readShow(ctx, p.ID)
		switch {
		case busyAnswer(err):
			log.Printf("mixmusic: checking the new episodes of %s: %v; the shows of %s wait for the next check", p.ID, err, p.Source)
			busy[p.Source] = true
			continue
		case err != nil:
			log.Printf("mixmusic: checking the new episodes of %s: %v", p.ID, err)
			continue
		}
		if found := b.note(f, media.Ref{ID: p.ID, Name: cmp.Or(page.Title, p.Title)}, page.Episodes); len(found) > 0 {
			b.tell(media.Ref{ID: p.ID, Name: cmp.Or(page.Title, p.Title)}, found)
			notify()
		}
	}
}

// readShow reads a show's first page, waiting newEpisodesBusy, then twice
// that, while its service answers 429 or 503, as long as Spotify asks
// when it says.
func (b *episodeChecks) readShow(ctx context.Context, id string) (media.Podcast, error) {
	wait := newEpisodesBusy
	for try := 1; ; try++ {
		rctx, cancel := context.WithTimeout(ctx, newEpisodeWait)
		p, err := b.read(rctx, id)
		cancel()
		if !busyAnswer(err) || try == busyTries {
			return p, err
		}
		var sp *spotify.APIError
		if errors.As(err, &sp) && sp.RetryAfter > wait {
			wait = sp.RetryAfter
		}
		if err := b.wait(ctx, wait); err != nil {
			return p, err
		}
		wait *= 2
	}
}

// busyAnswer reports whether err is a service's answer of 429 or 503: too
// many requests, or busy.
func busyAnswer(err error) bool {
	if err == nil {
		return false
	}
	status := 0
	var yt *youtube.APIError
	var sp *spotify.APIError
	switch {
	case errors.As(err, &yt):
		status = yt.Status
	case errors.As(err, &sp):
		status = sp.Status
	}
	return status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable
}

// note keeps what a check read of a show: its episodes the checks hadn't
// seen are new, unless it's the show's first check, which only records
// them, or they came out before it. It returns the new ones.
func (b *episodeChecks) note(f *store.File[newEpisodesFile], show media.Ref, episodes []media.Track) []media.Track {
	now := b.now()
	var found []media.Track
	err := f.Update(func(d *newEpisodesFile) error {
		found = nil
		if d.Shows == nil {
			d.Shows = map[string]checkedShow{}
		}
		e, known := d.Shows[show.ID]
		if !known {
			e.First = now
		}
		seen := map[string]bool{}
		for _, id := range e.Seen {
			seen[id] = true
		}
		var ids []string
		for _, t := range episodes {
			ids = append(ids, t.ID)
			if !known || seen[t.ID] || t.Episode == nil || cameBefore(t.Episode.Released, e.First) {
				continue
			}
			found = append(found, t)
		}
		for _, id := range e.Seen {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		e.Show, e.Seen, e.Checked = show, ids[:min(len(ids), seenPerShow)], now
		d.Shows[show.ID] = e
		for i := len(found) - 1; i >= 0; i-- {
			d.New = slices.Insert(d.New, 0, newEpisode{Track: found[i], Found: now})
		}
		d.New = d.New[:min(len(d.New), newEpisodesKept)]
		return nil
	})
	if err != nil {
		log.Printf("mixmusic: keeping the new episodes of %s: %v", show.ID, err)
		return nil
	}
	return found
}

// cameBefore reports whether an episode that came out on released, as a
// show's page tells it, came out a week or more before first, the show's
// first check: a page that reorders its episodes may list an old one
// first, while one listed a few days late is still new.
func cameBefore(released string, first time.Time) bool {
	day, err := time.Parse(time.DateOnly, released)
	return err == nil && day.Before(first.AddDate(0, 0, -7))
}

// prune forgets the shows no longer followed, and their new episodes, but
// those of the services in lost, whose lists didn't read. It tells
// whether it forgot any.
func (b *episodeChecks) prune(f *store.File[newEpisodesFile], shows []media.Podcast, lost map[media.Source]bool) bool {
	following := map[string]bool{}
	for _, p := range shows {
		following[p.ID] = true
	}
	gone := func(id string) bool {
		source, _, _ := media.ParseID(id)
		return !following[id] && !lost[source]
	}
	stale := false
	for id := range f.Get().Shows {
		if gone(id) {
			stale = true
		}
	}
	if !stale {
		return false
	}
	err := f.Update(func(d *newEpisodesFile) error {
		for id := range d.Shows {
			if gone(id) {
				delete(d.Shows, id)
			}
		}
		d.New = slices.DeleteFunc(d.New, func(n newEpisode) bool { return n.Track.Episode == nil || gone(n.Track.Episode.Show.ID) })
		return nil
	})
	if err != nil {
		log.Printf("mixmusic: forgetting the shows no longer followed: %v", err)
	}
	return err == nil
}

// followedShows returns the shows the user follows, each once: in
// MixMusic, then those saved on YouTube Music and Spotify, where they
// signed in. lost holds the services whose lists failed, of which a list
// that came in part counts what came.
func (a *App) followedShows(ctx context.Context) (shows []media.Podcast, lost map[media.Source]bool) {
	lists := []struct {
		source media.Source
		on     bool
		get    func(ctx context.Context) ([]media.Podcast, error)
		got    []media.Podcast
		err    error
	}{
		{source: media.SourceYouTube, on: a.youtube.SignedIn(), get: a.youtube.LibraryPodcasts},
		{source: media.SourceSpotify, on: a.spotify.SignedIn(), get: a.spotify.SavedShows},
	}
	var wg sync.WaitGroup
	for i := range lists {
		if l := &lists[i]; l.on {
			wg.Go(func() { l.got, l.err = l.get(ctx) })
		}
	}
	wg.Wait()
	shows, lost = a.library.Podcasts(), map[media.Source]bool{}
	for _, l := range lists {
		if l.err != nil {
			log.Printf("mixmusic: reading the podcasts saved on %s: %v", l.source, l.err)
			lost[l.source] = true
		}
		shows = append(shows, l.got...)
	}
	seen := map[string]bool{}
	return slices.DeleteFunc(shows, func(p media.Podcast) bool {
		dup := seen[p.ID]
		seen[p.ID] = true
		return dup
	}), lost
}

// tellNewEpisodes shows a notification of a show's new episodes, while
// New episodes is on in Settings › Desktop, or on a phone Settings ›
// Playback › Notifications (#1304). A phone's checks run while the app
// runs or plays, which keeps it alive, so the notification tells then. A
// click opens the show's page.
func (a *App) tellNewEpisodes(show media.Ref, found []media.Track) {
	if !a.settings.Get().NewEpisodeNotices || len(found) == 0 {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "new-episodes:" + show.ID,
		Title: locales.PodcastsNewEpisodesOf(len(found), show.Name), Body: found[0].Title})
	n.OnClick(func() {
		a.showMain()
		a.navigateTo("/podcast/" + url.PathEscape(show.ID))
	})
	if err := showNote(n); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
		log.Printf("mixmusic: notification: %v", err)
	}
}
