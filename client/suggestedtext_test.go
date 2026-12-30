package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestSuggestedKeepsWhatWasTyped has the search box go on holding what was
// typed once an item among the suggestions, or a link's, is chosen: it held the
// value of the item's row, "artist:yt:UCdaft", which a phone showed back at
// Search (#1818). The suggestions close.
func TestSuggestedKeepsWhatWasTyped(t *testing.T) {
	const link = "https://music.youtube.com/channel/UCdaft"
	daft := media.Artist{ID: "yt:UCdaft", Source: media.SourceYouTube, Name: "Daft Punk"}
	item := media.Item{Kind: media.ItemArtist, Artist: &daft}
	l, ok := media.ParseLink(link)
	if !ok {
		t.Fatal("the link isn't one")
	}
	for _, d := range []struct {
		name string
		w    int
	}{{"a computer", 1280}, {"a phone", 390}} {
		for _, typed := range []string{"daft", link} {
			for _, enter := range []bool{false, true} {
				if d.w < phoneWidth {
					asDevice(t, "android", 390, 844)
				}
				s := newTestShell(t)
				// The first key of a keyboard makes a phone's window again.
				s.keyboardSeen = true
				s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Items: []media.Item{item}}}
				s.loads["link:"+l.URL()] = &loaded[app.Linked]{done: true, value: app.Linked{Item: item}}
				s.loads["artist:"+daft.ID] = &loaded[media.Artist]{done: true, value: daft}
				tt := testerOf(t, s, d.w, 844)
				show(s, tt, "/search")
				if err := tt.Click("Search"); err != nil {
					t.Fatal(err)
				}
				tt.Type(typed)
				tt.Advance(time.Second)
				if enter {
					if typed != link {
						tt.Key(0, ui.KeyDown)
					}
					tt.Key(0, ui.KeyEnter)
				} else if err := tt.Click("Daft Punk, artist"); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				if got := s.router.Location(); got != artistPath(daft.ID) {
					t.Fatalf("%s, %q, Enter %v: went to %q", d.name, typed, enter, got)
				}
				if got := s.searchText().Peek(); got != typed || s.query != typed {
					t.Errorf("%s, %q, Enter %v: the box holds %q, and is asked for %q", d.name, typed, enter, got, s.query)
				}
				if tt.HasText("Daft Punk, artist") || ui.Untrack(s.searchCombo.Open) {
					t.Errorf("%s, %q, Enter %v: the suggestions show again", d.name, typed, enter)
				}
				if on, _ := tt.TextInputActive(); on != (d.w >= phoneWidth) {
					t.Errorf("%s, %q, Enter %v: the box takes text %v", d.name, typed, enter, on)
				}
				if d.w >= phoneWidth {
					tt.Type("!")
					if got := s.searchText().Peek(); got != typed+"!" {
						t.Errorf("%s, %q, Enter %v: typed on, the box holds %q", d.name, typed, enter, got)
					}
					tt.Key(0, ui.KeyBackspace)
				}
				s.router.Back()
				tt.Advance(time.Second)
				if v, ok := tt.AccessByRole(ui.RoleComboBox, "Search"); !ok || v.Value != typed {
					t.Errorf("%s, %q, Enter %v: back at Search, the box shows %q", d.name, typed, enter, v.Value)
				}
				if d.w < phoneWidth {
					if err := tt.Click("Search"); err != nil {
						t.Fatal(err)
					}
				}
				// It suggests for the same text.
				tt.Type("!")
				tt.Key(0, ui.KeyBackspace)
				tt.Advance(time.Second)
				if !tt.HasText("Daft Punk, artist") {
					t.Errorf("%s, %q, Enter %v: it suggests no more: %q", d.name, typed, enter, tt.Texts())
				}
				for key := range s.loads {
					if strings.HasPrefix(key, "suggest:\x00") {
						t.Errorf("%s, %q, Enter %v: it asked for %q", d.name, typed, enter, key)
					}
				}
			}
		}
	}
}

// TestSuggestedLibrarySongPlays plays a song of Your library that the search box
// suggests there: it searched the song's ID (#1818).
func TestSuggestedLibrarySongPlays(t *testing.T) {
	s, tt := librarySearchOf(t, "x", libraryTrack("yt-1", "Daft Hotline", "Drake"))
	at := s.router.Location()
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Type("daft")
	tt.Advance(time.Second)
	if err := tt.Click("Daft Hotline, song · Drake"); err != nil {
		t.Fatal(err)
	}
	s.settle(t, func(st player.State) bool {
		it, ok := st.Current()
		return ok && it.Track.ID == "yt-1"
	})
	if got := s.router.Location(); got != at || s.searchText().Peek() != "daft" {
		t.Errorf("at %q, from %q, the box holds %q", got, at, s.searchText().Peek())
	}
}

// TestSearchLinkFillsBox opens a link to a search, as Identify's Search does, while
// the box has the focus: it holds the link's words, suggests for them, and one types
// on after them.
func TestSearchLinkFillsBox(t *testing.T) {
	s := newTestShell(t)
	daft := media.Artist{ID: "yt:UCdaft", Source: media.SourceYouTube, Name: "Daft Punk"}
	s.loads["suggest:daft punk"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Items: []media.Item{{Kind: media.ItemArtist, Artist: &daft}}}}
	tt := testerOf(t, s, 1280, 844)
	show(s, tt, "/")
	click(t, s, tt, "Search")
	tt.Type("kites")
	tt.Advance(time.Second)
	s.open("/search?q=daft+punk")
	drain(s)
	tt.Advance(time.Second)
	if ui.Untrack(s.searchCombo.Open) {
		t.Error("the suggestions show by themselves")
	}
	s.searchCombo.SetOpen(true)
	tt.Advance(time.Second)
	if !tt.HasText("Daft Punk, artist") {
		t.Errorf("it suggests nothing for the link's words: %q", tt.Texts())
	}
	tt.Type("!")
	if got := s.searchText().Peek(); got != "daft punk!" {
		t.Errorf("typed on, the box holds %q", got)
	}
}

// TestSearchLinkSuggestsOnPhone opens a link to a search from Home, where a phone
// has no box: Search's, made then, suggests for the link's words, and not for those
// typed there before.
func TestSearchLinkSuggestsOnPhone(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	daft := media.Artist{ID: "yt:UCdaft", Source: media.SourceYouTube, Name: "Daft Punk"}
	s.loads["suggest:daft punk"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Items: []media.Item{{Kind: media.ItemArtist, Artist: &daft}}}}
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/search")
	click(t, s, tt, "Search")
	tt.Type("kites")
	tt.Advance(time.Second)
	show(s, tt, "/")
	s.open("/search?q=daft+punk")
	drain(s)
	tt.Advance(time.Second)
	click(t, s, tt, "Search")
	s.searchCombo.SetOpen(true)
	tt.Advance(time.Second)
	if got := s.searchText().Peek(); got != "daft punk" || !tt.HasText("Daft Punk, artist") {
		t.Errorf("the box holds %q, and suggests %q", got, tt.Texts())
	}
}

// TestSearchKeyOpensLinkOnPhone presses the search key for a song's link before the
// box suggests what it names: the song plays, and the keyboard goes.
func TestSearchKeyOpensLinkOnPhone(t *testing.T) {
	const link = "https://music.youtube.com/watch?v=abcdefghijk"
	l, ok := media.ParseLink(link)
	if !ok {
		t.Fatal("the link isn't one")
	}
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	s.keyboardSeen = true
	track := testTracks[0]
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/search")
	click(t, s, tt, "Search")
	tt.Type(link)
	s.searchCombo.SetOpen(false)
	s.loads["link:"+l.URL()] = &loaded[app.Linked]{done: true, value: app.Linked{Item: media.Item{Kind: media.ItemTrack, Track: &track}}}
	if on, _ := tt.TextInputActive(); !on {
		t.Fatal("no keyboard to go")
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Advance(time.Second)
	s.settle(t, func(st player.State) bool {
		it, ok := st.Current()
		return ok && it.Track.ID == track.ID
	})
	if on, _ := tt.TextInputActive(); on {
		t.Error("the keyboard stays")
	}
}
