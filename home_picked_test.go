package main

import (
	"slices"
	"testing"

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
