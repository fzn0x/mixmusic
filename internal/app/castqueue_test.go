package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/cast/casttest"
	"github.com/fzn0x/mixmusic/internal/fcast"
	"github.com/fzn0x/mixmusic/internal/fcast/fcasttest"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// castOn casts what p plays to dev, found by a, and waits for it to play
// there.
func castOn(t *testing.T, a *App, p *player.Player, dev *casttest.Device) {
	t.Helper()
	a.browseCast()
	waitPlayer(t, p, "playing on the computer", func(s player.State) bool { return s.Playing && !s.Loading })
	if err := (&Player{a}).Cast(context.Background(), dev.ID); err != nil {
		t.Fatal(err)
	}
	waitPlayer(t, p, "playing on the device", func(s player.State) bool { return s.Remote && s.Playing && !s.Loading })
}

func castTracks(ids ...string) []media.Track {
	var out []media.Track
	for _, id := range ids {
		out = append(out, castTrack(strings.Repeat(id, 11)))
	}
	return out
}

// queued is waitQueue of videos of one letter each.
func queued(t *testing.T, dev *casttest.Device, what string, letters ...string) {
	t.Helper()
	var ids []string
	for _, l := range letters {
		ids = append(ids, strings.Repeat(l, 11))
	}
	waitQueue(t, dev, what, 0, ids...)
}

// inStep waits for the cast under way to know the numbers of all the items
// of the device's queue. MixMusic asks for them after it adds items: a
// track that ends before the device takes the question moves it on, to a
// media session of its next item or idle between items, and it turns the
// question down.
func inStep(t *testing.T, a *App, dev *casttest.Device) {
	t.Helper()
	ok := func() bool {
		urls, _ := dev.Queue()
		a.cast.mu.Lock()
		c := a.cast.active
		a.cast.mu.Unlock()
		if c == nil {
			return false
		}
		c.out.mu.Lock()
		defer c.out.mu.Unlock()
		return !c.out.syncDue && !c.out.inserting && len(c.out.items) == len(urls)
	}
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			urls, _ := dev.Queue()
			t.Fatalf("the cast never knew the numbers of the %d items of the device's queue", len(urls))
		}
	}
}

// playingOn waits for the player to play the video of letter on the device.
func playingOn(t *testing.T, p *player.Player, letter string) {
	t.Helper()
	waitPlayer(t, p, letter+" on the device", func(s player.State) bool {
		cur, _ := s.Current()
		return s.Remote && cur.Track.ID == "yt:"+strings.Repeat(letter, 11) && s.Playing && !s.Loading
	})
}

// TestCastQueueInStep keeps the device's queue in step with the player's:
// a track taken out leaves those before it queued, repeat one queues the
// track again, repeat all goes round the queue, a track added joins at the
// end, and a shuffle queues its new order.
func TestCastQueueInStep(t *testing.T) {
	dev := casttest.New(t)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	p.PlayTracks(castTracks("a", "b", "c", "d", "e"), 0)
	castOn(t, a, p, dev)
	queued(t, dev, "all queued", "a", "b", "c", "d", "e")

	p.RemoveAt(2)
	queued(t, dev, "c out", "a", "b", "d", "e")
	if rm := dev.Wait(t, "QUEUE_REMOVE", 1); len(rm.Payload["itemIds"].([]any)) != 3 {
		t.Errorf("removed %v: b matches still", rm.Payload)
	}
	p.SetRepeat(player.RepeatOne)
	queued(t, dev, "a again", "a", "a", "a", "a")
	p.SetRepeat(player.RepeatAll)
	queued(t, dev, "round the queue", "a", "b", "d", "e", "a")
	p.SetRepeat(player.RepeatOff)
	p.Enqueue(castTracks("f"))
	queued(t, dev, "f added", "a", "b", "d", "e", "f")
	p.SetShuffle(true)
	waitPlayer(t, p, "shuffled", func(s player.State) bool { return s.Shuffle })
	s := p.State()
	letters := []string{"a"}
	for _, it := range s.Queue[s.Index+1:] {
		letters = append(letters, it.Track.ID[len("yt:"):len("yt:")+1])
	}
	queued(t, dev, "the shuffled order", letters...)
	if n := loads(dev); n != 1 {
		t.Errorf("%d loads: the queue's changes loaded it again", n)
	}
}

// TestCastQueueFollows follows the device as it goes on by itself: the
// player shows the track it plays, without loading it again, and sends
// the speed of its kind again, as an episode plays at podcasts' speed.
// The device plays the speed set, in no sound mood.
func TestCastQueueFollows(t *testing.T) {
	dev := casttest.New(t)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	st := a.settings.Get()
	st.PodcastSpeed = 1.5
	st.SoundMood.Mood = settings.MoodSlowed
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	p.SettingsChanged(st)
	tracks := castTracks("a", "e", "b")
	tracks[1].Episode = &media.Episode{Show: media.Ref{Name: "Show"}}
	p.PlayTracks(tracks, 0)
	castOn(t, a, p, dev)
	queued(t, dev, "all queued", "a", "e", "b")
	if dev.Count("SET_PLAYBACK_RATE") != 0 {
		t.Error("a song at its own speed got a speed")
	}

	inStep(t, a, dev)
	dev.Finish()
	playingOn(t, p, "e")
	if rate := dev.Wait(t, "SET_PLAYBACK_RATE", 1); rate.Float("playbackRate") != 1.5 {
		t.Errorf("the episode plays at %v", rate.Payload)
	}
	queued(t, dev, "a played, out of the queue", "e", "b")
	dev.GoOn()
	playingOn(t, p, "b")
	if rate := dev.Wait(t, "SET_PLAYBACK_RATE", 2); rate.Float("playbackRate") != 1 {
		t.Errorf("the song after it plays at %v", rate.Payload)
	}
	if s := p.State(); s.Mood != settings.MoodOff || s.Speed != 1 {
		t.Errorf("the song on the device in %q at %v", s.Mood, s.Speed)
	}
	if n := loads(dev); n != 1 {
		t.Errorf("%d loads: a track the device went on to loaded again", n)
	}
}

// TestCastQueueRepeatOne plays the track again and again on repeat one,
// as the device goes on to it, and keeps it queued.
func TestCastQueueRepeatOne(t *testing.T) {
	dev := casttest.New(t)
	dev.SessionPerItem()
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	p.SetRepeat(player.RepeatOne)
	p.PlayTracks(castTracks("a", "b"), 0)
	castOn(t, a, p, dev)
	queued(t, dev, "a queued again", "a", "a", "a", "a")
	inStep(t, a, dev)
	dev.Finish()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		urls, cur := dev.Queue()
		if cur == 0 && len(urls) == 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the device holds %q at %d", urls, cur)
		}
	}
	playingOn(t, p, "a")
	if s := p.State(); s.Index != 0 || loads(dev) != 1 {
		t.Errorf("at %d after %d loads", s.Index, loads(dev))
	}
}

// TestCastQueueItemFails plays one track at a time from a track of the
// queue the device couldn't play: the player loads it by itself, and the
// ones after it, as each ends.
func TestCastQueueItemFails(t *testing.T) {
	dev := casttest.New(t)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	p.PlayTracks(castTracks("a", "b", "c"), 0)
	castOn(t, a, p, dev)
	queued(t, dev, "all queued", "a", "b", "c")
	inStep(t, a, dev)
	dev.FailNext()
	dev.Finish()
	if load := dev.Wait(t, "LOAD", 1); !strings.HasSuffix(load.Media()["contentId"].(string), "/yt/bbbbbbbbbbb") {
		t.Errorf("loaded %v", load.Payload)
	}
	playingOn(t, p, "b")
	inserts := dev.Count("QUEUE_INSERT")
	dev.Finish()
	if load := dev.Wait(t, "LOAD", 2); !strings.HasSuffix(load.Media()["contentId"].(string), "/yt/ccccccccccc") {
		t.Errorf("loaded %v", load.Payload)
	}
	if dev.Count("QUEUE_INSERT") != inserts || dev.Count("QUEUE_LOAD") != 1 {
		t.Error("queued on a device that failed a track of its queue")
	}
}

// TestCastQueueItemFailsUnnumbered plays one track at a time from a track
// the device couldn't play, though it went on to it before it told its
// number, as the one before ended: what it told meanwhile waits for the
// number, rather than the end of the one before being taken for the end of
// the queue, and the queue loaded again.
func TestCastQueueItemFailsUnnumbered(t *testing.T) {
	dev := casttest.New(t)
	// The first answer numbers a, which loads alone; the second b and c,
	// added after it.
	release := dev.HoldItemIDs(t, 2)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	p.PlayTracks(castTracks("a", "b", "c"), 0)
	castOn(t, a, p, dev)
	queued(t, dev, "all queued", "a", "b", "c")
	if dev.Count("QUEUE_INSERT") != 1 {
		t.Fatal("b and c loaded with a: no number of theirs waits")
	}
	dev.FailNext()
	dev.Finish()
	release()
	if load := dev.Wait(t, "LOAD", 1); !strings.HasSuffix(load.Media()["contentId"].(string), "/yt/bbbbbbbbbbb") {
		t.Errorf("loaded %v", load.Payload)
	}
	playingOn(t, p, "b")
	if n := dev.Count("QUEUE_LOAD"); n != 1 {
		t.Errorf("%d queues loaded: the device's end of a was taken for the end of its queue", n)
	}
}

// TestCastingOneAtATime plays on a device that turns its queue down one
// track at a time: it loads each, as the one before ends.
func TestCastingOneAtATime(t *testing.T) {
	dev := casttest.New(t)
	dev.RefuseQueues()
	r := casttest.NewResponder(t, dev.Entry())
	a, p, _ := newCastApp(t, r)
	a.browseCast()
	p.PlayTracks([]media.Track{castTrack("aaaaaaaaaaa"), castTrack("bbbbbbbbbbb"), castTrack("ccccccccccc")}, 0)
	waitPlayer(t, p, "a on the computer", func(s player.State) bool { return s.Playing && !s.Loading })
	if err := (&Player{a}).Cast(context.Background(), dev.ID); err != nil {
		t.Fatal(err)
	}
	if load := dev.Wait(t, "LOAD", 1); !strings.HasSuffix(load.Media()["contentId"].(string), "/yt/aaaaaaaaaaa") {
		t.Errorf("loaded %v", load.Payload)
	}
	waitPlayer(t, p, "a on the device", func(s player.State) bool { return s.Remote && s.Playing && !s.Loading })
	p.Next()
	if next := dev.Wait(t, "LOAD", 2); !strings.HasSuffix(next.Media()["contentId"].(string), "/yt/bbbbbbbbbbb") {
		t.Errorf("next loaded %v", next.Payload)
	}
	waitPlayer(t, p, "b on the device", func(s player.State) bool {
		cur, _ := s.Current()
		return cur.Track.ID == "yt:bbbbbbbbbbb" && s.Playing && !s.Loading
	})
	dev.Finish()
	if next := dev.Wait(t, "LOAD", 3); !strings.HasSuffix(next.Media()["contentId"].(string), "/yt/ccccccccccc") {
		t.Errorf("after the end loaded %v", next.Payload)
	}
	if n := dev.Count("QUEUE_LOAD"); n != 1 {
		t.Errorf("asked for a queue %d times; it turned the first down", n)
	}
}

// loads counts the loads the device got, of a track or a queue.
func loads(dev *casttest.Device) int { return dev.Count("LOAD") + dev.Count("QUEUE_LOAD") }

// waitQueue waits for the device's queue to hold the videos ids, the one
// at cur playing.
func waitQueue(t *testing.T, dev *casttest.Device, what string, cur int, ids ...string) {
	t.Helper()
	ok := func() bool {
		urls, at := dev.Queue()
		if at != cur || len(urls) != len(ids) {
			return false
		}
		for i, u := range urls {
			if !strings.HasSuffix(u, "/yt/"+ids[i]) {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			urls, at := dev.Queue()
			t.Fatalf("%s didn't happen: the device holds %q, at %d", what, urls, at)
		}
	}
}

// TestCastingQueueToFCast queues the tracks after the one cast on a v4
// receiver, which goes on to the next by itself: the player follows it
// there, without loading it again.
func TestCastingQueueToFCast(t *testing.T) {
	fake := fcasttest.New(t, fcasttest.Options{Name: "Bedroom TV"})
	mdns := fake.Responder(t)
	a, p := newFarApp(t, func(o *Options) {
		o.FCastBrowse = func(ctx context.Context) ([]fcast.Receiver, error) {
			return fcast.Browse(ctx, fcast.BrowseOptions{To: mdns, From: "127.0.0.1:0", Wait: 200 * time.Millisecond})
		}
	})
	youtubeAAC(a, audioServer(t))
	svc := &Player{a}
	a.browseCast()
	p.PlayTracks([]media.Track{castTrack("aaaaaaaaaaa"), castTrack("bbbbbbbbbbb"), castTrack("ccccccccccc")}, 0)
	waitPlayer(t, p, "playing", func(s player.State) bool { return s.Playing && !s.Loading })
	if err := svc.Cast(context.Background(), svc.CastDevices()[0].ID); err != nil {
		t.Fatal(err)
	}
	waitPlayer(t, p, "on the receiver", func(s player.State) bool { return s.Remote && s.Playing && !s.Loading })
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		urls, cur := fake.Queue()
		if len(urls) == 3 && cur == 0 && strings.HasSuffix(urls[2], "/yt/ccccccccccc.webm") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the receiver holds %q at %d", urls, cur)
		}
	}
	fake.GoOn(false)
	waitPlayer(t, p, "b on the receiver", func(s player.State) bool {
		c, _ := s.Current()
		return c.Track.ID == "yt:bbbbbbbbbbb" && s.Playing && !s.Loading
	})
	if n := len(slices.DeleteFunc(fake.Messages(), func(m fcasttest.Message) bool { return m.Kind != "Load" })); n != 1 {
		t.Errorf("%d loads: the track the receiver went on to loaded again", n)
	}
}

// TestCastQueueStopsWhereItCant queues no track after one that doesn't
// cast: a song beyond the device's bounds, a Spotify track whose
// recording isn't found yet, until it is, and one a Spotify device plays.
func TestCastQueueStopsWhereItCant(t *testing.T) {
	dev := casttest.New(t)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	st := a.settings.Get()
	st.SpotifyPlayback = settings.SpotifyPlaybackMatch
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	p.SettingsChanged(st)
	found := make(chan struct{})
	rec := castTrack("sssssssssss")
	a.matcher.YouTube = finder(func(ctx context.Context) ([]media.Item, error) {
		select {
		case <-found:
			return []media.Item{{Kind: media.ItemTrack, Track: &rec}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	spotify := media.Track{ID: "spotify:track1", Source: media.SourceSpotify, Title: rec.Title, Artists: rec.Artists,
		DurationMs: rec.DurationMs}
	p.PlayTracks(append(castTracks("a", "b"), spotify, castTrack("ccccccccccc")), 0)
	castOn(t, a, p, dev)
	queued(t, dev, "up to the Spotify track", "a", "b")
	close(found)
	queued(t, dev, "its recording found", "a", "b", "s", "c")
}

// finder is a YouTube Music search of tests, which finds what it returns.
type finder func(ctx context.Context) ([]media.Item, error)

func (f finder) Search(ctx context.Context, _ string, _ youtube.Filter) ([]media.Item, error) {
	return f(ctx)
}

// TestCastOutWanted hands the device the entries ahead up to the first
// that doesn't cast.
func TestCastOutWanted(t *testing.T) {
	o, _, _ := newTestOut(t)
	o.castable = func(t media.Track) (string, bool) {
		_, id, _ := media.ParseID(t.ID)
		return streamURL(id), id != "lllllllllll"
	}
	items, medias := o.wanted([]player.Ahead{{UID: "1", Track: castTrack("aaaaaaaaaaa")},
		{UID: "2", Track: castTrack("bbbbbbbbbbb"), Start: time.Minute}, {UID: "3", Track: castTrack("lllllllllll")},
		{UID: "4", Track: castTrack("ccccccccccc")}})
	if len(items) != 2 || items[1].uid != "2" || medias[1].Start != time.Minute || medias[0].Title != "Song aaaaaaaaaaa" ||
		!slices.Equal([]string{medias[0].URL, medias[1].URL}, []string{"http://lan/yt/aaaaaaaaaaa", "http://lan/yt/bbbbbbbbbbb"}) {
		t.Errorf("wanted %+v %+v", items, medias)
	}
	if queueRefused(&cast.RequestError{Type: "LOAD_FAILED"}) || !queueRefused(&cast.RequestError{Type: "INVALID_REQUEST"}) ||
		!queueRefused(cast.ErrQueueIDs) {
		t.Error("a failed track taken for a queue turned down, or the other way")
	}
}

// queueFake is a fakeSession with a queue of its own, which numbers the
// items it's handed from 1.
type queueFake struct {
	*fakeSession
	ids int
}

func (q *queueFake) LoadQueue(ctx context.Context, items []cast.Media) (cast.MediaStatus, []int, error) {
	st, err := q.fakeSession.Load(ctx, items[0])
	q.record("queue %d", len(items))
	return st, q.number(len(items)), err
}

func (q *queueFake) InsertQueue(_ context.Context, items []cast.Media) ([]int, error) {
	q.record("insert %d", len(items))
	return q.number(len(items)), nil
}

func (q *queueFake) RemoveQueue(_ context.Context, ids []int) error {
	q.record("remove %v", ids)
	return nil
}

func (q *queueFake) number(n int) []int {
	q.mu.Lock()
	defer q.mu.Unlock()
	var ids []int
	for range n {
		q.ids++
		ids = append(ids, q.ids)
	}
	return ids
}

// TestCastOutFollows takes the player's load of the entry the device went
// on to by itself as what the device plays, and stops the device that went
// on to one the player didn't move on to.
func TestCastOutFollows(t *testing.T) {
	ev := &heardEvents{}
	q := &queueFake{fakeSession: &fakeSession{volume: cast.Volume{Level: 0.5}}}
	o := newCastOut(ev)
	o.served = func(path string) string { return "http://lan" + path }
	o.fetched = func() int64 { return 0 }
	o.contentType = func(string, bool) string { return "audio/webm" }
	o.castable = func(t media.Track) (string, bool) {
		_, id, _ := media.ParseID(t.ID)
		return streamURL(id), true
	}
	o.start(q)
	t.Cleanup(o.close)
	ahead := func(letters ...string) []player.Ahead {
		var out []player.Ahead
		for _, l := range letters {
			out = append(out, player.Ahead{UID: l, Track: castTrack(strings.Repeat(l, 11)), Speed: 1})
		}
		return out
	}
	o.Queue("a", ahead("b", "c"))
	o.Load(streamURL("aaaaaaaaaaa"), audio.Cue{Autoplay: true})
	q.wait(t, "queue 3")
	ev.wait(t, "playing true")

	// The device goes on to b: the player hears the end of a, moves on to b
	// and loads it, which the device plays already.
	o.onMedia(cast.MediaStatus{Session: 1, State: cast.Playing, Item: 2, Rate: 1, At: time.Now()})
	ev.wait(t, "ended")
	o.Unload()
	o.Queue("b", ahead("c"))
	o.Load(streamURL("bbbbbbbbbbb"), audio.Cue{Autoplay: true, Speed: 1.25})
	q.wait(t, "rate 1.25")
	q.wait(t, "remove [1]")
	if q.has("stop") || strings.Count(strings.Join(q.copyCalls(), ","), "load") != 1 {
		t.Errorf("b loaded again: %q", q.copyCalls())
	}

	// It goes on to c, but the player went elsewhere: it stops there.
	o.onMedia(cast.MediaStatus{Session: 1, State: cast.Playing, Item: 3, Rate: 1, At: time.Now()})
	for deadline := time.Now().Add(5 * time.Second); strings.Count(strings.Join(ev.all(), ","), "ended") < 2; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not told the end of b: %q", ev.all())
		}
	}
	o.Unload()
	o.Queue("d", nil)
	q.wait(t, "stop")
	o.Load(streamURL("ddddddddddd"), audio.Cue{Autoplay: true})
	q.wait(t, "load http://lan/yt/ddddddddddd 0s true")
}

// TestCastQueuePaused loads a track to wait paused alone, as before, and
// queues the tracks after it in the queue that load makes.
func TestCastQueuePaused(t *testing.T) {
	dev := casttest.New(t)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	p.PlayTracks(castTracks("a", "b", "c"), 0)
	a.browseCast()
	waitPlayer(t, p, "playing on the computer", func(s player.State) bool { return s.Playing && !s.Loading })
	p.Pause()
	waitPlayer(t, p, "paused", func(s player.State) bool { return !s.Playing })
	if err := (&Player{a}).Cast(context.Background(), dev.ID); err != nil {
		t.Fatal(err)
	}
	if load := dev.Wait(t, "LOAD", 1); load.Payload["autoplay"] != false {
		t.Errorf("loaded %v", load.Payload)
	}
	queued(t, dev, "the tracks after a queued", "a", "b", "c")
	if _, state, _, _ := dev.Media(); state != "PAUSED" || dev.Count("QUEUE_LOAD") != 0 {
		t.Errorf("the device %s, with %d queues loaded", state, dev.Count("QUEUE_LOAD"))
	}
}

// TestCastAheadOwnServer queues no track of the user's own music server,
// which doesn't cast, nor looks for its recording.
func TestCastAheadOwnServer(t *testing.T) {
	a := newQuietApp(t, nil)
	searched := false
	a.matcher.YouTube = finder(func(context.Context) ([]media.Item, error) {
		searched = true
		return nil, nil
	})
	ahead := a.castAhead(newCastOut(&heardEvents{}))
	if _, ok := ahead(media.Track{ID: media.ID(media.SourceServer, "42"), Source: media.SourceServer, Title: "Song"}); ok {
		t.Error("a track of the music server cast ahead")
	}
	if url, ok := ahead(castTrack("aaaaaaaaaaa")); !ok || url != streamURL("aaaaaaaaaaa") {
		t.Errorf("a YouTube Music track ahead at %q, %v", url, ok)
	}
	time.Sleep(50 * time.Millisecond)
	if searched {
		t.Error("looked for the recording of a track of the music server")
	}
}
