package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// lessHome is Home with New releases opened in place on n albums, and
// six shelves under it, with the labels of New releases' More and less.
func lessHome(t *testing.T, n int) (s *shell, tt *ui.Tester, more, less string) {
	t.Helper()
	more = locales.ShelfMoreLabel("New releases")
	less = locales.ShelfLessLabel("New releases")
	s, tt = lessFeed(t, n)
	click(t, s, tt, more)
	return s, tt, more, less
}

// lessFeed is lessHome's Home with New releases still a row.
func lessFeed(t *testing.T, n int) (s *shell, tt *ui.Tester) {
	t.Helper()
	whole := moreAlbums("Jam", n)
	feed := []media.Shelf{{Title: "New releases", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
		Items: whole[:10], MoreID: "FEmusic_new_releases_albums", MoreParams: "ggMCCAE%3D"}}
	for i := range 6 {
		name := fmt.Sprintf("Below%d", i)
		feed = append(feed, media.Shelf{Title: name, Source: media.SourceYouTube, Items: moreAlbums(name, 6)})
	}
	s, tt = homeOf(t, feed)
	s.loads["more:FEmusic_new_releases_albums/ggMCCAE%3D"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: whole},
	}}
	return s, tt
}

// lessButtons are the shelf's two less buttons, labeled less, as built:
// the one of its header and the one under its grid.
func lessButtons(tt *ui.Tester, less string) (head, under ui.AccessInfo, n int) {
	for _, a := range tt.AccessAll() {
		if a.Name == less {
			if n == 0 {
				head = a
			}
			under, n = a, n+1
		}
	}
	return head, under, n
}

// scrollToLessUnder scrolls the page down by step until the less under
// the grid shows whole and shows returns true for both buttons, and
// returns it.
func scrollToLessUnder(t *testing.T, tt *ui.Tester, less string, step float32, shows func(head, under ui.Rect) bool) ui.Rect {
	t.Helper()
	b := tt.Image().Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	for range 120 {
		head, under, n := lessButtons(tt, less)
		r := under.Bounds
		if n == 2 && r.H > 0 && r.Y > 0 && r.Y+r.H < h && shows(head.Bounds, r) {
			return r
		}
		tt.Scroll(pt(w/2, h/2), 0, step)
	}
	t.Fatalf("the less under the grid didn't come into view: %q", tt.Texts())
	return ui.Rect{}
}

// TestShelfMoreLessUnderTheGridShowsTheShelf opens New releases in place
// and scrolls down to the less under its grid (#1372): pressing it turns
// the shelf back into its row, which the grid had left far above the
// view, and brings its header back into view.
func TestShelfMoreLessUnderTheGridShowsTheShelf(t *testing.T) {
	s, tt, more, less := lessHome(t, 60)
	h := float32(tt.Image().Bounds().Dy())
	r := scrollToLessUnder(t, tt, less, revealStep, func(head, _ ui.Rect) bool {
		return head.H == 0 || head.Y+head.H <= 0
	})

	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	drain(s)
	tt.Frame()
	tt.Frame()
	if !labeled(tt, more) || labeled(tt, less) {
		t.Fatalf("the less under the grid didn't turn the shelf back into its row: %q", tt.Texts())
	}
	// The header's More shows where the less was.
	if head, ok := tt.Find(more); !ok || head.H == 0 || head.Y < 0 || head.Y+head.H > h {
		t.Errorf("the shelf's header, its More at %v (built: %v), isn't in the view of height %v", head, ok, h)
	}
	if s.shelfMore.reveal != "" {
		t.Errorf("the shelf to show stays %q once shown", s.shelfMore.reveal)
	}
}

// TestShelfMoreLessUnderTheGridKeepsTheViewWhenTheHeaderShows: a grid of
// 13 albums leaves its header in view beside the less under it, and that
// less turns it back into its row without scrolling the page (#1372).
func TestShelfMoreLessUnderTheGridKeepsTheViewWhenTheHeaderShows(t *testing.T) {
	s, tt, more, less := lessHome(t, 13)
	h := float32(tt.Image().Bounds().Dy())
	r := scrollToLessUnder(t, tt, less, 50, func(head, under ui.Rect) bool {
		return head.H > 0 && head.Y > 0 && under.Y+under.H < 0.85*h
	})
	before := s.pageScrolled().Y()
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	drain(s)
	tt.Frame()
	tt.Frame()
	if !labeled(tt, more) || labeled(tt, less) {
		t.Fatalf("the less under the grid didn't turn the shelf back into its row: %q", tt.Texts())
	}
	if s.pageScrolled().Y() != before {
		t.Errorf("the page scrolled from %v to %v, though the shelf's header showed", before, s.pageScrolled().Y())
	}
}

// focusedName is the name of the control that has the focus, or <none>.
func focusedName(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return "<none>"
}

// TestShelfMoreLessKeepsTheFocus: on a TV, OK on a button of a shelf that
// goes with what it did gives the focus to the button that takes its
// place (#1372). The less under the grid and the one of the header give
// it to the More of the row they turn the shelf back into, and the More
// to the header's less of the shelf it opens: the remote's Down goes on
// from there inside the shelf rather than from the window's first
// control. Show all gives it to the less beside it, under the albums it
// shows, and the view stays where they start; the case checks the focus
// and the view only.
func TestShelfMoreLessKeepsTheFocus(t *testing.T) {
	more := locales.ShelfMoreLabel("New releases")
	less := locales.ShelfLessLabel("New releases")
	all := locales.ShelfShowAllLabel("New releases")
	back := locales.TilesScrollBack("New releases")
	for _, tc := range []struct {
		name   string
		open   bool
		press  func(t *testing.T, tt *ui.Tester) ui.Rect // what OK presses
		takes  func(tt *ui.Tester) bool                  // whether the focus went where it should
		next   string                                    // what Down focuses then, if anything
		shows  []string                                  // labels that show once pressed
		hidden []string                                  // labels that don't
		albums int                                       // the albums the shelf opens on, 60 if 0
		stays  bool                                      // whether the view stays where it is
	}{
		{
			name: "under", open: true,
			press: func(t *testing.T, tt *ui.Tester) ui.Rect {
				return scrollToLessUnder(t, tt, less, revealStep, func(ui.Rect, ui.Rect) bool { return true })
			},
			takes: func(tt *ui.Tester) bool { return tt.Focused(more) },
			next:  back, shows: []string{more}, hidden: []string{less},
		},
		{
			name: "header", open: true,
			press: func(t *testing.T, tt *ui.Tester) ui.Rect {
				head, _, _ := lessButtons(tt, less)
				return head.Bounds
			},
			takes: func(tt *ui.Tester) bool { return tt.Focused(more) },
			next:  back, shows: []string{more}, hidden: []string{less},
		},
		{
			name: "more",
			press: func(t *testing.T, tt *ui.Tester) ui.Rect {
				r, ok := tt.Find(more)
				if !ok {
					t.Fatalf("no More: %q", tt.Texts())
				}
				return r
			},
			takes: func(tt *ui.Tester) bool {
				head, _, n := lessButtons(tt, less)
				return n == 2 && head.Focused
			},
			next: "Jam 00", shows: []string{less}, hidden: []string{more},
		},
		{
			name: "show all", open: true,
			press: func(t *testing.T, tt *ui.Tester) ui.Rect {
				b := tt.Image().Bounds()
				w, h := float32(b.Dx()), float32(b.Dy())
				for range 120 {
					if a, ok := tt.AccessNamed(all); ok && a.Bounds.H > 0 && a.Bounds.Y > 0 && a.Bounds.Y+a.Bounds.H < h {
						return a.Bounds
					}
					tt.Scroll(pt(w/2, h/2), 0, revealStep)
				}
				t.Fatalf("Show all didn't come into view: %q", tt.Texts())
				return ui.Rect{}
			},
			takes: func(tt *ui.Tester) bool {
				_, under, n := lessButtons(tt, less)
				return n == 2 && under.Focused
			},
			shows: []string{less}, hidden: []string{all},
			albums: 200, stays: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tabs, _ := asTV(t)
			s, tt := lessFeed(t, cmp.Or(tc.albums, 60))
			if tc.open {
				click(t, s, tt, more)
			}
			r := tc.press(t, tt)
			// The remote's arrows bring the focus to it, which a press
			// let go elsewhere gives as well, without pressing it.
			tt.Press(pt(r.X+r.W/2, r.Y+r.H/2), 0)
			tt.CancelPress()
			tt.Frame()
			was := focusedName(tt)
			if was == "<none>" || !tt.Focused(was) {
				t.Fatalf("the button at %v didn't take the focus", r)
			}
			before := s.pageScrolled().Y()
			tt.Key(0, ui.KeyEnter)
			drain(s)
			tt.Frame()
			tt.Frame()
			for _, l := range tc.shows {
				if !labeled(tt, l) {
					t.Fatalf("OK on %q left no %q: %q", was, l, tt.Texts())
				}
			}
			for _, l := range tc.hidden {
				if labeled(tt, l) {
					t.Fatalf("OK on %q left %q: %q", was, l, tt.Texts())
				}
			}
			if !tc.takes(tt) {
				t.Fatalf("OK on %q left the focus on %q", was, focusedName(tt))
			}
			if s.shelfMore.focus != "" {
				t.Errorf("the button to focus stays %q once focused", s.shelfMore.focus)
			}
			if tc.stays && s.pageScrolled().Y() != before {
				t.Errorf("OK on %q scrolled the page from %v to %v", was, before, s.pageScrolled().Y())
			}
			if tc.next == "" {
				return
			}
			*tabs = nil
			tt.Key(0, ui.KeyDown)
			tt.Frame()
			if len(*tabs) != 1 || (*tabs)[0] {
				t.Fatalf("Down pressed %v, not one Tab forward", *tabs)
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			if !tt.Focused(tc.next) {
				t.Errorf("Down after OK on %q focused %q, not the shelf's %q", was, focusedName(tt), tc.next)
			}
		})
	}
}

// TestShelfMoreClicksKeepTheView: a click focuses the button it presses,
// with no ring, and passes no focus on (#1372). Show all, clicked, leaves
// the view where the albums it shows start, rather than scrolling to the
// less under them, though the less takes its place, and so its focus, with
// no ring, as MyGo keeps the focus in place. More leaves the focus to no
// button of the shelf.
func TestShelfMoreClicksKeepTheView(t *testing.T) {
	t.Run("show all", func(t *testing.T) {
		s, tt, _, _ := lessHome(t, 200)
		all := locales.ShelfShowAllLabel("New releases")
		b := tt.Image().Bounds()
		w, h := float32(b.Dx()), float32(b.Dy())
		var r ui.Rect
		for range 120 {
			if a, ok := tt.AccessNamed(all); ok && a.Bounds.H > 0 && a.Bounds.Y > 0 && a.Bounds.Y+a.Bounds.H < h {
				r = a.Bounds
				break
			}
			tt.Scroll(pt(w/2, h/2), 0, revealStep)
		}
		if r.H == 0 {
			t.Fatalf("Show all didn't come into view: %q", tt.Texts())
		}
		before := s.pageScrolled().Y()
		tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
		drain(s)
		tt.Frame()
		tt.Frame()
		if labeled(tt, all) {
			t.Fatalf("the click on Show all showed no more: %q", tt.Texts())
		}
		if s.pageScrolled().Y() != before {
			t.Errorf("the click on Show all scrolled the page from %v to %v", before, s.pageScrolled().Y())
		}
		if first, ok := tt.Find("Jam 48"); !ok || first.H == 0 || first.Y+first.H < 0 || first.Y > h {
			t.Errorf("the first album Show all showed, at %v (built: %v), isn't in the view of height %v", first, ok, h)
		}
	})
	t.Run("more", func(t *testing.T) {
		s, tt, _, less := lessHome(t, 60)
		drain(s)
		tt.Frame()
		if !labeled(tt, less) {
			t.Fatalf("the click on More didn't open the shelf: %q", tt.Texts())
		}
		if focusedName(tt) == less {
			t.Errorf("the click on More gave the focus to the shelf's less")
		}
	})
}

// TestShelfMoreFocusMarkGoes: the focus passed to a button that isn't
// built within focusFrames, as when the page changed in between, goes,
// and the button doesn't take it when its page shows again (#1372).
func TestShelfMoreFocusMarkGoes(t *testing.T) {
	asTV(t)
	more := locales.ShelfMoreLabel("New releases")
	s, tt := lessFeed(t, 60)
	const home = "/"
	mark := home + " home:youtube-" + count(0) + "-more"
	show(s, tt, "/stats")
	s.update(func() { s.focusSoon(mark) })
	drain(s)
	tt.Advance(focusWait)
	show(s, tt, "/")
	tt.Frame()
	if focusedName(tt) == more {
		t.Errorf("the More took the focus passed to it pages ago")
	}
	if s.shelfMore.focus != "" {
		t.Errorf("the focus mark %q stays", s.shelfMore.focus)
	}
	// The mark's key is the More's: built at once, it takes the focus.
	s.update(func() { s.focusSoon(mark) })
	drain(s)
	redraw(s)
	tt.Frame()
	if focusedName(tt) != more {
		t.Errorf("the More keyed %q didn't take the focus passed to it now", mark)
	}
}

// TestShelfMoreFocusAfterFeed turns a shelf back into its row that the feed,
// come anew, put where one was too far to be built: its More is built after
// the page, and takes the focus still (#1600).
func TestShelfMoreFocusAfterFeed(t *testing.T) {
	asTV(t)
	more, less := locales.ShelfMoreLabel("New releases"), locales.ShelfLessLabel("New releases")
	whole := moreAlbums("Jam", 12)
	rel := media.Shelf{Title: "New releases", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
		Items: whole[:10], MoreID: "FEmusic_new_releases_albums", MoreParams: "ggMCCAE%3D"}
	var below []media.Shelf
	for i := range 9 {
		name := "Below " + strconv.Itoa(i)
		below = append(below, media.Shelf{Title: name, Source: media.SourceYouTube, Items: moreAlbums(name, 6)})
	}
	s, tt := homeOf(t, append([]media.Shelf{rel}, below...))
	s.loads["more:"+rel.MoreID+"/"+rel.MoreParams] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Source: media.SourceYouTube, Items: whole}}}
	settle(tt)
	click(t, s, tt, more)
	settle(tt)
	s.update(func() {
		s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: append(slices.Clone(below), rel)}
		s.touch()
	})
	redraw(s)
	settle(tt)
	if !reveal(tt, less) {
		t.Fatalf("no %q in view", less)
	}
	if err := tt.Focus(less); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Key(0, ui.KeyEnter)
	drain(s)
	settle(tt)
	if got := focusedName(tt); got != more {
		t.Errorf("the focus is on %q, not on %q", got, more)
	}
}
