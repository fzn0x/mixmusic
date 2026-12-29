package main

import (
	"image/color"
	"slices"
	"strconv"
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

// hasFocus is what has the focus.
func hasFocus(tt *ui.Tester) ui.AccessInfo {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a
		}
	}
	return ui.AccessInfo{}
}

// isRow reports whether a, which has the focus, is a row of a list: its button on
// a computer, which has its place (rowButton), and itself on a phone and a TV.
func isRow(a ui.AccessInfo) bool {
	return a.Role == ui.RoleListItem || a.Role == ui.RoleButton && a.SetSize > 0
}

// rowHasFocus reports whether the row of the track title has the focus itself.
func rowHasFocus(tt *ui.Tester, title string) bool {
	a := hasFocus(tt)
	return isRow(a) && strings.HasPrefix(a.Name+",", title+",")
}

// focusRow goes to the row of the track title by the keys: with Tab to the list
// that has it, and with Home and the arrow through its rows.
func focusRow(t *testing.T, s *shell, tt *ui.Tester, title string) {
	t.Helper()
	key := func(k ui.Key) {
		tt.Key(0, k)
		drain(s)
		settle(tt)
	}
	for range 150 {
		if a := hasFocus(tt); isRow(a) {
			key(ui.KeyHome)
			for was := ""; focusedName(tt) != was; key(ui.KeyDown) {
				if rowHasFocus(tt, title) {
					return
				}
				was = focusedName(tt)
			}
		}
		key(ui.KeyTab)
	}
	t.Fatalf("the keys don't reach the row of %q", title)
}

// goInRow goes on from a row that has the focus to its control label.
func goInRow(t *testing.T, s *shell, tt *ui.Tester, label string) {
	t.Helper()
	row := focusedName(tt)
	for range 12 {
		tt.Key(0, ui.KeyRight)
		drain(s)
		settle(tt)
		if focusedName(tt) == label {
			return
		}
	}
	t.Fatalf("Right doesn't reach %q in the row %q, but %q", label, row, focusedName(tt))
}

// TestTrackListKeys goes through a mix of 80 songs with the keyboard (#1603).
func TestTrackListKeys(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	mix := longMix(t, s, tt, 80)
	at := func(what, want string) {
		t.Helper()
		if !rowHasFocus(tt, want) {
			t.Fatalf("%s goes to %q, not the row of %q", what, focusedName(tt), want)
		}
		r, ok := tt.Find(locales.TracksPlay(want))
		if !ok {
			r, ok = tt.Find(locales.TracksPause(want))
		}
		if !ok || r.Y+r.H > 820-92 {
			t.Fatalf("%s: the row of %q shows at %v (found %v)", what, want, r, ok)
		}
		if box, ok := tt.Find("Search this mix"); ok && r.Y < box.Y+box.H {
			t.Fatalf("%s: the row of %q is at %v, under the search at %v", what, want, r, box)
		}
	}
	key := func(mods ui.Modifiers, k ui.Key) {
		tt.Key(mods, k)
		drain(s)
		settle(tt)
	}
	focusOn(t, tt, "Sort by")
	key(0, ui.KeyTab)
	at("Tab", "Song 0")
	key(0, ui.KeyTab)
	if name := focusedName(tt); strings.Contains(name, "Song") {
		t.Fatalf("the second Tab is still in the list, on %q", name)
	}
	key(ui.Shift, ui.KeyTab)
	at("Shift+Tab", "Song 0")
	volume := s.st.Volume
	for _, step := range []struct {
		name string
		key  ui.Key
		want string
	}{{"Down", ui.KeyDown, "Song 1"}, {"Down", ui.KeyDown, "Song 2"}, {"Up", ui.KeyUp, "Song 1"}, {"Page Down", ui.KeyPageDown, "Song 11"},
		{"Page Down", ui.KeyPageDown, "Song 21"}, {"Page Up", ui.KeyPageUp, "Song 11"}, {"End", ui.KeyEnd, "Song 79"}, {"Down", ui.KeyDown, "Song 79"},
		{"Home", ui.KeyHome, "Song 0"}, {"Up", ui.KeyUp, "Song 0"}, {"Left", ui.KeyLeft, "Song 0"}, {"Page Down", ui.KeyPageDown, "Song 10"}} {
		key(0, step.key)
		at(step.name, step.want)
	}
	for _, k := range []ui.Key{ui.KeyHome, ui.KeyRight, ui.KeyUp} {
		key(0, k)
	}
	at("Up from a button of the first row", "Song 0")
	key(0, ui.KeyPageDown)
	// Tab comes back to the row it left, scrolled away as it is.
	key(0, ui.KeyTab)
	s.pageScrolled().ScrollTo(0, s.pageScrolled().MaxY())
	settle(tt)
	key(ui.Shift, ui.KeyTab)
	at("Shift+Tab, scrolled away", "Song 10")

	for _, want := range []string{"Someone", "Long", locales.TracksMoreFor("Song 10")} {
		key(0, ui.KeyRight)
		if got := focusedName(tt); got != want {
			t.Fatalf("Right goes to %q, not %q", got, want)
		}
	}
	key(0, ui.KeyRight)
	at("Right past the last button", "Song 10")
	key(ui.Shift, ui.KeyTab)
	key(0, ui.KeyTab)
	at("Tab again", "Song 10")
	for range 3 {
		key(0, ui.KeyRight)
	}
	if got := focusedName(tt); got != locales.TracksMoreFor("Song 10") {
		t.Fatalf("the third Right goes to %q", got)
	}
	key(0, ui.KeyDown)
	if len(tt.Menu()) > 0 {
		t.Error("Down on a row's More opens its menu")
	}
	at("Down from a button", "Song 11")
	key(0, ui.KeyRight)
	key(0, ui.KeyLeft)
	at("Left from the first button", "Song 11")
	if s.st.Volume != volume {
		t.Errorf("the list's keys took the volume from %v to %v", volume, s.st.Volume)
	}

	key(0, ui.KeyContextMenu)
	if menu := tt.Menu(); len(menu) == 0 {
		t.Error("the menu key opens no menu on the row")
	}
	tt.CloseMenu()
	key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.Title == "Song 11" && st.Playing
	})
	at("Enter", "Song 11")

	// The page made again, as a like does, leaves the focus on the row.
	for range 3 {
		redraw(s)
		drain(s)
		settle(tt)
		at("the page made again", "Song 11")
	}
	// Scrolled away by the wheel, and back, too.
	for _, y := range []float32{s.pageScrolled().MaxY(), s.pageScrolled().Y()} {
		s.pageScrolled().ScrollTo(0, y)
		drain(s)
		settle(tt)
	}
	at("scrolled away and back", "Song 11")
	s.pageScrolled().ScrollTo(0, s.pageScrolled().MaxY())
	settle(tt)
	redraw(s)
	drain(s)
	settle(tt)
	key(0, ui.KeyDown)
	at("Down, made again while scrolled away", "Song 12")

	// Another visit to the page begins anew, and Back finds the row again.
	show(s, tt, "/settings")
	show(s, tt, playlistPath(mix))
	drain(s)
	settle(tt)
	focusOn(t, tt, "Sort by")
	key(0, ui.KeyTab)
	at("Tab, on another visit", "Song 0")
	s.router.Back()
	s.router.Back()
	drain(s)
	settle(tt)
	focusOn(t, tt, "Sort by")
	key(0, ui.KeyTab)
	at("Tab, back on the page", "Song 12")
}

// TestTabEntersListInView comes to a list whose page is scrolled down: Tab goes
// to the first row that shows, and Shift+Tab into it too.
func TestTabEntersListInView(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, 200)
	focusOn(t, tt, "Search this mix")
	s.pageScrolled().ScrollTo(0, 3000)
	settle(tt)
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyTab)
	for range 4 {
		drain(s)
		settle(tt)
	}
	a, y := hasFocus(tt), s.pageScrolled().Y()
	box, _ := tt.Find("Search this mix")
	if !isRow(a) || a.Bounds.Y < box.Y+box.H || a.Bounds.Y > box.Y+box.H+80 || y != 3000 {
		t.Errorf("Tab goes to %q at %v, below the search at %v, the page at %v", a.Name, a.Bounds, box, y)
	}
}

// TestLongListKeys goes from the first row of a list of more tracks than one
// list of MyGo's holds (listChunk) to its last, and on across two of them.
func TestLongListKeys(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, listChunk+3)
	focusRow(t, s, tt, "Song 0")
	key := func(k ui.Key, want string) {
		t.Helper()
		tt.Key(0, k)
		for range 3 {
			drain(s)
			settle(tt)
		}
		if !rowHasFocus(tt, want) {
			t.Fatalf("key %v goes to %q, not %q", k, focusedName(tt), want)
		}
		if r := hasFocus(tt).Bounds; r.H < 50 {
			t.Fatalf("%q shows at %v", want, r)
		}
	}
	last := listChunk + 2
	key(ui.KeyEnd, "Song "+strconv.Itoa(last))
	for i := last - 1; i > last-6; i-- {
		key(ui.KeyUp, "Song "+strconv.Itoa(i))
	}
	key(ui.KeyDown, "Song "+strconv.Itoa(last-4))
	key(ui.KeyDown, "Song "+strconv.Itoa(last-3))
	key(ui.KeyHome, "Song 0")
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if name := focusedName(tt); strings.HasPrefix(name, "Song") {
		t.Errorf("Tab leaves the first list for the second: %q", name)
	}
}

// TestQueueKeys goes through Up next, past its headings, which take no focus.
func TestQueueKeys(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 2)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	focusRow(t, s, tt, testTracks[0].Title)
	key := func(k ui.Key, want int) {
		t.Helper()
		tt.Key(0, k)
		drain(s)
		settle(tt)
		if !rowHasFocus(tt, testTracks[want].Title) {
			t.Fatalf("key %v goes to %q, not %q", k, focusedName(tt), testTracks[want].Title)
		}
	}
	key(ui.KeyDown, 1)
	key(ui.KeyDown, 2)
	key(ui.KeyDown, 3)
	key(ui.KeyUp, 2)
	key(ui.KeyEnd, len(testTracks)-1)
	key(ui.KeyHome, 0)
	key(ui.KeyDown, 1)
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	drain(s)
	settle(tt)
	if !rowHasFocus(tt, testTracks[1].Title) {
		t.Errorf("Enter plays the entry and leaves the focus on %q", focusedName(tt))
	}
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 2 })
	drain(s)
	settle(tt)
	if !rowHasFocus(tt, testTracks[1].Title) {
		t.Errorf("the next song plays, and the focus is on %q", focusedName(tt))
	}
	key(ui.KeyEnd, len(testTracks)-1)
	key(ui.KeyUp, len(testTracks)-2)
	s.p.RemoveEntry(s.st.Queue[len(testTracks)-2].UID)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1 })
	drain(s)
	settle(tt)
	if !rowHasFocus(tt, testTracks[len(testTracks)-1].Title) {
		t.Errorf("the entry with the focus is gone, and the focus is on %q", focusedName(tt))
	}
}

// TestTVRowKeys goes through a mix with a TV's remote: Up and Down move among
// its tracks, and past the ends out of the list, Right goes on to a row's
// buttons and back to the row, and Left from a row leaves the list.
func TestTVRowKeys(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	tt := testerOf(t, s, 960, 540)
	longMix(t, s, tt, 20)
	focusRow(t, s, tt, "Song 0")
	press := func(k ui.Key, want string, pressed ...bool) {
		t.Helper()
		*tabs = nil
		tt.Key(0, k)
		drain(s)
		settle(tt)
		if !rowHasFocus(tt, want) || !slices.Equal(*tabs, pressed) {
			t.Fatalf("key %v goes to %q and presses Tab %v, not to %q and %v", k, focusedName(tt), *tabs, want, pressed)
		}
		if r := hasFocus(tt).Bounds; r.Y < 0 || r.Y+r.H > 540 || r.H < 40 {
			t.Fatalf("the row of %q shows at %v", want, r)
		}
	}
	press(ui.KeyUp, "Song 0", true)
	press(ui.KeyLeft, "Song 0", true)
	for i := 1; i < 20; i++ {
		press(ui.KeyDown, "Song "+strconv.Itoa(i))
	}
	press(ui.KeyDown, "Song 19", false)
	press(ui.KeyUp, "Song 18")
	goInRow(t, s, tt, locales.TracksPlay("Song 18"))
	goInRow(t, s, tt, locales.TracksMoreFor("Song 18"))
	press(ui.KeyRight, "Song 18")
	goInRow(t, s, tt, locales.TracksPlay("Song 18"))
	press(ui.KeyDown, "Song 19")
	// A menu closed with nothing chosen gives the focus back without its ring.
	press(ui.KeyUp, "Song 18")
	goInRow(t, s, tt, locales.TracksMoreFor("Song 18"))
	for _, k := range []ui.Key{ui.KeyEnter, ui.KeyEscape} {
		tt.Key(0, k)
		drain(s)
		settle(tt)
	}
	press(ui.KeyDown, "Song 19")
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.Title == "Song 19" && st.Playing
	})
}

// TestRowKeysRightToLeft goes to a row's buttons by Left, and back by Right, in
// a window laid out right to left.
func TestRowKeysRightToLeft(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	tt.SetDirection(ui.RightToLeft)
	longMix(t, s, tt, 5)
	focusRow(t, s, tt, "Song 2")
	for _, step := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyRight, "Song 2,"}, {ui.KeyLeft, "Someone"}, {ui.KeyRight, "Song 2,"}, {ui.KeyRight, "Song 2,"}} {
		tt.Key(0, step.key)
		drain(s)
		settle(tt)
		if got := focusedName(tt); !strings.HasPrefix(got, step.want) {
			t.Fatalf("key %v goes to %q, not %q", step.key, got, step.want)
		}
	}
}

// TestRowKeysAfterClick leaves the arrows, Home and End to the window after a
// click on a row, as after one on a button, and gives them to the list again
// once a key moved the focus.
func TestRowKeysAfterClick(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.p.SetVolume(0.5)
	longMix(t, s, tt, 60)
	s.settle(t, func(st player.State) bool { return st.Volume == 0.5 })
	click(t, s, tt, "Song 2")
	tt.Key(0, ui.KeyUp)
	s.settle(t, func(st player.State) bool { return st.Volume > 0.5 })
	if rowHasFocus(tt, "Song 1") {
		t.Error("Up after a click moves among the rows")
	}
	tt.Key(0, ui.KeyTab)
	settle(tt)
	tt.Key(ui.Shift, ui.KeyTab)
	settle(tt)
	if !rowHasFocus(tt, "Song 2") {
		t.Fatalf("Tab and Shift+Tab after a click on a row go to %q", focusedName(tt))
	}
	for _, step := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyDown, "Song 3"}, {ui.KeyEnd, "Song 59"}, {ui.KeyHome, "Song 0"}} {
		tt.Key(0, step.key)
		drain(s)
		settle(tt)
		if !rowHasFocus(tt, step.want) {
			t.Fatalf("key %v goes to %q, not %q", step.key, focusedName(tt), step.want)
		}
	}

	// The menu of a row's More, clicked open and let go: Down opens it anew, as
	// a menu's button does, and moves no focus that doesn't show.
	click(t, s, tt, locales.TracksMoreFor("Song 4"))
	tt.CloseMenu()
	settle(tt)
	tt.Key(0, ui.KeyDown)
	drain(s)
	settle(tt)
	if name := focusedName(tt); name != locales.TracksMoreFor("Song 4") || len(tt.Menu()) == 0 {
		t.Errorf("Down after a click on a row's More goes to %q, the menu showing %v", name, tt.Menu())
	}
}

// TestRowRing draws the ring inside the row's edges as the keys come to it, in
// the ink of the row that plays on that one, and none after a click.
func TestRowRing(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, 20)
	focusRow(t, s, tt, "Song 3")
	// edge is what the row shows a DIP inside its start edge, half way down.
	edge := func() color.Color {
		b := hasFocus(tt).UnclippedBounds
		return tt.Image().At(int(b.X)+1, int(b.Y+b.H/2))
	}
	wears := func(what string, ink style.Color) {
		t.Helper()
		if got := edge(); !nearInk(got, ink) {
			t.Errorf("%s wears %v at its edge, not %v", what, got, ink)
		}
	}
	wears("the row with the focus", s.lk.theme.Accent)
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.Title == "Song 3" })
	settle(tt)
	wears("the row that plays", s.lk.selectedText)
	click(t, s, tt, "Song 8")
	if nearInk(edge(), s.lk.theme.Accent) {
		t.Error("a row clicked wears the ring")
	}
}

// TestEnterHeldPlaysOnce holds Enter on a row: its track plays once.
func TestEnterHeldPlaysOnce(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, 20)
	focusRow(t, s, tt, "Song 3")
	tt.KeyPress(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.Title == "Song 3" })
	uid := s.p.State().Queue[s.p.State().Index].UID
	for range 3 {
		tt.KeyRepeat(0, ui.KeyEnter)
		drain(s)
	}
	tt.KeyRelease(0, ui.KeyEnter)
	time.Sleep(50 * time.Millisecond)
	if st := s.p.State(); st.Queue[st.Index].UID != uid || !st.Playing {
		t.Errorf("Enter held plays the track anew, or pauses it: playing %v", st.Playing)
	}
}

// TestRowsWithoutTheKeyboard has a list made again while another window has the
// keyboard: the focus is on its row as the user comes back.
func TestRowsWithoutTheKeyboard(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	mix := longMix(t, s, tt, 40)
	r := rowTest{t, s, tt, 820 - 92}
	focusRow(t, s, tt, "Song 5")
	tt.SetFocused(false)
	if err := s.svc.Collection.RemoveFromPlaylist(mix, 0); err != nil {
		t.Fatal(err)
	}
	r.again("playlist:" + mix)
	// Not SetFocused(true), which gives the focus to the row there was.
	r.on("in the window left", "Song 5")
}

// TestEpisodeKeys goes through a podcast's episodes, and plays one.
func TestEpisodeKeys(t *testing.T) {
	s := newPodcastShell(t)
	s.loads["podcast:"+testShow.ID] = &loaded[media.Podcast]{done: true, value: testShow}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, podcastPath(testShow.ID))
	e := testShow.Episodes
	focusRow(t, s, tt, e[0].Title)
	for _, step := range []struct {
		key  ui.Key
		want int
	}{{ui.KeyEnd, len(e) - 1}, {ui.KeyHome, 0}, {ui.KeyDown, 1}} {
		tt.Key(0, step.key)
		drain(s)
		settle(tt)
		if !rowHasFocus(tt, e[step.want].Title) {
			t.Fatalf("key %v goes to %q, not %q", step.key, focusedName(tt), e[step.want].Title)
		}
	}
	tt.Key(ui.Shift, ui.KeyF10)
	if len(tt.Menu()) == 0 {
		t.Error("Shift+F10 opens no menu on the episode")
	}
	tt.CloseMenu()
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.ID == e[1].ID })
}

// TestRowPlace finds the row left among the rows a list has now.
func TestRowPlace(t *testing.T) {
	rows := func(s string) (keys []string) {
		for _, r := range s {
			keys = append(keys, strings.TrimSpace(string(r)))
		}
		return keys
	}
	for _, c := range []struct {
		was   string
		at    int
		now   string
		place int // or -1
		near  int // of at
		what  string
	}{
		{"abcde", 2, "abcde", 2, 2, "the same rows"},
		{"abcde", 2, "xabcde", 3, 2, "a row more at the top"},
		{"abcde", 2, "abcdex", 2, 2, "one more at the foot"},
		{"abcde", 2, "bcde", 1, 2, "one less at the top"},
		{"abcde", 2, "abde", -1, 2, "the row gone"},
		{"abcde", 4, "abcd", -1, 3, "the last row gone"},
		{"a", 0, "", -1, -1, "every row gone"},
		{"abcde", 1, "edcba", 3, 1, "sorted the other way"},
		{"abcde", 3, "de", 0, 1, "searched, and found"},
		{"abcde", 1, "de", -1, 1, "searched, and not found"},
		{"abaca", 2, "xabaca", 3, 2, "a track there three times, and a row more at the top"},
		{"abaca", 2, "abca", -1, 2, "the second of three gone"},
		{"1a2a3", 3, "9a8a7", 3, 3, "a track there twice, all around it new"},
		{" a b", 3, " ab ", 2, 2, "an entry past a heading"},
		{" a b", 1, "   ", -1, -1, "headings alone"},
		{"abc", -1, "abc", -1, 0, "no row left"},
	} {
		n := &rowStops{rows: func() []string { return rows(c.now) }, seen: rows(c.was), at: c.at}
		if got := n.place(); got != c.place {
			t.Errorf("%s: the row %d of %q is at %d of %q, not %d", c.what, c.at, c.was, got, c.now, c.place)
		}
		if got := n.near(c.at); got != c.near {
			t.Errorf("%s: near %d of %q is %d, not %d", c.what, c.at, c.now, got, c.near)
		}
	}
}

// rowTest goes through a list's rows with the keys.
type rowTest struct {
	t  *testing.T
	s  *shell
	tt *ui.Tester
	// foot is where what shows of the page ends.
	foot float32
}

// key presses k with mods, and lets the page follow.
func (r rowTest) key(mods ui.Modifiers, k ui.Key) {
	r.tt.Key(mods, k)
	r.settle()
}

func (r rowTest) settle() {
	for range 3 {
		drain(r.s)
		settle(r.tt)
	}
}

// again has the page of key load again, showing that it does for a while.
func (r rowTest) again(key string) {
	r.t.Helper()
	r.loading(key)
	delete(r.s.loads, key)
	redraw(r.s)
	until(r.t, r.s, r.tt, "the page again", func() bool { return len(listRows(r.tt)) > 0 })
	r.settle()
}

// tracks has the page of key made again at once, with its tracks as change
// leaves them.
func (r rowTest) tracks(key string, change func(tracks []media.Track)) {
	was := r.s.loads[key].(*loaded[media.Playlist]).value
	was.Tracks = slices.Clone(was.Tracks)
	change(was.Tracks)
	r.s.loads[key] = &loaded[media.Playlist]{done: true, value: was}
	redraw(r.s)
}

// loading has the page of key show that it loads.
func (r rowTest) loading(key string) {
	r.t.Helper()
	r.s.loads[key] = &loaded[media.Playlist]{}
	redraw(r.s)
	r.settle()
	if rows := listRows(r.tt); len(rows) > 0 {
		r.t.Fatalf("the page shows %d rows as it loads", len(rows))
	}
}

// listRows are the rows of the lists that show.
func listRows(tt *ui.Tester) (rows []ui.AccessInfo) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleListItem && strings.HasPrefix(a.Name, "Song ") {
			rows = append(rows, a)
		}
	}
	return rows
}

// TestMovedEntryKeys has the arrows go on from an entry of the queue that moved
// while it had the focus, which MyGo leaves the place it had, and a menu or the
// palette closed since.
func TestMovedEntryKeys(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(manyTracks(60), 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	r := rowTest{t, s, tt, 820 - 92}
	plays := func(i int) {
		t.Helper()
		s.p.PlayAt(i)
		s.settle(t, func(st player.State) bool { return st.Index == i })
		r.settle()
	}
	palette := func() {
		t.Helper()
		r.key(ui.Cmd, ui.KeyK)
		if isRow(hasFocus(tt)) {
			t.Fatal("the palette doesn't open")
		}
		r.key(0, ui.KeyEscape)
	}
	focusRow(t, s, tt, "Song 0")
	r.key(0, ui.KeyEnd)
	plays(1)
	r.key(0, ui.KeyEnd)
	r.on("End, the next song playing", "Song 59")
	// An entry has no button for Right to go on to: nothing moves, not for a
	// frame either.
	was := hasFocus(tt)
	tt.Key(0, ui.KeyRight)
	for i := range 4 {
		if now := hasFocus(tt); now.Name != was.Name || now.UnclippedBounds != was.UnclippedBounds {
			t.Errorf("%d frames after Right, the focus is on %q at %v, not on %q at %v", i, now.Name, now.UnclippedBounds, was.Name, was.UnclippedBounds)
		}
		drain(s)
		tt.Frame()
	}
	r.key(0, ui.KeyHome)

	for range 3 {
		r.key(0, ui.KeyDown)
	}
	plays(2)
	palette()
	r.key(0, ui.KeyDown)
	r.on("Down, the next song playing", "Song 4")
	shift := func(title string, to int) { // Alt+Down, which the player does by itself
		t.Helper()
		r.key(ui.Alt, ui.KeyDown)
		s.settle(t, func(st player.State) bool { return st.Queue[to].Track.Title == title })
		r.settle()
	}
	shift("Song 4", 5)
	palette()
	r.key(0, ui.KeyDown)
	r.on("Down from an entry moved", "Song 6")
	r.key(0, ui.KeyHome)
	r.key(0, ui.KeyDown)
	plays(50)
	palette()
	r.key(0, ui.KeyDown)
	r.on("Down from a song passed over", "Song 2")

	r.key(0, ui.KeyEnd)
	for range 8 { // to those that play next
		r.key(0, ui.KeyUp)
	}
	r.on("Up", "Song 51")
	for to := 52; to < 58; to++ {
		shift("Song 51", to)
	}
	if a := hasFocus(tt); a.PosInSet != 58 || a.SetSize != 60 {
		t.Errorf("the entry moved is %d of %d to a screen reader, not 58 of 60", a.PosInSet, a.SetSize)
	}
	r.key(0, ui.KeyContextMenu)
	if err := tt.ChooseMenuItem(locales.PanelRemoveFromQueue()); err != nil {
		t.Fatal(err)
	}
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 59 })
	r.settle()
	r.on("the entry moved is removed", "Song 58")
	for i := 53; i > 50; i-- { // from another device, above it
		s.p.RemoveAt(i)
	}
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 56 })
	r.settle()
	r.on("others removed above it", "Song 58")
	s.p.RemoveAt(54)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 55 })
	r.settle()
	r.on("then it is", "Song 59")
}

// TestRepeatedTrackKeys goes through a mix that has a track twice.
func TestRepeatedTrackKeys(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	key := "playlist:" + longMix(t, s, tt, 20)
	r := rowTest{t, s, tt, 820 - 92}
	r.tracks(key, func(tracks []media.Track) { tracks[5] = tracks[2] })
	r.settle()
	focusRow(t, s, tt, "Song 1")
	for _, want := range []string{"Song 2", "Song 3", "Song 4", "Song 2", "Song 6"} {
		r.key(0, ui.KeyDown)
		r.on("Down", want)
	}
	r.key(0, ui.KeyUp)
	redraw(s)
	r.settle()
	r.key(0, ui.KeyDown)
	r.on("Down from the second, the page made again", "Song 6")
}

// TestRowsMadeAgainShow has the row with the focus show whole as its page is
// made again with others above it, but where the user scrolled away from it.
func TestRowsMadeAgainShow(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	key := "playlist:" + longMix(t, s, tt, 60)
	r := rowTest{t, s, tt, 820 - 92}
	last := func() { // of the mix, come first
		r.tracks(key, func(tracks []media.Track) {
			it := tracks[len(tracks)-1]
			copy(tracks[1:], tracks)
			tracks[0] = it
		})
	}
	focusRow(t, s, tt, "Song 0")
	for range 12 {
		r.key(0, ui.KeyDown)
	}
	r.on("Down", "Song 12")
	for range 3 {
		last()
		r.settle()
		r.on("another came above it", "Song 12")
	}
	r.key(0, ui.KeyHome)
	r.on("Home", "Song 57")
	for range 15 {
		r.key(0, ui.KeyDown)
	}
	r.on("Down again", "Song 12")
	tt.Key(0, ui.KeyPageDown) // whose frame hasn't come
	last()
	r.settle()
	name, _, _ := strings.Cut(focusedName(tt), ",")
	if name == "Song 12" {
		t.Fatal("Page Down stays")
	}
	r.on("Page Down, the page made again at once", name)

	s.pageScrolled().ScrollTo(0, 0)
	r.settle()
	last()
	r.settle()
	if y := s.pageScrolled().Y(); y != 0 {
		t.Errorf("the page scrolled away from the row goes back to %v as it is made again", y)
	}

	// Made twice before a frame, the second time with another above the row.
	r.key(0, ui.KeyHome)
	for range 30 {
		r.key(0, ui.KeyDown)
	}
	atFoot(r)
	name, _, _ = strings.Cut(focusedName(tt), ",")
	redraw(s)
	last()
	r.settle()
	r.on("made twice, another came above it", name)
	r.key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnd) // to a row that has to be made first
	for i := 0; i < 9 && s.rowsLast.see == nil; i++ {
		drain(s)
		tt.Frame()
	}
	if s.rowsLast.see == nil {
		t.Fatal("End scrolls to nothing")
	}
	name, _, _ = strings.Cut(focusedName(tt), ",")
	redraw(s)
	r.settle()
	r.on("End, the page made again before it shows", name)
}

// atFoot scrolls the page so that the row with the focus shows whole, just over
// the foot of what shows.
func atFoot(r rowTest) {
	r.t.Helper()
	a, sc := hasFocus(r.tt).UnclippedBounds, r.s.pageScrolled()
	sc.ScrollTo(0, sc.Y()+a.Y+a.H-r.foot)
	r.settle()
	if a := hasFocus(r.tt).Bounds; a.Y+a.H < r.foot-1 || a.Y+a.H > r.foot+1 {
		r.t.Fatalf("the row is at %v, not at the foot %v", a, r.foot)
	}
}

// TestRowsLeaveThePage has the page stay where the user scrolled it as it is
// made again: with a row half out of view, with one a key moved left behind, and
// with one that a click or a tap gave the focus, wherever its track goes.
func TestRowsLeaveThePage(t *testing.T) {
	for _, on := range []string{"computer", "Glass", "phone"} {
		t.Run(on, func(t *testing.T) {
			var (
				s     *shell
				tt    *ui.Tester
				foot  float32 = 820 - 92
				phone         = on == "phone"
			)
			switch on {
			case "Glass": // whose pages run under the bars
				s, tt = arrangedShell(t, settings.LayoutGlass, 1280, nil)
				foot = 784
			case "phone":
				asPhone(t)
				s = newTestShell(t)
				tt = testerOf(t, s, 400, 820)
			default:
				s = newTestShell(t)
				tt = testerOf(t, s, 1280, 820)
			}
			mix := longMix(t, s, tt, 60)
			key := "playlist:" + mix
			r := rowTest{t, s, tt, foot}
			stays := func(what string, y float32) {
				t.Helper()
				if at := s.pageScrolled().Y(); at != y || y == 0 {
					t.Errorf("%s: the page goes from %v to %v", what, y, at)
				}
			}
			to := func(y float32) {
				s.pageScrolled().ScrollTo(0, y)
				r.settle()
			}
			top := func(title string) { // the track title comes first
				r.tracks(key, func(tracks []media.Track) {
					i := slices.IndexFunc(tracks, func(t media.Track) bool { return t.Title == title })
					it := tracks[i]
					copy(tracks[1:i+1], tracks[:i])
					tracks[0] = it
				})
				r.settle()
			}
			press := func(title string) {
				t.Helper()
				b, ok := tt.Find(title)
				if !ok {
					t.Fatalf("%s doesn't show", title)
				}
				if at := pt(b.X+5, b.Y+5); phone {
					tt.FingerDown(at)
					tt.FingerUp(at)
				} else if err := tt.Click(title); err != nil {
					t.Fatal(err)
				}
				r.settle()
			}
			if !phone {
				for _, title := range []string{"Song 5", "Song 12", "Song 30", "Song 5"} {
					focusRow(t, s, tt, title)
					end := s.pageScrolled().MaxY()
					to(end)
					redraw(s)
					r.settle()
					stays("the page's end, "+title+" far above", end)
				}
			}
			to(1500)
			press("Song 25")
			top("Song 25")
			stays("a song pressed comes first", 1500)
			if phone {
				return
			}

			to(1500)
			press("Song 26")
			if err := tt.RightClick("Song 26"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem(locales.MoveToTop()); err != nil {
				t.Fatal(err)
			}
			r.settle()
			if at := mixPlace(t, s, mix, "Song 26"); at != 0 {
				t.Fatalf("Song 26 is at %d, not at the top", at)
			}
			stays("a song moved to the top by a right click", 1500)

			focusRow(t, s, tt, "Song 3")
			r.key(ui.Alt, ui.KeyDown)
			r.on("Alt+Down", "Song 3")
			to(1600)
			redraw(s)
			r.settle()
			stays("a song moved by a key, scrolled away from", 1600)
			r.key(0, ui.KeyHome)
			to(1600)
			r.key(0, ui.KeyUp)
			r.on("Up on the first row, scrolled away from", "Song 26")

			focusRow(t, s, tt, "Song 30")
			atFoot(r)
			half := s.pageScrolled().Y() - s.lk.row/2
			to(half)
			redraw(s)
			r.settle()
			stays("a row half out of view", half)

			focusRow(t, s, tt, "Song 5")
			to(1600)
			top("Song 50")
			stays("another comes first, scrolled away from", 1600)

			// But it goes along with one that Tab came to since.
			to(1500)
			press("Song 27")
			r.key(ui.Shift, ui.KeyTab)
			r.key(0, ui.KeyTab)
			r.on("Tab", "Song 27")
			top("Song 27")
			r.on("Tab, and the song comes first", "Song 27")
		})
	}
}

// TestRowShowsAsAllIsMadeAgain has the row with the focus show in a list that
// scrolls itself, as the window is made again, and on a page made again before
// the scroll to the row is done.
func TestRowShowsAsAllIsMadeAgain(t *testing.T) {
	for _, mini := range []bool{false, true} {
		s := newTestShell(t)
		s.p.PlayTracks(manyTracks(60), 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		r := rowTest{t: t, s: s, foot: 820 - 92}
		last := func(what string) {
			t.Helper()
			if !mini {
				r.on(what, "Song 59")
			} else if a := hasFocus(r.tt); a.Name != "Song 59, Someone" || a.Bounds.H < a.UnclippedBounds.H-0.5 {
				t.Fatalf("%s: the focus is on %q, %v of %v", what, a.Name, a.Bounds, a.UnclippedBounds)
			}
		}
		if mini { // whose rows' own buttons take the focus
			r.tt = partTester(t, s, func() { s.miniQueue() }, 420, 300)
			r.key(0, ui.KeyTab)
		} else {
			r.tt = tester(t, s)
			focusRow(t, s, r.tt, "Song 0")
		}
		r.key(0, ui.KeyEnd)
		last("End")
		again := func() {
			t.Helper()
			n := s.rowsLast
			s.layout.Set(s.layout.Peek() + 1)
			redraw(s)
			r.settle()
			if n == s.rowsLast {
				t.Fatal("the list isn't made again")
			}
		}
		again()
		last("the window made again")

		// But not one scrolled away from, or that a click gave the focus.
		away := func(what string) {
			t.Helper()
			again()
			if a := hasFocus(r.tt); a.Bounds.H > 0 {
				t.Errorf("%s, the window made again: the list goes to %q, at %v", what, a.Name, a.Bounds)
			}
		}
		b := hasFocus(r.tt).Bounds
		r.tt.Scroll(pt(b.X+b.W/2, b.Y+b.H/2), 0, -9999)
		r.settle()
		away("scrolled away from")
		r.key(0, ui.KeyEnd)
		last("End again")
		b = hasFocus(r.tt).Bounds
		r.tt.Press(pt(b.X+b.W/2, b.Y+b.H/2), 0)
		r.tt.CancelPress()
		r.settle()
		last("pressed")
		away("pressed")
	}

	s := newTestShell(t)
	tt := tester(t, s)
	key := "playlist:" + longMix(t, s, tt, 60)
	r := rowTest{t, s, tt, 820 - 92}
	for frames := range 6 {
		focusRow(t, s, tt, "Song 30")
		r.tracks(key, func(tracks []media.Track) { // it comes first
			i := slices.IndexFunc(tracks, func(t media.Track) bool { return t.Title == "Song 30" })
			it := tracks[i]
			copy(tracks[1:i+1], tracks[:i])
			tracks[0] = it
		})
		for range frames {
			tt.Frame()
		}
		s.layout.Set(s.layout.Peek() + 1)
		r.settle()
		r.on("made again "+strconv.Itoa(frames)+" frames after it moved", "Song 30")
		r.tracks(key, func(tracks []media.Track) { // and goes back down
			it := tracks[0]
			copy(tracks, tracks[1:])
			tracks[len(tracks)-1] = it
		})
		r.settle()
	}
}

// TestRowsLeaveTheFocus has a list whose page loaded again leave the focus where
// the user took it meanwhile, and Tab come back to the row it left.
func TestRowsLeaveTheFocus(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	key := "playlist:" + longMix(t, s, tt, 40)
	r := rowTest{t, s, tt, 820 - 92}
	focusRow(t, s, tt, "Song 5")
	r.loading(key)
	s.searchBox.Focus()
	r.settle()
	delete(s.loads, key)
	redraw(s)
	until(t, s, tt, "the page again", func() bool { return len(listRows(tt)) > 0 })
	r.settle()
	if !s.searchBox.Focused() {
		t.Fatalf("the page loaded again takes the focus from the search box to %q", focusedName(tt))
	}
	for range 60 {
		if r.key(0, ui.KeyTab); isRow(hasFocus(tt)) {
			break
		}
	}
	r.on("Tab to the list", "Song 5")
}

// TestRowsComeBack has a list that comes back with its page or its panel, which
// the user left, leave the focus alone, and Tab enter the page's at the row it
// left.
func TestRowsComeBack(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, 40)
	r := rowTest{t, s, tt, 820 - 92}
	none := func(what string) {
		t.Helper()
		if a := hasFocus(tt); isRow(a) {
			t.Errorf("%s: the focus goes to %q by itself", what, a.Name)
		}
	}
	focusRow(t, s, tt, "Song 5")
	for i := range 12 { // more pages than MixMusic keeps made
		show(s, tt, "/album/none"+strconv.Itoa(i))
	}
	for range 12 {
		s.router.Back()
		r.settle()
	}
	until(t, s, tt, "the page again", func() bool { return len(listRows(tt)) > 0 })
	r.settle()
	none("back on the page")
	for range 60 {
		if r.key(0, ui.KeyTab); isRow(hasFocus(tt)) {
			break
		}
	}
	r.on("Tab, back on the page", "Song 5")

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	if !s.panelOpen("queue") {
		s.togglePanel("queue")
	}
	r.settle()
	focusRow(t, s, tt, testTracks[1].Title)
	for range 2 {
		s.togglePanel("queue")
		r.settle()
	}
	if !s.panelOpen("queue") {
		t.Fatal("the queue doesn't show")
	}
	none("the queue shown again")
}

// on checks that the row of the track title has the focus and shows whole.
func (r rowTest) on(what, title string) {
	r.t.Helper()
	if !rowHasFocus(r.tt, title) {
		r.t.Fatalf("%s: the focus is on %q, not on the row of %q", what, focusedName(r.tt), title)
	}
	if a := hasFocus(r.tt); a.Bounds.H < a.UnclippedBounds.H-0.5 || a.Bounds.Y+a.Bounds.H > r.foot {
		r.t.Fatalf("%s: %v of the row of %q show, of %v, down to %v", what, a.Bounds, title, a.UnclippedBounds, r.foot)
	}
}

// TestRowKeepsItsTrack has the focus, and Tab's way back to a list, follow the
// track rather than its place as rows come and go around it.
func TestRowKeepsItsTrack(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	mix := longMix(t, s, tt, 60)
	r := rowTest{t, s, tt, 820 - 92}
	remove := func(i int) {
		t.Helper()
		if err := s.svc.Collection.RemoveFromPlaylist(mix, i); err != nil {
			t.Fatal(err)
		}
		r.again("playlist:" + mix)
	}
	focusRow(t, s, tt, "Song 5")
	remove(0)
	r.on("the first track gone", "Song 5")
	r.key(0, ui.KeyDown)
	r.on("Down", "Song 6")
	remove(5)
	r.on("its own track gone", "Song 7")

	// Searched, the list begins with what was found, but for the row left.
	search := func(text string) {
		focusOn(t, tt, "Search this mix")
		tt.Key(ui.Cmd, ui.KeyA)
		if text == "" {
			tt.Key(0, ui.KeyDelete)
		}
		tt.Type(text)
		r.settle()
		r.key(0, ui.KeyTab)
		for range 4 {
			if isRow(hasFocus(tt)) {
				return
			}
			r.key(0, ui.KeyTab)
		}
	}
	search("Song 2")
	r.on("a search that hasn't the row left", "Song 2")
	r.key(0, ui.KeyEnd)
	r.on("End", "Song 52")
	search("Song 5")
	r.on("a search that has the row left", "Song 52")
	search("")
	r.on("all of them again", "Song 52")
}

// TestLastRowGone takes away the last track of a mix from its menu: the focus
// goes to the one before it.
func TestLastRowGone(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, 30)
	r := rowTest{t, s, tt, 820 - 92}
	focusRow(t, s, tt, "Song 0")
	r.key(0, ui.KeyEnd)
	for _, want := range []string{"Song 28", "Song 27"} {
		r.key(0, ui.KeyContextMenu)
		if err := tt.ChooseMenuItem(locales.CollectionRemoveFromMix()); err != nil {
			t.Fatal(err)
		}
		until(t, s, tt, "the focus on the last track there is", func() bool { r.settle(); return rowHasFocus(tt, want) })
		r.on("the last track gone", want)
	}
	r.key(0, ui.KeyUp)
	r.on("Up", "Song 26")
}

// TestTabFindsRowLeft leaves a list at a row, scrolls it anywhere, and comes
// back with Shift+Tab, time after time.
func TestTabFindsRowLeft(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	longMix(t, s, tt, 200)
	r := rowTest{t, s, tt, 820 - 92}
	focusRow(t, s, tt, "Song 0")
	for i, to := range []float32{0.9, 0.2, 0.55, 0, 1, 0.35, 0.7, 0.1, 0.8, 0.45, 0.95, 0.05} {
		for range i%4 + 1 {
			r.key(0, []ui.Key{ui.KeyPageDown, ui.KeyDown, ui.KeyEnd, ui.KeyPageUp, ui.KeyUp}[i%5])
		}
		left, _, _ := strings.Cut(focusedName(tt), ",")
		r.key(0, ui.KeyTab)
		s.pageScrolled().ScrollTo(0, to*s.pageScrolled().MaxY())
		r.settle()
		r.key(ui.Shift, ui.KeyTab)
		r.on("Shift+Tab, the page at "+strconv.Itoa(int(to*100))+"%", left)
	}
}

// TestLongQueueKeys goes through a long Up next: its rows show whole at its
// ends, past a row's last button too, and clear of the bar of those selected.
func TestLongQueueKeys(t *testing.T) {
	s := newTestShell(t)
	tracks := manyTracks(60)
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	r := rowTest{t, s, tt, 820 - 92}
	focusRow(t, s, tt, "Song 0")
	r.key(0, ui.KeyEnd)
	r.on("End", "Song 59")
	for range 8 {
		r.key(0, ui.KeyRight)
		if rowHasFocus(tt, "Song 59") {
			break
		}
	}
	r.on("Right past the last button", "Song 59")
	r.key(0, ui.KeyHome)
	r.on("Home", "Song 0")
	r.key(0, ui.KeyPageDown)
	name, _, _ := strings.Cut(focusedName(tt), ",")
	r.on("Page Down", name)

	// The next song, played while a button of the entry that played has the
	// focus, whose row the list makes anew.
	r.key(0, ui.KeyHome)
	s.queuePick(s.st.Queue[0].UID, true)
	r.settle()
	r.key(0, ui.KeyRight)
	if got, want := focusedName(tt), locales.TrackSelectRow("Song 0"); got != want {
		t.Fatalf("Right goes to %q, not %q", got, want)
	}
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	s.queuePickSet().Clear()
	r.settle()
	// Up next shows the song that plays at its top, the row above it.
	if !rowHasFocus(tt, "Song 0") {
		t.Fatalf("the next song plays: the focus is on %q", focusedName(tt))
	}
	r.key(0, ui.KeyDown)
	r.on("Down from the song that played", "Song 1")

	// Another far down plays: Up next goes there, and what was to come before it
	// has played, the entry with the focus too, whose row is far away now.
	r.key(0, ui.KeyDown)
	s.p.PlayAt(50)
	s.settle(t, func(st player.State) bool { return st.Index == 50 })
	r.settle()
	if !rowHasFocus(tt, "Song 2") {
		t.Fatalf("a song far down plays: the focus is on %q", focusedName(tt))
	}
	r.key(0, ui.KeyDown)
	r.on("Down from a song passed over", "Song 3")
	r.key(0, ui.KeyUp)
	r.key(0, ui.KeyUp)
	r.on("Up from it", "Song 1")

	// The entry with the focus goes, as from another device, while the list shows
	// others far down: the next one has it.
	s.p.PlayAt(51)
	s.settle(t, func(st player.State) bool { return st.Index == 51 })
	r.settle()
	s.p.RemoveAt(1)
	s.settle(t, func(st player.State) bool { return st.Index == 50 })
	r.settle()
	if !rowHasFocus(tt, "Song 2") {
		t.Fatalf("the entry with the focus gone: the focus is on %q", focusedName(tt))
	}
	s.p.PlayAt(1)
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	r.settle()

	s.queuePick(s.st.Queue[3].UID, true)
	r.settle()
	r.foot -= pickBar + pickGap
	for i := range 12 {
		r.key(0, ui.KeyDown)
		r.on("Down over the bar of those selected", "Song "+strconv.Itoa(i+3))
	}
	r.key(0, ui.KeyEnd)
	r.on("End over it", "Song 59")
}

// TestRowsClearOfPicks goes down a mix with a track selected: the bar of the
// tracks selected covers none of the rows it goes to.
func TestRowsClearOfPicks(t *testing.T) {
	for _, layout := range []settings.Layout{settings.LayoutBlend, settings.LayoutGlass} {
		s, tt := arrangedShell(t, layout, 1280, nil)
		longMix(t, s, tt, 40)
		r := rowTest{t: t, s: s, tt: tt}
		focusRow(t, s, tt, "Song 0")
		r.key(0, ui.KeyContextMenu)
		if err := tt.ChooseMenuItem(locales.TrackSelectItem()); err != nil {
			t.Fatal(err)
		}
		r.settle()
		bar, ok := tt.AccessNamed(locales.TrackSelectBar())
		if !ok {
			t.Fatal("no bar of the tracks selected")
		}
		r.foot = bar.Bounds.Y
		for i := range 39 {
			r.key(0, ui.KeyDown)
			r.on(string(layout)+": Down", "Song "+strconv.Itoa(i+1))
		}
	}
}

// TestRowMenuKeyOnPhones opens a row's menu with a keyboard's menu key on a
// phone, and with a TV's remote.
func TestRowMenuKeyOnPhones(t *testing.T) {
	for name, on := range map[string]func(){"a phone": func() { asPhone(t) }, "a TV": func() { asTV(t) }} {
		on()
		s := newTestShell(t)
		tt := testerOf(t, s, 960, 540)
		longMix(t, s, tt, 20)
		focusRow(t, s, tt, "Song 3")
		tt.Key(0, ui.KeyContextMenu)
		for range 4 {
			drain(s)
			settle(tt)
		}
		if _, rows := menuShown(tt); len(rows) == 0 {
			t.Errorf("%s: the menu key opens no menu on a row", name)
		}
	}
}
