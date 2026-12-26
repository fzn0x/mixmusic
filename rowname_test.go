package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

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
		"Midnight City, M83, 3:31, Playing, liked, YouTube Music, 1 of 3 / Pause Midnight City / M83 / Like Midnight City / More for Midnight City",
		"Teardrop, Massive Attack, 3:31, liked, Spotify, 2 of 3 / Play Teardrop / Massive Attack / Like Teardrop / More for Teardrop",
		"Strobe, deadmau5, 3:31, liked, YouTube Music, 3 of 3 / Play Strobe / deadmau5 / Like Strobe / More for Strobe")

	// Paused, a song still reads as the current one, and a like taken back or
	// a dislike is heard at once.
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	s.setLiked(testTracks[1], false)
	s.setDisliked(testTracks[2], true)
	until(t, s, tt, "the rows to follow", func() bool {
		rows := rowsRead(t, tt, list)
		return strings.HasPrefix(rows[0], "Midnight City, M83, 3:31, Paused, liked, YouTube Music, 1 of 3 / Play Midnight City / ") &&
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
		if a.Role == ui.RoleListItem {
			at, of = a.PosInSet, a.SetSize
		}
	}
	if at != len(tracks) || of != len(tracks) {
		t.Errorf("the last song reads as %d of %d, want %d of them", at, of, len(tracks))
	}
}

// TestQueueRowsReadAsOne reads the queue: an entry's place is its own in the
// queue, whose headings are none, and the one the queue passes over says so.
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
		menu := func(title string) string {
			if phone {
				return " / More for " + title
			}
			return ""
		}
		wantRows(t, tt, locales.PanelUpNext(),
			"Midnight City, M83, 3:31, liked, YouTube Music, 1 of 4 / Play Midnight City"+menu("Midnight City"),
			"Teardrop, Massive Attack, 3:31, Playing, liked, Spotify, 2 of 4 / Pause Teardrop"+menu("Teardrop"),
			"Strobe, deadmau5, 3:31, liked, YouTube Music, 3 of 4 / Play Strobe"+menu("Strobe"),
			"Windowlicker, Aphex Twin, 3:31, liked, YouTube Music, 4 of 4 / Play Windowlicker"+menu("Windowlicker"))
		for _, head := range []string{s.lk.words(locales.PanelPlayed()), s.lk.words(locales.NowPlayingTitle())} {
			if _, ok := tt.AccessByRole(ui.RoleHeading, head); !ok {
				t.Errorf("a phone %v: %q isn't a heading", phone, head)
			}
		}
		tabsRead(t, tt)
	}
}

// TestMiniQueueRowsReadAsOne reads the mini player's queue.
func TestMiniQueueRowsReadAsOne(t *testing.T) {
	s := accessShell(t)
	tt := partTester(t, s, func() { s.miniQueue() }, 420, 300)
	settle(tt)
	wantRows(t, tt, locales.RailUpNext(),
		"Midnight City, M83, 3:31, Playing, liked, YouTube Music, 1 of 3 / Midnight City, playing",
		"Teardrop, Massive Attack, 3:31, liked, Spotify, 2 of 3 / Play Teardrop",
		"Strobe, deadmau5, 3:31, liked, YouTube Music, 3 of 3 / Play Strobe")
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
		"Sleep and the brain, "+day(0)+", 2 hr 18 min, YouTube Music, 1 of 3 / Play Sleep and the brain / More for Sleep and the brain",
		"Why we dream, "+day(1)+", 34 min, 12 min left, YouTube Music, 2 of 3 / Play Why we dream / More for Why we dream",
		"Light at night, "+day(2)+", 1 hr 0 min, played, YouTube Music, 3 of 3 / Play Light at night / More for Light at night")
}
