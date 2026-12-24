package main

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSearchShowsSpotifyPlays shows in a search how many times Spotify's
// songs played, which it asks of the songs shown alone, and only with a
// web session (#1579). Most played orders by them.
func TestSearchShowsSpotifyPlays(t *testing.T) {
	was := spotifyPlaysFor
	t.Cleanup(func() { spotifyPlaysFor = was })
	var mu sync.Mutex
	var asked [][]string
	spotifyPlaysFor = func(_ *shell, _ context.Context, tracks []media.Track) map[string]int64 {
		mu.Lock()
		defer mu.Unlock()
		var ids []string
		out := map[string]int64{}
		for i, t := range tracks {
			ids = append(ids, t.ID)
			out[t.ID] = int64(i+1) * 1_000_000
		}
		asked = append(asked, ids)
		return out
	}
	asks := func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
	var spotify, youtube []media.Track
	for i := range 20 {
		spotify = append(spotify, media.Track{ID: fmt.Sprintf("sp:t%d", i), Source: media.SourceSpotify, Title: fmt.Sprintf("Harbour %d", i), Artists: []media.Ref{{Name: "The Kites"}}})
	}
	youtube = append(youtube, media.Track{ID: "yt:y0", Source: media.SourceYouTube, Title: "Lanterns", Artists: []media.Ref{{Name: "The Kites"}}, Plays: 9_500_000})
	for _, web := range []bool{false, true} {
		s := newTestShell(t)
		s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Spotify: app.SpotifyAccount{SignedIn: true, WebSession: web}}}
		s.loads["search:kites"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{SpotifySignedIn: true,
			Spotify: media.SearchResults{Tracks: spotify}, YouTube: media.SearchResults{Tracks: youtube}}}
		tt := testerOf(t, s, 390, 2400)
		show(s, tt, searchPath("kites"))
		if !web {
			settle(tt)
			if got := asks(); len(got) != 0 || !tt.HasText("Harbour 0") {
				t.Errorf("with a Client ID, Spotify is asked for %q", got)
			}
			continue
		}
		untilText(t, s, tt, "1M plays")
		if got := asks(); len(got) != 1 || len(got[0]) != 9 || got[0][0] != "sp:t0" {
			t.Errorf("All asked for %q, not Spotify's 9 songs shown", got)
		}
		if !tt.HasText("9.5M plays") || spotify[0].Plays != 0 {
			t.Errorf("YouTube Music's count is gone, or the results kept are changed: %q", tt.Texts())
		}
		// Most played has the counts of them all, and says no more that
		// Spotify has none.
		s.searchSort = searchSorting{query: "kites", general: sortMostPlayed}
		s.touch()
		untilText(t, s, tt, "20M plays")
		texts := tt.Texts()
		if first, last := slices.Index(texts, "Harbour 19"), slices.Index(texts, "Lanterns"); first < 0 || last >= 0 && last < first {
			t.Errorf("Most played shows %q", texts)
		}
		if tt.HasText(locales.SearchSortSpotifyNote()) {
			t.Error("Most played says Spotify's songs have no counts")
		}
	}
}
