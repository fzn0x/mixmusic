package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestShelfMoreLessUnderTheGridShowsTheShelf opens New releases in place
// and scrolls down to the less under its grid (#1372): pressing it turns
// the shelf back into its row, which the grid had left far above the
// view, and brings its header back into view.
func TestShelfMoreLessUnderTheGridShowsTheShelf(t *testing.T) {
	more := locales.ShelfMoreLabel("New releases")
	less := locales.ShelfLessLabel("New releases")
	whole := moreAlbums("Jam", 60)
	feed := []media.Shelf{{Title: "New releases", Source: media.SourceYouTube, Key: "FEmusic_new_releases_albums",
		Items: whole[:10], MoreID: "FEmusic_new_releases_albums", MoreParams: "ggMCCAE%3D"}}
	for i := range 6 {
		name := fmt.Sprintf("Below%d", i)
		feed = append(feed, media.Shelf{Title: name, Source: media.SourceYouTube, Items: moreAlbums(name, 6)})
	}
	s, tt := homeOf(t, feed)
	s.loads["more:FEmusic_new_releases_albums/ggMCCAE%3D"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Source: media.SourceYouTube, Items: whole},
	}}
	click(t, s, tt, more)

	// The less under the grid is the last of the two the shelf has.
	b := tt.Image().Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	under := func() (ui.Rect, bool) {
		var r ui.Rect
		n := 0
		for _, a := range tt.AccessAll() {
			if a.Name == less {
				r, n = a.Bounds, n+1
			}
		}
		return r, n == 2 && r.H > 0 && r.Y > 0 && r.Y+r.H < h
	}
	var r ui.Rect
	shows := false
	for range 120 {
		if r, shows = under(); shows {
			break
		}
		tt.Scroll(w/2, h/2, 0, revealStep)
	}
	if !shows {
		t.Fatalf("the less under the grid didn't come into view: %q", tt.Texts())
	}
	if top, ok := tt.Access(less); ok && top.Bounds.H > 0 && top.Bounds.Y+top.Bounds.H > 0 {
		t.Fatalf("the less of the shelf's header, at %v, shows already beside the less under its grid", top.Bounds)
	}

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
