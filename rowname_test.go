package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// rowsRead are the rows of the list named list as a screen reader reads them:
// the name and the place of each, then what it meets inside, between slashes.
func rowsRead(t *testing.T, tt *ui.Tester, list string) (out []string) {
	t.Helper()
	of, ok := tt.AccessByRole(ui.RoleList, list)
	if !ok {
		t.Fatalf("no list named %q", list)
	}
	// Whose row each element is in, as the tree has parents first.
	rows := map[uint64]int{}
	for _, a := range tt.AccessAll() {
		in, inside := rows[a.ParentID]
		switch {
		case a.Role == ui.RoleListItem && a.ParentID == of.ID:
			rows[a.ID] = len(out)
			out = append(out, fmt.Sprintf("%s, %d of %d", a.Name, a.PosInSet, a.SetSize))
		case inside:
			rows[a.ID] = in
			if a.Name != "" {
				out[in] += " / " + a.Name
			}
		}
	}
	return out
}

// wantRows fails unless the rows of list read as want.
func wantRows(t *testing.T, tt *ui.Tester, list string, want ...string) {
	t.Helper()
	if got := rowsRead(t, tt, list); !slices.Equal(got, want) {
		t.Errorf("the rows of %q read\n%s\nwant\n%s", list, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestTrackRowsReadAsOne reads an album's songs as a screen reader does: each
// row once, with only what is true of it, then its buttons and links, each
// named with its song (#1602).
func TestTrackRowsReadAsOne(t *testing.T) {
	s := accessShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/album/al-x")
	list := locales.TracksOf("Paper Lanterns")
	wantRows(t, tt, list,
		"Midnight City, M83, 3:31, Playing, liked, YouTube Music, 1 of 3 / Midnight City, M83 / M83 / Like Midnight City / More for Midnight City",
		"Teardrop, Massive Attack, 3:31, liked, Spotify, 2 of 3 / Teardrop, Massive Attack / Massive Attack / Like Teardrop / More for Teardrop",
		"Strobe, deadmau5, 3:31, liked, YouTube Music, 3 of 3 / Strobe, deadmau5 / deadmau5 / Like Strobe / More for Strobe")

	// Paused, a song still reads as the current one, and a like taken back or
	// a dislike is heard at once.
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	s.setLiked(testTracks[1], false)
	s.setDisliked(testTracks[2], true)
	until(t, s, tt, "the rows to follow", func() bool {
		rows := rowsRead(t, tt, list)
		return strings.HasPrefix(rows[0], "Midnight City, M83, 3:31, Paused, liked, YouTube Music, 1 of 3 / Midnight City, M83 / ") &&
			strings.HasPrefix(rows[1], "Teardrop, Massive Attack, 3:31, Spotify, 2 of 3 / ") &&
			strings.HasPrefix(rows[2], "Strobe, deadmau5, 3:31, disliked, YouTube Music, 3 of 3 / ")
	})
}

// TestPhoneTrackRowsReadAsOne reads them on a phone, whose screen readers
// meet each part of a row after the row: the artists are no part there, nor a
// stop of a keyboard's Tab, and on a TV they are links as on a computer.
func TestPhoneTrackRowsReadAsOne(t *testing.T) {
	defer func(was bool, tv func() bool) { onPhone, television = was, tv }(onPhone, television)
	onPhone = true
	list := locales.TracksOf("Paper Lanterns")
	first := "Midnight City, M83, 3:31, Playing, liked, YouTube Music, 1 of 3 / Pause Midnight City / "
	for _, tv := range []bool{false, true} {
		television = func() bool { return tv }
		s := accessShell(t)
		tt := testerOf(t, s, 390, 900)
		show(s, tt, "/album/al-x")
		want := first + "Like Midnight City / More for Midnight City"
		if tv {
			want = first + "M83 / Like Midnight City / More for Midnight City"
		}
		if got := rowsRead(t, tt, list); got[0] != want {
			t.Errorf("a TV %v: the first row reads\n%s\nwant\n%s", tv, got[0], want)
		}
		tabsRead(t, tt)
	}
}

// TestPhoneOrderedRowsReadAsOne reads a list ordered by hand on a phone and
// on a TV, whose rows drag under a finger: their words are one button there
// (dragFace), which nobody hears, and holds no stop of Tab.
func TestPhoneOrderedRowsReadAsOne(t *testing.T) {
	defer func(was bool, tv func() bool) { onPhone, television = was, tv }(onPhone, television)
	onPhone = true
	for _, tv := range []bool{false, true} {
		television = func() bool { return tv }
		s := accessShell(t)
		o := trackListOptions{art: true, name: "Songs", move: func(from, to int) bool { return true }}
		tt := partTester(t, s, func() { s.trackList("songs", testTracks[:2], o) }, 600, 200)
		tt.Frame()
		artist := func(name string) string {
			if tv {
				return " / " + name
			}
			return ""
		}
		wantRows(t, tt, "Songs",
			"Midnight City, M83, 3:31, Playing, liked, YouTube Music, 1 of 2 / Pause Midnight City"+artist("M83")+" / Like Midnight City / More for Midnight City",
			"Teardrop, Massive Attack, 3:31, liked, Spotify, 2 of 2 / Play Teardrop"+artist("Massive Attack")+" / Like Teardrop / More for Teardrop")
		tabsRead(t, tt)
	}
}

// TestPhoneMenuGoesToEachArtist opens the menu of a song by two artists, which
// goes to both on a phone, whose rows link to none for a screen reader.
func TestPhoneMenuGoesToEachArtist(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	duet := testTracks[0]
	duet.Artists = []media.Ref{{ID: "ar-1", Name: "Ada"}, {Name: "Nobody's page"}, {ID: "ar-2", Name: "Bo"}}
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: []media.Track{duet}}}
		tt := testerOf(t, s, 390, 900)
		show(s, tt, "/album/al-x")
		if err := tt.Click(locales.TracksMoreFor(duet.Title)); err != nil {
			t.Fatal(err)
		}
		drain(s)
		settle(tt)
		menu := tt.Menu()
		if phone {
			menu = drawnMenu(tt)
		}
		if !slices.Contains(menu, locales.PanelGoToArtist("Ada")) || slices.Contains(menu, locales.PanelGoToArtist("Bo")) != phone {
			t.Errorf("a phone %v: the menu holds %q", phone, menu)
		}
	}
}

// TestPressRow presses a row's line on a phone, as a screen reader's double
// tap does, and what is in it with a finger, which presses that alone.
func TestPressRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		var line, inside int
		tt := partTester(t, s, func() {
			row := ui.Row().Label("line").Style(style.Width(200), style.Height(40))
			pressRow(row, func() { line++ })
			row.Children(func() {
				ui.ButtonBase().Label("inside").Style(style.Width(40), style.Height(40)).OnClick(func() { inside++ })
			})
		}, 200, 40)
		tapOn(t, s, tt, "inside")
		tap(s, tt, 150, 20)
		want := 0
		if phone {
			want = 1
		}
		if line != want || inside != 1 {
			t.Errorf("a phone %v: the line was pressed %d times and what is in it %d times", phone, line, inside)
		}
	}
}

// tabsRead goes through the window with Tab, and fails if it stops at what a
// screen reader has no word of.
func tabsRead(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for i := range 60 {
		tt.Key(0, ui.KeyTab)
		if !slices.ContainsFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Focused }) {
			t.Errorf("stop %d of Tab isn't read", i+1)
		}
	}
}

// TestRowTellsAllItShows has a row's name tell what its marks and columns do:
// that a song is explicit, hidden by the settings, how often it played and
// where it is kept.
func TestRowTellsAllItShows(t *testing.T) {
	s, _ := newKeptShell(t, keptTracks[0])
	explicit := testTracks[3]
	explicit.Explicit, explicit.Plays = true, 1200000
	tracks := []media.Track{keptTracks[0], explicit}
	o := trackListOptions{art: true, plays: true, name: "Songs", where: func(t media.Track) string { return "Mixes" }}
	named := func(phone bool) []string {
		s.phone.on = phone
		tt := partTester(t, s, func() { s.trackList("songs", tracks, o) }, 900, 200)
		tt.Frame()
		return rowsRead(t, tt, "Songs")
	}
	want := []string{
		rowSays(keptTracks[0].Title, names(keptTracks[0].Artists), rowLength(keptTracks[0]), "Downloaded", "Mixes", "YouTube Music, 1 of 2"),
		rowSays("Windowlicker, Explicit, Aphex Twin, 3:31", playsLabel(explicit), "Mixes", "YouTube Music, 2 of 2"),
	}
	for _, phone := range []bool{false, true} {
		for i, got := range named(phone) {
			if name, _, _ := strings.Cut(got, " / "); name != want[i] {
				t.Errorf("a phone %v: the row reads %q, want %q", phone, name, want[i])
			}
		}
	}
	s.setPref(func(st *settings.Settings) { st.HideExplicit = true })
	if got, want := named(false)[1], rowSays("Windowlicker, Explicit, Aphex Twin", locales.ExplicitTagHidden(), "3:31"); !strings.HasPrefix(got, want) {
		t.Errorf("a song the settings hide reads %q, want it to start %q", got, want)
	}
}

// TestLongListPlaces reads the place of a song among all of a list too long
// for one of MyGo's.
func TestLongListPlaces(t *testing.T) {
	s := newTestShell(t)
	tracks := make([]media.Track, listChunk+2)
	for i := range tracks {
		tracks[i] = testTracks[0]
	}
	var at, of int
	sizes := []int{}
	tt := partTester(t, s, func() {
		// The last rows alone are in the window.
		ui.ScrollView().Children(func() {
			s.trackList("songs", tracks, trackListOptions{name: "Songs"})
		})
	}, 900, 400)
	tt.Frame()
	tt.Scroll(pt(400, 200), 0, 1e7)
	tt.Frame()
	for _, a := range tt.AccessAll() {
		switch a.Role {
		case ui.RoleListItem:
			at, of = a.PosInSet, a.SetSize
		case ui.RoleList:
			sizes = append(sizes, a.SetSize)
		}
	}
	if !slices.Equal(sizes, []int{len(tracks), len(tracks)}) {
		t.Errorf("the list's two parts tell of %d songs, want %d each", sizes, len(tracks))
	}
	if at != len(tracks) || of != len(tracks) {
		t.Errorf("the last song reads as %d of %d, want %d of them", at, of, len(tracks))
	}
}

// TestQueueRowsReadAsOne reads the queue: an entry's place is its own in the
// queue, whose headings are none.
func TestQueueRowsReadAsOne(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := accessShell(t)
		s.p.PlayTracks(testTracks[:4], 1)
		s.settle(t, func(st player.State) bool { return st.Playing && st.Index == 1 })
		if err := s.svc.Collection.SetLiked(context.Background(), testTracks[3], true); err != nil {
			t.Fatal(err)
		}
		tt := partTester(t, s, func() { s.queueEntries() }, 390, 600)
		settle(tt)
		// What a row holds: its button on a computer, which names the song alone.
		holds := func(title, artist, press string) string {
			if phone {
				return press + " " + title + " / More for " + title
			}
			return title + ", " + artist
		}
		wantRows(t, tt, locales.PanelUpNext(),
			"Midnight City, M83, 3:31, liked, YouTube Music, 1 of 4 / "+holds("Midnight City", "M83", "Play"),
			"Teardrop, Massive Attack, 3:31, Playing, liked, Spotify, 2 of 4 / "+holds("Teardrop", "Massive Attack", "Pause"),
			"Strobe, deadmau5, 3:31, liked, YouTube Music, 3 of 4 / "+holds("Strobe", "deadmau5", "Play"),
			"Windowlicker, Aphex Twin, 3:31, liked, YouTube Music, 4 of 4 / "+holds("Windowlicker", "Aphex Twin", "Play"))
		if list, _ := tt.AccessByRole(ui.RoleList, locales.PanelUpNext()); list.SetSize != 4 {
			t.Errorf("a phone %v: the queue tells of %d entries, want 4", phone, list.SetSize)
		}
		for _, head := range []string{s.lk.words(locales.PanelPlayed()), s.lk.words(locales.NowPlayingTitle())} {
			if _, ok := tt.AccessByRole(ui.RoleHeading, head); !ok {
				t.Errorf("a phone %v: %q isn't a heading", phone, head)
			}
		}
		tabsRead(t, tt)
	}
}

// TestMiniQueueRowsReadAsOne reads the mini player's queue: an entry the
// queue passes over says so, and the current one says when it is paused.
func TestMiniQueueRowsReadAsOne(t *testing.T) {
	s := accessShell(t)
	tt := partTester(t, s, func() { s.miniQueue() }, 420, 300)
	settle(tt)
	wantRows(t, tt, locales.RailUpNext(),
		"Midnight City, M83, 3:31, Playing, liked, YouTube Music, 1 of 3 / Midnight City, M83",
		"Teardrop, Massive Attack, 3:31, liked, Spotify, 2 of 3 / Teardrop, Massive Attack",
		"Strobe, deadmau5, 3:31, liked, YouTube Music, 3 of 3 / Strobe, deadmau5")

	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	s.setArtistBlocked(media.Artist{Name: "deadmau5"}, true)
	s.settle(t, func(st player.State) bool { return st.Queue[2].Skip == player.SkipBlocked })
	settle(tt)
	wantRows(t, tt, locales.RailUpNext(),
		"Midnight City, M83, 3:31, Paused, liked, YouTube Music, 1 of 3 / Midnight City, M83",
		"Teardrop, Massive Attack, 3:31, liked, Spotify, 2 of 3 / Teardrop, Massive Attack",
		"Strobe, "+locales.PanelBlockedArtist("deadmau5")+", 3:31, liked, YouTube Music, 3 of 3 / Strobe, deadmau5")
}

// focusSays is what a screen reader says as the keyboard comes to a row: its
// button's name, what tells of it and its place.
func focusSays(t *testing.T, tt *ui.Tester) string {
	t.Helper()
	a := hasFocus(tt)
	if a.Role != ui.RoleButton {
		t.Fatalf("the focus is on %q, no button but %v", a.Name, a.Role)
	}
	return fmt.Sprintf("%s | %s | %d of %d", a.Name, a.Description, a.PosInSet, a.SetSize)
}

// TestRowsAreButtons goes through each list of songs and episodes with the
// keyboard, as a screen reader's user does: each row is a button, named by its
// title and artists alone, which tells after that what plays, and why a song
// doesn't (#1821).
func TestRowsAreButtons(t *testing.T) {
	says := func(t *testing.T, tt *ui.Tester, what, want string) {
		t.Helper()
		if got := focusSays(t, tt); got != want {
			t.Errorf("%s reads %q, want %q", what, got, want)
		}
	}
	t.Run("songs", func(t *testing.T) {
		s := accessShell(t)
		tt := testerOf(t, s, 1280, 900)
		show(s, tt, "/album/al-x")
		focusRow(t, s, tt, "Midnight City")
		says(t, tt, "the song playing", "Midnight City, M83 | Playing | 1 of 3")
		s.p.Toggle()
		s.settle(t, func(st player.State) bool { return !st.Playing })
		settle(tt)
		says(t, tt, "the song paused", "Midnight City, M83 | Paused | 1 of 3")
		tt.Key(0, ui.KeyDown)
		drain(s)
		settle(tt)
		says(t, tt, "Down", "Teardrop, Massive Attack |  | 2 of 3")

		// Right goes on to what Enter doesn't do, and round to the row.
		var stops []string
		for range 5 {
			tt.Key(0, ui.KeyRight)
			drain(s)
			settle(tt)
			stops = append(stops, focusedName(tt))
		}
		if want := []string{"Massive Attack", "Like Teardrop", "More for Teardrop", "Teardrop, Massive Attack", "Massive Attack"}; !slices.Equal(stops, want) {
			t.Errorf("Right goes to %q, want %q", stops, want)
		}
	})
	t.Run("a mix", func(t *testing.T) {
		s := accessShell(t)
		blocked := testTracks[1]
		blocked.Explicit = true
		s.setPref(func(st *settings.Settings) { st.HideExplicit = true })
		// Some of a longer list, after others.
		o := trackListOptions{art: true, plays: true, name: "Songs", before: 10, of: 40, where: func(media.Track) string { return "Mixes" }}
		tt := partTester(t, s, func() { s.trackList("songs", []media.Track{testTracks[2], blocked}, o) }, 900, 200)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		says(t, tt, "a song", "Strobe, deadmau5 |  | 11 of 40")
		tt.Key(0, ui.KeyDown)
		says(t, tt, "a song hidden", "Teardrop, Massive Attack | "+locales.ExplicitTagHidden()+" | 12 of 40")
	})
	for _, list := range []string{"queue", "mini"} {
		t.Run(list, func(t *testing.T) {
			s := accessShell(t)
			s.setArtistBlocked(media.Artist{Name: "deadmau5"}, true)
			s.settle(t, func(st player.State) bool { return st.Queue[2].Skip == player.SkipBlocked })
			view := s.queueEntries
			if list == "mini" {
				view = s.miniQueue
			}
			tt := partTester(t, s, view, 420, 400)
			settle(tt)
			tt.Key(0, ui.KeyTab)
			says(t, tt, "the entry playing", "Midnight City, M83 | Playing | 1 of 3")
			tt.Key(0, ui.KeyDown)
			says(t, tt, "the next", "Teardrop, Massive Attack |  | 2 of 3")
			tt.Key(0, ui.KeyDown)
			says(t, tt, "an entry passed over", "Strobe, deadmau5 | "+locales.BlockedNote()+" | 3 of 3")
		})
	}
	t.Run("episodes", func(t *testing.T) {
		for _, shows := range []bool{false, true} {
			s := newPodcastShell(t)
			day := func(i int) string { return releasedLabel(testShow.Episodes[i].Episode.Released, time.Now()) }
			o := episodeListOptions{show: shows, all: testShow.Episodes, name: "Episodes"}
			tt := partTester(t, s, func() { s.episodeList("eps", testShow.Episodes, o) }, 900, 400)
			settle(tt)
			tt.Key(0, ui.KeyTab)
			tt.Key(0, ui.KeyDown)
			name := "Why we dream"
			if shows {
				name += ", " + testShow.Episodes[1].Episode.Show.Name
			}
			says(t, tt, "an episode", name+" | "+day(1)+", 34 min, 12 min left | 2 of 3")
		}
	})
}

// TestRowsPressed plays a row by Enter. Space, though the row reads as a button,
// plays or pauses what plays, as in the window.
func TestRowsPressed(t *testing.T) {
	for key, want := range map[ui.Key]int{ui.KeyEnter: 1, ui.KeySpace: 0} {
		s := accessShell(t)
		tt := testerOf(t, s, 1280, 900)
		show(s, tt, "/album/al-x")
		focusRow(t, s, tt, "Teardrop")
		tt.Key(0, key)
		s.settle(t, func(st player.State) bool { return st.Index == 1 || !st.Playing })
		if st := s.p.State(); st.Index != want || st.Playing != (want == 1) {
			t.Errorf("key %v: entry %d, playing %v", key, st.Index, st.Playing)
		}
	}
}

// TestRowButtonLeavesThePointer clicks on a row, over which its button lies: a
// click selects none and leaves the focus on the row, its cover plays it, and
// its heart likes it.
func TestRowButtonLeavesThePointer(t *testing.T) {
	s := accessShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/album/al-x")
	click(t, s, tt, "Like Teardrop")
	// The heart is told beside the main thread (setLiked).
	until(t, s, tt, "the click on the heart under the row's button", func() bool { return !s.a.IsLiked(testTracks[1].ID) })
	click(t, s, tt, locales.TracksPlay("Teardrop"))
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing })
	if a := hasFocus(tt); a.Name != "Teardrop, Massive Attack" {
		t.Errorf("the click leaves the focus on %q, not on the row", a.Name)
	}
	click(t, s, tt, "Strobe")
	if a := hasFocus(tt); a.Name != "Strobe, deadmau5" || s.st.Index != 1 {
		t.Errorf("a click on the words leaves the focus on %q, and plays entry %d", a.Name, s.st.Index)
	}
	// Where the row shows nothing, before its cover, its button is what is there.
	row, _ := tt.AccessByRole(ui.RoleButton, "Midnight City, M83")
	tt.ClickAt(pt(row.Bounds.X+3, row.Bounds.Y+row.Bounds.H/2))
	drain(s)
	settle(tt)
	if a := hasFocus(tt); a.Name != "Midnight City, M83" || s.p.State().Index != 1 {
		t.Errorf("a click beside the cover leaves the focus on %q, and plays entry %d", a.Name, s.p.State().Index)
	}
}

// TestEpisodeRowsReadAsOne reads a show's episodes: the day, the length and
// what is left of each, once.
func TestEpisodeRowsReadAsOne(t *testing.T) {
	s := newPodcastShell(t)
	s.loads["podcast:"+testShow.ID] = &loaded[media.Podcast]{done: true, value: testShow}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, podcastPath(testShow.ID))
	day := func(i int) string { return releasedLabel(testShow.Episodes[i].Episode.Released, time.Now()) }
	wantRows(t, tt, locales.PodcastsEpisodes(),
		"Sleep and the brain, "+day(0)+", 2 hr 18 min, YouTube Music, 1 of 3 / Sleep and the brain / More for Sleep and the brain",
		"Why we dream, "+day(1)+", 34 min, 12 min left, YouTube Music, 2 of 3 / Why we dream / More for Why we dream",
		"Light at night, "+day(2)+", 1 hr 0 min, played, YouTube Music, 3 of 3 / Light at night / More for Light at night")
}
