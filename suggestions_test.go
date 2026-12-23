package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestSuggestedItemsAskTheirArtwork has the songs and artists the box
// suggests ask for their pictures as the suggestions show: in the popup,
// which a pose moves over its scroll view, MyGo's InView read false, and
// they stayed grey (egoist/mygo#4425).
func TestSuggestedItemsAskTheirArtwork(t *testing.T) {
	s := newTestShell(t)
	photo := media.Image{URL: "https://lh3.googleusercontent.com/suggested-artist=w120-h120", Width: 120, Height: 120}
	cover := media.Image{URL: "https://i.ytimg.com/vi/suggested/hqdefault.jpg", Width: 480, Height: 360}
	s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{
		Searches: []string{"daft punk"},
		Items: []media.Item{
			{Kind: media.ItemArtist, Artist: &media.Artist{ID: "ar-dp", Name: "Daft Punk", Artwork: []media.Image{photo}, Source: media.SourceYouTube}},
			{Kind: media.ItemTrack, Track: &media.Track{ID: "tr-gl", Title: "Get Lucky", Artwork: []media.Image{cover}, Source: media.SourceYouTube}},
		},
	}}
	tt := tester(t, s)
	tt.Click("Search")
	tt.Type("daft")
	tt.Advance(time.Second)
	if !tt.HasText("Get Lucky") {
		t.Fatalf("no suggestions: %q", tt.Texts())
	}
	// The addresses ask for the size shown: their names stay.
	var asked []string
	for k := range s.art.m {
		asked = append(asked, k.url)
	}
	for _, name := range []string{"suggested-artist", "vi/suggested/"} {
		if !slices.ContainsFunc(asked, func(u string) bool { return strings.Contains(u, name) }) {
			t.Errorf("the suggestions didn't ask for the picture of %s: %q", name, asked)
		}
	}
}

// TestSuggestedItems shows, below the searches the box suggests, the
// songs, albums, artists and playlists YouTube Music suggests, saying
// what each is and by whom, in the words of the layout (Tiles's are
// lowercase). The arrows reach them past the searches: a
// song chosen plays at once, and the others open their page.
func TestSuggestedItems(t *testing.T) {
	s := newTestShell(t)
	daft := []media.Ref{{ID: "yt:UCdaft", Name: "Daft Punk"}}
	song := media.Track{ID: "yt:4D7u5KF7SP8", Source: media.SourceYouTube, Title: "Get Lucky", Artists: daft, DurationMs: 248000}
	s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{
		Searches: []string{"daft punk"},
		Items: []media.Item{
			{Kind: media.ItemArtist, Artist: &media.Artist{ID: "yt:UCdaft", Source: media.SourceYouTube, Name: "Daft Punk"}},
			{Kind: media.ItemTrack, Track: &song},
			{Kind: media.ItemAlbum, Album: &media.Album{ID: "yt:MPREb_ram", Source: media.SourceYouTube, Title: "Random Access Memories", Artists: daft, Kind: media.AlbumKindAlbum}},
			{Kind: media.ItemPlaylist, Playlist: &media.Playlist{ID: "yt:PLchill", Source: media.SourceYouTube, Title: "Chill Bangers", Owner: "YouTube Music"}},
		},
	}}
	s.loads["album:yt:MPREb_ram"] = &loaded[media.Album]{done: true, value: media.Album{ID: "yt:MPREb_ram", Source: media.SourceYouTube, Title: "Random Access Memories"}}
	s.loads["playlist:yt:PLchill"] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: "yt:PLchill", Source: media.SourceYouTube, Title: "Chill Bangers"}}
	s.loads["artist:yt:UCdaft"] = &loaded[media.Artist]{done: true, value: media.Artist{ID: "yt:UCdaft", Source: media.SourceYouTube, Name: "Daft Punk"}}
	tt := tester(t, s)
	open := func() []string {
		t.Helper()
		s.searchText().Set("")
		redraw(s)
		if err := tt.Click("Search"); err != nil {
			t.Fatal(err)
		}
		tt.Type("daft")
		tt.Advance(time.Second)
		return tt.Texts()
	}

	texts := open()
	for _, want := range []string{"daft punk", "artist", "Get Lucky", "song · Daft Punk", "Random Access Memories", "album · Daft Punk", "Chill Bangers", "playlist · YouTube Music"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("the suggestions lack %q: %q", want, texts)
		}
	}
	if slices.Index(texts, "Get Lucky") < slices.Index(texts, "daft punk") {
		t.Errorf("the items come before the searches: %q", texts)
	}

	// From daft, highlighted as typed: daft punk, the artist, the song.
	for range 3 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == song.ID
	})
	if got := s.router.Location(); got == searchPath("daft") {
		t.Errorf("choosing the song searched as well")
	}

	for label, want := range map[string]string{
		"Random Access Memories, album · Daft Punk": albumPath("yt:MPREb_ram"),
		"Chill Bangers, playlist · YouTube Music":   playlistPath("yt:PLchill"),
		"Daft Punk, artist":                         artistPath("yt:UCdaft"),
	} {
		open()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if got := s.router.Location(); got != want {
			t.Errorf("a click on %s went to %q", label, got)
		}
	}
}

// TestSuggestedItemsFit has the suggestions scroll in a window too short
// for them all, rather than run past its bottom, and a long title end in
// an ellipsis, rather than widen them past the search box.
func TestSuggestedItemsFit(t *testing.T) {
	s := newTestShell(t)
	var items []media.Item
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		items = append(items, media.Item{Kind: media.ItemTrack, Track: &media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: "Song " + id}})
	}
	long := "Get Lucky (feat. Pharrell Williams and Nile Rodgers) [Radio Edit, Remastered]"
	items[0].Track.Title = long
	s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{
		Searches: []string{"daft 1", "daft 2", "daft 3", "daft 4", "daft 5", "daft 6", "daft 7"}, Items: items,
	}}
	tt := testerOf(t, s, 920, 480)
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Type("daft")
	tt.Advance(time.Second)
	// The box holds the input 40 from its left (edge, padding, icon and gap)
	// and 50 from its right, after the button that identifies a song; the
	// popup is as wide, or 360 in a narrower box.
	in, _ := tt.Find("Search")
	if row, ok := tt.Find(long); !ok || row.X+row.W > in.X-40+max(in.W+90, 360) {
		t.Errorf("the long title shows at %v, the box's input at %v", row, in)
	}
	last, ok := tt.Find("Song e")
	if !ok {
		t.Fatalf("the suggestions are %q", tt.Texts())
	}
	const h = 480
	if last.Y+last.H <= h {
		t.Fatalf("the last song shows at %v, so the window had room for all", last)
	}
	for range 13 {
		tt.Key(0, ui.KeyDown)
	}
	if last, _ := tt.Find("Song e"); last.Y+last.H > h {
		t.Errorf("the last song, reached by the arrows, stays below the window, at %v", last)
	}
}

// TestCaptureSuggestions types in the search box and chooses a suggested
// song, as capture mode's act:search and act:suggested do: the
// suggestions show for what was typed, and the song plays.
func TestCaptureSuggestions(t *testing.T) {
	s := newTestShell(t)
	song := media.Track{ID: "yt:4D7u5KF7SP8", Source: media.SourceYouTube, Title: "Get Lucky", DurationMs: 248000}
	s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{
		Searches: []string{"daft punk"},
		Items: []media.Item{
			{Kind: media.ItemArtist, Artist: &media.Artist{ID: "yt:UCdaft", Source: media.SourceYouTube, Name: "Daft Punk"}},
			{Kind: media.ItemTrack, Track: &song},
		},
	}}
	tt := tester(t, s)
	s.typeSearch("daft")
	tt.Advance(time.Second)
	if !tt.HasText("daft punk") || !tt.HasText("Get Lucky") {
		t.Fatalf("typed in, the box suggests %q", tt.Texts())
	}
	s.chooseSuggested("song")
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == song.ID
	})
	tt.Frame()
	if tt.HasText("daft punk") {
		t.Errorf("once a song was chosen, the suggestions still show: %q", tt.Texts())
	}
}

// TestChosenSuggestionCaret has a search chosen among the suggestions run
// with the caret after its text, and on a phone drop the focus, which hides
// the soft keyboard over the results; a computer's keyboard covers nothing,
// so the box keeps the focus there (#1228).
func TestChosenSuggestionCaret(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		s.loads["suggest:wen"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"wendy"}}}
		width := 1280
		if phone {
			width = 400
		}
		tt := testerOf(t, s, width, 800)
		show(s, tt, "/search")
		if err := tt.Click("Search"); err != nil {
			t.Fatal(err)
		}
		tt.Type("wen")
		tt.Advance(time.Second)
		if err := tt.Click("wendy"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if s.query != "wendy" || s.router.Location() != searchPath("wendy") {
			t.Fatalf("phone %v: the query is %q at %q", phone, s.query, s.router.Location())
		}
		if got := tt.Focused("Search"); got == phone {
			t.Errorf("phone %v: the box has the focus: %v", phone, got)
		}
		if active, _ := tt.TextInputActive(); active == phone {
			t.Errorf("phone %v: the keyboard takes text: %v", phone, active)
		}
		if !phone {
			tt.Type("!")
			if s.query != "wendy!" {
				t.Errorf("typed after the choice, the box holds %q: the caret was not at the end", s.query)
			}
		}
	}
}
