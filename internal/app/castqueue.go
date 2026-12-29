package app

// The tracks after the one cast, handed to the device ahead, so that it
// goes on to each by itself with no gap (#553). The player tells the cast
// output the entries it moves on to after the current one (player.Queuer),
// and the output keeps the device's queue in step with them: a Google Cast
// device's own queue holds the track that plays and up to 99 after it, a
// renderer the one after it (SetNextAVTransportURI). As the device goes on
// to one by itself, the player follows as at the end of a track, and the
// output takes the player's load of it as what the device plays already.
// A device that turns its queue down, or one of its items, plays one track
// at a time, as before.

import (
	"context"
	"errors"
	"log"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/upnp"
)

// These times are the device's queue's; tests shorten them.
var (
	// castSyncAfter is how long after the entries that come next changed
	// the device's queue is brought in line: changes that come at once go
	// together.
	castSyncAfter = 100 * time.Millisecond
	// castGoOn is how long a device whose item ended may take to tell it
	// went on to the next by itself, before the player moves on instead.
	castGoOn = 3 * time.Second
)

// castQueue is a session on a device with a queue of its own, which plays
// its items one after another by itself, as Google Cast's default media
// receiver (cast.Session).
type castQueue interface {
	LoadQueue(ctx context.Context, items []cast.Media) (cast.MediaStatus, []int, error)
	InsertQueue(ctx context.Context, items []cast.Media) ([]int, error)
	RemoveQueue(ctx context.Context, ids []int) error
}

// castNext is a session that takes the media that plays next ahead, one
// step, as a renderer's SetNextAVTransportURI (upnp.Session).
type castNext interface {
	Next(ctx context.Context, m cast.Media) error
}

// castItem is an item of the device's queue: the device's number of it,
// 0 for a renderer's next, the entry it plays, the stream of that entry as
// the player plays it, whose files the server serves while it is queued,
// and the address and type it was handed as, which an item queued again
// as it changed doesn't keep.
type castItem struct {
	id  int
	uid string
	of  string
	key string
}

// keyOf is what tells the items handed as m apart.
func keyOf(m cast.Media) string {
	return m.URL + "\x00" + m.ContentType + "\x00" + strconv.FormatInt(int64(m.Start), 10)
}

// castFollow is the item of the queue the device went on to by itself, and
// its latest status, until the player loads its entry: failed is set once
// the device couldn't play it.
type castFollow struct {
	item   castItem
	st     cast.MediaStatus
	failed bool
}

// Queue takes in the entries the player moves on to after its current
// one, uid current, as player.Queuer: the device's queue is brought in
// line with them a moment later. A device that went on by itself to an
// entry the player didn't move on to stops.
func (o *castOut) Queue(current string, ahead []player.Ahead) {
	o.mu.Lock()
	o.toldCur, o.toldAhead = current, ahead
	if o.uid == "" && (o.loading || o.media != 0) {
		// The load the player told of after it.
		o.uid = current
	}
	stray := o.followed != nil && o.followed.item.uid != current
	if stray {
		// What it plays tells the player nothing more.
		o.gen++
		o.media, o.idle = 0, true
		o.dropQueue()
	}
	o.mu.Unlock()
	if stray {
		o.serveOnly()
		o.do(func(ctx context.Context) { _ = o.session.Stop(ctx) })
	}
	o.syncSoon()
}

// dropQueue forgets the device's queue, as a load replaces it. o.mu is
// held.
func (o *castOut) dropQueue() {
	o.items, o.cur, o.next, o.followed = nil, 0, castItem{}, nil
	if o.goOn != nil {
		o.goOn.Stop()
		o.goOn = nil
	}
}

// syncSoon brings the device's queue in line after castSyncAfter, unless
// that is due already.
func (o *castOut) syncSoon() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.syncDue || o.closed {
		return
	}
	o.syncDue = true
	time.AfterFunc(castSyncAfter, func() { o.do(o.sync) })
}

// sync brings the device's queue in line with the entries the player moves
// on to after the one the device plays: the part that still matches
// stays, and the rest is replaced. It waits while the device plays
// another entry than the player's, until its load.
func (o *castOut) sync(ctx context.Context) {
	o.mu.Lock()
	o.syncDue = false
	if o.closed || o.loading || o.idle || o.media == 0 || o.noQueue || o.followed != nil || o.uid == "" || o.uid != o.toldCur {
		o.mu.Unlock()
		return
	}
	gen, ahead, items, cur := o.gen, o.toldAhead, slices.Clone(o.items), o.cur
	o.mu.Unlock()
	switch s := o.session.(type) {
	case castQueue:
		o.syncQueue(ctx, s, gen, items, cur, ahead)
	case castNext:
		o.syncNext(ctx, s, gen, ahead)
	}
}

// syncQueue brings a device's own queue, items, which plays the item cur,
// in line with the entries ahead: the items it played go, as do those
// after the first that no longer matches, and the entries from there are
// added.
func (o *castOut) syncQueue(ctx context.Context, s castQueue, gen int, items []castItem, cur int, ahead []player.Ahead) {
	at := slices.IndexFunc(items, func(it castItem) bool { return it.id == cur })
	if at < 0 {
		return
	}
	want, medias := o.wanted(ahead)
	var gone []int
	for _, it := range items[:at] {
		gone = append(gone, it.id)
	}
	after := items[at+1:]
	k := 0
	for k < len(after) && k < len(want) && after[k].uid == want[k].uid && after[k].key == want[k].key {
		k++
	}
	for _, it := range after[k:] {
		gone = append(gone, it.id)
	}
	add := want[k:]
	if len(gone) == 0 && len(add) == 0 {
		return
	}
	if err := s.RemoveQueue(ctx, gone); err != nil {
		o.queueFailed(err)
		return
	}
	var ids []int
	var err error
	if len(add) > 0 {
		o.mu.Lock()
		o.inserting = true
		o.mu.Unlock()
		ids, err = s.InsertQueue(ctx, medias[k:])
	}
	o.mu.Lock()
	if o.gen == gen {
		o.items = slices.DeleteFunc(o.items, func(it castItem) bool { return slices.Contains(gone, it.id) })
		for i, id := range ids {
			add[i].id = id
			o.items = append(o.items, add[i])
		}
	}
	o.mu.Unlock()
	if err != nil {
		o.queueFailed(err)
	}
	o.release()
	o.serveOnly()
}

// holdBack keeps st, a status the device told while items are added to
// its queue, until their numbers are known, and reports whether it kept
// it. The device holds the items before MixMusic hears their numbers, and
// may go on to one meanwhile, as the one before ends: told of an item it
// doesn't know, the output would take the end of the one before for the
// end of the queue, and the player would load the entry after it again,
// though the device went on to it, or failed it.
func (o *castOut) holdBack(st cast.MediaStatus) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.inserting {
		return false
	}
	o.held = append(o.held, st)
	return true
}

// release takes in the statuses held back while items were added, in the
// order the device told them, now that their numbers are known: those it
// tells meanwhile wait their turn.
func (o *castOut) release() {
	for {
		o.mu.Lock()
		if len(o.held) == 0 {
			o.inserting = false
			o.mu.Unlock()
			return
		}
		st := o.held[0]
		o.held = o.held[1:]
		o.mu.Unlock()
		o.status(st)
	}
}

// syncNext hands a renderer the entry after the one it plays, unless it
// has it: one that starts elsewhere than at its start it can't take.
func (o *castOut) syncNext(ctx context.Context, s castNext, gen int, ahead []player.Ahead) {
	want, medias := o.wanted(ahead[:min(len(ahead), 1)])
	if len(want) == 0 || medias[0].Start > 0 {
		return
	}
	o.mu.Lock()
	has := o.next.uid == want[0].uid && o.next.key == want[0].key
	o.mu.Unlock()
	if has {
		return
	}
	if err := s.Next(ctx, medias[0]); err != nil {
		log.Printf("mixmusic: the cast device didn't take the next track ahead: %v", err)
		if f := (*upnp.Fault)(nil); errors.As(err, &f) {
			// It turned it down: it plays one track at a time.
			o.mu.Lock()
			o.noQueue = true
			o.mu.Unlock()
		}
		return
	}
	o.mu.Lock()
	if o.gen == gen {
		o.next = want[0]
	}
	o.mu.Unlock()
	o.serveOnly()
}

// queueFailed takes in the device failing a change of its queue: it plays
// one track at a time from then on, as the queue it holds may not be the
// one MixMusic knows.
func (o *castOut) queueFailed(err error) {
	log.Printf("mixmusic: the cast device's queue failed, and it plays one track at a time: %v", err)
	o.mu.Lock()
	o.noQueue = true
	o.mu.Unlock()
}

// queueRefused reports whether err, of a queue's load, is the device
// turning the queue down, rather than the track it was to play first: the
// track loads alone then.
func queueRefused(err error) bool {
	var re *cast.RequestError
	if errors.As(err, &re) {
		return re.Type != "LOAD_FAILED" && re.Type != "LOAD_CANCELLED"
	}
	return errors.Is(err, cast.ErrQueueIDs)
}

// loadQueue loads m, the stream of the entry first, as the first item of
// the device's queue, with the entries ahead after it as far as one
// message holds them, on a device that queues; the rest are added once it
// plays (sync). A device that doesn't, or turned its queue down, loads m
// alone, as before. It returns the device's items, the one that plays
// first.
func (o *castOut) loadQueue(ctx context.Context, m cast.Media, first castItem, ahead []player.Ahead) (cast.MediaStatus, []castItem, error) {
	o.mu.Lock()
	no := o.noQueue
	o.mu.Unlock()
	q, ok := o.session.(castQueue)
	if !ok || no {
		st, err := o.session.Load(ctx, m)
		return st, nil, err
	}
	if !m.Autoplay {
		// A track to wait paused loads alone, as before: the entries after
		// it join the queue the load makes, as the device tells its item.
		st, err := o.session.Load(ctx, m)
		if err != nil || st.Item == 0 {
			return st, nil, err
		}
		first.id, first.key = st.Item, keyOf(m)
		return st, []castItem{first}, nil
	}
	want, medias := o.wanted(ahead)
	first.key = keyOf(m)
	items := append([]castItem{first}, want...)
	st, ids, err := q.LoadQueue(ctx, append([]cast.Media{m}, medias...))
	if err == nil {
		items = items[:len(ids)]
		for i, id := range ids {
			items[i].id = id
		}
		return st, items, nil
	}
	if !queueRefused(err) {
		return st, nil, err
	}
	o.queueFailed(err)
	st, err = o.session.Load(ctx, m)
	return st, nil, err
}

// wanted returns the device's items of the entries ahead, with the media
// each is handed as: up to the first that doesn't cast, or that may once
// its recording is found (castAhead).
func (o *castOut) wanted(ahead []player.Ahead) ([]castItem, []cast.Media) {
	if o.castable == nil {
		return nil, nil
	}
	var items []castItem
	var medias []cast.Media
	for _, a := range ahead {
		rawURL, ok := o.castable(a.Track)
		if !ok {
			break
		}
		path, contentType, err := o.pick(rawURL)
		if err != nil {
			break
		}
		u, _ := url.Parse(rawURL)
		m := cast.Media{URL: o.served(path) + query(u), ContentType: contentType, Start: a.Start, Autoplay: true}
		o.describe(&m, a.Track, rawURL)
		items = append(items, castItem{uid: a.UID, of: rawURL, key: keyOf(m)})
		medias = append(medias, m)
	}
	return items, medias
}

// movedOn takes in st telling the device plays an item of its queue after
// the one it played, which it went on to by itself: the player moves on as
// at the end of a track, and its load of that entry takes in what the
// device plays (adopt). Its Unload stops nothing meanwhile. o.mu is held.
func (o *castOut) movedOn(st cast.MediaStatus) bool {
	if st.Item == 0 || st.Item == o.cur {
		return false
	}
	at := slices.IndexFunc(o.items, func(it castItem) bool { return it.id == st.Item })
	if at < 0 || at <= slices.IndexFunc(o.items, func(it castItem) bool { return it.id == o.cur }) {
		return false
	}
	o.cur = st.Item
	o.followed = &castFollow{item: o.items[at], st: st, failed: st.State == cast.Idle && st.IdleReason == cast.Failed}
	o.idle, o.playing, o.buffering = true, false, true
	if o.goOn != nil {
		o.goOn.Stop()
		o.goOn = nil
	}
	return true
}

// waitsToGoOn reports whether st, the end of the item that plays, is to
// wait for the device to tell it went on to the next item of its queue, as
// it does by itself: until castGoOn, after which it ended. o.mu is held.
func (o *castOut) waitsToGoOn(st cast.MediaStatus) bool {
	if st.State != cast.Idle || st.IdleReason != cast.Finished || o.noQueue || st.Item != 0 && st.Item != o.cur {
		return false
	}
	at := slices.IndexFunc(o.items, func(it castItem) bool { return it.id == o.cur })
	if at < 0 || at+1 >= len(o.items) {
		return false
	}
	if o.goOn == nil {
		gen, cur := o.gen, o.cur
		o.goOn = time.AfterFunc(castGoOn, func() {
			o.mu.Lock()
			late := !o.closed && o.gen == gen && o.cur == cur && o.followed == nil
			o.goOn = nil
			o.mu.Unlock()
			if late {
				o.take(st)
			}
		})
	}
	return true
}

// adopt takes the load of rawURL, as cue asks, as that of the entry the
// device went on to by itself, which it plays already: it isn't loaded
// again, nor started over. Only the speed of the entry's kind is sent
// again. One the device couldn't play loads as before, and the device
// plays one track at a time from then on.
func (o *castOut) adopt(rawURL string, cue audio.Cue) bool {
	o.mu.Lock()
	f := o.followed
	if f == nil || o.closed || f.item.uid != o.toldCur {
		o.mu.Unlock()
		return false
	}
	if f.failed {
		o.noQueue = true
		o.mu.Unlock()
		log.Printf("mixmusic: the cast device couldn't play the track it went on to, and plays one track at a time")
		return false
	}
	o.followed = nil
	o.gen++
	o.loading, o.idle = false, false
	o.uid = f.item.uid
	o.loadedURL, o.loadedCue, o.at = rawURL, cue, cue.Start
	o.wantPlay = cue.Autoplay
	st := f.st
	o.mu.Unlock()
	o.serveOnly()
	o.native(true)
	o.take(st)
	o.do(func(ctx context.Context) {
		if cue.Speed > 0 && cue.Speed != st.Rate {
			if err := o.session.SetRate(ctx, cue.Speed); err != nil {
				log.Printf("mixmusic: the cast device didn't take the speed %v: %v", cue.Speed, err)
			}
		}
		if !cue.Autoplay {
			o.command(o.session.Pause(ctx))
		}
	})
	o.syncSoon()
	return true
}

// describe gives m what the device's screen shows of t, the track of the
// stream of: its cover too, online, or served by MixMusic for a song on
// this computer or a track of the user's music server (art).
func (o *castOut) describe(m *cast.Media, t media.Track, of string) {
	m.Title, m.Artist, m.Image = t.Title, t.ArtistNames(), coverOf(t)
	if m.Image == "" && o.art != nil {
		m.Image = o.art(t, of)
	}
	if t.Album != nil {
		m.Album = t.Album.Name
	}
	m.Duration = time.Duration(t.DurationMs) * time.Millisecond
}

// serveOnly has the server serve the files of the stream cast and of those
// queued on the device after it alone.
func (o *castOut) serveOnly() {
	if o.keep == nil {
		return
	}
	o.mu.Lock()
	of := []string{o.loadedURL, o.next.of}
	for _, it := range o.items {
		of = append(of, it.of)
	}
	if o.followed != nil {
		of = append(of, o.followed.item.of)
	}
	if o.went != "" {
		of = append(of, o.went)
	}
	o.mu.Unlock()
	o.keep(of...)
}

// pick returns the path a cast device fetches a stream's audio at, past
// its server's token, and its type: by the device's own formats (source),
// or, on Google Cast, the stream's own.
func (o *castOut) pick(rawURL string) (string, string, error) {
	if o.source != nil {
		return o.source(rawURL)
	}
	videoID, surround, err := videoOf(rawURL)
	if err != nil {
		return "", "", err
	}
	u, _ := url.Parse(rawURL)
	return u.Path, o.contentType(videoID, surround), nil
}

var _ player.Queuer = (*castOut)(nil)
