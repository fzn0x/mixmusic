package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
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

// TestPhoneRowsDontHover keeps a phone's rows as they are under a finger,
// held on a row and scrolling the list: the rows under it lit up, one
// after another, and showed their buttons, as the like button of a song
// not liked (#1040). A computer's row still shows them under the pointer.
func TestPhoneRowsDontHover(t *testing.T) {
	tracks := []media.Track{
		{ID: "yt-1", Source: media.SourceYouTube, Title: "Hotline Bling", DurationMs: 267000, Artists: []media.Ref{{Name: "Drake"}}},
		{ID: "yt-2", Source: media.SourceYouTube, Title: "One Dance", DurationMs: 173000, Artists: []media.Ref{{Name: "Drake"}}},
	}
	// The row's own like button, at its end: a phone's row has another,
	// its swipe's, at the start behind it (#912).
	likes := func(tt *ui.Tester, row ui.Rect) bool {
		for _, a := range tt.AccessAll() {
			if a.Name == locales.TracksLike(tracks[0].Title) && a.Bounds.X > 200 && a.Bounds.Y < row.Y+row.H && a.Bounds.Y+a.Bounds.H > row.Y {
				return true
			}
		}
		return false
	}
	for _, phone := range []bool{true, false} {
		func() {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			s.loads["search:drake"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
				YouTube: media.SearchResults{Tracks: tracks}}}
			tt := testerOf(t, s, 392, 1200)
			show(s, tt, searchPath("drake"))
			row, ok := tt.Find(tracks[0].Title)
			if !ok {
				t.Fatalf("phone %v: no row: %q", phone, tt.Texts())
			}
			if phone {
				tt.FingerDown(pt(row.X, row.Y+row.H/2))
				tt.Advance(300 * time.Millisecond)
				tt.FingerMove(pt(row.X, row.Y+row.H/2-30))
				tt.Advance(16 * time.Millisecond)
				if likes(tt, row) {
					t.Error("a finger on a phone's row shows its like button")
				}
				tt.FingerUp(pt(row.X, row.Y+row.H/2-30))
				return
			}
			tt.MoveTo(pt(row.X, row.Y+row.H/2))
			if !likes(tt, row) {
				t.Error("the pointer over a computer's row shows no like button")
			}
		}()
	}
}
