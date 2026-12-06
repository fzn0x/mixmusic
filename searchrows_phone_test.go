package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// TestPhoneSearchRowsShowTitles keeps a song's title and artists in a
// phone's search: the album's and the plays' columns of a computer left
// the title no room, and only its "e" showed. The plays go after the
// artists instead.
func TestPhoneSearchRowsShowTitles(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	album := &media.Ref{ID: "sp-al", Name: "Lyfestyle"}
	spotify := []media.Track{
		{ID: "sp-1", Source: media.SourceSpotify, Title: "MISS MY DAWG (feat. Drake)", Explicit: true, DurationMs: 235000,
			Artists: []media.Ref{{ID: "sp-ar1", Name: "Yeat"}, {ID: "sp-ar2", Name: "Drake"}}, Album: album},
		{ID: "sp-2", Source: media.SourceSpotify, Title: "Marvins Room", DurationMs: 347000,
			Artists: []media.Ref{{ID: "sp-ar2", Name: "Drake"}}, Album: album},
	}
	youtube := []media.Track{
		{ID: "yt-1", Source: media.SourceYouTube, Title: "Hotline Bling", DurationMs: 267000,
			Artists: []media.Ref{{Name: "Drake"}}, Plays: 1_200_000_000},
		{ID: "yt-2", Source: media.SourceYouTube, Title: "God's Plan", DurationMs: 199000, Video: true,
			Artists: []media.Ref{{Name: "DrakeVEVO"}}, Plays: 905_000_000},
	}
	// The Redmi Note 13's 1080 by 2400 pixels at 440 dpi, and a smaller
	// phone.
	for _, size := range [][2]int{{392, 2000}, {360, 2000}} {
		s := newTestShell(t)
		s.loads["search:drake"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
			YouTube: media.SearchResults{Tracks: youtube[:1], Videos: youtube[1:]},
			Spotify: media.SearchResults{Tracks: spotify}, SpotifySignedIn: true}}
		tt := testerOf(t, s, size[0], size[1])
		show(s, tt, searchPath("drake"))
		for _, tr := range append(append([]media.Track{}, spotify...), youtube...) {
			title, ok := tt.Find(tr.Title)
			if !ok {
				t.Fatalf("%v: no %q: %q", size, tr.Title, tt.Texts())
			}
			// The short titles show whole; the long one, cut, takes about
			// a third of the row.
			if title.W < 60 || len(tr.Title) > 20 && title.W < 90 {
				t.Errorf("%v: %q is %v wide", size, tr.Title, title.W)
			}
		}
		for _, want := range []string{"Yeat,", "1.2B plays", "905M views"} {
			if !tt.HasText(want) {
				t.Errorf("%v: the search doesn't say %q: %q", size, want, tt.Texts())
			}
		}
		// The album's name is a computer's column.
		if tt.HasText("Lyfestyle") {
			t.Errorf("%v: a phone's row shows the album", size)
		}
	}
}
