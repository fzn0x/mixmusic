package app

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/player"
)

// carTrack is a YouTube track of the car's tests.
func carTrack(id, title string) media.Track {
	return media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: title,
		Artists: []media.Ref{{Name: "M83"}, {Name: "Zola Jesus"}}, Album: &media.Ref{Name: "Hurry Up"}}
}

// TestCarBrowse lists on the car's screen the entries after the current
// one, in the queue's order, but for those the queue passes over, by their
// UID and their track's ID, the tracks played last by their ID, with their
// artists and album, and the current entry (#1919).
func TestCarBrowse(t *testing.T) {
	a, b, c, d := carTrack("a", "A"), carTrack("b", "B"), carTrack("c", "C"), carTrack("d", "D")
	st := player.State{Index: 1, Queue: []player.Item{
		{UID: "1", Track: a}, {UID: "2", Track: b}, {UID: "3", Track: c, Skip: "disliked"}, {UID: "4", Track: d}, {UID: "5", Track: a},
	}}
	got := carBrowse(st, []media.Track{b, a})
	if got.UpNextName != "Up next" || got.RecentName != "Recently played" {
		t.Errorf("names %q and %q", got.UpNextName, got.RecentName)
	}
	ids := func(items []nowplaying.BrowseItem) (out []string) {
		for _, it := range items {
			out = append(out, it.ID)
		}
		return out
	}
	q := func(uid, track string) string { return "q:" + carRun + ":" + uid + ":yt:" + track }
	if want := []string{q("4", "d"), q("5", "a")}; !slices.Equal(ids(got.UpNext), want) {
		t.Errorf("up next %q, want %q", ids(got.UpNext), want)
	}
	if want := []string{"r:yt:b", "r:yt:a"}; !slices.Equal(ids(got.Recent), want) {
		t.Errorf("recent %q, want %q", ids(got.Recent), want)
	}
	if it := got.UpNext[0]; it.Title != "D" || !slices.Equal(it.Artists, []string{"M83", "Zola Jesus"}) || it.Album != "Hurry Up" {
		t.Errorf("listed %+v", it)
	}
	if got.Current == nil || got.Current.ID != q("2", "b") || got.Current.Title != "B" {
		t.Errorf("current %+v", got.Current)
	}
	if got := carBrowse(player.State{Index: -1, Queue: st.Queue[:2]}, nil); !slices.Equal(ids(got.UpNext), []string{q("1", "a"), q("2", "b")}) ||
		got.Recent != nil || got.Current != nil {
		t.Errorf("with nothing current: %+v", got)
	}
	var long []player.Item
	for i := range carUpNext + 20 {
		long = append(long, player.Item{UID: fmt.Sprint(i), Track: a})
	}
	if got := carBrowse(player.State{Index: 0, Queue: long}, nil); len(got.UpNext) != carUpNext || got.UpNext[0].ID != q("1", "a") {
		t.Errorf("a long queue lists %d from %+v", len(got.UpNext), got.UpNext[0])
	}
}

// carScreenApp is a quiet app whose car's screen shows its lists to the
// test, as Android's session would, started as the player starts there
// (carscreen.go): opened counts the media controls reached for.
func carScreenApp(t *testing.T) (a *App, p *player.Player, shown func() []nowplaying.Browse, opened *atomic.Int32) {
	t.Helper()
	was, wasControls := carScreen, carControls
	t.Cleanup(func() {
		// The last show may still be on its way.
		if a != nil {
			a.car.going.Wait()
		}
		carScreen, carControls = was, wasControls
	})
	var mu sync.Mutex
	var browses []nowplaying.Browse
	carScreen = true
	carControls = func(*App) func(nowplaying.Browse) {
		return func(b nowplaying.Browse) {
			mu.Lock()
			defer mu.Unlock()
			browses = append(browses, b)
		}
	}
	opened = &atomic.Int32{}
	a = newQuietApp(t, func(o *Options) {
		o.Controls = func(func(nowplaying.Request)) (*nowplaying.Controls, error) {
			opened.Add(1)
			return nil, nowplaying.ErrUnsupported
		}
	})
	p = a.GoPlayer()
	a.startCar(p)
	return a, p, func() []nowplaying.Browse {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(browses)
	}, opened
}

// waitCar waits for the car's screen to show what ok takes.
func waitCar(t *testing.T, shown func() []nowplaying.Browse, what string, ok func(nowplaying.Browse) bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if s := shown(); len(s) > 0 && ok(s[len(s)-1]) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the car's screen didn't show %s: %+v", what, shown())
		}
	}
}

// TestCarFollowsTheQueue shows the car's screen the queue anew as it moves
// on, and plays the entry and the recent track it chooses, through the
// media controls' request, as Android's session passes it on (#1919).
func TestCarFollowsTheQueue(t *testing.T) {
	a, p, shown, opened := carScreenApp(t)
	if n := opened.Load(); n != 1 {
		t.Errorf("the media controls were reached for %d times with nothing playing, want once", n)
	}
	x, y, z := carTrack("x", "X"), carTrack("y", "Y"), carTrack("z", "Z")
	p.PlayTracks([]media.Track{x, y, z}, 0)
	waitPlayer(t, p, "X playing", trackPlays("yt:x"))
	titles := func(items []nowplaying.BrowseItem) (out []string) {
		for _, it := range items {
			out = append(out, it.Title)
		}
		return out
	}
	waitCar(t, shown, "Y and Z up next", func(b nowplaying.Browse) bool { return slices.Equal(titles(b.UpNext), []string{"Y", "Z"}) })
	var zID string
	for _, it := range shown()[len(shown())-1].UpNext {
		if it.Title == "Z" {
			zID = it.ID
		}
	}
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: zID})
	waitPlayer(t, p, "Z playing", trackPlays("yt:z"))
	waitCar(t, shown, "nothing up next", func(b nowplaying.Browse) bool { return len(b.UpNext) == 0 })

	// An entry of this run that left the queue plays nothing, though its
	// track is still there.
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "q:" + carRun + ":gone:yt:x"})
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "r:yt:gone"})
	time.Sleep(50 * time.Millisecond)
	if cur, _ := p.State().Current(); cur.Track.ID != "yt:z" {
		t.Errorf("a choice gone meanwhile played %s", cur.Track.ID)
	}

	// The tracks played last: a play the player counts shows there, and
	// one chosen plays them from it.
	for _, tr := range []media.Track{x, y} {
		playerServices{a}.RecordPlay(tr)
	}
	waitCar(t, shown, "X and Y played last", func(b nowplaying.Browse) bool {
		return slices.Contains(titles(b.Recent), "X") && slices.Contains(titles(b.Recent), "Y")
	})
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "r:yt:x"})
	waitPlayer(t, p, "X playing again", trackPlays("yt:x"))
}

// TestCarShowsOnce shows the car's screen nothing new while its lists
// stay as they were: a seek, a pause.
func TestCarShowsOnce(t *testing.T) {
	a, p, shown, _ := carScreenApp(t)
	p.PlayTracks([]media.Track{carTrack("x", "X"), carTrack("y", "Y")}, 0)
	waitPlayer(t, p, "X playing", trackPlays("yt:x"))
	waitCar(t, shown, "Y up next", func(b nowplaying.Browse) bool { return len(b.UpNext) == 1 })
	n := len(shown())
	a.carChanged()
	p.Pause()
	waitPlayer(t, p, "paused", func(s player.State) bool { return !s.Playing })
	time.Sleep(50 * time.Millisecond)
	if got := len(shown()); got != n {
		t.Errorf("the car's screen was shown the same lists again: %d times, then %d", n, got)
	}
}

// TestCarAfterARestart plays the entry a car chose from the lists the phone
// kept from the run before, whose UIDs are gone: the first after the
// current one of its track, else any of it (#1919).
func TestCarAfterARestart(t *testing.T) {
	a, p, _, _ := carScreenApp(t)
	x, y := carTrack("x", "X"), carTrack("y", "Y")
	p.PlayTracks([]media.Track{y, x, y}, 1)
	waitPlayer(t, p, "X playing", trackPlays("yt:x"))
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "q:old:gone:yt:y"})
	waitPlayer(t, p, "the Y after X playing", func(s player.State) bool { return trackPlays("yt:y")(s) && s.Index == 2 })
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "q:old:gone:yt:x"})
	waitPlayer(t, p, "X before it playing", func(s player.State) bool { return trackPlays("yt:x")(s) && s.Index == 1 })
}

// TestCarKeepsPlaysPrivate lists nothing played last while a private
// session keeps the plays, as Home does, nor once the history is cleared.
func TestCarKeepsPlaysPrivate(t *testing.T) {
	a, _, shown, _ := carScreenApp(t)
	playerServices{a}.RecordPlay(carTrack("x", "X"))
	waitCar(t, shown, "X played last", func(b nowplaying.Browse) bool { return len(b.Recent) == 1 })
	if err := a.SetPrivateSession(true); err != nil {
		t.Fatal(err)
	}
	waitCar(t, shown, "nothing played last in private", func(b nowplaying.Browse) bool { return len(b.Recent) == 0 })
	if err := a.SetPrivateSession(false); err != nil {
		t.Fatal(err)
	}
	waitCar(t, shown, "X played last again", func(b nowplaying.Browse) bool { return len(b.Recent) == 1 })
	if err := (&Collection{a}).ClearHistory(); err != nil {
		t.Fatal(err)
	}
	waitCar(t, shown, "nothing played last once cleared", func(b nowplaying.Browse) bool { return len(b.Recent) == 0 })
}
