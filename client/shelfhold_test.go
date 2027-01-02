package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// shelfFinger is a finger on a phone's shelf, which the window hears as a
// finger and as the pointer the system makes of it.
type shelfFinger struct {
	tt   *ui.Tester
	x, y float32
}

func putFinger(tt *ui.Tester, x, y float32) *shelfFinger {
	tt.Touch(1, ui.TouchBegan, pt(x, y))
	tt.FingerDown(pt(x, y))
	return &shelfFinger{tt, x, y}
}

func (f *shelfFinger) move(dx float32) {
	f.x += dx
	f.tt.Touch(1, ui.TouchMoved, pt(f.x, f.y))
	f.tt.FingerMove(pt(f.x, f.y))
	f.tt.Advance(16 * time.Millisecond)
}

func (f *shelfFinger) lift() {
	f.tt.Touch(1, ui.TouchEnded, pt(f.x, f.y))
	f.tt.FingerUp(pt(f.x, f.y))
}

// shelfPages are pages with a shelf of covers, each with a cover of it that a
// phone shows.
func shelfPages() []shelfPage {
	albums := func(n int) []media.Album {
		var out []media.Album
		for _, it := range shelves(1, n)[0].Items {
			out = append(out, *it.Album)
		}
		return out
	}
	return []shelfPage{
		{name: "Home", path: "/", shelf: "Shelf 0", fill: func(s *shell) {
			s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(3, 12)}
		}},
		{name: "an artist", path: artistPath("yt:UCwaits"), shelf: locales.LibraryAlbums(), fill: func(s *shell) {
			s.loads["artist:yt:UCwaits"] = &loaded[media.Artist]{done: true, value: media.Artist{ID: "yt:UCwaits", Source: media.SourceYouTube,
				Name: "Harbour Lights", TopTracks: testTracks[:2], Albums: albums(12)}}
		}},
		{name: "the Library", path: "/library/youtube", shelf: locales.LibraryAlbums(), fill: func(s *shell) {
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
			s.loads["youtube:playlists"] = &loaded[[]media.Playlist]{done: true}
			s.loads["youtube:albums"] = &loaded[[]media.Album]{done: true, value: albums(12)}
			s.loads["youtube:artists"] = &loaded[[]media.Artist]{done: true}
			s.loads["youtube:liked"] = &loaded[media.Playlist]{done: true}
		}},
	}
}

type shelfPage struct {
	name, path, shelf string
	// fill gives the window what the page shows, and shell makes the window,
	// nil for a plain one.
	fill  func(s *shell)
	shell func(t *testing.T) *shell
}

// shown shows p in a window w wide, with every answer it waits for in, and
// returns its first shelf that scrolls.
func (p shelfPage) shown(t *testing.T, w int) (*shell, *ui.Tester, *ui.ScrollState) {
	t.Helper()
	made := p.shell
	if made == nil {
		made = func(t *testing.T) *shell { return newTestShell(t) }
	}
	s := made(t)
	tt := testerOf(t, s, w, 1400)
	if p.fill != nil {
		p.fill(s)
	}
	show(s, tt, p.path)
	answered(t, s, tt)
	var keys []string
	for key, st := range s.shelfScroll {
		if strings.HasPrefix(key, p.path+" ") && ui.Untrack(st.MaxX) > 0 && !strings.Contains(key, "chip") {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		t.Fatalf("%s has no shelf that scrolls: %q", p.name, places(tt))
	}
	slices.Sort(keys)
	return s, tt, s.shelfScroll[keys[0]]
}

// scrollOn clicks the arrow that scrolls p's first shelf on.
func (p shelfPage) scrollOn(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	if tt.Click(locales.TilesScrollOn(s.lk.words(p.shelf))) != nil {
		if err := tt.Click(locales.TilesScrollOn(p.shelf)); err != nil {
			t.Fatal(err)
		}
	}
}

// cover is where the first cover of the first shelf shows.
func (p shelfPage) cover(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name, "Album 1") && a.Bounds.H > 60 && a.Bounds.Y > 100 {
			return a.Bounds
		}
	}
	t.Fatalf("%s shows no cover: %q", p.name, places(tt))
	return ui.Rect{}
}

// swipeShelf swipes a finger 300 to the left over the shelf st at y, and returns
// where that ends. at are the moves of the finger after which change runs and a
// frame more shows: from the 11th on, frames after its lift.
func swipeShelf(tt *ui.Tester, st *ui.ScrollState, y float32, at []int, change func()) float32 {
	f := putFinger(tt, 350, y)
	for i := 1; i <= 20; i++ {
		switch {
		case i <= 10:
			f.move(-30)
		case i == 11:
			f.lift()
		default:
			tt.Advance(16 * time.Millisecond)
		}
		if slices.Contains(at, i) {
			change()
			tt.Frame()
		}
	}
	settle(tt)
	settle(tt)
	return ui.Untrack(st.X)
}

// TestShelfSwipeKept: an answer that comes while a finger swipes a shelf, or
// while the shelf goes on after it, leaves it to end where it would (#1935).
func TestShelfSwipeKept(t *testing.T) {
	asDevice(t, "android", 390, 1400)
	for _, p := range shelfPages() {
		swipe := func(t *testing.T, touched bool, at []int) float32 {
			s, tt, st := p.shown(t, 390)
			return swipeShelf(tt, st, p.cover(t, tt).Y+40, at, func() {
				if touched {
					s.touch()
				}
			})
		}
		for _, at := range [][]int{{1}, {3}, {10}, {11}, {15}, {2, 6, 9, 12, 18}} {
			calm, got := swipe(t, false, at), swipe(t, true, at)
			if calm < 350 || got != calm {
				t.Errorf("%s: touched after %v, the swiped shelf ends at %v, and at %v left alone", p.name, at, got, calm)
			}
		}
	}
}

// downloadsShelf is the page of the downloads, with a shelf of 20 albums.
func downloadsShelf(t *testing.T) shelfPage {
	t.Helper()
	dir := seedDownloads(t, keptTracks...)
	index := filepath.Join(dir, "index.json")
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	var idx map[string]any
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatal(err)
	}
	cols := map[string]downloads.Collection{}
	for i := range 20 {
		id := "album:al-" + count(i)
		cols[id] = downloads.Collection{ID: id, Kind: "album", Title: "Album " + count(i), Source: media.SourceYouTube,
			Tracks: []string{keptTracks[0].ID}, Added: time.Now().Add(-time.Duration(i) * time.Minute)}
	}
	idx["collections"] = cols
	if data, err = json.Marshal(idx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return shelfPage{name: "the downloads", path: "/library/downloads", shelf: locales.DownloadsShelfAlbums(), shell: func(t *testing.T) *shell {
		return newTestShellOf(t, func(o *app.Options) { o.DownloadsDir = dir })
	}}
}

// TestDownloadsShelfSwipeKept: so does a change of the downloads, which make
// their page again by themselves.
func TestDownloadsShelfSwipeKept(t *testing.T) {
	asDevice(t, "android", 390, 1400)
	p := downloadsShelf(t)
	swipe := func(change bool) float32 {
		s, tt, st := p.shown(t, 390)
		paused := false
		got := swipeShelf(tt, st, p.cover(t, tt).Y+40, []int{3, 12}, func() {
			if change {
				paused = !paused
				s.svc.Downloads.SetPaused(paused)
				s.keptChanged()
			}
		})
		if st := s.kept.Status(); st.Paused {
			t.Error("the downloads stay paused")
		}
		return got
	}
	if calm, got := swipe(false), swipe(true); calm < 350 || got != calm {
		t.Errorf("the downloads changed, the swiped shelf ends at %v, and at %v left alone", got, calm)
	}
}

// TestShelfArrowKept: an answer that comes as an arrow scrolls its shelf leaves
// it to go the whole way (#1935).
func TestShelfArrowKept(t *testing.T) {
	for _, p := range shelfPages() {
		arrow := func(t *testing.T, remade int) float32 {
			s, tt, st := p.shown(t, 1000)
			p.scrollOn(t, s, tt)
			for i := range 60 {
				if i == remade {
					s.touch()
				}
				tt.Frame()
			}
			settle(tt)
			return ui.Untrack(st.X)
		}
		calm := arrow(t, -1)
		if calm < 300 {
			t.Errorf("%s: the arrow takes its shelf to %v alone", p.name, calm)
		}
		for _, remade := range []int{0, 2, 5, 10} {
			if got := arrow(t, remade); got != calm {
				t.Errorf("%s made again %d frames after the click, the shelf ends at %v, and at %v left alone", p.name, remade, got, calm)
			}
		}
	}
}

// homeWaits is Home on a phone, with a finger that swiped its first shelf and
// is on it still, and the answer that came since: a shelf more.
func homeWaits(t *testing.T) (*shell, *ui.Tester, *shelfFinger) {
	t.Helper()
	asDevice(t, "android", 390, 1400)
	p := shelfPages()[0]
	s, tt, _ := p.shown(t, 390)
	f := putFinger(tt, 350, p.cover(t, tt).Y+40)
	for range 5 {
		f.move(-30)
	}
	l := s.loads["home:youtube"].(*loaded[[]media.Shelf])
	l.value = append([]media.Shelf{{Title: "Came since", Source: media.SourceYouTube, Items: shelves(1, 3)[0].Items}}, l.value...)
	l.changed()
	tt.Frame()
	if cameSince(tt) {
		t.Fatal("the answer shows under the finger")
	}
	return s, tt, f
}

func cameSince(tt *ui.Tester) bool {
	return slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.EqualFold(text, "Came since") })
}

// TestShelfAnswerShows: what came while a shelf scrolled shows once it rests, a
// few seconds after it came at the most, and at once as the user does something
// else (#1935).
func TestShelfAnswerShows(t *testing.T) {
	// after is how long the answer takes to show from now on.
	after := func(t *testing.T, tt *ui.Tester) time.Duration {
		t.Helper()
		for d := time.Duration(0); d <= 10*time.Second; d += 50 * time.Millisecond {
			if cameSince(tt) {
				return d
			}
			tt.Advance(50 * time.Millisecond)
		}
		t.Fatal("the answer never shows")
		return 0
	}
	t.Run("as the finger lifts from a shelf at rest", func(t *testing.T) {
		_, tt, f := homeWaits(t)
		tt.Advance(300 * time.Millisecond)
		f.lift()
		if d := after(t, tt); d > 400*time.Millisecond {
			t.Errorf("the answer shows %v after the lift", d)
		}
	})
	t.Run("as the shelf comes to rest", func(t *testing.T) {
		s, tt, f := homeWaits(t)
		st := s.shelfHold.st
		f.lift()
		was, moving := ui.Untrack(st.X), time.Duration(0)
		for at := time.Duration(0); !cameSince(tt) && at < 10*time.Second; at += 16 * time.Millisecond {
			tt.Advance(16 * time.Millisecond)
			if x := ui.Untrack(st.X); x != was {
				was, moving = x, at
			}
			if cameSince(tt) && at-moving > 400*time.Millisecond {
				t.Errorf("the answer shows %v after the shelf rested", at-moving)
			}
		}
		if !cameSince(tt) || moving == 0 {
			t.Errorf("the answer shows: %v; the shelf went on for %v", cameSince(tt), moving)
		}
	})
	t.Run("under a finger that stays", func(t *testing.T) {
		_, tt, _ := homeWaits(t)
		if d := after(t, tt); d < time.Second || d > shelfHoldMost+200*time.Millisecond {
			t.Errorf("the answer shows %v after it came", d)
		}
	})
	t.Run("as the finger is taken away", func(t *testing.T) {
		_, tt, f := homeWaits(t)
		tt.Advance(300 * time.Millisecond)
		tt.Touch(1, ui.TouchCanceled, pt(f.x, f.y))
		tt.FingerCancel()
		if d := after(t, tt); d > 400*time.Millisecond {
			t.Errorf("the answer shows %v after the finger went", d)
		}
	})
	t.Run("after a tap elsewhere", func(t *testing.T) {
		_, tt, f := homeWaits(t)
		f.lift()
		tt.Advance(32 * time.Millisecond)
		tt.FingerDown(pt(5, 690))
		tt.Advance(50 * time.Millisecond)
		if cameSince(tt) {
			t.Error("the page is made again between the press and its release")
		}
		tt.FingerUp(pt(5, 690))
		tt.Frame()
		if !cameSince(tt) {
			t.Error("the answer doesn't show after the tap")
		}
	})
	t.Run("as the page scrolls", func(t *testing.T) {
		_, tt, f := homeWaits(t)
		f.lift()
		tt.Advance(32 * time.Millisecond)
		tt.FingerDown(pt(5, 690))
		for y := float32(690); y > 600; y -= 30 {
			tt.FingerMove(pt(5, y))
			tt.Frame()
		}
		tt.FingerUp(pt(5, 600))
		tt.Frame()
		if cameSince(tt) {
			t.Error("a finger that scrolled the page cut the shelf's scroll")
		}
	})
	t.Run("as the page shows again", func(t *testing.T) {
		s, tt, _ := homeWaits(t)
		show(s, tt, "/settings")
		show(s, tt, "/")
		if d := after(t, tt); d > shelfHoldMost {
			t.Errorf("the answer shows %v after the page does", d)
		}
	})
}

// TestShelfArrowAgain: a second click of the arrow as the shelf glides goes on
// from there, whatever came between the two (#1935).
func TestShelfArrowAgain(t *testing.T) {
	p := shelfPages()[0]
	twice := func(came bool) float32 {
		s, tt, st := p.shown(t, 1000)
		r, ok := tt.Find(locales.TilesScrollOn(p.shelf))
		if !ok {
			t.Fatalf("no arrow: %q", places(tt))
		}
		at := pt(r.X+r.W/2, r.Y+r.H/2)
		tt.ClickAt(at)
		tt.Advance(100 * time.Millisecond)
		if came {
			s.touch()
		}
		tt.Frame()
		tt.Press(at, 0)
		tt.Advance(100 * time.Millisecond)
		tt.Release(at)
		settle(tt)
		settle(tt)
		return ui.Untrack(st.X)
	}
	if calm, got := twice(false), twice(true); got != calm {
		t.Errorf("with an answer between the clicks, the shelf ends at %v, and at %v without", got, calm)
	}
}

// TestShelfActsAtOnce: what the user does as a shelf glides shows at once, in
// the shelf, elsewhere in its page, and by the keys (#1935).
func TestShelfActsAtOnce(t *testing.T) {
	// soon reports whether shows is true within a few frames.
	soon := func(tt *ui.Tester, shows func() bool) bool {
		for range 3 {
			tt.Frame()
		}
		return shows()
	}
	t.Run("a tile of the shelf", func(t *testing.T) {
		p := downloadsShelf(t)
		s, tt, _ := p.shown(t, 1000)
		p.scrollOn(t, s, tt)
		tt.Advance(500 * time.Millisecond)
		var at ui.Rect
		for _, a := range tt.AccessAll() {
			if strings.HasPrefix(a.Name, "Album ") && a.Bounds.H > 60 && a.Bounds.W > 120 && a.Bounds.X > 200 && a.Bounds.X < 800 {
				at = a.Bounds
			}
		}
		if at.W == 0 {
			t.Fatalf("no tile: %q", places(tt))
		}
		tt.ClickAt(pt(at.X+40, at.Y+60))
		if s.downloadsOf == "" {
			t.Fatal("the click chose no album")
		}
		if !soon(tt, func() bool { _, ok := tt.Find(locales.DownloadsShowAll()); return ok }) {
			t.Error("the album clicked doesn't show its tracks")
		}
	})
	t.Run("a tap on a phone", func(t *testing.T) {
		asDevice(t, "android", 390, 1400)
		p := downloadsShelf(t)
		_, tt, _ := p.shown(t, 390)
		c := p.cover(t, tt)
		f := putFinger(tt, c.X+30, c.Y+40)
		tt.Advance(60 * time.Millisecond)
		f.lift()
		if !soon(tt, func() bool { _, ok := tt.Find(locales.DownloadsShowAll()); return ok }) {
			t.Error("the album tapped doesn't show its tracks")
		}
	})
	for _, came := range []bool{false, true} {
		t.Run("a button of the page, an answer waiting: "+map[bool]string{true: "yes", false: "no"}[came], func(t *testing.T) {
			p := shelfPages()[0]
			s, tt, _ := p.shown(t, 1000)
			p.scrollOn(t, s, tt)
			if came {
				s.touch()
				tt.Frame()
			}
			if err := tt.Click(locales.HomeEditButton()); err != nil {
				t.Fatal(err)
			}
			if !soon(tt, func() bool { _, ok := tt.Find(locales.HomeEditButton()); return !ok }) {
				t.Error("Edit home doesn't change the page")
			}
		})
	}
	t.Run("a key", func(t *testing.T) {
		asTV(t)
		_, tt := lessFeed(t, 60)
		if err := tt.Focus(locales.TilesScrollOn("New releases")); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		for range 2 {
			tt.Key(ui.Shift, ui.KeyTab)
		}
		if was := focusedName(tt); was != locales.ShelfMoreLabel("New releases") {
			t.Fatalf("the focus is on %q", was)
		}
		tt.Key(0, ui.KeyEnter)
		less := locales.ShelfLessLabel("New releases")
		if !soon(tt, func() bool { return labeled(tt, less) }) {
			t.Error("More doesn't show all at once")
		}
		if now := focusedName(tt); now != less {
			t.Errorf("the focus goes to %q, not to %q", now, less)
		}
	})
}

// TestShelfKeyGlides: the shelf a key's press of its arrow scrolls goes the
// whole way too, though the key is let go as it glides (#1935).
func TestShelfKeyGlides(t *testing.T) {
	p := shelfPages()[0]
	press := func(key ui.Key, came bool) float32 {
		s, tt, st := p.shown(t, 1000)
		if err := tt.Focus(locales.TilesScrollOn(p.shelf)); err != nil {
			t.Fatal(err)
		}
		tt.KeyPress(0, key)
		if came && s.shelfHold.st != nil { // Space clicks as it's let go
			s.touch()
		}
		tt.Advance(50 * time.Millisecond)
		tt.KeyRelease(0, key)
		if came {
			s.touch()
		}
		settle(tt)
		settle(tt)
		return ui.Untrack(st.X)
	}
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
		if calm, got := press(key, false), press(key, true); calm < 300 || got != calm {
			t.Errorf("%v: the shelf ends at %v, and at %v left alone", key, got, calm)
		}
	}
}

// TestShelfHoldsItsPage: only the page of the shelf that scrolls waits for it,
// and no longer than the eye sees the shelf move (#1935).
func TestShelfHoldsItsPage(t *testing.T) {
	p := shelfPages()[0]
	s, tt, _ := p.shown(t, 1000)
	p.scrollOn(t, s, tt)
	home := s.shelfHold.page
	if home == nil || !s.heldForShelf(&pageCtx{title: home}) {
		t.Fatal("the shelf's page doesn't wait")
	}
	if s.heldForShelf(&pageCtx{title: ui.NewSignal("another")}) || s.heldForShelf(&pageCtx{}) {
		t.Error("another page waits for the shelf")
	}
	// The glide's last point takes as long as the rest of it, unseen.
	for range 60 {
		tt.Frame()
	}
	if s.shelfHold.st != nil {
		t.Error("the page still waits a second after the arrow")
	}
}
