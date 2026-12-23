package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// moreAlbums are n albums of YouTube Music titled name and their place, in
// two digits, as the items of a shelf.
func moreAlbums(name string, n int) []media.Item {
	items := make([]media.Item, n)
	for i := range items {
		items[i] = media.Item{Kind: media.ItemAlbum, Album: &media.Album{
			ID: fmt.Sprintf("yt:MPRE%s%02d", name, i), Source: media.SourceYouTube, Title: fmt.Sprintf("%s %02d", name, i),
		}}
	}
	return items
}

// moreTracks are n tracks of YouTube Music titled name and their place, in
// two digits.
func moreTracks(name string, n int) []media.Track {
	tracks := make([]media.Track, n)
	for i := range tracks {
		tracks[i] = testTrack(fmt.Sprintf("yt:%s%02d", name, i), fmt.Sprintf("%s %02d", name, i), "Artist", "", media.SourceYouTube)
	}
	return tracks
}

// homeOf shows Home with feed as YouTube Music's shelves, in a wide window.
func homeOf(t *testing.T, feed []media.Shelf) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.panel = ""
	tt := testerOf(t, s, 1400, 1200)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: feed}
	show(s, tt, "/")
	return s, tt
}

// labeled tells whether something shows the text, or has the label, s.
func labeled(tt *ui.Tester, s string) bool {
	_, ok := tt.Find(s)
	return ok
}

// revealAbove scrolls the page up, as reveal scrolls it down, until what
// is labeled label, above the view, shows clear of the top bar.
func revealAbove(tt *ui.Tester, label string) {
	b := tt.Image().Bounds()
	for range 100 {
		if r, ok := tt.Find(label); !ok || r.H > 0 && r.Y > 0.2*float32(b.Dy()) {
			return
		}
		tt.Scroll(float32(b.Dx())/2, float32(b.Dy())/2, 0, -revealStep)
	}
}

// scrollToText scrolls down until text appears in the built UI tree (for
// virtualized rows that do not exist until scrolled near) or the limit hits.
func scrollToText(tt *ui.Tester, text string) bool {
	b := tt.Image().Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	for range 120 {
		if tt.HasText(text) {
			return true
		}
		tt.Scroll(w/2, h/2, 0, revealStep)
	}
	return tt.HasText(text)
}

// TestShelfMoreButton offers More on a shelf of YouTube Music whose header
// opens a page, and on no other: not one whose button plays it, which
// keeps no page, nor Speed dial, whose History opens the Library's.
func TestShelfMoreButton(t *testing.T) {
	more := locales.ShelfMoreLabel("Listen again")
	picks := media.Shelf{Title: "Quick picks", Source: media.SourceYouTube, Items: moreAlbums("Pick", 6)}
	dial := media.Shelf{Title: "Speed dial", Source: media.SourceYouTube, Key: "FEmusic_history",
		Items: moreAlbums("Dial", 6), MoreID: "FEmusic_history"}
	again := media.Shelf{Title: "Listen again", Source: media.SourceYouTube, Key: "FEmusic_listen_again",
		Items: moreAlbums("Again", 6), MoreID: "FEmusic_listen_again", MoreParams: "ggMCCAI%3D"}

	_, tt := homeOf(t, []media.Shelf{picks, dial})
	if !tt.HasText("Pick 00") || !tt.HasText("Dial 00") {
		t.Fatalf("Home doesn't show the shelves: %q", tt.Texts())
	}
	if labeled(tt, locales.ShelfMoreLabel("Quick picks")) || labeled(tt, locales.ShelfMoreLabel("Speed dial")) {
		t.Errorf("shelves that open no page offer More: %q", tt.Texts())
	}

	s, tt := homeOf(t, []media.Shelf{picks, dial, again})
	if !labeled(tt, more) {
		t.Fatalf("a shelf that opens a page offers no More: %q", tt.Texts())
	}
	// It is Listen again's: the others stay rows.
	s.loads["more:FEmusic_listen_again/ggMCCAI%3D"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "Listen again", Source: media.SourceYouTube, Items: moreAlbums("Again", 30)},
	}}
	click(t, s, tt, more)
	if want := s.shelfMoreAt("home:youtube-2", again); !s.shelfMore.expanded[want] || len(s.shelfMore.expanded) != 1 {
		t.Errorf("More opened %v, want %q alone", s.shelfMore.expanded, want)
	}
	if !tt.HasText("Pick 00") || !tt.HasText("Dial 00") || !scrollToText(tt, "Again 29") {
		t.Errorf("Listen again opened in place shows: %q", tt.Texts())
	}
}

// TestShelfMoreGrid opens a shelf whose page is one long grid in place: a
// grid that wraps, of 48 tiles at first, then all of them, and its row
// again.
func TestShelfMoreGrid(t *testing.T) {
	more := locales.ShelfMoreLabel("New releases")
	less := locales.ShelfLessLabel("New releases")
	all := locales.ShelfShowAllLabel("New releases")
	whole := moreAlbums("Jam", 60)
	s, tt := homeOf(t, []media.Shelf{{Title: "New releases", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
		Items: whole[:10], MoreID: "FEmusic_new_releases_albums", MoreParams: "ggMCCAE%3D"}})
	s.loads["more:FEmusic_new_releases_albums/ggMCCAE%3D"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: whole},
	}}
	if !tt.HasText("Jam 09") || tt.HasText("Jam 10") || !shelfShows(tt, "New releases") {
		t.Fatalf("the shelf's row: %q", tt.Texts())
	}
	if labeled(tt, less) || labeled(tt, all) {
		t.Errorf("a row offers less, or show all: %q", tt.Texts())
	}

	click(t, s, tt, more)
	if shelfShows(tt, "New releases") || labeled(tt, more) || !labeled(tt, less) || !labeled(tt, all) {
		t.Errorf("the shelf opened has arrows: %v, More: %v, less: %v, show all: %v",
			shelfShows(tt, "New releases"), labeled(tt, more), labeled(tt, less), labeled(tt, all))
	}
	// A grid that wraps: the tiles of a row side by side, the next under.
	first, _ := tt.Find("Jam 00")
	second, _ := tt.Find("Jam 01")
	wrapped := false
	for i := 2; i < 16; i++ {
		if r, ok := tt.Find(fmt.Sprintf("Jam %02d", i)); ok && r.Y > first.Y {
			wrapped = true
			break
		}
	}
	if second.Y != first.Y || second.X <= first.X || !wrapped {
		t.Errorf("tiles at %v, %v (wrapped=%v), want rows that wrap", first, second, wrapped)
	}
	// Scroll to the foot of the capped grid to confirm it stops at moreInitialCap.
	if !reveal(tt, all) {
		t.Fatalf("show all button did not come into view")
	}
	if !tt.HasText("Jam 47") || tt.HasText("Jam 48") {
		t.Fatalf("the shelf opened shows 47: %v, 48: %v, want the first %d", tt.HasText("Jam 47"), tt.HasText("Jam 48"), moreInitialCap)
	}
	last, _ := tt.Find("Jam 47")
	if last.X+last.W > 1400 {
		t.Errorf("the last tile, at %v, runs out of the window", last)
	}

	click(t, s, tt, all)
	if !scrollToText(tt, "Jam 59") || !tt.HasText("Jam 48") || labeled(tt, all) {
		t.Fatalf("show all shows 48: %v, 59: %v, and still offers it: %v", tt.HasText("Jam 48"), tt.HasText("Jam 59"), labeled(tt, all))
	}

	// The shelf's header, scrolled away to reach show all, turns it back.
	revealAbove(tt, less)
	click(t, s, tt, less)
	if !tt.HasText("Jam 09") || tt.HasText("Jam 10") || !shelfShows(tt, "New releases") || !labeled(tt, more) || labeled(tt, less) {
		t.Fatalf("less left: %q", tt.Texts())
	}
	// Opened again, it shows the first 48 again.
	click(t, s, tt, more)
	if !reveal(tt, all) || !tt.HasText("Jam 47") || tt.HasText("Jam 48") {
		t.Errorf("opened again, it shows 47: %v, 48: %v", tt.HasText("Jam 47"), tt.HasText("Jam 48"))
	}
}

// TestShelfMoreWaitsAndFails shows that the page of a shelf opened is on
// its way, and why it didn't come, with what the shelf had, and a way to
// ask again.
func TestShelfMoreWaitsAndFails(t *testing.T) {
	more, less := locales.ShelfMoreLabel("Mixed for you"), locales.ShelfLessLabel("Mixed for you")
	s, tt := homeOf(t, []media.Shelf{{Title: "Mixed for you", Source: media.SourceYouTube, Key: "FEmusic_mixed_for_you",
		Items: moreAlbums("Mix", 8), MoreID: "FEmusic_mixed_for_you"}})
	const fetchKey = "more:FEmusic_mixed_for_you/"
	waiting := &loaded[[]media.Shelf]{}
	s.loads[fetchKey] = waiting
	click(t, s, tt, more)
	if !labeled(tt, locales.WidgetsLoading()) || !labeled(tt, less) || !tt.HasText("Mix 00") || !tt.HasText("Mix 07") {
		t.Fatalf("a page on its way (expected existing items visible): %q", tt.Texts())
	}

	waiting.done, waiting.err = true, errors.New("YouTube Music is away")
	tt.Frame()
	if !tt.HasText("YouTube Music is away") || !tt.HasText("Mix 07") || !labeled(tt, locales.WidgetsTryAgain()) || !labeled(tt, less) {
		t.Fatalf("a page that didn't come: %q", tt.Texts())
	}
	// Trying again forgets the answer, and asks for the page anew.
	click(t, s, tt, locales.WidgetsTryAgain())
	if l, ok := s.loads[fetchKey].(*loaded[[]media.Shelf]); !ok || l == waiting {
		t.Fatalf("try again didn't ask for the page again: %+v", s.loads[fetchKey])
	}
	s.loads[fetchKey] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Source: media.SourceYouTube, Items: moreAlbums("Mix", 20)}}}
	tt.Frame()
	if !tt.HasText("Mix 19") || tt.HasText("YouTube Music is away") {
		t.Errorf("the page that came: %q", tt.Texts())
	}
}

// TestShelfMoreShelves opens a shelf whose page has several shelves, as
// the user's recaps, in place: each a row under the shelf's title, which
// opens nothing further, and the shelf's own row again.
func TestShelfMoreShelves(t *testing.T) {
	more, less := locales.ShelfMoreLabel("Recaps"), locales.ShelfLessLabel("Recaps")
	songs := moreTracks("Repeat", 4)
	s, tt := homeOf(t, []media.Shelf{{Title: "Recaps", Source: media.SourceYouTube, Key: "UC93x5w-V7qZ2vC1c0kuFWqQ",
		Items: moreAlbums("Recap", 3), MoreID: "UC93x5w-V7qZ2vC1c0kuFWqQ", MorePageType: "MUSIC_PAGE_TYPE_USER_CHANNEL"}})
	s.loads["more:UC93x5w-V7qZ2vC1c0kuFWqQ/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "Songs on repeat", Source: media.SourceYouTube, Items: trackItems(songs)},
		{Title: "Artists on repeat", Source: media.SourceYouTube, Items: []media.Item{
			{Kind: media.ItemArtist, Artist: &media.Artist{ID: "yt:UCone", Source: media.SourceYouTube, Name: "Loop One"}},
			{Kind: media.ItemArtist, Artist: &media.Artist{ID: "yt:UCtwo", Source: media.SourceYouTube, Name: "Loop Two"}},
		}},
		// A shelf of the page with a More of its own opens nothing here.
		{Title: "Playlists", Source: media.SourceYouTube, Items: moreAlbums("List", 6), MoreID: "FEmusic_library_landing"},
	}}
	if !shelfShows(tt, "Recaps") || !tt.HasText("Recap 02") || shelfShows(tt, "Songs on repeat") {
		t.Fatalf("the shelf's row: %q", tt.Texts())
	}

	click(t, s, tt, more)
	for _, title := range []string{"Songs on repeat", "Artists on repeat", "Playlists"} {
		if !shelfShows(tt, title) {
			t.Errorf("the page's shelf %q doesn't show: %q", title, tt.Texts())
		}
	}
	if !tt.HasText("Repeat 03") || !tt.HasText("Loop Two") || !tt.HasText("List 05") {
		t.Errorf("the page's shelves miss items: %q", tt.Texts())
	}
	if tt.HasText("Recap 02") || shelfShows(tt, "Recaps") {
		t.Errorf("the shelf's own row stays beside its page's shelves: %q", tt.Texts())
	}
	if labeled(tt, more) || !labeled(tt, less) {
		t.Errorf("the shelf opened offers More: %v, less: %v", labeled(tt, more), labeled(tt, less))
	}
	if labeled(tt, locales.TilesOpen()) {
		t.Errorf("a shelf that isn't an artist's offers to open one: %q", tt.Texts())
	}
	// The shelf's title stays over them, and its buttons play their songs.
	if !labeled(tt, s.lk.words("Recaps")) || !labeled(tt, locales.TilesPlay("Recaps")) {
		t.Errorf("the shelf opened lost its title, or its play button: %q", tt.Texts())
	}

	click(t, s, tt, less)
	if !shelfShows(tt, "Recaps") || !tt.HasText("Recap 02") || shelfShows(tt, "Songs on repeat") || !labeled(tt, more) {
		t.Errorf("less left: %q", tt.Texts())
	}
}

// TestShelfMoreArtist opens the shelf of an artist's highlights in place:
// the shelves of their page, with a button that opens the page itself.
func TestShelfMoreArtist(t *testing.T) {
	more, open := locales.ShelfMoreLabel("EDEN"), locales.TilesOpen()
	const channel = "UCzn2gx8zzhF0A4Utk8TEDNQ"
	artist := media.Artist{ID: media.ID(media.SourceYouTube, channel), Source: media.SourceYouTube, Name: "EDEN", TopTracks: testTracks[:2]}
	s, tt := homeOf(t, []media.Shelf{{Title: "EDEN", Source: media.SourceYouTube, Key: channel,
		Items: moreAlbums("Eden", 4), MoreID: channel, MorePageType: "MUSIC_PAGE_TYPE_ARTIST"}})
	s.loads["more:"+channel+"/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "Top songs", Source: media.SourceYouTube, Items: trackItems(moreTracks("Top", 5))},
		{Title: "Albums", Source: media.SourceYouTube, Items: moreAlbums("Album", 5)},
		{Title: "Singles & EPs", Source: media.SourceYouTube, Items: moreAlbums("Single", 10)},
	}}
	s.loads["artist:"+artist.ID] = &loaded[media.Artist]{done: true, value: artist}
	if labeled(tt, open) {
		t.Fatalf("the shelf's row offers to open the artist: %q", tt.Texts())
	}

	click(t, s, tt, more)
	if !shelfShows(tt, "Top songs") || !shelfShows(tt, "Albums") || !shelfShows(tt, "Singles & EPs") || !tt.HasText("Top 04") {
		t.Fatalf("the artist's shelves: %q", tt.Texts())
	}
	if !labeled(tt, open) {
		t.Fatalf("the artist's shelf opened has no button to open them: %q", tt.Texts())
	}
	click(t, s, tt, open)
	if got, want := s.router.Path(), artistPath(artist.ID); got != want {
		t.Errorf("open went to %q, want the artist's page %q", got, want)
	}
}

// TestShelfMoreRecent offers More on the user's own Recently played once
// they played more tracks than it shows, and opens them in place, without
// asking a service: not while it shows all they played.
func TestShelfMoreRecent(t *testing.T) {
	more, less := locales.ShelfMoreLabel("Recently played"), locales.ShelfLessLabel("Recently played")
	s := newTestShell(t)
	s.panel = ""
	// Record enough plays to observe LocalShelves' built-in cap without hardcoding it.
	probe := moreTracks("Probe", 60)
	for _, tr := range probe {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	recentCap := len(s.svc.Catalog.LocalShelves()[0].Items)
	s = newTestShell(t)
	s.panel = ""
	played := moreTracks("Played", recentCap+4)
	for _, tr := range played[:recentCap] {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	lastFirst := fmt.Sprintf("Played %02d", recentCap-1)
	newest := fmt.Sprintf("Played %02d", recentCap+3)
	tt := testerOf(t, s, 1400, 1200)
	show(s, tt, "/")
	if !shelfShows(tt, "Recently played") || !tt.HasText(lastFirst) {
		t.Fatalf("Home's own shelf: %q", tt.Texts())
	}
	if labeled(tt, more) {
		t.Errorf("a shelf of all the user played offers More: %q", tt.Texts())
	}

	// Four more plays: the shelf holds the recentCap played last, the last first.
	for _, tr := range played[recentCap:] {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	if !tt.HasText(newest) || tt.HasText("Played 03") {
		t.Fatalf("the shelf's row of the %d played last: %q", recentCap, tt.Texts())
	}
	if !labeled(tt, more) {
		t.Fatalf("a shelf of more plays than it shows offers no More: %q", tt.Texts())
	}

	before := len(s.loads)
	click(t, s, tt, more)
	if !tt.HasText("Played 03") || shelfShows(tt, "Recently played") || !labeled(tt, less) || labeled(tt, more) {
		t.Fatalf("the shelf opened: %q", tt.Texts())
	}
	if recentCap+4 <= moreInitialCap && !tt.HasText("Played 00") {
		t.Fatalf("the shelf opened missing oldest track: %q", tt.Texts())
	}
	if len(s.loads) != before {
		t.Errorf("opening what the user played asked for %d things", len(s.loads)-before)
	}
	// The last played first, in rows that wrap.
	first, _ := tt.Find(newest)
	older, _ := tt.Find("Played 04")
	if older.Y <= first.Y {
		t.Errorf("tiles at %v … %v, want rows that wrap", first, older)
	}

	revealAbove(tt, less)
	click(t, s, tt, less)
	if !tt.HasText(newest) || tt.HasText("Played 03") || !shelfShows(tt, "Recently played") || !labeled(tt, more) {
		t.Errorf("less left: %q", tt.Texts())
	}
}

// TestShelfMorePlaylistNavigates opens a playlist-backed shelf's playlist page
// directly instead of issuing a single-column BrowseShelfMore request.
func TestShelfMorePlaylistNavigates(t *testing.T) {
	more := locales.ShelfMoreLabel("Trending")
	const rawID = "OLAK5uy_trending01"
	plID := media.ID(media.SourceYouTube, rawID)
	s, tt := homeOf(t, []media.Shelf{{Title: "Trending", Source: media.SourceYouTube, Key: "VL" + rawID,
		Items: moreAlbums("Trend", 4), MoreID: "VL" + rawID, MorePageType: "MUSIC_PAGE_TYPE_PLAYLIST"}})
	s.loads["playlist:"+plID] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: plID, Source: media.SourceYouTube, Title: "Trending"}}
	click(t, s, tt, more)
	if got, want := s.router.Path(), playlistPath(plID); got != want {
		t.Errorf("More on playlist shelf navigated to %q, want %q", got, want)
	}
	if _, fetched := s.loads["more:VL"+rawID+"/"]; fetched {
		t.Error("playlist shelf unexpectedly fetched BrowseShelfMore")
	}
	if len(s.shelfMore.expanded) != 0 {
		t.Errorf("playlist shelf left inline expanded state: %v", s.shelfMore.expanded)
	}
}

// TestShelfMoreRecentFiltersHidden does not offer More on Recently played when
// every extra older play is hidden by HideExplicit, and clears stale expanded
// state once the filtered count drops back.
func TestShelfMoreRecentFiltersHidden(t *testing.T) {
	more := locales.ShelfMoreLabel("Recently played")
	s := newTestShell(t)
	s.panel = ""
	for _, tr := range moreTracks("Probe", 60) {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	recentCap := len(s.svc.Catalog.LocalShelves()[0].Items)

	s = newTestShell(t)
	s.panel = ""
	played := moreTracks("Mix", recentCap+2)
	played[0].Explicit = true
	played[1].Explicit = true
	for _, tr := range played {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	tt := testerOf(t, s, 1400, 1200)
	show(s, tt, "/")
	if !labeled(tt, more) {
		t.Fatalf("expected More before HideExplicit: %q", tt.Texts())
	}
	click(t, s, tt, more)
	if len(s.shelfMore.expanded) != 1 {
		t.Fatalf("expected Recently played expanded: %v", s.shelfMore.expanded)
	}
	s.setPref(func(st *settings.Settings) { st.HideExplicit = true })
	tt.Frame()
	if labeled(tt, more) {
		t.Errorf("More still shown when extra plays are all explicit: %q", tt.Texts())
	}
	if len(s.shelfMore.expanded) != 0 {
		t.Errorf("stale expanded state lingered after filtering: %v", s.shelfMore.expanded)
	}
}

// TestShelfMoreCountryKey ensures expanded more:* shelves are refetched when
// YouTube Music's content country changes.
func TestShelfMoreCountryKey(t *testing.T) {
	if !youtubeCountryKey("more:FEmusic_new_releases_albums/") {
		t.Error("youtubeCountryKey returned false for more:* key")
	}
}

// TestShelfMoreGridBuildsNearRows verifies that expanding a long shelf with
// Show all builds only the grid rows near the viewport, preserves unique tile
// keys and partial last-row alignment, and swaps rows in as the page scrolls.
func TestShelfMoreGridBuildsNearRows(t *testing.T) {
	// 203 = 7 * 29 is not divisible by 2..6, so the last row is partial.
	const n = 203
	more := locales.ShelfMoreLabel("New releases")
	all := locales.ShelfShowAllLabel("New releases")
	less := locales.ShelfLessLabel("New releases")

	whole := moreAlbums("Long", n)
	s := newTestShell(t)
	s.panel = ""
	tt := testerOf(t, s, 1280, 820)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{
		Title: "New releases", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
		Items: whole[:8], MoreID: "FEmusic_new_releases_albums",
	}}}
	s.loads["more:FEmusic_new_releases_albums/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: whole},
	}}
	show(s, tt, "/")

	var built []string
	orig := moreGridTile
	t.Cleanup(func() { moreGridTile = orig })
	moreGridTile = func(sh *shell, c *ui.Context, key string, it media.Item, tracks []media.Track) {
		built = append(built, key)
		orig(sh, c, key, it, tracks)
	}
	captureFrame := func() map[string]bool {
		t.Helper()
		for range 8 {
			if !tt.FramePending() {
				break
			}
			tt.Frame()
		}
		built = built[:0]
		tt.Frame()
		if tt.FramePending() {
			t.Fatalf("grid did not settle; frame still pending")
		}
		seen := make(map[string]bool, len(built))
		for _, k := range built {
			if seen[k] {
				t.Fatalf("duplicate tile key built in one frame: %q", k)
			}
			seen[k] = true
		}
		return seen
	}

	click(t, s, tt, more)
	if s.shelfMore.rowHeight <= 0 {
		t.Fatalf("expected measured rowHeight after expanding, got %v", s.shelfMore.rowHeight)
	}
	click(t, s, tt, all)

	// Scroll back to the top of the shelf and inspect one settled frame.
	revealAbove(tt, less)
	topBuilt := captureFrame()
	if len(topBuilt) == 0 || len(topBuilt) >= n/2 {
		t.Fatalf("at top of Show all grid, built %d of %d tiles (want far fewer)", len(topBuilt), n)
	}
	if !tt.HasText("Long 00") || tt.HasText("Long 202") {
		t.Fatalf("at top of grid: first=%v last=%v", tt.HasText("Long 00"), tt.HasText("Long 202"))
	}
	// Count columns from row 0 to confirm the last row is partial.
	r0, _ := tt.Find("Long 00")
	cols := 0
	for i := range 12 {
		if r, ok := tt.Find(fmt.Sprintf("Long %02d", i)); ok && math.Abs(float64(r.Y-r0.Y)) < 0.5 {
			cols++
		} else {
			break
		}
	}
	if cols < 2 || n%cols == 0 {
		t.Fatalf("unexpected column count %d for n=%d", cols, n)
	}
	rNext, ok := tt.Find(fmt.Sprintf("Long %02d", cols))
	if !ok {
		t.Fatalf("second row's first tile not found")
	}
	step := rNext.Y - r0.Y
	wantStep := s.shelfMore.rowHeight + s.lk.gap*1.25
	if math.Abs(float64(step-wantStep)) > 1 {
		t.Errorf("row step = %v, want %v (rowHeight=%v, gapY=%v)", step, wantStep, s.shelfMore.rowHeight, s.lk.gap*1.25)
	}
	// Record total height from grid top to the bottom Less button before scrolling.
	bottomLessRect := func() ui.Rect {
		t.Helper()
		var last ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleButton && a.Name == less {
				last = a.Bounds
			}
		}
		if last == (ui.Rect{}) {
			t.Fatalf("bottom Less button not found in accessibility tree")
		}
		return last
	}
	topToBottom := bottomLessRect().Y - r0.Y

	// Scroll to the very bottom of the page.
	b := tt.Image().Bounds()
	for range 30 {
		tt.Scroll(float32(b.Dx())/2, float32(b.Dy())/2, 0, 2000)
	}
	botBuilt := captureFrame()
	if len(botBuilt) == 0 || len(botBuilt) >= n/2 {
		t.Fatalf("at bottom of Show all grid, built %d of %d tiles (want far fewer)", len(botBuilt), n)
	}
	if !tt.HasText("Long 202") || tt.HasText("Long 00") {
		t.Fatalf("at bottom of grid: first=%v last=%v", tt.HasText("Long 00"), tt.HasText("Long 202"))
	}
	// Partial last row starts aligned with column 0 of the full row above it.
	lastRowStart := (n / cols) * cols
	rLastStart, ok1 := tt.Find(fmt.Sprintf("Long %02d", lastRowStart))
	rPrevStart, ok2 := tt.Find(fmt.Sprintf("Long %02d", lastRowStart-cols))
	if !ok1 || !ok2 {
		t.Fatalf("could not find partial last row (%d) or row above (%d)", lastRowStart, lastRowStart-cols)
	}
	if math.Abs(float64(rLastStart.X-rPrevStart.X)) > 0.5 {
		t.Errorf("partial last row X=%v, row above X=%v", rLastStart.X, rPrevStart.X)
	}
	// Total distance between row 0 (via top spacer offset) and bottom Less stays exact.
	lastRowIndex := n / cols
	impliedTopToBottom := float32(lastRowIndex)*step + (bottomLessRect().Y - rLastStart.Y)
	if math.Abs(float64(impliedTopToBottom-topToBottom)) > 2 {
		t.Errorf("grid height shifted across scroll: top=%v bottom=%v", topToBottom, impliedTopToBottom)
	}
}

// TestShelfMoreAccessibleLabels ensures More, Show all, and both Less buttons
// carry accessible names containing the shelf's title, and fall back cleanly
// when a shelf has no title.
func TestShelfMoreAccessibleLabels(t *testing.T) {
	whole := moreAlbums("Release", 60)
	s, tt := homeOf(t, []media.Shelf{
		{Title: "Listen again", Source: media.SourceYouTube, Key: "FEmusic_listen_again",
			Items: moreAlbums("Again", 4), MoreID: "FEmusic_listen_again"},
		{Title: "New releases", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
			Items: whole[:6], MoreID: "FEmusic_new_releases_albums"},
		{Title: "   ", Source: media.SourceYouTube, Key: "FEmusic_untitled",
			Items: moreAlbums("Anon", 4), MoreID: "FEmusic_untitled"},
	})
	s.loads["more:FEmusic_new_releases_albums/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: whole},
	}}
	s.loads["more:FEmusic_untitled/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: moreAlbums("Anon", 10)},
	}}

	for _, title := range []string{"Listen again", "New releases"} {
		want := locales.ShelfMoreLabel(title)
		if !strings.Contains(want, title) {
			t.Fatalf("ShelfMoreLabel(%q) = %q does not contain title", title, want)
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, want); !ok {
			t.Errorf("missing accessible More button %q", want)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.ShelfMore()); !ok {
		t.Errorf("untitled shelf missing fallback More label %q", locales.ShelfMore())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.ShelfMoreLabel("")); ok {
		t.Errorf("untitled shelf unexpectedly used templated label %q", locales.ShelfMoreLabel(""))
	}
	if !tt.HasText(s.lk.sentence(s.lk.words(locales.ShelfMore()))) {
		t.Errorf("missing visible More button text")
	}

	click(t, s, tt, locales.ShelfMoreLabel("New releases"))
	wantAll := locales.ShelfShowAllLabel("New releases")
	wantLess := locales.ShelfLessLabel("New releases")
	if !strings.Contains(wantAll, "New releases") || !strings.Contains(wantLess, "New releases") {
		t.Fatalf("labels %q / %q missing title", wantAll, wantLess)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, wantAll); !ok {
		t.Errorf("missing accessible Show all button %q", wantAll)
	}
	lessCount := 0
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == wantLess {
			lessCount++
		}
	}
	if lessCount != 2 {
		t.Errorf("found %d accessible Less buttons named %q, want 2 (top and bottom)", lessCount, wantLess)
	}
	if !tt.HasText(s.lk.sentence(s.lk.words(locales.ShelfShowAll()))) || !tt.HasText(s.lk.sentence(s.lk.words(locales.ShelfLess()))) {
		t.Errorf("missing visible Show all or Less button text")
	}
	// Listen again keeps its distinct More button while New releases is expanded.
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.ShelfMoreLabel("Listen again")); !ok {
		t.Errorf("Listen again More button disappeared")
	}

	// Untitled shelf falls back cleanly to plain button labels for More, Show all, and Less.
	su, ttu := homeOf(t, []media.Shelf{
		{Title: "   ", Source: media.SourceYouTube, Key: "FEmusic_untitled",
			Items: moreAlbums("Anon", 6), MoreID: "FEmusic_untitled"},
	})
	su.loads["more:FEmusic_untitled/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: moreAlbums("Anon", 60)},
	}}
	if _, ok := ttu.AccessByRole(ui.RoleButton, locales.ShelfMore()); !ok {
		t.Errorf("untitled shelf missing fallback More label %q", locales.ShelfMore())
	}
	if _, ok := ttu.AccessByRole(ui.RoleButton, locales.ShelfMoreLabel("")); ok {
		t.Errorf("untitled shelf unexpectedly used templated label %q", locales.ShelfMoreLabel(""))
	}
	click(t, su, ttu, locales.ShelfMore())
	if _, ok := ttu.AccessByRole(ui.RoleButton, locales.ShelfLess()); !ok {
		t.Errorf("untitled shelf missing fallback Less label %q", locales.ShelfLess())
	}
	if _, ok := ttu.AccessByRole(ui.RoleButton, locales.ShelfShowAll()); !ok {
		t.Errorf("untitled shelf missing fallback Show all label %q", locales.ShelfShowAll())
	}
}

// TestShelfMoreOtherPages verifies inline expansion on Explore, mood pages,
// and Now playing's related shelves, which all render through itemShelf.
func TestShelfMoreOtherPages(t *testing.T) {
	s := newTestShell(t)
	s.panel = ""
	tt := testerOf(t, s, 1400, 1200)

	// Explore (New tab): browse shelf expands in place.
	s.loads["explore"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{
		Title: "New albums", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
		Items: moreAlbums("Exp", 4), MoreID: "FEmusic_new_releases_albums",
	}}}
	s.loads["more:FEmusic_new_releases_albums/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: moreAlbums("Exp", 12)},
	}}
	show(s, tt, "/explore/new")
	click(t, s, tt, locales.ShelfMoreLabel("New albums"))
	if !tt.HasText("Exp 11") {
		t.Fatalf("Explore shelf did not expand in place")
	}
	click(t, s, tt, locales.ShelfLessLabel("New albums"))
	if tt.HasText("Exp 11") {
		t.Fatalf("Explore shelf did not collapse")
	}

	// Mood page: distinct MoreParams keep sibling shelves independent.
	s.loads["mood:chill"] = &loaded[app.MoodPage]{done: true, value: app.MoodPage{
		Title: "Chill",
		Shelves: []media.Shelf{
			{Title: "Coffee blends", Source: media.SourceYouTube, Items: moreAlbums("Cof", 4),
				MoreID: "FEmusic_moods_and_genres_category", MoreParams: "p1"},
			{Title: "Unwind", Source: media.SourceYouTube, Items: moreAlbums("Unw", 4),
				MoreID: "FEmusic_moods_and_genres_category", MoreParams: "p2"},
		},
	}}
	s.loads["more:FEmusic_moods_and_genres_category/p1"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: moreAlbums("Cof", 10)},
	}}
	show(s, tt, "/mood/chill")
	click(t, s, tt, locales.ShelfMoreLabel("Coffee blends"))
	if !tt.HasText("Cof 09") || labeled(tt, locales.ShelfLessLabel("Unwind")) || !labeled(tt, locales.ShelfMoreLabel("Unwind")) {
		t.Fatalf("mood page expansion did not stay scoped to Coffee blends")
	}

	// Now playing: related artist shelf expands in place with Open.
	tr := testTracks[0]
	s.loads["lyrics:"+tr.ID] = &loaded[lyrics.Lyrics]{done: true}
	s.loads["related-"+tr.ID] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{
		Title: "Tame Impala", Source: media.SourceYouTube, Key: "UCtame",
		Items: moreAlbums("Tame", 4), MoreID: "UCtame", MorePageType: "MUSIC_PAGE_TYPE_ARTIST",
	}}}
	s.loads["more:UCtame/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "Top songs", Source: media.SourceYouTube, Items: trackItems(moreTracks("TameTop", 4))},
		{Title: "Albums", Source: media.SourceYouTube, Items: moreAlbums("TameAlb", 4)},
	}}
	s.p.PlayTracks([]media.Track{tr}, 0)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == tr.ID
	})
	show(s, tt, "/now-playing")
	click(t, s, tt, locales.ShelfMoreLabel("Tame Impala"))
	if !shelfShows(tt, "Top songs") || !labeled(tt, locales.TilesOpen()) || !labeled(tt, locales.ShelfLessLabel("Tame Impala")) {
		t.Fatalf("Now playing related artist shelf did not expand cleanly")
	}
}
