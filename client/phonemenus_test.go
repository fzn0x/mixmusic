package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// menuShown is where the menu drawn in the window is, and its items.
func menuShown(tt *ui.Tester) (panel ui.Rect, rows []ui.AccessInfo) {
	for _, a := range tt.AccessAll() {
		switch a.Role {
		case ui.RoleMenu:
			panel = a.Bounds
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
			rows = append(rows, a)
		}
	}
	return panel, rows
}

// openTrackMenu opens the menu of a track of an album, on a phone or a
// tablet w by h, by its more button.
func openTrackMenu(t *testing.T, w, h int) (*shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := touchAlbum(t, true, w, h)
	tt.SetInsets(47, 0, 34, 0)
	settle(tt)
	tapOn(t, s, tt, locales.TracksMoreFor("Lantern 1"))
	settle(tt)
	return s, tt
}

// TestPhoneTrackMenuFits shows a track's menu on a phone and on a tablet
// as a sheet at the window's foot, whole, in rows for a thumb, with what's
// asked for less under More (#1235).
func TestPhoneTrackMenuFits(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, size := range [][2]int{{390, 844}, {800, 1280}} {
		_, tt := openTrackMenu(t, size[0], size[1])
		w, h := float32(size[0]), float32(size[1])
		panel, rows := menuShown(tt)
		if abs32(panel.Y+panel.H-(h-34)) > 0.1 || panel.Y < 47 || panel.W != min(w, 480) || panel.X != (w-panel.W)/2 {
			t.Errorf("%v: the menu is at %+v, not over the home bar", size, panel)
		}
		if len(rows) > 14 {
			t.Errorf("%v: %d items: %q", size, len(rows), drawnMenu(tt))
		}
		for _, a := range rows {
			if a.Bounds.H < 44 || a.Bounds.Y < panel.Y || a.Bounds.Y+a.Bounds.H > h-34 {
				t.Errorf("%v: %q is at %+v, of the menu at %+v", size, a.Name, a.Bounds, panel)
			}
		}
		if menu := drawnMenu(tt); menu[0] != "Lantern 1, The Kites" || !slices.Contains(menu, locales.CollectionMore()) || slices.Contains(menu, locales.QueuesPlayInNew()) {
			t.Errorf("%v: the menu holds %q", size, menu)
		}
	}
}

// rowShades counts how many of the menu's rows show each ground, a DIP in
// from their start, where no words are.
func rowShades(tt *ui.Tester) map[color.RGBA]int {
	img := tt.Image()
	panel, rows := menuShown(tt)
	out := map[color.RGBA]int{}
	for _, a := range rows {
		if y := a.Bounds.Y + a.Bounds.H/2; y < panel.Y || y > panel.Y+panel.H {
			continue // scrolled away
		}
		out[img.RGBAAt(int(a.Bounds.X+6), int(a.Bounds.Y+a.Bounds.H/2))]++
	}
	return out
}

// TestPhoneMenuScrolls keeps no row lit as a finger scrolls a track's menu,
// taller than its sheet, and the track at the top of it (#1586). The row a
// finger rests on shows the press, and the one the keys are on the accent.
func TestPhoneMenuScrolls(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt := openTrackMenu(t, 390, 740)
	panel, rows := menuShown(tt)
	if last := rows[len(rows)-1].Bounds; last.Y+last.H <= panel.Y+panel.H {
		t.Fatalf("the menu fits, at %+v", panel)
	}
	head := func() ui.Rect {
		r, ok := tt.Find("Lantern 1, The Kites")
		if !ok {
			t.Fatalf("the menu has lost its head: %q", drawnMenu(tt))
		}
		return r
	}
	titles := func() (n int) {
		for _, text := range tt.Texts() {
			if text == "Lantern 1" {
				n++
			}
		}
		return n
	}
	was, shown := head(), titles()
	if plain := rowShades(tt); len(plain) != 1 {
		t.Fatalf("the menu opens with rows in %v", plain)
	}
	x, y := panel.X+panel.W/2, panel.Y+panel.H-60
	tt.FingerDown(pt(x, y))
	tt.Advance(200 * time.Millisecond)
	if got := rowShades(tt); len(got) != 2 {
		t.Errorf("the row under the finger shows no press: %v", got)
	}
	for step := range 10 {
		tt.FingerMove(pt(x, y-float32(step+1)*15))
		tt.Advance(16 * time.Millisecond)
	}
	if got := rowShades(tt); len(got) != 1 {
		t.Errorf("rows are lit under a finger that scrolls: %v", got)
	}
	tt.FingerUp(pt(x, y-150))
	settle(tt)
	if got := rowShades(tt); len(got) != 1 {
		t.Errorf("rows stay lit once the menu scrolled: %v", got)
	}
	tt.SetWindowActive(false)
	settle(tt)
	if got := rowShades(tt); len(got) != 1 {
		t.Errorf("rows are lit in a window behind another: %v", got)
	}
	tt.SetWindowActive(true)
	settle(tt)
	if now := head(); now.Y >= was.Y {
		t.Fatalf("the menu didn't scroll: its head is at %v, from %v", now.Y, was.Y)
	}
	if titles() != shown+1 {
		t.Errorf("the track scrolled away from the menu's top: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if got := rowShades(tt)[color.RGBA(nrgba(s.lk.accentRaw))]; got != 1 {
		t.Errorf("the keys light %d rows: %v", got, rowShades(tt))
	}
}

// inkOf is the color of a text furthest from ground.
func inkOf(t *testing.T, tt *ui.Tester, text string, ground color.NRGBA) (ink color.NRGBA, best float64) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no %q", text)
	}
	img := tt.Image()
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			if c := color.NRGBA(img.RGBAAt(x, y)); contrast(c, ground) > best {
				ink, best = c, contrast(c, ground)
			}
		}
	}
	return ink, best
}

// TestPhoneMenuWordsKeepTheirInk scrolls a menu by rows with a second line,
// words at their end and a warning's color, which keep them (#1586), and
// are readable where the keys are.
func TestPhoneMenuWordsKeepTheirInk(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt, _ := touchAlbum(t, true, 390, 740)
	for _, c := range []struct{ name, label, detail, trail, word string }{
		{"a second line", "Kitchen", "HHHHHHHH", "", "HHHHHHHH"},
		{"words at its end", "Evening", "", "HH of HH", "HH of HH"},
		{"a warning", "HHHHHHHH", "", "", "HHHHHHHH"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s.openMenu(0, func(m *ui.Menu) {
				s.menuWords(m.Item(c.label), c.label, c.detail, c.trail, c.name == "a warning")
				for i := range 30 {
					m.Item(fmt.Sprintf("Porch %d", i))
				}
			})
			drain(s)
			settle(tt)
			ground := nrgba(s.dialogGround())
			was, _ := inkOf(t, tt, c.word, ground)
			r, _ := tt.Find(c.word)
			at := pt(r.X+r.W/2, r.Y+r.H/2)
			tt.FingerDown(at)
			for step := range 5 {
				tt.FingerMove(pt(at.X, at.Y-float32(step+1)*6))
				tt.Advance(16 * time.Millisecond)
			}
			// Back where it was, not to scroll the row away.
			tt.FingerMove(at)
			tt.Advance(200 * time.Millisecond)
			tt.FingerUp(at)
			settle(tt)
			if now, _ := inkOf(t, tt, c.word, ground); now != was {
				t.Errorf("it shows in %v once a finger scrolled by it, not %v", now, was)
			}
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyUp)
			settle(tt)
			if got := rowShades(tt)[color.RGBA(nrgba(s.lk.accentRaw))]; got != 1 {
				t.Fatalf("%d rows show the keys: %v", got, rowShades(tt))
			}
			if _, best := inkOf(t, tt, c.word, nrgba(s.lk.accentRaw)); best < 4.5 {
				t.Errorf("it has a contrast of %.1f where the keys are", best)
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
		})
	}
}

// TestTelevisionMenuKeepsRowsClear pins no head over a menu a remote's keys
// go through, which would hide the row they are on (#1586).
func TestTelevisionMenuKeepsRowsClear(t *testing.T) {
	asTV(t)
	s, tt := openTrackMenu(t, 390, 740)
	_, rows := menuShown(tt)
	for i := range rows[1:] { // from the last item up to the first
		tt.Key(0, ui.KeyUp)
		settle(tt)
		if got := rowShades(tt)[color.RGBA(nrgba(s.lk.accentRaw))]; got != 1 {
			t.Errorf("%d items up, %d rows show the keys: %v", i+1, got, rowShades(tt))
		}
	}
}

// scrollMenu drags the menu that shows up by a distance.
func scrollMenu(tt *ui.Tester, by float32) {
	panel, _ := menuShown(tt)
	x, y := panel.X+panel.W/2, panel.Y+panel.H-60
	tt.FingerDown(pt(x, y))
	for step := range 10 {
		tt.FingerMove(pt(x, y-float32(step+1)*by/10))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(x, y-by))
	settle(tt)
}

// TestPhoneMenuHeadTakesTaps keeps a tap on a menu's pinned head from the
// row that scrolled under it (#1586).
func TestPhoneMenuHeadTakesTaps(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt := openTrackMenu(t, 390, 740)
	scrollMenu(tt, 130)
	menu := drawnMenu(tt)
	panel, _ := menuShown(tt)
	at := pt(panel.X+panel.W/2, panel.Y+24)
	tt.FingerDown(at)
	tt.Advance(50 * time.Millisecond)
	tt.FingerUp(at)
	drain(s)
	settle(tt)
	if got := drawnMenu(tt); !slices.Equal(got, menu) {
		t.Errorf("a tap on the head chose a row: %q shows, not %q", got, menu)
	}
}

// TestPhoneMenuKeysShow shows the row the keys are on, clear of the pinned
// head, from the first key pressed in a menu on, and once the window was made again as the menu showed, as it is
// for a song's colors (#1586).
func TestPhoneMenuKeysShow(t *testing.T) {
	lit := func(s *shell, tt *ui.Tester) int { return rowShades(tt)[color.RGBA(nrgba(s.lk.accentRaw))] }
	t.Run("a keyboard's first key", func(t *testing.T) {
		defer func(was bool) { onPhone = was }(onPhone)
		s, tt := openTrackMenu(t, 390, 740)
		_, rows := menuShown(tt)
		for i := range rows[1:] {
			tt.Key(0, ui.KeyUp)
			settle(tt)
			if got := lit(s, tt); got != 1 {
				t.Errorf("%d items up, %d rows show the keys: %v", i+1, got, rowShades(tt))
			}
		}
		// The next menu, a finger's again, lights none.
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		tapOn(t, s, tt, locales.TracksMoreFor("Lantern 2"))
		settle(tt)
		scrollMenu(tt, 130)
		if got := rowShades(tt); len(got) != 1 {
			t.Errorf("a finger's menu after the keys' lights rows: %v", got)
		}
	})
	for _, how := range []string{"inks", "layout"} {
		t.Run("a phone's made again for its "+how, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			s, tt := openTrackMenu(t, 390, 740)
			again := s.inks
			if how == "layout" {
				again = s.layout
			}
			again.Set(again.Peek() + 1)
			settle(tt)
			tt.Key(0, ui.KeyUp)
			settle(tt)
			if got := lit(s, tt); got != 1 {
				t.Errorf("%d rows show the first key: %v", got, rowShades(tt))
			}
		})
		t.Run("a TV's made again for its "+how, func(t *testing.T) {
			asTV(t)
			s, tt := openTrackMenu(t, 1280, 740)
			again := s.inks
			if how == "layout" {
				again = s.layout
			}
			again.Set(again.Peek() + 1)
			settle(tt)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyDown)
			settle(tt)
			if got := lit(s, tt); got != 1 {
				t.Errorf("%d rows show the remote: %v", got, rowShades(tt))
			}
		})
	}
}

// TestPhoneSubmenuInPlace shows a submenu in its menu's place, with the
// whole names of the user's mixes, and goes back from it, on a phone,
// where MyGo's, beside its menu, cut them.
func TestPhoneSubmenuInPlace(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt := openTrackMenu(t, 390, 844)
	for i := range 25 {
		if _, err := s.svc.Collection.CreatePlaylist(fmt.Sprintf("A mix with a rather long name %d", i), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	first := drawnMenu(tt)
	step := func(name string) []string {
		t.Helper()
		chooseDrawn(t, s, tt, name)
		settle(tt)
		panel, _ := menuShown(tt)
		if panel.X != 0 || panel.W != 390 || panel.Y < 47 || abs32(panel.Y+panel.H-810) > 0.1 {
			t.Errorf("the menu %q opened is at %+v", name, panel)
		}
		return drawnMenu(tt)
	}
	add, more := locales.ExploreAddToMix(), locales.CollectionMore()
	if menu := step(add); menu[0] != add || !slices.Contains(menu, "A mix with a rather long name 24") {
		t.Errorf("%q holds %q", add, menu)
	}
	if r, ok := tt.Find("A mix with a rather long name 24"); !ok || r.X < 8 || r.X+r.W > 382 {
		t.Errorf("a mix's name is at %+v, %v", r, ok)
	}
	if menu := step(add); !slices.Equal(menu, first) {
		t.Errorf("back at %q, not %q", menu, first)
	}
	if menu := step(more); menu[0] != more || !slices.Contains(menu, locales.QueuesPlayInNew()) {
		t.Errorf("%q holds %q", more, menu)
	}
	copies := locales.CopySongMenu()
	if menu := step(copies); menu[0] != copies || len(menu) != 4 {
		t.Errorf("%q holds %q", copies, menu)
	}
	if menu := step(copies); menu[0] != more {
		t.Errorf("back at %q, not at %q", menu, more)
	}
	// Escape, as Android's back, closes it, and the next starts anew.
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if menu := drawnMenu(tt); menu != nil {
		t.Fatalf("Escape leaves %q", menu)
	}
	tapOn(t, s, tt, locales.TracksMoreFor("Lantern 2"))
	settle(tt)
	if menu := drawnMenu(tt); len(menu) == 0 || menu[0] != "Lantern 2, The Kites" {
		t.Errorf("the next track's menu holds %q", menu)
	}
}

// TestPhoneMenuSolid keeps the page from showing through a menu, in the
// themes of glass too, whose panels are translucent.
func TestPhoneMenuSolid(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, theme := range []string{"mix", "daylight", "aurora", "glasshouse"} {
		s, tt, _ := touchAlbum(t, true, 390, 844)
		wear(s, theme, nil)
		settle(tt)
		tapOn(t, s, tt, locales.TracksMoreFor("Lantern 1"))
		settle(tt)
		// At the panel's left edge, clear of its items, over the page's
		// tracks, its player bar and its tabs.
		img, want := tt.Image(), nrgba(s.dialogGround())
		for y := 400; y < 840; y += 10 {
			if got := color.NRGBAModel.Convert(img.At(4, y)).(color.NRGBA); !near(got, want) {
				t.Errorf("%s: the menu's ground at %d is %v, not %v", theme, y, got, want)
				break
			}
		}
	}
}

// TestPhoneToastClearOfMenu keeps a toast off the rows of a menu, which
// shows at a phone's foot as toasts do.
func TestPhoneToastClearOfMenu(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt := openTrackMenu(t, 390, 844)
	const said = "Something to say"
	s.tell(notice(said))
	drain(s)
	settle(tt)
	panel, _ := menuShown(tt)
	r, ok := tt.Find(said)
	if !ok || r.Y < 47 || r.Y+r.H > panel.Y {
		t.Errorf("with the menu at %+v, the toast is at %+v, %v", panel, r, ok)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if r, ok := tt.Find(said); !ok || r.Y < 600 || r.Y+r.H > 844 {
		t.Errorf("once the menu closed, the toast is at %+v, %v", r, ok)
	}
}

// TestPhoneMenuTapOutside closes a menu by a tap on the dimmed page, which
// does nothing else: MyGo's menus let it through, to play another song.
func TestPhoneMenuTapOutside(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, size := range [][2]int{{390, 844}, {800, 1280}} {
		s, tt := openTrackMenu(t, size[0], size[1])
		chooseDrawn(t, s, tt, locales.CollectionMore())
		settle(tt)
		panel, _ := menuShown(tt)
		row, ok := tt.Find("Lantern 0")
		if !ok || row.Y+row.H > panel.Y {
			t.Fatalf("%v: a track at %+v, %v, the menu at %+v", size, row, ok, panel)
		}
		path := s.router.Path()
		tap(s, tt, row.X+5, row.Y+row.H/2)
		settle(tt)
		if menu := drawnMenu(tt); menu != nil {
			t.Errorf("%v: a tap outside leaves the menu %q", size, menu)
		}
		if cur, ok := s.st.Current(); ok || s.router.Path() != path {
			t.Errorf("%v: a tap outside the menu plays %q, at %q", size, cur.Track.Title, s.router.Path())
		}
		// Once it closed, the page takes taps again.
		tap(s, tt, row.X+5, row.Y+row.H/2)
		s.settle(t, func(st player.State) bool { c, ok := st.Current(); return ok && c.Track.Title == "Lantern 0" })
	}
}

// TestPhoneMenuOverKeyboard opens a menu over the keyboard, which goes as
// the menu takes the focus: the menu comes down to the window's foot, with
// no room left where the keyboard was.
func TestPhoneMenuOverKeyboard(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt, _ := touchAlbum(t, true, 390, 844)
	at := func(foot float32) {
		t.Helper()
		tt.SetInsets(47, 0, foot, 0)
		settle(tt)
		panel, rows := menuShown(tt)
		if len(rows) == 0 || panel.Y < 47 || abs32(panel.Y+panel.H-(844-foot)) > 0.1 {
			t.Fatalf("over %v at the foot, the menu is at %+v, with %d items", foot, panel, len(rows))
		}
		if last := rows[len(rows)-1].Bounds; panel.Y+panel.H-last.Y-last.H > 20 {
			t.Errorf("over %v at the foot, the last item is at %+v, of the menu at %+v", foot, last, panel)
		}
	}
	tt.SetInsets(47, 0, 336, 0)
	settle(tt)
	// The first track's: the player bar lies over the next, over a keyboard.
	tapOn(t, s, tt, locales.TracksMoreFor("Lantern 0"))
	settle(tt)
	at(34)
	chooseDrawn(t, s, tt, locales.CollectionMore())
	settle(tt)
	at(336)
	at(34)
}

// TestPhoneQueueMenuKeepsItsEntry takes out the entry whose menu shows, by
// where it is by then, and nothing once it left the queue.
func TestPhoneQueueMenuKeepsItsEntry(t *testing.T) {
	for _, leaves := range []int{1, 2} {
		s, tt := longQueueSheet(t)
		titles := func() (out []string) {
			for _, it := range s.st.Queue {
				out = append(out, it.Track.Title)
			}
			return out
		}
		tapOn(t, s, tt, locales.TracksMoreFor("Song 02"))
		settle(tt)
		s.p.TakeEntry(s.st.Queue[leaves].UID, func(player.Taken, bool) {})
		s.settle(t, func(st player.State) bool { return len(st.Queue) == 29 })
		drain(s)
		settle(tt)
		if !slices.Contains(drawnMenu(tt), locales.PanelRemoveFromQueue()) {
			t.Fatalf("the menu holds %q", drawnMenu(tt))
		}
		chooseDrawn(t, s, tt, locales.PanelRemoveFromQueue())
		settle(tt)
		drain(s)
		want := []string{"Song 00", "Song 03", "Song 04"}
		if leaves == 2 {
			want = []string{"Song 00", "Song 01", "Song 03"}
		}
		s.settle(t, func(st player.State) bool { return len(st.Queue) == 30-3+leaves })
		if got := titles()[:3]; !slices.Equal(got, want) {
			t.Errorf("entry %d left, then Remove on Song 02: %q, not %q", leaves, got, want)
		}
	}
}

// TestPhoneQueueMenuKnowsAutoplay offers to hide a song from suggestions as
// autoplay added it, by what it was as the menu opened: More opens later,
// where another entry may be in its place.
func TestPhoneQueueMenuKnowsAutoplay(t *testing.T) {
	s, tt := longQueueSheet(t)
	tapOn(t, s, tt, locales.TracksMoreFor("Song 02"))
	settle(tt)
	s.st.Queue = slices.Delete(slices.Clone(s.st.Queue), 1, 2)
	s.st.Queue[2].Radio = true
	chooseDrawn(t, s, tt, locales.CollectionMore())
	settle(tt)
	if menu := drawnMenu(tt); !slices.Contains(menu, locales.PlayerDislike()) || slices.Contains(menu, locales.PanelHideSuggestion()) {
		t.Errorf("More of a song the user added holds %q", menu)
	}
}

// TestPhoneMenuGivesTheFocusBack gives the focus back to the button of a
// menu once the dialog that the menu opened closed, for a TV's remote and a
// tablet's keyboard.
func TestPhoneMenuGivesTheFocusBack(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt, _ := touchAlbum(t, true, 1280, 800)
	more := locales.TracksMoreFor("Lantern 1")
	if err := tt.Focus(more); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	chooseDrawn(t, s, tt, locales.ExploreAddToMix())
	settle(tt)
	chooseDrawn(t, s, tt, locales.ExploreNewMixItem())
	settle(tt)
	if !tt.HasText(s.lk.words(locales.RailNewMix())) || tt.Focused(more) {
		t.Fatalf("New mix didn't open its dialog: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !tt.Focused(more) {
		t.Error("the button of the menu doesn't have the focus once the dialog closed")
	}
}

// TestPhoneMenuAlone has screen readers hear the menu alone while it shows,
// over a page, a dialog and the now playing sheet, and what is under it
// again once it closed. A window made again, as a tablet turns, keeps it
// over the dialog.
func TestPhoneMenuAlone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt, _ := touchAlbum(t, true, 800, 1280)
	told := func(name string) bool {
		return slices.ContainsFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Name == name })
	}
	chosen, w, h := 0, float32(800), float32(1280)
	alone := func(where, under string) {
		t.Helper()
		if !told(under) {
			t.Fatalf("%s: %q isn't told before the menu", where, under)
		}
		s.openMenu(0, func(m *ui.Menu) { m.Item("Pick").OnClick(func() { chosen++ }) })
		settle(tt)
		for range 2 {
			if told(under) || !told("Pick") {
				t.Errorf("%s: with the menu open, what is under it is told: %v, the menu: %v", where, told(under), told("Pick"))
			}
			if w >= phoneWidth {
				w, h = h, w
				tt.Resize(w, h)
			}
			settle(tt)
		}
		was := chosen
		chooseDrawn(t, s, tt, "Pick")
		settle(tt)
		if chosen != was+1 || !told(under) || told("Pick") {
			t.Errorf("%s: chosen %d times, then %q is told: %v, the menu: %v", where, chosen-was, under, told(under), told("Pick"))
		}
	}
	alone("over a page", locales.TracksMoreFor("Lantern 1"))
	s.ask("Forget it?", "Really", "Forget", func() {})
	settle(tt)
	alone("over a dialog", "Forget")
	w = 390
	s, tt = longQueueSheet(t)
	alone("over the sheet", locales.TracksMoreFor("Song 02"))
}

// TestIPadMiniPlayerMenus keeps MyGo's own menus in an iPad's mini player,
// a small window of its own: a submenu's items, and the queue's button.
func TestIPadMiniPlayerMenus(t *testing.T) {
	forgetMiniSizes(t)
	asDevice(t, "ios", 820, 1180)
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: testTracks})
	s.set.MiniPanel = settings.MiniQueue
	tt, _ := miniAt(t, s, 100, 100, 420, 432)
	settle(tt)
	if s.sheetMenus() {
		t.Fatal("the mini player's menus show as sheets")
	}
	tt.RightClickAt(pt(200, 60))
	if err := tt.ChooseMenuItem(locales.SleepTimerTitle(), locales.SleepMinutes(30)); err != nil {
		t.Fatal(err)
	}
	s.settle(t, func(st player.State) bool { _, on := st.SleepLeft(time.Now()); return on })
	tapOn(t, s, tt, locales.QueuesButtonLabel())
	settle(tt)
	if len(drawnMenu(tt)) == 0 && len(tt.Menu()) == 0 {
		t.Error("the queues' button shows no menu")
	}
}

// TestTabletAccountMenu shows the menu of the YouTube accounts, at the top
// of a tablet's window, as its other menus.
func TestTabletAccountMenu(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: twoSessions()}
	s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true, value: twoSessionsChannels()}
	tt := testerOf(t, s, 1024, 1366)
	show(s, tt, "/")
	tapOn(t, s, tt, locales.CmdSwitchYouTubeAccount())
	settle(tt)
	if panel, _ := menuShown(tt); panel.W != 480 || abs32(panel.Y+panel.H-1366) > 0.1 || !tt.HasText("Ada Records") {
		t.Errorf("the accounts' menu is at %+v: %q", panel, drawnMenu(tt))
	}
}

// TestPhoneMenuNames tells screen readers what a menu is of, and that a
// submenu's first row goes back, and doesn't read its mark out.
func TestPhoneMenuNames(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt := openTrackMenu(t, 390, 844)
	add := locales.ExploreAddToMix()
	find := func(name string) ui.AccessInfo {
		t.Helper()
		_, rows := menuShown(tt)
		for _, a := range rows {
			if a.Name == name {
				return a
			}
		}
		t.Fatalf("no item %q: %q", name, drawnMenu(tt))
		return ui.AccessInfo{}
	}
	if a := find(add); a.Description != "" {
		t.Errorf("%q is told as %q", add, a.Description)
	}
	chooseDrawn(t, s, tt, add)
	settle(tt)
	if a := find(add); a.Description != locales.TopbarBack() {
		t.Errorf("the way back is told as %q", a.Description)
	}
}

// TestMenusShowOnPhones keeps every menu a phone may show on menuOn,
// contextMenu and submenu: MyGo's own would show the system's there, of
// one level, or a submenu beside its menu. The mini player's window keeps
// them (sheetMenus).
func TestMenusShowOnPhones(t *testing.T) {
	raw := regexp.MustCompile(`\.(Menu|ContextMenu|Submenu|MenuButton|PopoverMenu|PopoverMenuButton)\(`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || slices.Contains([]string{"phonemenus.go", "mini.go", "minipanel.go"}, name) {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if raw.MatchString(line) && !strings.Contains(line, "(s.miniMenu)") && !strings.Contains(line, "PopoverMenuButton(s.youtubeAccountMenu,") {
				t.Errorf("%s:%d makes a menu phones can't show: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
}
