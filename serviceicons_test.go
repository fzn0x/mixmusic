package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestSourceMarks marks what comes from Spotify and from YouTube Music with
// their own icons, in the theme's colours of the two, and names every source to
// screen readers.
func TestSourceMarks(t *testing.T) {
	s := newTestShell(t)
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			for _, source := range []media.Source{media.SourceSpotify, media.SourceYouTube, media.SourceFile, media.SourceLocal} {
				s.sourceMark(source, false)
			}
		})
	}, 15, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	img := tt.Image()
	for _, source := range []media.Source{media.SourceFile, media.SourceLocal} {
		if _, ok := tt.Find(sourceName(source)); !ok {
			t.Errorf("no mark is named %q", sourceName(source))
		}
	}
	// Both are discs, with their corners empty, and what is cut out of them
	// tells one from the other: under the middle, the last of Spotify's waves
	// is over a full row, and YouTube Music's ring is open.
	for _, c := range []struct {
		source media.Source
		ink    style.Color
		inked  bool
	}{{media.SourceSpotify, s.lk.spotify, true}, {media.SourceYouTube, s.lk.youtube, false}} {
		r, ok := tt.Find(sourceName(c.source))
		if !ok {
			t.Fatalf("no mark is named %q", sourceName(c.source))
		}
		inked := func(x, y int) bool {
			p := img.RGBAAt(int(r.X)+x, int(r.Y)+y)
			return p.R == c.ink.R && p.G == c.ink.G && p.B == c.ink.B
		}
		if r.W != sourceMarkSize || r.H != sourceMarkSize {
			t.Errorf("%s's icon is at %v", sourceName(c.source), r)
		}
		if !inked(7, 1) || inked(0, 0) || inked(14, 14) {
			t.Errorf("%s's icon isn't a disc", sourceName(c.source))
		}
		if inked(7, 11) != c.inked {
			t.Errorf("%s's icon isn't its own", sourceName(c.source))
		}
	}
}
