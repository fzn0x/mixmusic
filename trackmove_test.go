package main

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queueOrder is the order of the queue's tracks, by their indices in
// testTracks.
func queueOrder(st player.State) []int {
	var out []int
	for _, it := range st.Queue {
		out = append(out, trackIndices([]media.Track{it.Track})...)
	}
	return out
}

// queueGoes waits for the queue to go in the order want, and shows it.
func queueGoes(t *testing.T, s *shell, tt *ui.Tester, want ...int) {
	t.Helper()
	s.settle(t, func(st player.State) bool { return slices.Equal(queueOrder(st), want) })
	tt.Frame()
	tt.Frame()
}

// TestQueueMoveKeys moves an entry of Up next with Alt+Up and Alt+Down, as a
// mix's track (#1599): the focus goes with it, screen readers hear its place
// among those to come, and it stays among them.
func TestQueueMoveKeys(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:4], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	title := testTracks[1].Title
	focusRow(t, s, tt, title)
	tt.Announcements()
	press := func(key ui.Key, told string, want ...int) {
		t.Helper()
		tt.Key(ui.Alt, key)
		queueGoes(t, s, tt, want...)
		if !rowHasFocus(tt, title) {
			t.Errorf("the focus didn't follow the entry to %v", want)
		}
		if got := tt.Announcements(); told != "" && !slices.Contains(got, told) || told == "" && len(got) > 0 {
			t.Errorf("moved to %v, screen readers hear %q, not %q", want, got, told)
		}
	}
	press(ui.KeyDown, locales.ArrangeMoved(title, 2, 3), 0, 2, 1, 3)
	press(ui.KeyDown, locales.ArrangeMoved(title, 3, 3), 0, 2, 3, 1)
	press(ui.KeyDown, "", 0, 2, 3, 1)
	press(ui.KeyUp, locales.ArrangeMoved(title, 2, 3), 0, 2, 1, 3)
	press(ui.KeyUp, locales.ArrangeMoved(title, 1, 3), 0, 1, 2, 3)
	// The track playing stays above it.
	press(ui.KeyUp, "", 0, 1, 2, 3)
}

// manyTracks are n tracks: Song 0, Song 1 and on.
func manyTracks(n int) []media.Track {
	tracks := make([]media.Track, n)
	for i := range tracks {
		n := strconv.Itoa(i)
		tracks[i] = testTrack("yt:long"+n, "Song "+n, "Someone", "Long", media.SourceYouTube)
	}
	return tracks
}

// TestQueueMoveKeysScroll holds Alt+Down on an entry of a long queue: the
// list scrolls with it, and it keeps the focus (#1599).
func TestQueueMoveKeysScroll(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(manyTracks(60), 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	art := locales.PanelPlayTrack("Song 1")
	focusRow(t, s, tt, "Song 1")
	for i := 2; i <= 40; i++ {
		tt.Key(ui.Alt, ui.KeyDown)
		s.settle(t, func(st player.State) bool { return st.Queue[i].Track.ID == "yt:long1" })
		settle(tt)
		r, ok := tt.Find(art)
		if on := rowHasFocus(tt, "Song 1"); !ok || !on || r.Y < 0 || r.Y+r.H > 820 {
			t.Fatalf("at place %d the entry is at %+v (found %v), focused %v", i, r, ok, on)
		}
	}
}

// TestQueueMoveMenu moves an entry of Up next from its menu, whose items that
// would leave it in its place are greyed out; the track playing and the played
// ones have none (#1599).
func TestQueueMoveMenu(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:5], 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	up, down, top := locales.PhonePageMoveUp(), locales.PhonePageMoveDown(), locales.MoveToTop()
	choose := func(i int, item string) error {
		t.Helper()
		if err := tt.RightClick(testTracks[i].Title); err != nil {
			t.Fatal(err)
		}
		defer tt.CloseMenu()
		return tt.ChooseMenuItem(item)
	}
	moves := func(i int, item string, want ...int) {
		t.Helper()
		if err := choose(i, item); err != nil {
			t.Fatal(err)
		}
		queueGoes(t, s, tt, want...)
	}
	moves(2, down, 0, 1, 3, 2, 4)
	moves(4, up, 0, 1, 3, 4, 2)
	tt.Announcements()
	moves(2, top, 0, 1, 2, 3, 4)
	if want, got := locales.ArrangeMoved(testTracks[2].Title, 1, 3), tt.Announcements(); !slices.Contains(got, want) {
		t.Errorf("moved to the top, screen readers hear %q, not %q", got, want)
	}
	for i, items := range map[int][]string{1: {up, down, top}, 2: {up, top}, 4: {down}} {
		for _, item := range items {
			if choose(i, item) == nil {
				t.Errorf("the menu of %s offers %s", testTracks[i].Title, item)
			}
		}
	}
}

// TestMixMoveMenu moves a track of a mix from its menu, with the focus, and
// tells screen readers its place; a mix sorted otherwise offers none (#1599).
func TestMixMoveMenu(t *testing.T) {
	s, tt, id := mixPage(t)
	moves := func(i int, item string, place int, want ...int) {
		t.Helper()
		tt.Announcements()
		title := testTracks[i].Title
		focusRow(t, s, tt, title)
		if err := tt.RightClick(title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		drain(s)
		tt.Frame()
		tt.Frame()
		if got := mixOrder(t, s, id); !slices.Equal(got, want) {
			t.Errorf("%s on %s leaves the mix as %v, not %v", item, title, got, want)
		}
		if !rowHasFocus(tt, title) {
			t.Errorf("%s on %s leaves the focus elsewhere", item, title)
		}
		if told, got := locales.ArrangeMoved(title, place, 4), tt.Announcements(); !slices.Contains(got, told) {
			t.Errorf("screen readers hear %q, not %q", got, told)
		}
	}
	moves(0, locales.PhonePageMoveDown(), 2, 1, 0, 2, 3)
	moves(3, locales.PhonePageMoveUp(), 3, 1, 0, 3, 2)
	moves(2, locales.MoveToTop(), 1, 2, 1, 0, 3)
	if items := menuOf(t, tt, testTracks[1].Title); !slices.Contains(items, locales.MoveToTop()) {
		t.Errorf("the mix's menu holds %q", items)
	}
	click(t, s, tt, "Sort by")
	click(t, s, tt, "Title")
	if items := menuOf(t, tt, testTracks[1].Title); slices.Contains(items, locales.MoveToTop()) {
		t.Errorf("a mix sorted by title offers to move its tracks: %q", items)
	}
}

// longMix shows the page of a mix of n tracks (manyTracks).
func longMix(t *testing.T, s *shell, tt *ui.Tester, n int) (id string) {
	t.Helper()
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", manyTracks(n))
	if err != nil {
		t.Fatal(err)
	}
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's tracks", func() bool { return tt.HasText("Song 1") })
	return mix.ID
}

// mixPlace is the place of a track, by title, in the mix id.
func mixPlace(t *testing.T, s *shell, id, title string) int {
	t.Helper()
	pl, err := s.svc.Catalog.PlaylistStart(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return slices.IndexFunc(pl.Tracks, func(t media.Track) bool { return t.Title == title })
}

// TestLongMixMoves moves a track of a long mix far out of view: down and up with
// Alt held, then to the top from its menu. The page scrolls with it, clear of
// the search pinned over the tracks, and it has the focus each time; nothing is
// left to take the focus later. A right click on another row moves its track and
// leaves the page where it is (#1599).
func TestLongMixMoves(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	id := longMix(t, s, tt, 80)
	lead := locales.TracksPlay("Song 3")
	focusRow(t, s, tt, "Song 3")
	at := func(place int) {
		t.Helper()
		drain(s)
		settle(tt)
		if got := mixPlace(t, s, id, "Song 3"); got != place {
			t.Fatalf("the track is at place %d, not %d", got, place)
		}
		r, ok := tt.Find(lead)
		if on := rowHasFocus(tt, "Song 3"); !ok || !on || r.Y < 0 || r.Y+r.H > 820 || s.moves.focus != rowNone {
			t.Fatalf("moved to %d, the track is at %+v (found %v), focused %v, waited for %v", place, r, ok, on, s.moves.focus)
		}
		if box, ok := tt.Find("Search this mix"); ok && r.Y < box.Y+box.H && box.Y < r.Y+r.H {
			t.Fatalf("moved to %d, the track is at %+v, under the search at %+v", place, r, box)
		}
	}
	toTheTop := func(title string) {
		t.Helper()
		if err := tt.RightClick(title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(locales.MoveToTop()); err != nil {
			t.Fatal(err)
		}
	}
	for i := 4; i <= 60; i++ {
		tt.Key(ui.Alt, ui.KeyDown)
		at(i)
	}
	for i := 59; i >= 20; i-- {
		tt.Key(ui.Alt, ui.KeyUp)
		at(i)
	}
	y := s.pageY()
	toTheTop("Song 25")
	drain(s)
	settle(tt)
	if got := mixPlace(t, s, id, "Song 25"); got != 0 || s.pageY() != y {
		t.Fatalf("right-clicked, the track is at place %d, and the page went from %v to %v", got, y, s.pageY())
	}
	focusRow(t, s, tt, "Song 3")
	toTheTop("Song 3")
	at(0)
}

// TestSpotifyMoveKeepsFocus moves a track of a playlist on Spotify: the focus is
// in its row while Spotify answers, and Spotify's answer leaves the focus where
// the user took it meanwhile (#1599).
func TestSpotifyMoveKeepsFocus(t *testing.T) {
	asks := answerCollab(t)
	asks.hold()
	p := bandPractice
	p.Tracks = nil
	for i := range 40 {
		p.Tracks = append(p.Tracks, testTrack("sp:f"+strconv.Itoa(i), "Song "+strconv.Itoa(i), "Someone", "Long", media.SourceSpotify))
	}
	p.TrackCount = len(p.Tracks)
	s, tt := collabShell(t, signedInTo(false, true), p)
	focusRow(t, s, tt, "Song 3")
	tt.Key(ui.Alt, ui.KeyDown)
	drain(s)
	settle(tt)
	if !s.keeping[collabKey(p.ID)] {
		t.Fatal("Spotify answered already")
	}
	if !rowHasFocus(tt, "Song 3") || s.moves.focus != rowNone {
		t.Errorf("while Spotify answers, the focus is on %q, waited for %v", focusedName(tt), s.moves.focus)
	}
	const search = "Search this playlist"
	focusOn(t, tt, search)
	asks.release()
	until(t, s, tt, "Spotify's answer", func() bool { return !s.keeping[collabKey(p.ID)] })
	settle(tt)
	if got := focusedName(tt); got != search {
		t.Errorf("Spotify's answer took the focus to %q", got)
	}
}

// TestTVMixMoves moves a track of a mix with a TV's remote, twice from the menu
// of its row: the focus is on its menu's button after each, so that the same
// presses move the same track on (#1599).
func TestTVMixMoves(t *testing.T) {
	asTV(t)
	s := newTestShell(t)
	tt := testerOf(t, s, 960, 540)
	id := longMix(t, s, tt, 30)
	more := locales.TracksMoreFor("Song 1")
	focusRow(t, s, tt, "Song 1")
	goInRow(t, s, tt, more)
	press := func(name string) {
		t.Helper()
		for range 40 {
			if a, _ := tt.AccessByRole(ui.RoleMenuItem, name); a.Focused {
				tt.Key(0, ui.KeyEnter)
				drain(s)
				settle(tt)
				return
			}
			tt.Key(0, ui.KeyDown)
			tt.Frame()
		}
		t.Fatalf("the arrows don't reach %q in %q", name, drawnMenu(tt))
	}
	for i := 2; i <= 8; i++ {
		tt.Key(0, ui.KeyEnter)
		drain(s)
		settle(tt)
		press(locales.CollectionMore())
		press(locales.PhonePageMoveDown())
		if got := mixPlace(t, s, id, "Song 1"); got != i {
			t.Fatalf("the track is at place %d, not %d", got, i)
		}
		r, _ := tt.Find(more)
		if a, _ := tt.AccessNamed(more); !a.Focused || r.Y < 0 || r.Y+r.H > 540 {
			t.Fatalf("at place %d the track's menu button is at %+v, focused %v: the focus is on %q", i, r, a.Focused, focusedName(tt))
		}
	}
}

// TestPhoneMoveMenuLate opens the menu of an entry of the queue on a phone, and
// More once the queue changed: the entry of the menu moves, not the one that
// took its place (#1599).
func TestPhoneMoveMenuLate(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:6], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 412, 915)
	phoneQueue(t, s, tt)
	tapOn(t, s, tt, locales.TracksMoreFor(testTracks[2].Title))
	settle(tt)
	s.p.RemoveEntry(s.st.Queue[1].UID)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 5 })
	settle(tt)
	chooseDrawn(t, s, tt, locales.CollectionMore())
	settle(tt)
	chooseDrawn(t, s, tt, locales.PhonePageMoveDown())
	queueGoes(t, s, tt, 0, 3, 2, 4, 5)
}

// phoneQueue opens Up next in a phone's now playing sheet.
func phoneQueue(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	s.openNowSheet()
	settle(tt)
	s.phone.pageSig().Set(sheetQueue)
	settle(tt)
	drain(s)
	settle(tt)
}

// TestPhoneMoveMenu: on a phone, the items that move a track are under More in
// its menu, in a mix and in Up next (#1599).
func TestPhoneMoveMenu(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", testTracks[:4])
	if err != nil {
		t.Fatal(err)
	}
	s.p.PlayTracks(testTracks[:4], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 412, 915)
	title := testTracks[1].Title
	down := func(where string) {
		t.Helper()
		tapOn(t, s, tt, locales.TracksMoreFor(title))
		settle(tt)
		if menu := drawnMenu(tt); slices.Contains(menu, locales.PhonePageMoveDown()) {
			t.Errorf("%s: the menu holds the moves before More: %q", where, menu)
		}
		chooseDrawn(t, s, tt, locales.CollectionMore())
		settle(tt)
		chooseDrawn(t, s, tt, locales.PhonePageMoveDown())
		settle(tt)
	}
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's tracks", func() bool { return tt.HasText(title) })
	down("a mix")
	if got, want := mixOrder(t, s, mix.ID), []int{0, 2, 1, 3}; !slices.Equal(got, want) {
		t.Errorf("Move down leaves the mix as %v, not %v", got, want)
	}
	phoneQueue(t, s, tt)
	down("Up next")
	queueGoes(t, s, tt, 0, 2, 1, 3)
}

// TestMiniQueueMoves moves an entry of the mini player's queue with the keys
// and from its menu (#1599).
func TestMiniQueueMoves(t *testing.T) {
	s := miniShell(t, nil)
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	click(t, s, tt, "Queue")
	f.settle(t, s)
	name := songSays(testTracks[2])
	tabTo(t, tt, songSays(testTracks[0]), "")
	for range 2 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if !tt.Focused(name) {
		t.Fatalf("Down twice goes to %q, not %q", focusedName(tt), name)
	}
	tt.Announcements()
	tt.Key(ui.Alt, ui.KeyUp)
	queueGoes(t, s, tt, 0, 2, 1, 3, 4, 5)
	if !tt.Focused(name) {
		t.Error("the focus didn't follow the entry")
	}
	if a := hasFocus(tt); a.PosInSet != 2 || a.SetSize != 6 {
		t.Errorf("the entry moved is %d of %d to a screen reader, not 2 of 6", a.PosInSet, a.SetSize)
	}
	if want, got := locales.ArrangeMoved(testTracks[2].Title, 1, 5), tt.Announcements(); !slices.Contains(got, want) {
		t.Errorf("screen readers hear %q, not %q", got, want)
	}
	if err := tt.RightClick(name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.PhonePageMoveDown()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	queueGoes(t, s, tt, 0, 1, 2, 3, 4, 5)
}
