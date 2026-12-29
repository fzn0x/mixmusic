package app

// The check of the downloaded lists (#677): the tracks added to a playlist,
// an album or a mix that is downloaded, found without its page open. Off at
// first (settings.CheckDownloadedLists). Once on, MixMusic reads every
// downloaded playlist and album whole every listChecksEvery while it
// runs, in the tray too, and at start, once the network is up, when the
// last full check is listChecksAtStart old or more. The mixes live in MixMusic's library and
// ask nothing.
//
// A check reads one collection at a time, as its page does, so that a
// playlist of a hundred tracks costs YouTube Music one request, two with
// the page of the playlist's own details first, and a long one about one
// for each hundred tracks more; the requests keep listPause apart, and the
// collections listGap, so that many playlists never ask at once. What it
// reads goes through Downloads.SyncAdded, the rules the page of a
// collection follows: only the tracks the download never held download,
// and as many as BigDownload, or a gigabyte, wait for the user.
//
// It stops, and tries again listChecksRetry later, when the network is
// gone, a connection is metered and downloads don't go on over one, a
// service answers 429 or 503, YouTube turns requests down, the disk is
// full, or a private session is on; a collection that fails to read
// (removed, made private, a network error) is left as it is, and read
// again at the next check. When it ends, listchecks.json in the data
// folder keeps when it started: no backup holds the file.

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// These time the checks; tests change them.
var (
	// listChecksFirst is how long after start the first look waits, and
	// listChecksPoll how long after it each other one does: a look finds
	// whether a check is due, which costs nothing.
	listChecksFirst = time.Minute
	listChecksPoll  = time.Minute
	// listChecksEvery is how long after a full check the next is due, and
	// listChecksRetry how long after one that stopped.
	listChecksEvery = 12 * time.Hour
	// listChecksAtStart is how old the last full check is at start for a
	// check to run at once, once the network is up.
	listChecksAtStart = 6 * time.Hour
	listChecksRetry   = time.Hour
	// listPause is how long a check waits between two requests of one
	// collection, and listGap between two collections it asked a service
	// for.
	listPause = 400 * time.Millisecond
	listGap   = 20 * time.Second
	// listWait bounds the reading of one collection.
	listWait = 5 * time.Minute
)

// listChecksFile is listchecks.json.
type listChecksFile struct {
	// Last is when the last full check started: one that went through
	// every collection without stopping.
	Last time.Time `json:"last"`
	// Stopped is when a check stopped before the end, until a full one
	// ends; zero otherwise.
	Stopped time.Time `json:"stopped,omitzero"`
}

// listChecks checks the downloaded lists, one check at a time. Its methods
// are safe for concurrent use.
type listChecks struct {
	once sync.Once
	file *store.File[listChecksFile]
	// running is set while a check runs. atStart is set from start until
	// the first check runs, or the first look finds the setting off: the
	// catch-up counts listChecksAtStart then, not listChecksEvery.
	running atomic.Bool
	atStart atomic.Bool
	// read reads a collection whole as its page does, and tells whether it
	// asked a service; wait waits, now tells the time, and online tells
	// whether the network answers: App's, unless tests set them. hold says
	// why the downloads themselves wait, as downloads.Status.HoldKind.
	read   func(ctx context.Context, c downloads.Collection, pause func()) (downloads.Collection, []media.Track, bool, error)
	wait   func(ctx context.Context, d time.Duration) error
	now    func() time.Time
	online func(ctx context.Context) bool
	hold   func() string
	// tell tells of what a check found, as a notification.
	tell func(c downloads.Collection, got Synced)

	mu sync.Mutex
	// found are told of each collection a check found tracks added to.
	found []*func(c downloads.Collection, got Synced)
}

// open returns the file of the checks, nil when it can't be read, or an
// app has no data folder.
func (b *listChecks) open(a *App) *store.File[listChecksFile] {
	b.once.Do(func() {
		b.atStart.Store(true)
		if b.read == nil {
			b.read = a.readList
		}
		if b.wait == nil {
			b.wait = sleepCtx
		}
		if b.now == nil {
			b.now = time.Now
		}
		if b.online == nil {
			b.online = func(ctx context.Context) bool { return a.online == nil || a.online.Check(ctx) }
		}
		if b.hold == nil {
			b.hold = func() string { return a.downloads.Status().HoldKind }
		}
		if b.tell == nil {
			b.tell = a.tellListFound
		}
		if a.opts.DataDir == "" {
			return
		}
		f, err := store.Open(filepath.Join(a.opts.DataDir, "listchecks.json"), listChecksFile{})
		if err != nil {
			log.Printf("mixmusic: opening the checks of the downloaded lists: %v", err)
			return
		}
		b.file = f
	})
	return b.file
}

// watchListChecks looks listChecksFirst after start, then every
// listChecksPoll, for a check that is due. Its checks run beside the
// windows and the player, one collection at a time.
func (a *App) watchListChecks() {
	go func() {
		wait := listChecksFirst
		for {
			time.Sleep(wait)
			wait = listChecksPoll
			a.listChecks.tick(context.Background(), a)
			// Set off at the first look, the check isn't waiting for the
			// network: what turns it on later counts 12 hours.
			if s := a.settings.Get(); !s.CheckDownloadedLists || !s.DownloadAdded {
				a.listChecks.atStart.Store(false)
			}
		}
	}()
}

// tick runs a check when one is due and nothing keeps it.
func (b *listChecks) tick(ctx context.Context, a *App) {
	if b.open(a) == nil || b.running.Load() || !b.due(a) || b.blocked(ctx, a) != "" {
		return
	}
	b.check(ctx, a)
}

// due reports whether a check is due: the setting is on, the last full
// check began listChecksEvery ago or more (listChecksAtStart, until the
// first check runs after start), or none did, and one that
// stopped did listChecksRetry ago or more. A time ahead of the clock, as
// a clock set back leaves, counts for none.
func (b *listChecks) due(a *App) bool {
	f := b.open(a)
	if f == nil {
		return false
	}
	set := a.settings.Get()
	if !set.CheckDownloadedLists || !set.DownloadAdded {
		return false
	}
	now, st := b.now(), f.Get()
	if st.Last.After(now) {
		st.Last = time.Time{}
	}
	if st.Stopped.After(now) {
		st.Stopped = time.Time{}
	}
	every := listChecksEvery
	if b.atStart.Load() {
		every = listChecksAtStart
	}
	return now.Sub(st.Last) >= every && (st.Stopped.IsZero() || now.Sub(st.Stopped) >= listChecksRetry)
}

// blocked tells why a check can't go on now, in English for the logs, or
// "" when it can: the settings, a private session, a metered connection
// the downloads don't use, the network gone, and the holds of the
// downloads that keep them waiting: YouTube turning requests down, a full
// disk, a folder that can't be reached.
func (b *listChecks) blocked(ctx context.Context, a *App) string {
	set := a.settings.Get()
	switch {
	case !set.CheckDownloadedLists || !set.DownloadAdded:
		return "it's off"
	case set.Private.On:
		return "a private session is on"
	case a.metered.Load() && !set.DownloadOnMetered:
		return "the connection is metered"
	}
	switch b.hold() {
	case downloads.HoldThrottled:
		return "YouTube is turning down requests"
	case downloads.HoldDisk:
		return "the disk is full"
	case downloads.HoldFolder, downloads.HoldMoving:
		return "the downloads' folder can't be used now"
	case downloads.HoldOffline, downloads.HoldMetered:
		return "the downloads wait for the network"
	}
	if !b.online(ctx) {
		return "the network is gone"
	}
	return ""
}

// check reads the playlists, albums and mixes downloaded, one at a time,
// unless a check runs, and downloads the tracks added to them. It keeps
// when it started, as the last full check, or, when it stopped, as a
// stop.
func (b *listChecks) check(ctx context.Context, a *App) {
	f := b.open(a)
	if f == nil || !b.running.CompareAndSwap(false, true) {
		return
	}
	defer b.running.Store(false)
	started := b.now()
	b.atStart.Store(false)
	svc := &Downloads{a}
	stopped, asked := false, false
	for _, v := range svc.Snapshot().Collections() {
		if v.Kind != "album" && v.Kind != "playlist" && v.Kind != "mix" {
			continue
		}
		if v.Source == media.SourceSpotify && !a.spotify.SignedIn() {
			continue
		}
		if ctx.Err() != nil {
			stopped = true
			break
		}
		if why := b.blocked(ctx, a); why != "" {
			log.Printf("mixmusic: the check of the downloaded lists stops: %s", why)
			stopped = true
			break
		}
		// The collections that asked a service keep apart, so that many
		// of them never ask at once.
		if asked && b.wait(ctx, listGap) != nil {
			stopped = true
			break
		}
		got, err := b.checkOne(ctx, a, svc, v.Collection)
		asked = asked || got
		if busyAnswer(err) {
			log.Printf("mixmusic: checking %s for new songs: %v; the check waits for the next turn", v.ID, err)
			stopped = true
			break
		}
		if err != nil {
			log.Printf("mixmusic: checking %s for new songs: %v", v.ID, err)
		}
	}
	err := f.Update(func(d *listChecksFile) error {
		if stopped {
			d.Stopped = started
		} else {
			d.Last, d.Stopped = started, time.Time{}
		}
		return nil
	})
	if err != nil {
		log.Printf("mixmusic: keeping the check of the downloaded lists: %v", err)
	}
}

// checkOne reads one collection and downloads the tracks added to it. It
// tells whether it asked a service.
func (b *listChecks) checkOne(ctx context.Context, a *App, svc *Downloads, c downloads.Collection) (asked bool, err error) {
	rctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	now, tracks, asked, err := b.read(rctx, c, func() { _ = b.wait(rctx, listPause) })
	if err != nil || len(tracks) == 0 {
		return asked, err
	}
	// The collection as it is now, with its new title and count, in the
	// place of the one downloaded.
	got := svc.SyncAdded(now, tracks)
	if got.Started > 0 || got.Waiting > 0 {
		b.tell(now, got)
	}
	return asked, nil
}

// readList reads a collection downloaded whole, as its page does: an
// album at once, a playlist a page at a time, a mix from MixMusic's
// library. It returns the collection as its page would make it, its
// tracks, and whether it asked a service.
func (a *App) readList(ctx context.Context, c downloads.Collection, pause func()) (downloads.Collection, []media.Track, bool, error) {
	c.Tracks = nil
	switch {
	case c.Kind == "album":
		al, err := (&Catalog{a}).Album(ctx, strings.TrimPrefix(c.ID, "album:"))
		if err != nil {
			return c, nil, true, err
		}
		c.Title, c.Artwork, c.Total = cmp.Or(al.Title, c.Title), al.Artwork, al.TrackCount
		return c, a.downloads.Snapshot().AlbumTracks(al), true, nil
	case c.Kind == "playlist" || c.Kind == "mix":
		id := strings.TrimPrefix(c.ID, "playlist:")
		p, err := a.playlist(ctx, id)
		asked := c.Kind != "mix"
		if err == nil && p.More != "" {
			pause()
			p, err = a.readOn(ctx, p, func(media.Playlist) { pause() })
		}
		if err != nil {
			return c, nil, asked, err
		}
		c.Title, c.Artwork, c.Total = cmp.Or(p.Title, c.Title), p.Artwork, p.TrackCount
		return c, p.Tracks, asked, nil
	}
	return c, nil, false, errors.New("no way to read it")
}

// OnListFound has fn told, from any goroutine, of each collection a check
// found tracks added to, with what it did of them, until cancel: the
// window shows them as its page open does, or tells of those that wait.
func (d *Downloads) OnListFound(fn func(c downloads.Collection, got Synced)) (cancel func()) {
	b := &d.a.listChecks
	f := &fn
	b.mu.Lock()
	b.found = append(b.found, f)
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		for i, g := range b.found {
			if g == f {
				b.found = append(b.found[:i:i], b.found[i+1:]...)
				return
			}
		}
	}
}

// ListPath is the path of the page of c, a collection downloaded.
func ListPath(c downloads.Collection) string {
	if id, ok := strings.CutPrefix(c.ID, "album:"); ok && c.Kind == "album" {
		return "/album/" + url.PathEscape(id)
	}
	return "/playlist/" + url.PathEscape(strings.TrimPrefix(c.ID, "playlist:"))
}

// tellListFound tells of the tracks a check found added to c: the windows
// first, which show them, and, while none is in front, a notification of
// those that wait for the user's word, as Settings › Desktop allows
// notifications. Tracks that started to download need none: the downloads'
// page shows them.
func (a *App) tellListFound(c downloads.Collection, got Synced) {
	b := &a.listChecks
	b.mu.Lock()
	fns := slices.Clone(b.found)
	b.mu.Unlock()
	for _, fn := range fns {
		(*fn)(c, got)
	}
	if got.Waiting == 0 || onPhone || !a.settings.Get().Notifications || a.inFront() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "download-check:" + c.ID, Title: c.Title,
		Body: locales.DownloadSyncWaiting(got.Waiting, c.Title, ByteSize(got.Size))})
	n.OnClick(func() {
		a.showMain()
		a.navigateTo(ListPath(c))
	})
	if err := showNote(n); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
		log.Printf("mixmusic: notification: %v", err)
	}
}
