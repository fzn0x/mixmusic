package main

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/phoneaccess"
	"github.com/fzn0x/mixmusic/locales"
)

// talkBack goes through the window of s as Android's TalkBack does: from each
// element that shows to the next one, or the one before.
type talkBack struct {
	t  *testing.T
	s  *shell
	tt *ui.Tester
	// at is the element it is at.
	at uint64
	// lands is where the window had it go.
	lands []ui.Point
}

// readWith has the window of s follow a screen reader.
func readWith(t *testing.T, s *shell, tt *ui.Tester) *talkBack {
	r := &talkBack{t: t, s: s, tt: tt}
	s.read.land = func(at ui.Point) { r.lands = append(r.lands, at) }
	return r
}

// onlyHolds tells that a, which TalkBack goes to by its name, holds others.
func onlyHolds(a ui.AccessInfo) bool {
	return slices.Contains([]ui.AccessRole{ui.RoleList, ui.RoleGroup, ui.RoleRadioGroup, ui.RoleDialog}, a.Role)
}

// shown are the elements it goes to, in order: those that show and have a name.
func (r *talkBack) shown() []ui.AccessInfo {
	return slices.DeleteFunc(r.tt.AccessAll(), func(a ui.AccessInfo) bool {
		return a.Name == "" || a.Bounds.W <= 0 || a.Bounds.H <= 0
	})
}

// goTo has it go to a, and the window along with it.
func (r *talkBack) goTo(a ui.AccessInfo) {
	r.at = a.ID
	b := a.UnclippedBounds
	r.s.readerWent(phoneaccess.Stop{X: float64(b.X), Y: float64(b.Y), W: float64(b.W), H: float64(b.H), Holds: onlyHolds(a)})
	drain(r.s)
	r.tt.Advance(time.Second)
}

// swipe has it go to the next element, or the one before, and returns its name,
// "" where there is none.
func (r *talkBack) swipe(back bool) string {
	r.t.Helper()
	shown := r.shown()
	i := slices.IndexFunc(shown, func(a ui.AccessInfo) bool { return a.ID == r.at })
	if i < 0 {
		r.t.Fatalf("what the reader is at went out of view: %q", r.tt.Texts())
	}
	if i++; back {
		i -= 2
	}
	if i < 0 || i >= len(shown) {
		return ""
	}
	r.goTo(shown[i])
	return shown[i].Name
}

// starts has it go to the element named name.
func (r *talkBack) starts(name string) {
	r.t.Helper()
	for _, a := range r.shown() {
		if a.Name == name {
			r.goTo(a)
			return
		}
	}
	r.t.Fatalf("no %q shows", name)
}

// reads has it swipe on, or back, until it gets to last, and returns the names
// it read on the way that want asks for.
func (r *talkBack) reads(back bool, last string, want func(name string) bool) (names []string) {
	r.t.Helper()
	for range 2000 {
		was := r.places()
		name := r.swipe(back)
		if name == last {
			return names
		}
		if name == "" {
			break
		}
		for sc, y := range r.places() {
			if from, ok := was[sc]; ok && y != from && y < from != back {
				r.t.Errorf("back %v, at %q it scrolled the other way, from %v to %v", back, name, from, y)
			}
		}
		if want(name) {
			names = append(names, name)
		}
	}
	r.t.Fatalf("it never got to %q, past %q", last, names)
	return nil
}

// places are how far down the window's scrollers are.
func (r *talkBack) places() map[*ui.ScrollState]float32 {
	at := map[*ui.ScrollState]float32{}
	for _, room := range r.s.read.rooms {
		at[room.scroll] = room.scroll.Y()
	}
	return at
}

// isLantern tells that a row of pullAlbum's songs is named name.
func isLantern(name string) bool { return strings.HasPrefix(name, "Lantern ") }

// songNames are the names of the rows of the first n of pullAlbum's songs.
func songNames(names []string) (songs []string) {
	for _, name := range names {
		song, _, _ := strings.Cut(name, ",")
		songs = append(songs, song)
	}
	return songs
}

// TestReaderGoesThroughAlbum swipes with a phone's screen reader through an
// album far longer than the screen (#1665): each song comes, in turn, and only
// then the tabs at the foot. TalkBack goes to what shows alone, so the page
// scrolls before it runs out of songs. Back up, each comes again.
func TestReaderGoesThroughAlbum(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	pullAlbum(s, 60)
	tt := testerOf(t, s, 412, 915)
	show(s, tt, "/album/al-x")
	r := readWith(t, s, tt)
	var want []string
	for i := range 60 {
		want = append(want, fmt.Sprintf("Lantern %d", i))
	}
	r.starts("Paper Lanterns")
	if got := songNames(r.reads(false, s.lk.words(locales.RailHome()), isLantern)); !slices.Equal(got, want) {
		t.Errorf("down the album, it read %q", got)
	}
	slices.Reverse(want)
	if got := songNames(r.reads(true, "Paper Lanterns", isLantern)); !slices.Equal(got, want) {
		t.Errorf("up the album, it read %q", got)
	}
}

// TestReaderGoesThroughPages swipes through whole pages, the queue and a dialog
// of a phone: the reader meets all that is there, as on a screen as tall as
// they are.
func TestReaderGoesThroughPages(t *testing.T) {
	asDevice(t, "android", 412, 915)
	for _, path := range []string{"/settings", "/settings/playback", "/settings/about"} {
		read := func(h int) (names []string) {
			s := newTestShell(t)
			tt := testerOf(t, s, 412, h)
			show(s, tt, path)
			settle(tt)
			r := readWith(t, s, tt)
			r.goTo(r.shown()[0])
			return append([]string{r.shown()[0].Name}, r.reads(false, s.lk.words(locales.RailHome()), func(string) bool { return true })...)
		}
		got, want := read(915), read(12000)
		for i, name := range want {
			if i >= len(got) || got[i] != name {
				t.Errorf("%s: after %q it read %q, not %q", path, want[:i][max(i-3, 0):], got[min(i, len(got)):min(i+3, len(got))], name)
				break
			}
		}
	}
}

// TestReaderGoesThroughShelf swipes along a shelf wider than the screen, whose
// tiles come from past its edge, and on to the shelf under it: right to left
// too.
func TestReaderGoesThroughShelf(t *testing.T) {
	asDevice(t, "android", 412, 915)
	shelves := []string{"First", "Second", "Third", "Fourth", "Fifth"}
	for _, way := range []ui.Direction{ui.LeftToRight, ui.RightToLeft} {
		s := newTestShell(t)
		// Made once the window goes that way, as the app's is.
		made := ui.NewSignal(false)
		tt := newTester(t, s, func() {
			ui.Show(made.Get, func() {
				s.inPage(s.newPage("/"), func() {
					s.pageScroll(func() {
						for _, name := range shelves {
							s.shelf(name, name, func() {
								for i := range 9 {
									s.albumTile(name, media.Album{ID: fmt.Sprintf("%s-%d", name, i), Title: fmt.Sprintf("%s %d", name, i)})
								}
							})
						}
					})
				})
			})
		}, 412, 915)
		tt.SetDirection(way)
		made.Set(true)
		settle(tt)
		r := readWith(t, s, tt)
		r.goTo(r.shown()[0])
		var seen []string
		for name := r.swipe(false); name != ""; name = r.swipe(false) {
			seen = append(seen, name)
		}
		for _, shelf := range shelves {
			for i := range 9 {
				name := fmt.Sprintf("%s %d", shelf, i)
				if !slices.ContainsFunc(seen, func(s string) bool { return strings.HasPrefix(s, name) }) {
					t.Errorf("way %v, it never got to %q", way, name)
				}
			}
		}
	}
}

// TestReaderGoesThroughInner swipes through a list that scrolls by itself in a
// page, as a room's chat: through the list, and on to what is under it, and back.
func TestReaderGoesThroughInner(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	tt := newTester(t, s, func() {
		s.inPage(s.newPage("/"), func() {
			s.pageScroll(func() {
				lines := func(name string, n int) {
					for i := range n {
						ui.Text(fmt.Sprintf("%s %d", name, i)).Style(style.Height(40), style.NoShrink(true))
					}
				}
				lines("Above", 18)
				list := ui.ScrollView().Style(style.MaxHeight(360), style.NoShrink(true))
				s.readsInner(list)
				list.Children(func() { lines("Inner", 30) })
				lines("Under", 30)
			})
		})
	}, 412, 915)
	settle(tt)
	var want []string
	for _, part := range []struct {
		name string
		n    int
	}{{"Above", 18}, {"Inner", 30}, {"Under", 30}} {
		for i := range part.n {
			want = append(want, fmt.Sprintf("%s %d", part.name, i))
		}
	}
	r := readWith(t, s, tt)
	r.starts("Above 0")
	for _, back := range []bool{false, true} {
		got := []string{want[0]}
		for name := r.swipe(back); name != ""; name = r.swipe(back) {
			got = append(got, name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("back %v, it read %q", back, got)
		}
		slices.Reverse(want)
	}
}

// TestReaderGoesThroughDialog swipes through a dialog whose body is longer than
// the screen, to its last line and the buttons under it, while the page behind
// it stays.
func TestReaderGoesThroughDialog(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	pullAlbum(s, 60)
	open := ui.NewSignal(false)
	testerOf(t, s, 412, 915)
	tt := newTester(t, s, func() {
		s.view()
		s.dialog(open, dialogOptions{key: "long", title: "Long"}, func() {
			for i := range 60 {
				ui.Text(fmt.Sprintf("Line %d", i))
			}
		}, func() { s.dialogButton("done", "Done", true) })
	}, 412, 915)
	show(s, tt, "/album/al-x")
	scrollBy(tt, 900)
	page := s.pageY()
	open.Set(true)
	drain(s)
	settle(tt)
	r := readWith(t, s, tt)
	var want []string
	for i := range 60 {
		want = append(want, fmt.Sprintf("Line %d", i))
	}
	r.starts("Line 0")
	got := append([]string{"Line 0"}, r.reads(false, "Done", func(name string) bool { return strings.HasPrefix(name, "Line ") })...)
	if !slices.Equal(got, want) {
		t.Errorf("it read %q", got)
	}
	if y := s.pageY(); page == 0 || y != page {
		t.Errorf("the page behind it scrolled from %v to %v", page, y)
	}
}

// TestReaderGoesThroughQueue swipes through Up next, a list of its own in the
// sheet, on and back, while the page behind it, as long, stays where it is.
func TestReaderGoesThroughQueue(t *testing.T) {
	s, tt := longQueueSheetOver(t, "/settings", 900)
	r, page := readWith(t, s, tt), s.pageY()
	if page == 0 {
		t.Fatal("the page behind the sheet didn't scroll")
	}
	var want []string
	for i := 3; i < 30; i++ {
		want = append(want, fmt.Sprintf("Song %02d", i))
	}
	for _, a := range r.shown() {
		if strings.HasPrefix(a.Name, "Song 03") {
			r.goTo(a)
			break
		}
	}
	for _, back := range []bool{false, true} {
		got := []string{want[0]}
		for got[len(got)-1] != want[len(want)-1] {
			name := r.swipe(back)
			if name == "" {
				break
			}
			if song, _, _ := strings.Cut(name, ","); strings.HasPrefix(song, "Song ") && song != got[len(got)-1] {
				got = append(got, song)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("back %v, it read %q", back, got)
		}
		slices.Reverse(want)
	}
	if s.pageY() != page {
		t.Errorf("the page behind the sheet scrolled from %v to %v", page, s.pageY())
	}
}

// TestReaderTurnsPages scrolls an album by the gestures of a screen reader, and
// of the services that press for the user: by most of a screen, after which the
// reader goes to the first song that came into view, or back, the last. It lands
// where nothing has to scroll for it. At the page's ends nothing scrolls: at its
// top, a pull would refresh it.
func TestReaderTurnsPages(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	pullAlbum(s, 60)
	tt := testerOf(t, s, 412, 915)
	show(s, tt, "/album/al-x")
	r := readWith(t, s, tt)
	// turn scrolls on, or back, and returns the song the reader lands on, once
	// the window went along with it.
	turn := func(back bool) string {
		t.Helper()
		was := r.shown()
		r.lands = nil
		s.readerTurns(back)
		drain(s)
		tt.Advance(time.Second)
		if len(r.lands) == 0 {
			return ""
		}
		at := r.lands[0]
		for _, a := range r.shown() {
			if b := a.Bounds; a.Role == ui.RoleListItem && at.Y >= b.Y && at.Y < b.Y+b.H {
				if slices.ContainsFunc(was, func(old ui.AccessInfo) bool { return old.ID == a.ID && old.Bounds.H == a.Bounds.H }) {
					t.Errorf("back %v, it landed on %q, which showed already", back, a.Name)
				}
				y := s.pageY()
				r.goTo(a)
				if s.pageY() != y {
					t.Errorf("back %v, the page scrolled on from %v to %v as it landed on %q", back, y, s.pageY(), a.Name)
				}
				song, _, _ := strings.Cut(a.Name, ",")
				return song
			}
		}
		t.Fatalf("back %v, no song shows at %v", back, at)
		return ""
	}
	view := s.hereNow().scrolls.Bounds().H
	first := turn(false)
	if y := s.pageY(); y <= view/2 || y >= view {
		t.Errorf("a screen of %v scrolled by %v", view, y)
	}
	second := turn(false)
	if first == "" || second == "" || first == second {
		t.Errorf("two turns landed on %q and %q", first, second)
	}
	// The page itself and what it holds, which a service may go to as what it
	// was at went out of view, hold still.
	y := s.pageY()
	for _, what := range []ui.Rect{s.hereNow().scrolls.Bounds(), s.hereNow().content.Bounds()} {
		s.readerWent(phoneaccess.Stop{X: float64(what.X), Y: float64(what.Y), W: float64(what.W), H: float64(what.H), Holds: true})
	}
	drain(s)
	tt.Advance(time.Second)
	if s.pageY() != y {
		t.Errorf("the page itself, as the reader came to it, scrolled from %v to %v", y, s.pageY())
	}
	for range 8 {
		turn(false)
	}
	if y := s.pageY(); y != s.pageScrolled().MaxY() {
		t.Errorf("turned to its end, the page is at %v of %v", y, s.pageScrolled().MaxY())
	}
	if turn(false); len(r.lands) != 0 {
		t.Errorf("at the end, the reader went to %v", r.lands)
	}
	for range 12 {
		s.readerTurns(true)
		drain(s)
		tt.Advance(time.Second)
	}
	if s.pageY() != 0 {
		t.Fatalf("turned back to its top, the page is at %v", s.pageY())
	}
	if turn(true); len(r.lands) != 0 || s.refreshing() {
		t.Errorf("at the top, the reader went to %v, refreshing %v", r.lands, s.refreshing())
	}
}

// TestReaderLeavesPinnedRows goes to the search of a playlist's songs, pinned
// under the top bar: no scrolling moves it, so the page stays.
func TestReaderLeavesPinnedRows(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 80)
	tt := testerOf(t, s, 412, 915)
	show(s, tt, playlistPath(p.ID))
	r := readWith(t, s, tt)
	for range 3 {
		s.readerTurns(false)
		drain(s)
		tt.Advance(time.Second)
	}
	at, found := s.pageY(), false
	for _, a := range r.shown() {
		if a.Role == ui.RoleTextField {
			r.goTo(a)
			found = true
		}
	}
	if !found || at == 0 || s.pageY() != at {
		t.Errorf("at the pinned search, found %v, the page went from %v to %v", found, at, s.pageY())
	}
}

// TestReaderScrollsNothingUnderMenu goes to the last row of a song's menu, over
// a page that would scroll for what is there.
func TestReaderScrollsNothingUnderMenu(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	pullAlbum(s, 60)
	tt := testerOf(t, s, 412, 915)
	show(s, tt, "/album/al-x")
	at := phoneaccess.Stop{X: 8, Y: 700, W: 395, H: 46}
	for _, open := range []bool{true, false} {
		s.phoneMenu().dims.Set(open)
		s.readerWent(at)
		s.readerTurns(false)
		tt.Advance(time.Second)
		if y := s.pageY(); y > 0 == open {
			t.Errorf("with a menu open %v, the page scrolled to %v", open, y)
		}
	}
}

// TestReaderHearsPlaces has the rows of a list tell their place in it on a
// phone, whose screen readers get no other word of it from MyGo. A computer's
// have it from the system, once.
func TestReaderHearsPlaces(t *testing.T) {
	asDevice(t, "android", 412, 915)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		pullAlbum(s, 60)
		tt := testerOf(t, s, 412, 915)
		show(s, tt, "/album/al-x")
		row, ok := tt.AccessByRole(ui.RoleListItem, "Lantern 2, The Kites, 3:31, YouTube Music")
		if !ok {
			t.Fatal("no third row")
		}
		want := ""
		if phone {
			want = locales.TracksPlace(3, 60)
		}
		if row.Value != want || row.PosInSet != 3 || row.SetSize != 60 {
			t.Errorf("on a phone %v, the third row reads %q, %d of %d", phone, row.Value, row.PosInSet, row.SetSize)
		}
	}
}

// TestReaderRoomsGo has the scrollers known go with their pages, and those of a
// computer never known.
func TestReaderRoomsGo(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	pullAlbum(s, 60)
	tt := testerOf(t, s, 412, 915)
	visit := func() int {
		for _, path := range []string{"/settings", "/album/al-x", "/"} {
			show(s, tt, path)
		}
		return len(s.read.rooms)
	}
	// The window keeps the last pages made.
	var known [2]int
	for i := range known {
		for range 5 {
			known[i] = visit()
		}
	}
	if known[0] == 0 || known[1] != known[0] {
		t.Errorf("%d scrollers are known, then %d", known[0], known[1])
	}
	onPhone = false
	s = newTestShell(t)
	show(s, testerOf(t, s, 1280, 800), "/settings")
	if len(s.read.rooms) != 0 {
		t.Errorf("a computer knows %d scrollers", len(s.read.rooms))
	}
}

// TestClearOf scrolls for what the reader is at near an edge of what shows, or
// past it, and leaves it where the ones around it show.
func TestClearOf(t *testing.T) {
	for _, c := range []struct {
		what                       string
		start, end, from, to, want float32
	}{
		{"in the middle", 400, 450, 100, 1100, 0},
		{"near the foot, to the top", 760, 820, 100, 1100, 260},
		{"cut by the foot", 1080, 1140, 100, 1100, 580},
		{"near the top, to the foot", 150, 200, 100, 1100, -500},
		{"cut by the top", 60, 110, 100, 1100, -590},
		{"longer than the middle, to its end", 780, 1700, 100, 1100, 900},
		{"longer than the middle, from below to its start", -300, 420, 100, 1100, -700},
		{"longer than the middle, at its end", 90, 800, 100, 1100, -310},
	} {
		if got := clearOf(c.start, c.end, c.from, c.to); got != c.want {
			t.Errorf("%s: %v, not %v", c.what, got, c.want)
		}
	}
}

// TestReaderIsFollowed has a phone's window follow the reader of the module,
// once, and scroll as it goes; a TV's and a computer's follow none.
func TestReaderIsFollowed(t *testing.T) {
	wasTV, wasNew := television, newReader
	t.Cleanup(func() { television, newReader = wasTV, wasNew })
	for _, c := range []struct {
		what      string
		phone, tv bool
		want      int32
	}{{"a phone", true, false, 1}, {"a TV", true, true, 0}, {"a computer", false, false, 0}} {
		asDevice(t, "android", 412, 915)
		onPhone = c.phone
		television = func() bool { return c.tv }
		r := &fakeReader{}
		newReader = func() (phoneaccess.Reader, error) { return r, nil }
		s := newTestShell(t)
		pullAlbum(s, 60)
		tt := testerOf(t, s, 412, 915)
		show(s, tt, "/album/al-x")
		if c.want == 0 {
			time.Sleep(20 * time.Millisecond)
			if n := r.follows.Load(); n != 0 || s.read.land != nil {
				t.Errorf("%s followed a reader %d times", c.what, n)
			}
			continue
		}
		waitFor(t, s, func() bool { return s.read.land != nil })
		tt.Frame()
		r.went(phoneaccess.Stop{X: 20, Y: 700, W: 300, H: 60})
		waitFor(t, s, func() bool { tt.Advance(time.Second); return s.pageY() > 0 })
		if n := r.follows.Load(); n != c.want {
			t.Errorf("%s followed the reader %d times", c.what, n)
		}
	}
}

// fakeReader is a phone's screen reader, which keeps what the window asks.
type fakeReader struct {
	follows atomic.Int32
	went    func(phoneaccess.Stop)
}

func (r *fakeReader) Follow(_ *mygo.Window, went func(phoneaccess.Stop), _ func(bool)) error {
	r.went = went
	r.follows.Add(1)
	return nil
}

func (r *fakeReader) Land(*mygo.Window, float64, float64) error { return nil }
