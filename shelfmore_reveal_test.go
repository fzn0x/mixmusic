package main

import (
	"fmt"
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
	click(t, s, tt, more)
	return s, tt, more, less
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
		tt.Scroll(w/2, h/2, 0, step)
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

	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	s.drain()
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
	before := s.here.scroll.Y
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	s.drain()
	tt.Frame()
	tt.Frame()
	if !labeled(tt, more) || labeled(tt, less) {
		t.Fatalf("the less under the grid didn't turn the shelf back into its row: %q", tt.Texts())
	}
	if s.here.scroll.Y != before {
		t.Errorf("the page scrolled from %v to %v, though the shelf's header showed", before, s.here.scroll.Y)
	}
}

// TestShelfMoreLessKeepsTheFocus: on a TV, OK on the less under the grid,
// or on the one of the header, which had the focus, gives it to the More
// the shelf's header shows then, and the remote's Down goes on from there
// to the shelf's own controls rather than from the window's first one
// (#1372).
func TestShelfMoreLessKeepsTheFocus(t *testing.T) {
	for _, under := range []bool{true, false} {
		t.Run(map[bool]string{true: "under", false: "header"}[under], func(t *testing.T) {
			tabs, _ := asTV(t)
			s, tt, more, less := lessHome(t, 60)
			var r ui.Rect
			if under {
				r = scrollToLessUnder(t, tt, less, revealStep, func(ui.Rect, ui.Rect) bool { return true })
			} else {
				head, _, _ := lessButtons(tt, less)
				r = head.Bounds
			}
			// The remote's arrows bring the focus to it, which a press
			// let go elsewhere gives as well, without pressing it.
			tt.Press(r.X+r.W/2, r.Y+r.H/2)
			tt.CancelPress()
			tt.Frame()
			if !tt.Focused(less) {
				t.Fatalf("the less at %v didn't take the focus", r)
			}
			tt.Key(0, ui.KeyEnter)
			s.drain()
			tt.Frame()
			tt.Frame()
			if !labeled(tt, more) || labeled(tt, less) {
				t.Fatalf("OK on the less didn't turn the shelf back into its row: %q", tt.Texts())
			}
			if !tt.Focused(more) {
				t.Fatalf("the shelf's More doesn't have the focus the less left")
			}
			if s.shelfMore.focus != "" {
				t.Errorf("the shelf to focus stays %q once focused", s.shelfMore.focus)
			}
			*tabs = nil
			tt.Key(0, ui.KeyDown)
			tt.Frame()
			if len(*tabs) != 1 || (*tabs)[0] {
				t.Fatalf("Down pressed %v, not one Tab forward", *tabs)
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			next := locales.TilesScrollBack("New releases")
			if !tt.Focused(next) {
				focused := "<none>"
				for _, a := range tt.AccessAll() {
					if a.Focused {
						focused = a.Name
					}
				}
				t.Errorf("Down after the More focused %q, not the shelf's %q", focused, next)
			}
		})
	}
}
