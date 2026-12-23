package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/libsearch"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func libraryTrack(id, title, artist string) media.Track {
	return media.Track{ID: id, Source: media.SourceYouTube, Title: title, DurationMs: 180000,
		Artists: []media.Ref{{ID: "ar-" + artist, Name: artist}}}
}

// librarySearchOf is a shell showing the search page of q with Your
// library chosen, whose liked songs are tracks and which no service
// answers.
func librarySearchOf(t *testing.T, q string, tracks ...media.Track) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	for _, tr := range tracks {
		if err := s.svc.Collection.SetLiked(context.Background(), tr, true); err != nil {
			t.Fatal(err)
		}
	}
	s.searchScopeOf().Set(libraryScope)
	tt := tester(t, s)
	show(s, tt, searchPath(q))
	return s, tt
}

// TestLibrarySearchFindsWhatIsKeptWithoutAService searches the liked songs
// by every word, without case or accents, says where each is kept, and asks
// no service.
func TestLibrarySearchFindsWhatIsKeptWithoutAService(t *testing.T) {
	s, tt := librarySearchOf(t, "BLING drake",
		libraryTrack("yt-1", "Hotline Bling", "Drake"), libraryTrack("yt-2", "One Dance", "Drake"))
	if !tt.HasText("Hotline Bling") || tt.HasText("One Dance") {
		t.Errorf("found %q", tt.Texts())
	}
	if !tt.HasText(locales.LibraryLiked()) {
		t.Errorf("no word of where it's kept: %q", tt.Texts())
	}
	if _, asked := s.loads["search:BLING drake"]; asked {
		t.Error("Your library asked the services")
	}
	// Nothing matches: a line says so.
	s.navigate(searchPath("zzz"))
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText(locales.SearchLibraryNone()) {
		t.Errorf("no line for nothing found: %q", tt.Texts())
	}
}

// TestLibrarySearchTellsMixesAndDownloads counts the mixes that hold a
// song, and follows the lists as they change.
func TestLibrarySearchTellsMixesAndDownloads(t *testing.T) {
	tr := libraryTrack("yt-1", "Hotline Bling", "Drake")
	s, tt := librarySearchOf(t, "hotline", tr)
	for _, name := range []string{"One", "Two"} {
		if _, err := s.svc.Collection.CreatePlaylist(name, "", []media.Track{tr}); err != nil {
			t.Fatal(err)
		}
	}
	redraw(s)
	tt.Advance(time.Second)
	if want := locales.SearchWhereMixes(2); !tt.HasText(want) {
		t.Errorf("no %q: %q", want, tt.Texts())
	}
	// A like taken back leaves the line.
	if err := s.svc.Collection.SetLiked(context.Background(), tr, false); err != nil {
		t.Fatal(err)
	}
	redraw(s)
	tt.Advance(time.Second)
	if tt.HasText(locales.LibraryLiked()) {
		t.Errorf("still liked: %q", tt.Texts())
	}
	if !tt.HasText("Hotline Bling") {
		t.Errorf("the mixes' song is gone: %q", tt.Texts())
	}
}

// TestLibrarySearchHoldsPlaylistsByNameUntilRead lists the playlists of a
// service by their names, says how many aren't read, and reads them with
// Read them now, after which their tracks are found.
func TestLibrarySearchHoldsPlaylistsByNameUntilRead(t *testing.T) {
	defer func(was func(*shell, context.Context, string) (media.Playlist, error)) { readListToIndex = was }(readListToIndex)
	readListToIndex = func(_ *shell, _ context.Context, id string) (media.Playlist, error) {
		if id != "PL1" {
			return media.Playlist{}, errors.New("no such list")
		}
		return media.Playlist{ID: id, Title: "Gym", Tracks: []media.Track{libraryTrack("yt-9", "Eye of the Tiger", "Survivor")}}, nil
	}
	s := newTestShell(t)
	s.loads["spotify:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{
		{ID: "PL1", Source: media.SourceYouTube, Title: "Gym"}, {ID: "PL2", Source: media.SourceYouTube, Title: "Chill"}}}
	s.searchScopeOf().Set(libraryScope)
	s.searchPivotOf().Set(slices.Index(searchPivots, "playlists"))
	tt := tester(t, s)
	show(s, tt, searchPath("gym"))
	if !tt.HasText("Gym") || tt.HasText("Chill") {
		t.Errorf("playlists by name: %q", tt.Texts())
	}
	if want := locales.SearchLibraryUnread(2); !tt.HasText(want) {
		t.Errorf("no %q: %q", want, tt.Texts())
	}
	if err := tt.Click(locales.SearchLibraryReadNow()); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		time.Sleep(10 * time.Millisecond)
		drain(s)
		tt.Frame()
		if tt.HasText(locales.SearchLibraryReadNow()) == false && s.library.readNow == false {
			break
		}
	}
	s.searchPivotOf().Set(slices.Index(searchPivots, "songs"))
	show(s, tt, searchPath("tiger"))
	if !tt.HasText("Eye of the Tiger") || !tt.HasText("Gym") {
		t.Errorf("a read playlist's track isn't found, with its name: %q", tt.Texts())
	}
	if n := len(s.library.unread); n != 0 {
		t.Errorf("%d lists still unread", n)
	}
}

// TestLibrarySearchSuggestsItsMatchesFirst puts the library's songs before
// what the box suggests, while Your library is chosen.
func TestLibrarySearchSuggestsItsMatchesFirst(t *testing.T) {
	s, _ := librarySearchOf(t, "x", libraryTrack("yt-1", "Hotline Bling", "Drake"))
	other := media.Track{ID: "yt-2", Title: "Hotline"}
	items := s.libraryMatches("hotline", []media.Item{{Track: &other}})
	if len(items) != 2 || items[0].Track.ID != "yt-1" || items[1].Track.ID != "yt-2" {
		t.Errorf("suggested %v", items)
	}
}

// TestLibrarySearchSortOptions offers its own orders to the songs only.
func TestLibrarySearchSortOptions(t *testing.T) {
	if got := searchSortOptions("songs", libraryScope); !slices.Equal(got, []string{sortBestMatch, sortRecent, sortMostPlayed}) {
		t.Errorf("songs: %v", got)
	}
	if got := searchSortOptions("albums", libraryScope); got != nil {
		t.Errorf("albums: %v", got)
	}
	s := newTestShell(t)
	s.searchSort = searchSorting{query: "q", general: sortRecent}
	if s.libraryOrder("q") != libsearch.Recent || s.libraryOrder("other") != libsearch.BestMatch {
		t.Error("the order chosen is lost, or kept for another search")
	}
}

// TestLibrarySearchOnAPhone shows the search on a phone's page, with where
// a song is kept after its artists.
func TestLibrarySearchOnAPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	if err := s.svc.Collection.SetLiked(context.Background(), libraryTrack("yt-1", "Hotline Bling", "Drake"), true); err != nil {
		t.Fatal(err)
	}
	s.searchScopeOf().Set(libraryScope)
	tt := testerOf(t, s, 392, 1200)
	show(s, tt, searchPath("hotline"))
	if !tt.HasText("Hotline Bling") || !tt.HasText(strings.ToLower(locales.SearchScopeLibrary())) {
		t.Errorf("phone: %q", tt.Texts())
	}
	if !tt.HasText(locales.LibraryLiked()) {
		t.Errorf("phone shows no word of where it's kept: %q", tt.Texts())
	}
}
