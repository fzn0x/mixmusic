package app

import (
	"fmt"
	"slices"
	"sync"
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
// UID, and the tracks played last by their ID, with their artists and
// album (#1919).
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
	if want := []string{"q:4", "q:5"}; !slices.Equal(ids(got.UpNext), want) {
		t.Errorf("up next %q, want %q", ids(got.UpNext), want)
	}
	if want := []string{"r:yt:b", "r:yt:a"}; !slices.Equal(ids(got.Recent), want) {
		t.Errorf("recent %q, want %q", ids(got.Recent), want)
	}
	if it := got.UpNext[0]; it.Title != "D" || !slices.Equal(it.Artists, []string{"M83", "Zola Jesus"}) || it.Album != "Hurry Up" {
		t.Errorf("listed %+v", it)
	}
	if got := carBrowse(player.State{Index: -1, Queue: st.Queue[:2]}, nil); !slices.Equal(ids(got.UpNext), []string{"q:1", "q:2"}) || got.Recent != nil {
		t.Errorf("with nothing current: %+v", got)
	}
	var long []player.Item
	for i := range carUpNext + 20 {
		long = append(long, player.Item{UID: fmt.Sprint(i), Track: a})
	}
	if got := carBrowse(player.State{Index: 0, Queue: long}, nil); len(got.UpNext) != carUpNext || got.UpNext[0].ID != "q:1" {
		t.Errorf("a long queue lists %d from %+v", len(got.UpNext), got.UpNext[0])
	}
}

// carScreenApp is a quiet app whose car's screen shows its lists to the
// test, as Android's session would (carscreen.go).
func carScreenApp(t *testing.T) (*App, *player.Player, func() []nowplaying.Browse) {
	t.Helper()
	was, wasControls := carScreen, carControls
	t.Cleanup(func() { carScreen, carControls = was, wasControls })
	var mu sync.Mutex
	var shown []nowplaying.Browse
	carScreen = true
	carControls = func(*App) func(nowplaying.Browse) {
		return func(b nowplaying.Browse) {
			mu.Lock()
			defer mu.Unlock()
			shown = append(shown, b)
		}
	}
	a := newQuietApp(t, nil)
	p := a.GoPlayer()
	a.followCar(p)
	return a, p, func() []nowplaying.Browse {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(shown)
	}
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
	a, p, shown := carScreenApp(t)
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

	// An entry that left the queue plays nothing.
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "q:gone"})
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "r:yt:gone"})
	time.Sleep(50 * time.Millisecond)
	if cur, _ := p.State().Current(); cur.Track.ID != "yt:z" {
		t.Errorf("a choice gone meanwhile played %s", cur.Track.ID)
	}

	// The tracks played last: a play counted shows there, and one chosen
	// plays them from it.
	for _, tr := range []media.Track{x, y} {
		if err := (&Collection{a}).RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	a.carChanged()
	waitCar(t, shown, "X and Y played last", func(b nowplaying.Browse) bool {
		return slices.Contains(titles(b.Recent), "X") && slices.Contains(titles(b.Recent), "Y")
	})
	a.controlsAsked(nowplaying.Request{Command: nowplaying.PlayItem, Item: "r:yt:x"})
	waitPlayer(t, p, "X playing again", trackPlays("yt:x"))
}

// TestCarShowsOnce shows the car's screen nothing new while its lists
// stay as they were: a seek, a pause.
func TestCarShowsOnce(t *testing.T) {
	a, p, shown := carScreenApp(t)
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
