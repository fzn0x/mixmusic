package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// withReader has the system tell that a screen reader runs, or that none does.
func withReader(t *testing.T, runs bool) {
	t.Helper()
	was := systemReader
	systemReader = func() bool { return runs }
	t.Cleanup(func() { systemReader = was })
}

// foundTracks are songs of a search, by their titles.
func foundTracks(titles ...string) []media.Track {
	var out []media.Track
	for _, title := range titles {
		out = append(out, media.Track{ID: "yt:" + strings.ReplaceAll(strings.ToLower(title), " ", ""), Source: media.SourceYouTube, Title: title,
			Artists: []media.Ref{{Name: "Tam Reed"}}, DurationMs: 200000})
	}
	return out
}

// searchTest is a window whose search of "tide" hasn't come yet: with a screen
// reader if reads says so.
type searchTest struct {
	s    *shell
	tt   *ui.Tester
	load *loaded[app.SearchResponse]
}

func newSearchTest(t *testing.T, reads bool) *searchTest {
	t.Helper()
	x := &searchTest{s: newTestShell(t), load: &loaded[app.SearchResponse]{}}
	x.s.loads["search:tide"] = x.load
	x.tt = tester(t, x.s)
	if reads {
		x.tt.UseScreenReader()
	}
	x.settle()
	return x
}

func (x *searchTest) settle() {
	drain(x.s)
	settle(x.tt)
}

func (x *searchTest) key(mods ui.Modifiers, k ui.Key) {
	x.tt.Key(mods, k)
	x.settle()
}

// enter types tide in the search box and presses Enter.
func (x *searchTest) enter(t *testing.T) {
	t.Helper()
	if err := x.tt.Click(locales.TopbarSearch()); err != nil {
		t.Fatal(err)
	}
	x.s.boxHolds("")
	x.settle()
	x.tt.Type("tide")
	x.settle()
	if !x.tt.Focused(locales.TopbarSearch()) {
		t.Fatal("typing takes the focus out of the search box")
	}
	x.key(0, ui.KeyEnter)
	if got := x.s.router.Location(); got != searchPath("tide") {
		t.Fatalf("Enter goes to %q", got)
	}
	x.inBox(t, "before the results came")
}

func (x *searchTest) inBox(t *testing.T, when string) {
	t.Helper()
	if !x.tt.Focused(locales.TopbarSearch()) {
		t.Fatalf("%s, the focus is on %q, not in the search box", when, focusedName(x.tt))
	}
}

// fullSearch is what a search finds of everything, to fill the page past the
// window's foot.
func fullSearch() media.SearchResults {
	names := func(what string, n int) (out []string) {
		for i := range n {
			out = append(out, what+" "+strconv.Itoa(i))
		}
		return out
	}
	r := media.SearchResults{Tracks: foundTracks(names("Song", 20)...), Videos: foundTracks(names("Video", 10)...)}
	for _, n := range names("n", 40) {
		r.Albums = append(r.Albums, media.Album{ID: "yt:al" + n, Source: media.SourceYouTube, Title: "Album " + n})
		r.Artists = append(r.Artists, media.Artist{ID: "yt:ar" + n, Source: media.SourceYouTube, Name: "Artist " + n})
		r.Playlists = append(r.Playlists, media.Playlist{ID: "yt:pl" + n, Source: media.SourceYouTube, Title: "Playlist " + n})
	}
	return r
}

// after has the page show another search first, which found everything.
func (x *searchTest) after() {
	x.s.loads["search:kites"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: fullSearch()}}
	show(x.s, x.tt, searchPath("kites"))
	x.settle()
}

// lateSource adds a source of music, whose answer waits for release.
func (x *searchTest) lateSource() (release func()) {
	source, gate := seasideSource(), make(chan struct{})
	search := source.Search
	source.Search = func(ctx context.Context, q string) (media.SearchResults, error) {
		<-gate
		return search(ctx, q)
	}
	x.s.a.AddMusicSource(source)
	return func() { close(gate) }
}

// come has the results come.
func (x *searchTest) come(r media.SearchResults) {
	x.load.done, x.load.value = true, app.SearchResponse{YouTube: r}
	redraw(x.s)
	x.settle()
}

func (x *searchTest) on(t *testing.T, when, want string) {
	t.Helper()
	if got := focusedName(x.tt); !strings.HasPrefix(got, want) {
		t.Fatalf("%s, the focus is on %q, not %q", when, got, want)
	}
}

// TestSearchEnterGoesToTheFirstSong has Enter in the search box, while a screen
// reader runs, go on to the first song as the results come: the arrows go on
// from it, and Enter plays (#1823). Enter for the same search again goes there
// at once.
func TestSearchEnterGoesToTheFirstSong(t *testing.T) {
	withReader(t, true)
	x := newSearchTest(t, true)
	x.enter(t)
	x.tt.Announcements()
	x.come(media.SearchResults{Tracks: foundTracks("Low Tide", "High Tide"), Videos: foundTracks("Tide Live"), Albums: []media.Album{{ID: "yt:al", Source: media.SourceYouTube, Title: "Harbour"}}})
	x.on(t, "as the results came", "Low Tide")
	if got := x.tt.Announcements(); len(got) != 0 {
		t.Errorf("the window says %q beside it", got)
	}
	x.key(0, ui.KeyDown)
	x.on(t, "after Down", "High Tide")
	x.key(0, ui.KeyEnter)
	x.s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.Title == "High Tide"
	})

	if err := x.tt.Click(locales.TopbarSearch()); err != nil {
		t.Fatal(err)
	}
	x.settle()
	x.inBox(t, "after a click")
	redraw(x.s) // as something else changes
	x.settle()
	x.inBox(t, "as the page is made again")
	x.key(0, ui.KeyEnter)
	x.on(t, "after Enter again", "Low Tide")
	x.key(0, ui.KeyDown)
	x.on(t, "after Down again", "High Tide")
}

// TestSearchEnterFromAnotherSearch goes to the first song of a search from a page
// that another search was left for, which the router may keep (#1823).
func TestSearchEnterFromAnotherSearch(t *testing.T) {
	withReader(t, true)
	x := newSearchTest(t, true)
	x.s.loads["search:kites"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{Tracks: foundTracks("Paper Kites")}}}
	show(x.s, x.tt, searchPath("kites"))
	show(x.s, x.tt, "/library/mixes")
	x.enter(t)
	x.come(media.SearchResults{Tracks: foundTracks("Low Tide", "High Tide")})
	x.on(t, "as the results came", "Low Tide")
	x.key(0, ui.KeyDown)
	x.on(t, "after Down", "High Tide")
}

// TestSearchEnterWithoutReader leaves the focus in the search box with no screen
// reader, and with another program that reads the window (#1823).
func TestSearchEnterWithoutReader(t *testing.T) {
	for _, reads := range []bool{false, true} {
		withReader(t, !reads)
		x := newSearchTest(t, reads)
		if got := x.s.readerOn().Peek(); got != reads {
			t.Fatalf("something reads the window: %v, not %v", got, reads)
		}
		x.enter(t)
		x.come(media.SearchResults{Tracks: foundTracks("Low Tide")})
		x.inBox(t, "as the results came")
		if !x.tt.HasText("Low Tide") {
			t.Errorf("the results: %q", x.tt.Texts())
		}
	}
}

// TestSearchEnterWithNoSong goes to the first album or artist with no song, and
// says once that nothing was found, from the box, with none (#1823).
func TestSearchEnterWithNoSong(t *testing.T) {
	withReader(t, true)
	album := []media.Album{{ID: "yt:al", Source: media.SourceYouTube, Title: "Harbour"}}
	artist := []media.Artist{{ID: "yt:ar", Source: media.SourceYouTube, Name: "Tam Reed"}}
	for _, c := range []struct {
		name  string
		pivot int
		r     media.SearchResults
		focus string
		said  []string
	}{
		{"all, an album", 0, media.SearchResults{Albums: album}, "Harbour", nil},
		{"all, an artist", 0, media.SearchResults{Artists: artist}, "Tam Reed", nil},
		{"all, nothing", 0, media.SearchResults{}, "", []string{locales.SearchNoSongs()}},
		{"albums, one", 3, media.SearchResults{Tracks: foundTracks("Low Tide"), Albums: album}, "Harbour", nil},
		{"albums, none", 3, media.SearchResults{Tracks: foundTracks("Low Tide")}, "", []string{locales.PhonePageNoResults()}},
		{"artists, none", 4, media.SearchResults{}, "", []string{locales.PhonePageNoResults()}},
		{"playlists, none", 5, media.SearchResults{}, "", []string{locales.PhonePageNoResults()}},
	} {
		for _, first := range []bool{true, false} {
			testNoSong(t, c.name, c.pivot, c.r, c.focus, c.said, first)
		}
	}
}

// testNoSong searches with the pivot chosen, which finds r: the focus goes to
// focus, or, with "", stays in the box, and the window says said. It is the
// window's first search, or follows one that filled the page.
func testNoSong(t *testing.T, name string, pivot int, r media.SearchResults, focus string, said []string, first bool) {
	if !first {
		name += ", after another search"
	}
	t.Run(name, func(t *testing.T) {
		x := newSearchTest(t, true)
		if !first {
			x.after()
		}
		x.s.searchPivotOf().Set(pivot)
		x.settle()
		x.enter(t)
		x.tt.Announcements()
		x.come(r)
		if focus != "" {
			x.on(t, "as the results came", focus)
		} else {
			x.inBox(t, "with nothing found")
		}
		redraw(x.s)
		x.settle()
		if got := x.tt.Announcements(); !slices.Equal(got, said) {
			t.Errorf("the window says %q, not %q", got, said)
		}
		if said != nil && !x.tt.HasText(said[0]) {
			t.Errorf("the page doesn't show %q: %q", said[0], x.tt.Texts())
		}
		if focus == "Harbour" {
			x.key(0, ui.KeySpace) // which plays or pauses from where a click left the focus
			if got := x.s.router.Location(); got != albumPath("yt:al") {
				t.Errorf("Space on the album goes to %q", got)
			}
		}
	})
}

// TestSearchEnterLeftBeforeResults keeps the focus where the user went on to
// before the results came: elsewhere in the window, back in the box from there,
// typing on, among the suggestions, or on another page (#1823).
func TestSearchEnterLeftBeforeResults(t *testing.T) {
	withReader(t, true)
	for _, c := range []struct {
		name  string
		leave func(x *searchTest)
	}{
		{"Tab", func(x *searchTest) { x.key(0, ui.KeyTab) }},
		{"Tab and back", func(x *searchTest) { x.key(0, ui.KeyTab); x.key(ui.Shift, ui.KeyTab) }},
		{"typing on", func(x *searchTest) { x.tt.Type("s"); x.settle() }},
		{"typing on, its suggestions closed", func(x *searchTest) { x.tt.Type("s"); x.settle(); x.key(0, ui.KeyEscape) }},
		{"the suggestions", func(x *searchTest) { x.key(0, ui.KeyDown) }},
		{"another page", func(x *searchTest) { show(x.s, x.tt, "/library/mixes") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newSearchTest(t, true)
			x.enter(t)
			c.leave(x)
			want := focusedName(x.tt)
			x.come(media.SearchResults{Tracks: foundTracks("Low Tide")})
			x.on(t, "as the results came", want)
			if strings.HasPrefix(want, "Low Tide") {
				t.Fatalf("the focus was on %q before", want)
			}
			// Nor later, as the page shows anew.
			show(x.s, x.tt, "/library/mixes")
			show(x.s, x.tt, searchPath("tide"))
			x.settle()
			if got := focusedName(x.tt); strings.HasPrefix(got, "Low Tide") {
				t.Errorf("the page visited later gives the focus to %q", got)
			}
		})
	}
}

// TestSearchEnterWaitsForEverySource waits with no song for the sources of music
// that haven't answered, whose first song then takes the focus, and goes to a
// podcast or an episode where the page shows those (#1823).
func TestSearchEnterWaitsForEverySource(t *testing.T) {
	withReader(t, true)
	x := newSearchTest(t, true)
	release := x.lateSource()
	x.enter(t)
	x.come(media.SearchResults{Videos: foundTracks("Tide Live"), Albums: []media.Album{{ID: "yt:al", Source: media.SourceYouTube, Title: "Breakwater"}}})
	if !x.tt.HasText("Breakwater") {
		t.Fatalf("the results: %q", x.tt.Texts())
	}
	x.inBox(t, "with a video and an album alone so far")
	release()
	until(t, x.s, x.tt, "the song of the source", func() bool { return x.tt.HasText("Low Tide") })
	x.settle()
	x.on(t, "as the source answered", "Low Tide")

	for _, c := range []struct {
		focus string
		found media.PodcastResults
	}{
		{"Harbour Talks", media.PodcastResults{Podcasts: []media.Podcast{{ID: "yt:pod", Source: media.SourceYouTube, Title: "Harbour Talks"}}, Episodes: foundTracks("Low Tide")}},
		{"Low Tide", media.PodcastResults{Episodes: foundTracks("Low Tide")}},
	} {
		x := newSearchTest(t, true)
		x.s.searchPivotOf().Set(slices.Index(searchPivots, "podcasts"))
		x.s.loads["search-podcasts:tide"] = &loaded[app.PodcastSearch]{done: true, value: app.PodcastSearch{YouTube: c.found}}
		x.enter(t)
		x.come(media.SearchResults{})
		x.on(t, "among podcasts", c.focus)
	}
}

// TestSystemReader asks this system whether a screen reader runs, either answer
// being right (#1823).
func TestSystemReader(t *testing.T) { t.Logf("a screen reader runs: %v", systemReaderRuns()) }

// TestSearchEnterBackOnAPage goes to the first song from the box on a page that
// Back shows again: one that a source answered while another page showed, and one
// whose search was made again since (#1823).
func TestSearchEnterBackOnAPage(t *testing.T) {
	withReader(t, true)
	again := func(t *testing.T, x *searchTest, want string) {
		t.Helper()
		if got := x.s.router.Location(); got != searchPath("tide") {
			t.Fatalf("Back goes to %q", got)
		}
		if err := x.tt.Click(locales.TopbarSearch()); err != nil {
			t.Fatal(err)
		}
		x.settle()
		x.inBox(t, "after a click")
		x.key(0, ui.KeyEnter)
		x.on(t, "after Enter", want)
	}
	t.Run("a source answered", func(t *testing.T) {
		x := newSearchTest(t, true)
		release := x.lateSource()
		x.enter(t)
		x.come(media.SearchResults{Tracks: foundTracks("Blue One", "Blue Two")})
		x.on(t, "as the results came", "Blue One")
		show(x.s, x.tt, "/library/mixes")
		x.settle()
		release()
		key := "searchplugin:" + string(media.PluginSource("seaside", "archive")) + ":tide"
		until(t, x.s, x.tt, "the source's answer", func() bool {
			l, ok := x.s.loads[key].(*loaded[media.SearchResults])
			return ok && l.done
		})
		x.settle()
		x.s.router.Back()
		x.settle()
		again(t, x, "Low Tide")
	})
	t.Run("searched again since", func(t *testing.T) {
		x := newSearchTest(t, true)
		x.enter(t)
		x.come(media.SearchResults{Tracks: foundTracks("Blue One", "Blue Two")})
		show(x.s, x.tt, "/library/mixes")
		show(x.s, x.tt, searchPath("tide"))
		x.settle()
		for range 2 {
			x.s.router.Back()
			x.settle()
		}
		again(t, x, "Blue One")
	})
}

// TestSearchEnterHeld holds Enter in the search box, with the results there: the
// album it goes to doesn't open, nor does the song play, until Enter is pressed
// again (#1823).
func TestSearchEnterHeld(t *testing.T) {
	withReader(t, true)
	for _, c := range []struct {
		focus string
		r     media.SearchResults
	}{
		{"Album n 0", media.SearchResults{Albums: fullSearch().Albums}},
		{"Low Tide", media.SearchResults{Tracks: foundTracks("Low Tide")}},
	} {
		x := newSearchTest(t, true)
		x.load.done, x.load.value = true, app.SearchResponse{YouTube: c.r}
		if err := x.tt.Click(locales.TopbarSearch()); err != nil {
			t.Fatal(err)
		}
		x.tt.Type("tide")
		x.settle()
		x.tt.KeyPress(0, ui.KeyEnter)
		x.settle()
		for range 3 {
			x.tt.KeyRepeat(0, ui.KeyEnter)
			x.settle()
		}
		x.tt.KeyRelease(0, ui.KeyEnter)
		x.settle()
		x.on(t, "with Enter held", c.focus)
		if _, plays := x.s.p.State().Current(); plays || x.s.router.Location() != searchPath("tide") {
			t.Errorf("Enter held goes to %q, playing %v", x.s.router.Location(), plays)
		}
	}
}

// TestNothingFoundWaits says "Nothing found." only once every source of music has
// answered (#1823).
func TestNothingFoundWaits(t *testing.T) {
	x := newSearchTest(t, false)
	release := x.lateSource()
	x.s.searchPivotOf().Set(slices.Index(searchPivots, "playlists"))
	x.load.done = true
	show(x.s, x.tt, searchPath("tide"))
	x.settle()
	if x.tt.HasText(locales.PhonePageNoResults()) {
		t.Error("the page says that nothing was found before the source answered")
	}
	release()
	until(t, x.s, x.tt, "the page saying that nothing was found", func() bool { return x.tt.HasText(locales.PhonePageNoResults()) })
}

// TestNothingFoundBesideAnAlbum leaves "Nothing found." out beside an album of a
// source of music, also after a search scrolled far down (#1823).
func TestNothingFoundBesideAnAlbum(t *testing.T) {
	x := newSearchTest(t, false)
	x.s.a.AddMusicSource(seasideSource())
	x.s.searchPivotOf().Set(slices.Index(searchPivots, "albums"))
	x.after()
	until(t, x.s, x.tt, "the source's album", func() bool { return x.tt.HasText("Harbour") })
	for range 20 {
		x.tt.Scroll(pt(600, 500), 0, 200)
	}
	x.settle()
	x.load.done, x.load.value = true, app.SearchResponse{YouTube: media.SearchResults{Tracks: foundTracks("Low Tide")}}
	show(x.s, x.tt, searchPath("tide"))
	until(t, x.s, x.tt, "the source's album of the second search", func() bool { return x.tt.HasText("Harbour") })
	x.settle()
	if x.tt.HasText(locales.PhonePageNoResults()) {
		t.Errorf("the page with an album says that it found nothing: %q", x.tt.Texts())
	}
}

// TestSearchEnterFromFarDown goes to the first tile from the foot of the page
// too, which let the first shelf's tiles go: Enter for the same search builds
// them again (#1823).
func TestSearchEnterFromFarDown(t *testing.T) {
	withReader(t, true)
	x := &searchTest{s: newTestShell(t), load: &loaded[app.SearchResponse]{}}
	x.s.loads["search:tide"] = x.load
	source := seasideSource()
	source.Search = func(context.Context, string) (media.SearchResults, error) {
		return media.SearchResults{Albums: []media.Album{{ID: "seaside.archive:al", Source: source.Source(), Title: "Harbour"}}}, nil
	}
	x.s.a.AddMusicSource(source)
	x.tt = testerOf(t, x.s, 1000, 600)
	x.tt.UseScreenReader()
	x.settle()
	x.enter(t)
	r := fullSearch()
	r.Tracks, r.Videos = nil, nil
	x.come(r)
	first := "Harbour"
	until(t, x.s, x.tt, "the album of the source", func() bool { return x.tt.HasText(first) })
	x.settle()
	x.on(t, "as the results came", first)
	for range 20 {
		x.tt.Scroll(pt(600, 300), 0, 300)
	}
	x.settle()
	if got := focusedName(x.tt); strings.HasPrefix(got, first) {
		t.Fatalf("the first shelf keeps %q this far from it", got)
	}
	x.key(ui.Cmd, ui.KeyF)
	x.inBox(t, "after the keys that find")
	x.key(0, ui.KeyEnter)
	x.on(t, "from the foot of the page", first)
}
