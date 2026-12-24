package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// fakePlays tells how many times Spotify's tracks played: a million for
// sp:t0, two for sp:t1 and so on, or none while it refuses.
type fakePlays struct {
	mu     sync.Mutex
	refuse bool
	less   int64 // what it takes off each count
	asked  [][]string
}

func (f *fakePlays) tell(_ *shell, _ context.Context, tracks []media.Track) map[string]int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	out := map[string]int64{}
	for _, t := range tracks {
		ids = append(ids, t.ID)
		if n, err := strconv.Atoi(strings.TrimPrefix(t.ID, "sp:t")); err == nil && !f.refuse {
			out[t.ID] = int64(n+1)*1_000_000 - f.less
		}
	}
	f.asked = append(f.asked, ids)
	return out
}

// asks are how many tracks each ask was of, since the last call.
func (f *fakePlays) asks() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int
	for _, ids := range f.asked {
		out = append(out, len(ids))
	}
	f.asked = nil
	return out
}

func (f *fakePlays) set(refuse bool, less int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refuse, f.less = refuse, less
}

// playsShell is a phone's window at the search for kites, of 20 songs of
// Spotify and one of YouTube Music, signed in to Spotify with a web session
// or a Client ID.
func playsShell(t *testing.T, web bool) (*shell, *ui.Tester, *fakePlays) {
	t.Helper()
	was, f := spotifyPlaysFor, &fakePlays{}
	t.Cleanup(func() { spotifyPlaysFor = was })
	spotifyPlaysFor = f.tell
	var spotify []media.Track
	for i := range 20 {
		spotify = append(spotify, media.Track{ID: fmt.Sprintf("sp:t%d", i), Source: media.SourceSpotify, Title: fmt.Sprintf("Harbour %d", i), Artists: []media.Ref{{Name: "The Kites"}}})
	}
	youtube := []media.Track{{ID: "yt:y0", Source: media.SourceYouTube, Title: "Lanterns", Artists: []media.Ref{{Name: "The Kites"}}, Plays: 9_500_000}}
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Spotify: app.SpotifyAccount{SignedIn: true, WebSession: web}}}
	s.loads["search:kites"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{SpotifySignedIn: true,
		Spotify: media.SearchResults{Tracks: spotify}, YouTube: media.SearchResults{Tracks: youtube}}}
	tt := testerOf(t, s, 390, 2400)
	return s, tt, f
}

// TestSearchShowsSpotifyPlays shows in a search how many times Spotify's
// songs played, which it asks once of each song shown, and only with a web
// session (#1579). Most played orders by them.
func TestSearchShowsSpotifyPlays(t *testing.T) {
	s, tt, f := playsShell(t, false)
	show(s, tt, searchPath("kites"))
	settle(tt)
	if s.loads["plays:kites"] != nil || !tt.HasText("Harbour 0") {
		t.Errorf("with a Client ID, Spotify is asked for counts: %q", tt.Texts())
	}

	s, tt, f = playsShell(t, true)
	show(s, tt, searchPath("kites"))
	untilText(t, s, tt, "1M plays")
	if got := f.asks(); !slices.Equal(got, []int{9}) || !tt.HasText("9.5M plays") {
		t.Errorf("All asked for %v songs, not Spotify's 9 shown: %q", got, tt.Texts())
	}
	// The songs' own pivot has more of them, and asks for those alone.
	s.searchPivotOf().Set(slices.Index(searchPivots, "songs"))
	untilText(t, s, tt, "20M plays")
	if got := f.asks(); !slices.Equal(got, []int{11}) {
		t.Errorf("Songs asked for %v songs, not the 11 more it shows", got)
	}
	// Most played has the counts of them all, and says no more that
	// Spotify has none.
	s.searchSort = searchSorting{query: "kites", general: sortMostPlayed}
	s.touch()
	settle(tt)
	texts := tt.Texts()
	if first, last := slices.Index(texts, "Harbour 19"), slices.Index(texts, "Harbour 0"); first < 0 || last < first || tt.HasText(locales.SearchSortSpotifyNote()) {
		t.Errorf("Most played shows %q", texts)
	}
	if l := s.loads["plays:kites"].(*loaded[map[string]int64]); l.asks != 2 {
		t.Errorf("Most played asked again: %d asks", l.asks)
	}
}

// TestSearchPlaysAskedOnce asks for the songs of another pivot once, however
// often the page is made again meanwhile, and Most played doesn't say that
// Spotify's songs have no counts while they are still to come.
func TestSearchPlaysAskedOnce(t *testing.T) {
	s, tt, _ := playsShell(t, true)
	show(s, tt, searchPath("kites"))
	untilText(t, s, tt, "1M plays")
	release := holdLoads(t)
	s.searchPivotOf().Set(slices.Index(searchPivots, "songs"))
	for range 5 {
		s.touch()
		tt.Frame()
	}
	if l := s.loads["plays:kites"].(*loaded[map[string]int64]); l.asks != 2 {
		t.Errorf("asked %d times, not once for each pivot", l.asks)
	}
	release()
	untilText(t, s, tt, "20M plays")

	s, tt, _ = playsShell(t, true)
	release = holdLoads(t)
	s.searchSort = searchSorting{query: "kites", general: sortMostPlayed}
	show(s, tt, searchPath("kites"))
	settle(tt)
	if !tt.HasText("Lanterns") || tt.HasText(locales.SearchSortSpotifyNote()) {
		t.Errorf("before Spotify answered, Most played shows %q", tt.Texts())
	}
	release()
	untilText(t, s, tt, "20M plays")
}

// TestSearchPlaysRefused keeps the counts it had as a refresh gets none,
// takes those a refresh gets, and says in Most played that Spotify's songs
// have none when none came.
func TestSearchPlaysRefused(t *testing.T) {
	s, tt, f := playsShell(t, true)
	show(s, tt, searchPath("kites"))
	untilText(t, s, tt, "1M plays")
	f.asks()
	f.set(true, 0)
	l := s.loads["plays:kites"].(*loaded[map[string]int64])
	if !l.refresh() {
		t.Fatal("the counts aren't refreshed")
	}
	until(t, s, tt, "the refresh", func() bool { return !l.refreshing })
	if got := f.asks(); !slices.Equal(got, []int{9}) || !tt.HasText("1M plays") {
		t.Errorf("a refused refresh asked for %v songs, and leaves %q", got, tt.Texts())
	}
	f.set(false, 100_000)
	l.refresh()
	untilText(t, s, tt, "900K plays")

	s, tt, f = playsShell(t, true)
	f.set(true, 0)
	s.searchSort = searchSorting{query: "kites", general: sortMostPlayed}
	show(s, tt, searchPath("kites"))
	untilText(t, s, tt, locales.SearchSortSpotifyNote())
	settle(tt)
	if l := s.loads["plays:kites"].(*loaded[map[string]int64]); l.asks != 1 {
		t.Errorf("refused, it asked %d times", l.asks)
	}
}

// TestSearchPlaysOfYouTubeAlone asks Spotify nothing for a page that shows
// none of its songs.
func TestSearchPlaysOfYouTubeAlone(t *testing.T) {
	s, tt, _ := playsShell(t, true)
	s.searchSort = searchSorting{query: "kites", general: sortMostPlayed}
	s.searchScopeOf().Set(2)
	show(s, tt, searchPath("kites"))
	settle(tt)
	if s.loads["plays:kites"] != nil || !tt.HasText("Lanterns") || tt.HasText("Harbour 0") {
		t.Errorf("YouTube Music alone asks Spotify for counts, or shows its songs: %q", tt.Texts())
	}
}
