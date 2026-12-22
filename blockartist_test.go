package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestBlockArtist blocks an artist from the menu of a track of the queue,
// whatever Skip songs you dislike says: the queue passes over their entries
// at once and says so, a toast offers undo, and the menu offers to unblock.
func TestBlockArtist(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.SkipDisliked = false })
	s.save()
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	aphex := testTracks[3]
	if err := tt.RightClick(aphex.Title); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Block artist") {
		t.Fatalf("the menu of a track holds %q", menu)
	}
	if err := tt.ChooseMenuItem("Block artist", "Aphex Twin"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	s.drain()
	if !s.svc.Collection.IsBlocked(media.Artist{Name: "Aphex Twin"}) {
		t.Fatal("the artist isn't blocked")
	}
	s.settle(t, func(st player.State) bool { return st.Queue[3].Skip == player.SkipBlocked })
	tt.Frame()
	if !tt.HasText("Aphex Twin · blocked artist") || !tt.HasText("Blocked Aphex Twin") {
		t.Errorf("the queue and the toast don't say it: %q", tt.Texts())
	}
	if err := tt.RightClick(aphex.Title); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Unblock artist") || slices.Contains(menu, "Block artist") {
		t.Errorf("the menu of a blocked artist's track holds %q", menu)
	}
	tt.CloseMenu()
	// The undo takes the block back.
	click(t, s, tt, "undo")
	if s.svc.Collection.IsBlocked(media.Artist{Name: "Aphex Twin"}) {
		t.Error("undo left the artist blocked")
	}
	s.settle(t, func(st player.State) bool { return st.Queue[3].Skip == "" })
}

// TestBlockCurrentArtist moves on from what plays, and undo goes back to
// it, and to the follow the block removed.
func TestBlockCurrentArtist(t *testing.T) {
	s := newTestShell(t)
	first := testTracks[0]
	artist := media.Artist{ID: "ar-M83", Source: media.SourceYouTube, Name: "M83"}
	if err := s.svc.Collection.SetArtistFollowed(artist, true); err != nil {
		t.Fatal(err)
	}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	s.setArtistBlocked(artist, true)
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing })
	if s.svc.Collection.FollowsArtist(artist.ID) {
		t.Error("the block left the artist followed in MixMusic")
	}
	tt.Frame()
	click(t, s, tt, "undo")
	s.settle(t, func(st player.State) bool { return st.Index == 0 && st.Playing })
	if !s.svc.Collection.FollowsArtist(artist.ID) || s.svc.Collection.IsBlocked(artist) {
		t.Error("undo didn't bring back the follow")
	}
	if q := s.p.State().Queue; q[0].Skip != "" || q[0].Track.ID != first.ID {
		t.Errorf("after undo, %s is passed over: %q", first.Title, q[0].Skip)
	}
}

// TestBlockedArtistsList lists the blocked artists in Settings › Playback,
// the last blocked first, with their service and an Unblock button, which
// the settings' search finds; and a placeholder offers no block.
func TestBlockedArtistsList(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	show(s, tt, "/settings/playback")
	if !tt.HasText("Blocked artists") || !tt.HasText("You haven't blocked anyone. Block an artist from their page or from a song's menu, and their songs stay out of the queue, radios, search and Home.") {
		t.Errorf("an empty list doesn't say so: %q", tt.Texts())
	}
	s.setArtistBlocked(media.Artist{ID: "yt:UC1", Source: media.SourceYouTube, Name: "Alpha"}, true)
	s.setArtistBlocked(media.Artist{ID: "spotify:2", Source: media.SourceSpotify, Name: "Beta"}, true)
	show(s, tt, "/settings/playback")
	for _, want := range []string{"Alpha", "Beta", "YouTube Music", "Spotify", "Unblock"} {
		if !tt.HasText(want) {
			t.Errorf("the list doesn't show %q: %q", want, tt.Texts())
		}
	}
	if texts := tt.Texts(); slices.Index(texts, "Beta") > slices.Index(texts, "Alpha") {
		t.Errorf("the list isn't the last blocked first: %q", texts)
	}
	show(s, tt, settingsPath("", "blocked"))
	if !tt.HasText("Blocked artists") || !tt.HasText("Alpha") {
		t.Errorf("the search doesn't find the list: %q", tt.Texts())
	}
	if err := tt.Click("Unblock Alpha"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	s.drain()
	if s.svc.Collection.IsBlocked(media.Artist{ID: "yt:UC1", Name: "Alpha"}) || !s.svc.Collection.IsBlocked(media.Artist{ID: "spotify:2", Name: "Beta"}) {
		t.Error("Unblock took back the wrong block")
	}
}

// TestBlockedArtistInSearch leaves a blocked artist's songs out of what a
// search found, but keeps their tile, whose menu unblocks them.
func TestBlockedArtistInSearch(t *testing.T) {
	s := newTestShell(t)
	artist := media.Artist{ID: "yt:UCtile", Source: media.SourceYouTube, Name: "Harbour Lights"}
	mine := media.Track{ID: "yt:h1", Source: media.SourceYouTube, Title: "Low Tide", Artists: []media.Ref{{ID: artist.ID, Name: "H. Lights"}}}
	other := media.Track{ID: "yt:o1", Source: media.SourceYouTube, Title: "High Tide", Artists: []media.Ref{{ID: "yt:UCo", Name: "Someone Else"}}}
	s.loads["search:harbour"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		YouTube: media.SearchResults{Tracks: []media.Track{mine, other}, Artists: []media.Artist{artist}}}}
	s.loads["artist:"+artist.ID] = &loaded[media.Artist]{done: true, value: artist}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, searchPath("harbour"))
	if !tt.HasText("Low Tide") || !tt.HasText("High Tide") {
		t.Fatalf("the search doesn't show the songs: %q", tt.Texts())
	}
	if err := tt.RightClick(artist.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Block artist"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	s.drain()
	tt.Frame()
	if tt.HasText("Low Tide") || !tt.HasText("High Tide") || !tt.HasText(artist.Name) {
		t.Errorf("after the block, the search shows %q", tt.Texts())
	}
	if err := tt.RightClick(artist.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Unblock artist"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	s.drain()
	tt.Frame()
	if !tt.HasText("Low Tide") {
		t.Errorf("after the unblock, the search shows %q", tt.Texts())
	}
}
