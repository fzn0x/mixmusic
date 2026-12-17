package main

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestHomeShowsPickedForYou shows Picked for you on Home of its own
// (#1283), after the user's own shelves, once the taste profile found
// songs, and not before. An arrangement made before gets it once, after
// Recently played and Your mixes; placed, it stays there; hidden, it
// stays hidden.
func TestHomeShowsPickedForYou(t *testing.T) {
	s := newTestShell(t)
	col := s.svc.Collection
	if _, err := col.CreatePlaylist("Night drive", "", testTracks[2:4]); err != nil {
		t.Fatal(err)
	}
	if err := col.RecordPlay(testTracks[0]); err != nil {
		t.Fatal(err)
	}
	s.loads[homePicked] = &loaded[[]app.Pick]{done: true}
	s.loads["releases"] = &loaded[[]media.Release]{done: true}
	tt := homeWindow(t, s, nil)
	if tt.HasText("Picked for you") {
		t.Error("Picked for you shows before the profile found songs")
	}

	pick := media.Track{ID: "yt:pick0000001", Source: media.SourceYouTube, Title: "Picked Song", Artists: []media.Ref{{Name: "Band"}}}
	s.loads[homePicked] = &loaded[[]app.Pick]{done: true, value: []app.Pick{{Track: pick, Reason: app.PickLike}}}
	tt.Frame()
	titles := []string{"Recently played", "Your mixes", "Picked for you"}
	if got := homeShelfOrder(tt, titles...); !slices.Equal(got, titles) {
		t.Errorf("Home shows %q, want %q", got, titles)
	}
	if !tt.HasText("Picked Song") || !tt.HasText("One of your likes") {
		t.Errorf("Picked for you doesn't show its song: %q", tt.Texts())
	}
	if len(s.set.HomeShelves) != 0 {
		t.Errorf("Home, never arranged, keeps %q", keysOf(s.set.HomeShelves))
	}

	arrangeHome(s, settings.HomeShelf{Key: homeMixes, Title: "Your mixes"}, settings.HomeShelf{Key: homeRecent, Title: "Recently played"})
	tt.Frame()
	tt.Frame()
	if kept := keysOf(homeKept(t, s)); !slices.Equal(kept, []string{homeMixes, homeRecent, homePicked}) {
		t.Errorf("an arrangement made before keeps %q", kept)
	}
	titles = []string{"Your mixes", "Recently played", "Picked for you"}
	if got := homeShelfOrder(tt, titles...); !slices.Equal(got, titles) {
		t.Errorf("Home shows %q, want %q", got, titles)
	}

	// Placed by the user, as when they had added it to Home themselves, it
	// stays where they put it.
	arrangeHome(s, settings.HomeShelf{Key: homePicked, Title: "Picked for you"}, settings.HomeShelf{Key: homeMixes, Title: "Your mixes"}, settings.HomeShelf{Key: homeRecent, Title: "Recently played"})
	tt.Frame()
	tt.Frame()
	if kept := keysOf(homeKept(t, s)); !slices.Equal(kept, []string{homePicked, homeMixes, homeRecent}) {
		t.Errorf("Picked for you placed first keeps %q", kept)
	}
	titles = []string{"Picked for you", "Your mixes", "Recently played"}
	if got := homeShelfOrder(tt, titles...); !slices.Equal(got, titles) {
		t.Errorf("Home shows %q, want %q", got, titles)
	}

	arrangeHome(s, withHidden(s.set.HomeShelves, homePicked, true)...)
	tt.Frame()
	tt.Frame()
	if tt.HasText("Picked Song") {
		t.Error("Picked for you shows, hidden")
	}
	if kept := keysOf(homeKept(t, s)); !slices.Equal(kept, []string{"-" + homePicked, homeMixes, homeRecent}) {
		t.Errorf("hidden, settings.json keeps %q", kept)
	}
}

// TestHomeAsksPickedForYouOnceReady opens Home before the taste profile
// counted enough plays, when Picked for you has none, then plays songs: the
// plays under the count ask for it no more, the one that makes the count
// asks again, with no refresh, and the shelf comes (#1283).
func TestHomeAsksPickedForYouOnceReady(t *testing.T) {
	s := newTestShell(t)
	pick := media.Track{ID: "yt:pick0000001", Source: media.SourceYouTube, Title: "Picked Song", Artists: []media.Ref{{Name: "Band"}}}
	var asked atomic.Int32
	defer func(was func(*shell, context.Context) ([]app.Pick, error)) { pickedOf = was }(pickedOf)
	// The songs of Picked for you come of the services' radios, which the
	// tests don't ask: once the profile is ready, it has one.
	pickedOf = func(s *shell, ctx context.Context) ([]app.Pick, error) {
		asked.Add(1)
		if !s.svc.Collection.PickedReady() {
			return s.svc.Collection.Picked(ctx)
		}
		return []app.Pick{{Track: pick, Reason: app.PickLike}}, nil
	}
	played := 0
	play := func(n int) {
		t.Helper()
		for range n {
			played++
			song := media.Track{ID: fmt.Sprintf("yt:song%07d", played), Source: media.SourceYouTube, Title: fmt.Sprintf("Song %d", played),
				Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", played)}}, DurationMs: 180000}
			if err := s.svc.Collection.RecordPlay(song); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.loads["releases"] = &loaded[[]media.Release]{done: true}
	tt := homeWindow(t, s, nil)
	until(t, s, tt, "Picked for you's first answer", func() bool {
		l, ok := s.loads[homePicked].(*loaded[[]app.Pick])
		return ok && l.done
	})

	play(affinity.MinPlays - 1)
	for range 3 {
		s.drain()
		tt.Frame()
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("Picked for you was asked for %d times under %d plays, want once", n, affinity.MinPlays)
	}
	if tt.HasText("Picked for you") {
		t.Error("Picked for you shows under the plays it needs")
	}

	play(1)
	until(t, s, tt, "Picked for you, as the profile got ready", func() bool { return tt.HasText("Picked Song") })
	if n := asked.Load(); n != 2 {
		t.Errorf("Picked for you was asked for %d times, want twice", n)
	}
}
