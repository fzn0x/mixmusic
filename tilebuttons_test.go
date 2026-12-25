package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// readerButtons are the names of the buttons of names that a screen reader
// meets in the window, in its order.
func readerButtons(tt *ui.Tester, names ...string) []string {
	var got []string
	for _, a := range tt.AccessAll() {
		if (a.Role == ui.RoleButton || a.Role == ui.RoleMenuButton) && slices.Contains(names, a.Name) {
			got = append(got, a.Name)
		}
	}
	return got
}

// read has a screen reader read the window.
func read(s *shell, tt *ui.Tester) {
	tt.UseScreenReader()
	tt.Frame()
	drain(s)
	settle(tt)
}

// TestTileButtons has a screen reader meet a tile's button, which opens it, and
// those over its cover beside it, with no pointer over the tile: the play circle
// and a song's Add to queue and Play next (#1616). Without one they show for the
// pointer or the keyboard's focus alone.
func TestTileButtons(t *testing.T) {
	feed := shelves(1, 1)
	feed = append(feed, media.Shelf{Title: "Quick picks", Items: itemsOfTracks(testTracks[2])})
	song := testTracks[2].Title
	album := []string{"Album 0", locales.TilesPlay("Album 0")}
	songs := []string{song, locales.QueueButtonAdd(song), locales.QueueButtonPlayNext(song), locales.TilesPlay(song)}
	s, tt := homeShell(t, feed)
	if got := readerButtons(tt, append(album, songs...)...); !slices.Equal(got, []string{"Album 0", song}) {
		t.Errorf("before a screen reader runs, the tiles have the buttons %q", got)
	}
	read(s, tt)
	for _, label := range []string{locales.TilesPlay(song), locales.QueueButtonAdd(song)} {
		if err := tt.Click(label); err == nil {
			t.Errorf("a click where %q is unseen presses it", label)
		}
	}
	if got := readerButtons(tt, album...); !slices.Equal(got, album) {
		t.Errorf("a screen reader meets %q of the album's tile, not %q", got, album)
	}
	if got := readerButtons(tt, songs...); !slices.Equal(got, songs) {
		t.Errorf("a screen reader meets %q of the song's tile, not %q", got, songs)
	}
}

// TestTileOpensOrPlays opens a tile by its cover, and plays it by the circle over
// it, which the pointer or the keyboard's focus brings, and which doesn't open it
// too.
func TestTileOpensOrPlays(t *testing.T) {
	play := locales.TilesPlay(testTracks[2].Title)
	open := func(t *testing.T) (*shell, *ui.Tester) {
		s, tt := homeShell(t, []media.Shelf{{Title: "Quick picks", Items: itemsOfTracks(testTracks[2])}})
		if labeled(tt, play) {
			t.Fatal("the circle shows with no pointer over the tile")
		}
		return s, tt
	}
	plays := func(t *testing.T, s *shell) {
		t.Helper()
		s.settle(t, func(st player.State) bool {
			cur, ok := st.Current()
			return ok && cur.Track.ID == testTracks[2].ID
		})
	}

	t.Run("cover", func(t *testing.T) {
		s, tt := open(t)
		r, _ := tt.Find(testTracks[2].Title)
		tt.MoveTo(pt(r.X+20, r.Y+20))
		tt.Advance(time.Second)
		tt.ClickAt(pt(r.X+20, r.Y+20))
		drain(s)
		tt.Frame()
		if got, want := s.router.Path(), "/album/"+testTracks[2].Album.ID; got != want {
			t.Errorf("a click on the cover leads to %q, not %q", got, want)
		}
		if _, ok := s.p.State().Current(); ok {
			t.Error("a click on the cover plays")
		}
	})
	t.Run("circle", func(t *testing.T) {
		s, tt := open(t)
		r, _ := tt.Find(testTracks[2].Title)
		tt.MoveTo(pt(r.X+20, r.Y+20))
		tt.Advance(time.Second)
		if err := tt.RightClick(play); err != nil {
			t.Fatal(err)
		}
		if len(tt.Menu()) == 0 {
			t.Error("the tile's menu doesn't open over its circle")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		click(t, s, tt, play)
		plays(t, s)
		if got := s.router.Path(); got != "/" {
			t.Errorf("a click on the circle opened %q", got)
		}
	})
	t.Run("keys", func(t *testing.T) {
		s, tt := open(t)
		focusOn(t, tt, testTracks[2].Title)
		tt.Advance(time.Second)
		focusOn(t, tt, play)
		tt.Advance(time.Second)
		if !labeled(tt, play) {
			t.Fatal("the circle went as the focus came to it")
		}
		tt.Key(0, ui.KeyEnter)
		drain(s)
		tt.Frame()
		plays(t, s)
		if got := s.router.Path(); got != "/" {
			t.Errorf("Enter on the circle opened %q", got)
		}
	})
}

// TestPhoneTileMore gives a phone's tile a button for its menu while a screen
// reader runs, as a long press opens it otherwise (#1616).
func TestPhoneTileMore(t *testing.T) {
	asDevice(t, "android", 412, 1100)
	s := newTestShell(t)
	tt := testerOf(t, s, 412, 1100)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 1)}
	show(s, tt, "/")
	more := locales.TracksMoreFor("Album 0")
	if labeled(tt, more) {
		t.Error("the button shows with no screen reader")
	}
	read(s, tt)
	want := []string{"Album 0", locales.TilesPlay("Album 0"), more}
	if got := readerButtons(tt, want...); !slices.Equal(got, want) {
		t.Fatalf("a screen reader meets %q of the tile, not %q", got, want)
	}
	tapOn(t, s, tt, more)
	settle(tt)
	if got := s.router.Path(); got == "/" {
		t.Errorf("a finger where %q is unseen doesn't open the tile", more)
	}
	show(s, tt, "/")
	settle(tt)
	focusOn(t, tt, "Album 0")
	focusOn(t, tt, more)
	tt.Key(0, ui.KeyEnter)
	drain(s)
	settle(tt)
	if got := s.router.Path(); got != "/" || !tt.HasText(locales.PlayerPlay()) || !tt.HasText(locales.TilesDownload()) {
		t.Errorf("%q opened no menu, at %q: %q", more, got, tt.Texts())
	}
}

// TestSheetHidesOtherPages has a screen reader meet the page a phone's now
// playing sheet shows alone, and not those beside it, which are built for the
// finger that brings them (#1616).
func TestSheetHidesOtherPages(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: slices.Clone(testTracks[:3])})
	tt := testerOf(t, s, 412, 915)
	show(s, tt, "/")
	s.openNowSheet()
	settle(tt)
	s.phone.pageSig().Set(sheetLyrics)
	settle(tt)
	drain(s)
	settle(tt)
	playing, next := locales.PlayerShuffle(), locales.TracksMoreFor(testTracks[1].Title)
	for _, beside := range []string{playing, next} {
		if !labeled(tt, beside) {
			t.Errorf("%q isn't built beside the lyrics: %q", beside, tt.Texts())
		}
		if _, met := tt.AccessNamed(beside); met {
			t.Errorf("on the lyrics, a screen reader meets %q", beside)
		}
	}
	s.phone.pageSig().Set(sheetQueue)
	settle(tt)
	if _, met := tt.AccessNamed(next); !met {
		t.Errorf("on Up next, a screen reader doesn't meet %q", next)
	}
}
