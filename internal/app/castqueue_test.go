package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/cast/casttest"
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
func TestCastQueueFollows(t *testing.T) {
	dev := casttest.New(t)
	a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
	st := a.settings.Get()
	st.PodcastSpeed = 1.5
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	tracks := castTracks("a", "e", "b")
	tracks[1].Episode = &media.Episode{Show: media.Ref{Name: "Show"}}
	p.PlayTracks(tracks, 0)
	castOn(t, a, p, dev)
	queued(t, dev, "all queued", "a", "e", "b")
	if dev.Count("SET_PLAYBACK_RATE") != 0 {
		t.Error("a song at its own speed got a speed")
	}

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

// finder is a YouTube Music search of tests, which finds what fn returns.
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
