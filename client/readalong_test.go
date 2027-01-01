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

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/phoneaccess"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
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
	// rowsHold is set where nothing presses the rows, which only take the focus:
	// the tester doesn't tell.
	rowsHold bool
	// rowsPress is set where something presses them, though they never take the
	// focus.
	rowsPress bool
	// past is set for VoiceOver, which goes on to what is past the edge.
	past bool
}

// readWith has the window of s follow a screen reader.
func readWith(t *testing.T, s *shell, tt *ui.Tester) *talkBack {
	r := &talkBack{t: t, s: s, tt: tt}
	s.read.land = func(at ui.Point) { r.lands = append(r.lands, at) }
	return r
}

// onlyHolds tells that a is one that the module takes to hold others: nothing
// presses it, and Android has no class of its own for its role.
func (r *talkBack) onlyHolds(a ui.AccessInfo) bool {
	switch a.Role {
	case ui.RoleText, ui.RoleButton, ui.RoleCheckBox, ui.RoleRadio, ui.RoleSwitch, ui.RoleSlider, ui.RoleProgress, ui.RoleTextField,
		ui.RoleImage, ui.RolePopUpButton, ui.RoleTab, ui.RoleMenuButton, ui.RoleToggleButton, ui.RoleDisclosure, ui.RoleColorWell,
		ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
		return false
	case ui.RoleGroup, ui.RoleList, ui.RoleTable:
		return true
	case ui.RoleListItem, ui.RoleRow:
		if r.rowsHold || r.rowsPress {
			return r.rowsHold
		}
	}
	return !a.Focusable
}

// shown are the elements it goes to, in order: those that show, and for VoiceOver
// all there are, but for those that hold others without a name, and the texts in
// the cell of a table, which reads them itself: MyGo leaves both out.
func (r *talkBack) shown() []ui.AccessInfo {
	cells := map[uint64]bool{}
	return slices.DeleteFunc(r.tt.AccessAll(), func(a ui.AccessInfo) bool {
		if a.Role == ui.RoleCell && a.Name != "" {
			cells[a.ID] = true
		} else if a.Role == ui.RoleText && cells[a.ParentID] {
			return true
		}
		switch a.Role {
		case ui.RoleGroup, ui.RoleScroll, ui.RoleList, ui.RoleListBox, ui.RolePopup, ui.RoleMenu:
			if a.Name == "" && a.Value == "" {
				return true
			}
		}
		return !r.past && (a.Bounds.W <= 0 || a.Bounds.H <= 0)
	})
}

// aloud is the elements as MyGo tells VoiceOver of them, with what the module's
// Swift reads from each.
type aloud struct {
	all []ui.AccessInfo
	// holds are those that only hold others, and scrolls those that something
	// scrolls: one that is off, of which MyGo doesn't tell that, scrolls with
	// those around it.
	holds, scrolls []bool
}

func (r *talkBack) hears() aloud {
	at := map[uint64]ui.AccessInfo{}
	for _, a := range r.tt.AccessAll() {
		at[a.ID] = a
	}
	in := func(a ui.AccessInfo) bool {
		for up, ok := at[a.ParentID]; ok; up, ok = at[up.ParentID] {
			// The list that scrolls, or the page, as large as its scroller, which
			// isn't among them.
			if slices.ContainsFunc(r.s.read.rooms, func(o readRoom) bool { return o.box.Bounds() == up.UnclippedBounds }) {
				return true
			}
		}
		return false
	}
	// MyGo tells it of every link in a text, whose ID has the text's as its lower
	// half: the Swift asks the text.
	told := func(a ui.AccessInfo) bool { return in(a) || a.ID>>61 == 1 }
	asks := func(a ui.AccessInfo) bool {
		if text, ok := at[a.ID&0xffffffff]; ok && a.ID>>61 == 1 {
			a = text
		}
		return told(a)
	}
	w := aloud{all: r.shown()}
	on := func(a ui.AccessInfo) bool { return !a.Disabled }
	for i, a := range w.all {
		scrolls := on(a) && asks(a)
		if !on(a) {
			before, after := i-1, i+slices.IndexFunc(w.all[i:], on)
			for before >= 0 && !on(w.all[before]) {
				before--
			}
			scrolls = before >= 0 && after >= i && asks(w.all[before]) && asks(w.all[after])
		}
		w.holds, w.scrolls = append(w.holds, on(a) && r.onlyHolds(a)), append(w.scrolls, scrolls)
	}
	return w
}

// part is where the part of the window that holds the element at i shows it.
func (w aloud) part(i int) (box ui.Rect, at int) {
	for at = i - 1; at >= 0; at-- {
		if w.holds[at] && !w.scrolls[at] {
			return w.all[at].UnclippedBounds, at
		}
	}
	return ui.Rect{}, -1
}

// finger is what VoiceOver finds at p, or -1, as the Swift has it.
func (w aloud) finger(p ui.Point) int {
	for i := len(w.all) - 1; i >= 0; i-- {
		if !w.all[i].UnclippedBounds.Contains(p) {
			continue
		}
		if !w.scrolls[i] {
			return i
		}
		box, part := w.part(i)
		if part >= 0 && !box.Contains(p) {
			continue
		}
		for over := i - 1; over > part; over-- {
			row := w.all[over].Role == ui.RoleListItem || w.all[over].Role == ui.RoleRow
			if !w.holds[over] && !row && !w.scrolls[over] && w.all[over].UnclippedBounds.Contains(p) {
				return over
			}
		}
		return i
	}
	return -1
}

// goTo has it go to a, and the window along with it.
func (r *talkBack) goTo(a ui.AccessInfo) {
	r.at = a.ID
	b := a.UnclippedBounds
	to := phoneaccess.Stop{X: float64(b.X), Y: float64(b.Y), W: float64(b.W), H: float64(b.H), Holds: r.onlyHolds(a)}
	if r.past {
		w := r.hears()
		if i := slices.IndexFunc(w.all, func(o ui.AccessInfo) bool { return o.ID == a.ID }); i >= 0 {
			box, _ := w.part(i)
			to.Still, to.Part = !w.scrolls[i], phoneaccess.Box{X: float64(box.X), Y: float64(box.Y), W: float64(box.W), H: float64(box.H)}
		}
	}
	r.s.update(func() { r.s.readerWent(to) })
	drain(r.s)
	r.tt.Advance(time.Second)
}

// swipe has it go to the next element with a name, or the one before, by way of
// those without one, and returns its name, "" where there is none.
func (r *talkBack) swipe(back bool) string {
	r.t.Helper()
	for {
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
		if r.goTo(shown[i]); shown[i].Name != "" {
			return shown[i].Name
		}
	}
}

// all has it swipe on, or back, to the last element there is, and returns the
// names it read.
func (r *talkBack) all(back bool) (names []string) {
	r.t.Helper()
	for name := r.swipe(back); name != ""; name = r.swipe(back) {
		if names = append(names, name); len(names) > 2000 {
			r.t.Fatalf("it goes on and on: %q", names[1980:])
		}
	}
	return names
}

// turn has it scroll by a screen, on or back, and go to what is where the window
// has it land, and returns that: ok is false where nothing scrolled.
func (r *talkBack) turn(back bool) (on ui.AccessInfo, ok bool) {
	r.t.Helper()
	r.lands = nil
	r.s.update(func() { r.s.readerTurns(back) })
	drain(r.s)
	r.tt.Advance(time.Second)
	if len(r.lands) == 0 {
		return ui.AccessInfo{}, false
	}
	at := r.lands[0]
	for _, a := range r.shown() {
		// The last one there is the innermost.
		if b := a.Bounds; at.X >= b.X && at.X < b.X+b.W && at.Y >= b.Y && at.Y < b.Y+b.H {
			on, ok = a, true
		}
	}
	if !ok {
		r.t.Fatalf("back %v, nothing shows at %v", back, at)
	}
	was := r.places()
	r.goTo(on)
	for sc, y := range r.places() {
		if y != was[sc] {
			r.t.Errorf("back %v, it scrolled on from %v to %v as it landed on %q", back, was[sc], y, on.Name)
		}
	}
	return on, true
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
		seen := r.all(false)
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

// TestReaderGoesThroughHome swipes through Home, whose shelves lie in elements as
// wide as the page: going to those leaves each shelf at its start.
func TestReaderGoesThroughHome(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	tt := testerOf(t, s, 412, 915)
	var shelves []media.Shelf
	var want []string
	for i := range 4 {
		sh := media.Shelf{Key: fmt.Sprintf("sh%d", i), Source: media.SourceYouTube, Title: fmt.Sprintf("Shelf %d", i)}
		for j := range 9 {
			al := media.Album{ID: fmt.Sprintf("yt:al%d-%d", i, j), Title: fmt.Sprintf("Album %d-%d", i, j)}
			sh.Items, want = append(sh.Items, media.Item{Kind: media.ItemAlbum, Album: &al}), append(want, al.Title)
		}
		shelves = append(shelves, sh)
	}
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves}
	show(s, tt, "/")
	settle(tt)
	r := readWith(t, s, tt)
	for _, a := range r.shown() {
		if r.onlyHolds(a) {
			r.goTo(a)
		}
	}
	for _, room := range s.read.rooms {
		if x := room.scroll.X(); x != 0 {
			t.Errorf("as the reader went to what holds it, a shelf scrolled to %v", x)
		}
	}
	s.pageScrolled().ScrollTo(0, 0)
	drain(s)
	settle(tt)
	r.goTo(r.shown()[0])
	var got []string
	for _, name := range r.all(false) {
		if album, _, _ := strings.Cut(name, ","); strings.HasPrefix(album, "Album ") && !slices.Contains(got, album) {
			got = append(got, album)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("it read %q", got)
	}
}

// TestReaderGoesThroughSegments swipes to the last of a phone's segments, which
// scroll across as they are wider than the screen.
func TestReaderGoesThroughSegments(t *testing.T) {
	asDevice(t, "android", 360, 740)
	s := newTestShell(t)
	labels := []string{"Everything", "Downloaded", "Recommended", "Subscribed", "Unlistened"}
	tt := newTester(t, s, func() {
		s.inPage(s.newPage("/"), func() {
			s.pageScroll(func() { s.segmented("kinds", "Kinds", ui.NewSignal(0), nil, labels...) })
		})
	}, 360, 740)
	settle(tt)
	r := readWith(t, s, tt)
	for i, l := range labels {
		labels[i] = s.lk.words(l)
	}
	r.starts(labels[0])
	if got := r.all(false); !slices.Equal(got, labels[1:]) {
		t.Errorf("past the first segment, it read %q", got)
	}
}

// TestReaderGoesThroughOptions swipes through the options of selects longer than
// the screen, on and back, over a page that would scroll. MyGo makes the ones in
// view alone of a very long one.
func TestReaderGoesThroughOptions(t *testing.T) {
	asDevice(t, "android", 412, 915)
	for _, n := range []int{45, 80} {
		var options []string
		for i := range n {
			options = append(options, fmt.Sprintf("Option %d", i))
		}
		s := newTestShell(t)
		tt := newTester(t, s, func() {
			s.inPage(s.newPage("/"), func() {
				s.pageScroll(func() {
					for i := range 60 {
						if ui.Text(fmt.Sprintf("Line %d", i)).Style(style.Height(40), style.NoShrink(true)); i == 8 {
							s.selectOf(ui.NewSignal(options[0]), options).Label("Pick")
						}
					}
				})
			})
		}, 412, 915)
		settle(tt)
		scrollBy(tt, 90)
		page := s.pageY()
		clickRole(t, s, tt, ui.RolePopUpButton, "Pick")
		settle(tt)
		r := readWith(t, s, tt)
		r.starts(options[0])
		if got := r.all(false); !slices.Equal(got, options[1:]) {
			t.Errorf("past the first of %d options, it read %q", n, got)
		}
		back := []string{options[n-1]}
		for back[len(back)-1] != options[0] {
			back = append(back, r.swipe(true))
		}
		if slices.Reverse(back); !slices.Equal(back, options) {
			t.Errorf("back through %d options, it read %q", n, back)
		}
		if a, ok := r.turn(false); !ok || !strings.HasPrefix(a.Name, "Option ") {
			t.Errorf("of %d options, the gesture landed on %q", n, a.Name)
		}
		if page == 0 || s.pageY() != page {
			t.Errorf("under %d options, the page scrolled from %v to %v", n, page, s.pageY())
		}
	}
}

// longLyrics are lyrics of n lines, 3 seconds apart where synced.
func longLyrics(n int, synced bool) lyrics.Lyrics {
	ly := lyrics.Lyrics{Synced: synced}
	for i := range n {
		ly.Lines = append(ly.Lines, lyrics.Line{Text: fmt.Sprintf("Line number %d of the song", i)})
		if synced {
			ly.Lines[i].TimeMs = i * 3000
		}
	}
	return ly
}

// TestReaderGoesThroughLyrics swipes through a song's lyrics, in the sheet and
// over the whole screen.
func TestReaderGoesThroughLyrics(t *testing.T) {
	asDevice(t, "android", 390, 844)
	ly := longLyrics(60, false)
	s, tt := coverSheet(t, 390, 844, "Low Tide", ly)
	for _, stage := range []bool{false, true} {
		if stage {
			s.toggleStage()
		} else {
			s.phone.pageSig().Set(sheetLyrics)
		}
		drain(s)
		settle(tt)
		tt.Advance(time.Second)
		r := readWith(t, s, tt)
		r.starts(ly.Lines[0].Text)
		got := 1
		for _, name := range r.all(false) {
			if got < len(ly.Lines) && name == ly.Lines[got].Text {
				got++
			}
		}
		if got != len(ly.Lines) {
			t.Errorf("over the whole screen %v, it read %d lines of %d", stage, got, len(ly.Lines))
		}
	}
}

// TestReaderHoldsLyrics has lyrics that the reader goes on in stay there as the
// song goes on to its next line, as they do for a finger that scrolls them, and
// the reader where it is in them, in the sheet and over the whole screen. Each
// line is read once.
func TestReaderHoldsLyrics(t *testing.T) {
	asDevice(t, "android", 390, 844)
	ly := longLyrics(60, true)
	for _, c := range []struct{ stage, turns bool }{{false, false}, {true, false}, {false, true}} {
		s, tt := coverSheet(t, 390, 844, "Low Tide", ly)
		if c.stage {
			s.toggleStage()
		} else {
			s.phone.pageSig().Set(sheetLyrics)
		}
		drain(s)
		settle(tt)
		s.p.PlayTracks([]media.Track{testTracks[0]}, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		sungAtTime(t, s, tt, time.Second)
		r := readWith(t, s, tt)
		r.rowsPress = true
		if c.turns {
			// By the gestures alone, as with Switch Access, which goes nowhere.
			for range 2 {
				s.update(func() { s.readerTurns(false) })
				drain(s)
				tt.Advance(time.Second)
			}
		} else {
			r.starts(ly.Lines[1].Text)
			for i := range 14 {
				if name := r.swipe(false); name != ly.Lines[2+i].Text {
					t.Errorf("%+v: past line %d, it read %q", c, 1+i, name)
				}
			}
		}
		was := r.places()
		sungAtTime(t, s, tt, 4*time.Second)
		tt.Advance(500 * time.Millisecond)
		moved := false
		for sc, y := range r.places() {
			moved = moved || y > 0
			if y != was[sc] {
				t.Errorf("%+v: as the next line was sung, the lyrics went from %v to %v", c, was[sc], y)
			}
		}
		if !moved {
			t.Errorf("%+v: the lyrics didn't scroll along with the reader", c)
		}
		if !c.turns && !slices.ContainsFunc(r.shown(), func(a ui.AccessInfo) bool { return a.ID == r.at }) {
			t.Errorf("%+v: as the next line was sung, what the reader was at went", c)
		}
	}
}

// TestFingerPassesFaintLyrics taps where a line of the full-screen lyrics is too
// far from the one sung to show, which does nothing, and one that shows, which
// plays the song from there: the lines' rows are pressed by a screen reader alone.
func TestFingerPassesFaintLyrics(t *testing.T) {
	asDevice(t, "android", 390, 844)
	ly := longLyrics(60, true)
	s, tt := coverSheet(t, 390, 844, "Low Tide", ly)
	s.toggleStage()
	s.p.PlayTracks([]media.Track{testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	const sung = 20
	sungAtTime(t, s, tt, sung*3*time.Second)
	tt.Advance(time.Second)
	st := lyricStyleOf(s.set.LyricsStyle)
	faint := 1
	for st.depthAt(faint, false).opacity > 0 {
		faint++
	}
	for _, c := range []struct{ line, plays int }{{sung + faint, sung}, {sung + 1, sung + 1}} {
		row, ok := tt.AccessByRole(ui.RoleListItem, ly.Lines[c.line].Text)
		if !ok || row.Bounds.H == 0 {
			t.Fatalf("line %d doesn't show, %d from the one sung", c.line, c.line-sung)
		}
		tap(s, tt, row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
		s.settle(t, nil)
		if at := s.p.State().Position; at < time.Duration(c.plays)*3*time.Second || at >= time.Duration(c.plays+1)*3*time.Second {
			t.Errorf("a tap on line %d plays the song from %v", c.line, at)
		}
	}
}

// TestReaderPresses presses an element as a screen reader does, which clicks it
// with no pointer on it, and by a finger.
func TestReaderPresses(t *testing.T) {
	presses := 0
	tt := ui.NewTester(func() {
		readerPresses(ui.Box().Style(style.Size(100)).Focusable().AutoFocus(), func() { presses++ })
	}, 200, 200)
	tt.Frame()
	finger := func() {
		tt.FingerDown(pt(50, 50))
		tt.FingerUp(pt(50, 50))
		tt.Frame()
	}
	finger()
	if presses != 0 {
		t.Error("a finger pressed it")
	}
	tt.Key(0, ui.KeyEnter)
	finger()
	tt.Key(0, ui.KeyEnter)
	if presses != 2 {
		t.Errorf("of two presses, it took %d", presses)
	}
}

// TestReaderTurnsComments scrolls a song's comments by the gestures, on and back:
// their rows, which nothing presses, hold still as the reader lands on them.
func TestReaderTurnsComments(t *testing.T) {
	asDevice(t, "android", 390, 844)
	threads := fakeThreads(1, 40)
	for i := range threads {
		text := strings.Repeat(threads[i].Text+" goes on. ", 12)
		threads[i].Text, threads[i].Parts = text, []media.TextRun{{Text: text}}
	}
	withComments(t, &fakeComments{
		pages: map[string]youtube.VideoPage{"1": {VideoID: "1", Comments: "top"}},
		lists: map[string]youtube.CommentsPage{"top": {Count: 40, Comments: threads}},
	})
	s, tt := sheetShell(t)
	tapOn(t, s, tt, s.lk.words(locales.CommentsTitle()))
	settle(tt)
	until(t, s, tt, "comments", func() bool { return tt.HasText(threads[1].Text) })
	settle(tt)
	r := readWith(t, s, tt)
	r.rowsHold = true
	for _, back := range []bool{false, true} {
		turns, rows := 0, 0
		for a, ok := r.turn(back); ok; a, ok = r.turn(back) {
			if turns++; r.onlyHolds(a) {
				rows++
			}
		}
		if turns < 3 || rows == 0 {
			t.Errorf("back %v, the comments scrolled %d times, to %d rows", back, turns, rows)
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
		if got := append([]string{want[0]}, r.all(back)...); !slices.Equal(got, want) {
			t.Errorf("back %v, it read %q", back, got)
		}
		slices.Reverse(want)
	}
}

// TestReaderGoesThroughTables swipes through the tables of Stats, which scroll by
// themselves in the page, and on to what is under them, and back.
func TestReaderGoesThroughTables(t *testing.T) {
	asDevice(t, "android", 412, 915)
	var rows []statsRow
	st := library.Stats{}
	for i := range 40 {
		rows = append(rows, statsRow{name: fmt.Sprintf("Tune %d", i), plays: 50 - i, minutes: 1040 - i})
		st.Daily = append(st.Daily, library.DayPlays{Date: fmt.Sprintf("2026-%02d-%02d", 1+i/28, 1+i%28), Plays: 1, Minutes: 1001 + i})
	}
	for what, table := range map[string]func(s *shell){
		"songs": func(s *shell) { s.statsShowAll("tracks", "Song", rows) },
		"days":  func(s *shell) { s.dayChart(st) },
	} {
		s := newTestShell(t)
		s.statsAll = map[string]bool{"tracks": true}
		s.statsTableOpen().Set(true)
		tt := newTester(t, s, func() {
			s.inPage(s.newPage("/"), func() {
				s.pageScroll(func() {
					ui.Text("Above").Style(style.Height(40), style.NoShrink(true))
					table(s)
					for i := range 30 {
						ui.Text(fmt.Sprintf("Under %d", i)).Style(style.Height(40), style.NoShrink(true))
					}
				})
			})
		}, 412, 915)
		settle(tt)
		r := readWith(t, s, tt)
		r.rowsHold = true
		r.starts("Above")
		// Each row's minutes are its own.
		minutes := func(name string) bool { return len(name) == 5 && strings.HasPrefix(name, "1,0") }
		var want []string
		for i := range 40 {
			want = append(want, numeral(1040-i))
		}
		got := r.reads(false, "Under 9", minutes)
		if !slices.Equal(got, want) {
			t.Errorf("%s: it read %q", what, got)
		}
		slices.Reverse(want)
		if got := r.reads(true, "Above", minutes); !slices.Equal(got, want) {
			t.Errorf("%s: back, it read %q", what, got)
		}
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

// TestReaderGoesThroughDialogOptions swipes through the options of a select in a
// dialog lower than they are, on and back.
func TestReaderGoesThroughDialogOptions(t *testing.T) {
	asDevice(t, "android", 412, 915)
	var options []string
	for i := range 45 {
		options = append(options, fmt.Sprintf("Option %d", i))
	}
	s := newTestShell(t)
	open := ui.NewSignal(false)
	testerOf(t, s, 412, 915)
	tt := newTester(t, s, func() {
		s.view()
		s.dialog(open, dialogOptions{key: "low", title: "Low"}, func() {
			s.selectOf(ui.NewSignal(options[0]), options).Label("Pick").Style(s.lk.wideField(260))
			for i := range 8 {
				ui.Text(fmt.Sprintf("Line %d", i)).Style(style.Height(24))
			}
		}, func() { s.dialogButton("done", "Done", true) })
	}, 412, 915)
	show(s, tt, "/")
	open.Set(true)
	drain(s)
	settle(tt)
	clickRole(t, s, tt, ui.RolePopUpButton, "Pick")
	settle(tt)
	r := readWith(t, s, tt)
	r.starts(options[0])
	if got := r.all(false); !slices.Equal(got, options[1:]) {
		t.Errorf("past the first option, it read %q", got)
	}
	for i := len(options) - 2; i >= 0; i-- {
		if name := r.swipe(true); name != options[i] {
			t.Fatalf("back from %q, it read %q", options[i+1], name)
		}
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

// TestReaderLeavesRail swipes through Up next on a tablet, whose sheet covers the
// list of playlists beside the pages: that stays where it is.
func TestReaderLeavesRail(t *testing.T) {
	asDevice(t, "android", 800, 1000)
	var tracks []media.Track
	for i := range 40 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:q%02d", i), fmt.Sprintf("Song %02d", i), "Someone", "Album", media.SourceYouTube))
	}
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: tracks})
	for i := range 30 {
		if _, err := s.svc.Collection.CreatePlaylist(fmt.Sprintf("Mix %d", i), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	tt := testerOf(t, s, 800, 1000)
	show(s, tt, "/settings")
	s.toggleRail()
	s.layout.Set(s.layout.Peek() + 1)
	drain(s)
	settle(tt)
	beside := func() (y, most float32) {
		for _, room := range s.read.rooms {
			if room.aside {
				return room.scroll.Y(), room.scroll.MaxY()
			}
		}
		t.Fatal("no list of playlists beside the pages")
		return 0, 0
	}
	if _, most := beside(); most == 0 {
		t.Fatal("the list of playlists has nothing to scroll")
	}
	s.openNowSheet()
	drain(s)
	settle(tt)
	s.phone.pageSig().Set(sheetQueue)
	drain(s)
	settle(tt)
	r := readWith(t, s, tt)
	for _, a := range r.shown() {
		if strings.HasPrefix(a.Name, "Song 03") {
			r.goTo(a)
			break
		}
	}
	last := ""
	for _, name := range r.all(false) {
		if strings.HasPrefix(name, "Song ") {
			last, _, _ = strings.Cut(name, ",")
		}
	}
	if y, _ := beside(); last != "Song 39" || y != 0 {
		t.Errorf("it read as far as %q, and the list beside the pages went to %v", last, y)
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
	// turn returns the song that the reader lands on, new to the screen.
	turn := func(back bool) string {
		t.Helper()
		was := r.shown()
		a, ok := r.turn(back)
		if slices.ContainsFunc(was, func(old ui.AccessInfo) bool { return ok && old.ID == a.ID && old.Bounds.H == a.Bounds.H }) {
			t.Errorf("back %v, it landed on %q, which showed already", back, a.Name)
		}
		song, _, _ := strings.Cut(a.Name, ",")
		return song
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
	// A swipe right after a turn, to the last song in view, goes on.
	s.readerTurns(false)
	drain(s)
	tt.Advance(time.Second)
	songs := slices.DeleteFunc(r.shown(), func(a ui.AccessInfo) bool { return !isLantern(a.Name) || a.Bounds.H < a.UnclippedBounds.H })
	was := s.pageY()
	if r.goTo(songs[len(songs)-1]); s.pageY() <= was {
		t.Errorf("at the last song in view, the page stayed at %v", was)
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
	// With less than a row left, it lands on what is there, not on the bars.
	box := s.hereNow().scrolls.Bounds()
	for _, back := range []bool{false, true} {
		s.pageScrolled().ScrollTo(0, 8)
		if !back {
			s.pageScrolled().ScrollTo(0, s.pageScrolled().MaxY()-8)
		}
		drain(s)
		tt.Advance(time.Second)
		if r.turn(back); len(r.lands) != 1 || r.lands[0].Y <= box.Y || r.lands[0].Y >= box.Y+box.H {
			t.Errorf("back %v, 8 from the page's end, the reader went to %v, not in %v", back, r.lands, box)
		}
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
