package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestSourceMarks marks what comes from Spotify and from YouTube Music with
// their own icons, in the theme's colours of the two, and names every source
// to screen readers.
func TestSourceMarks(t *testing.T) {
	s := newTestShell(t)
	sources := []media.Source{media.SourceSpotify, media.SourceYouTube, media.SourceFile}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			for _, source := range sources {
				s.sourceMark(source, false)
			}
		})
	}, 100, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	img := tt.Image()
	drawn := map[[3]uint8]int{}
	for _, source := range sources {
		r, ok := tt.Find(sourceName(source))
		if !ok {
			t.Fatalf("no mark is named %q", sourceName(source))
		}
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				c := img.RGBAAt(x, y)
				drawn[[3]uint8{c.R, c.G, c.B}]++
			}
		}
	}
	// Each fills most of its box, as an icon does and a dot didn't.
	for name, ink := range map[string]style.Color{"Spotify": s.lk.spotify, "YouTube Music": s.lk.youtube} {
		if n := drawn[[3]uint8{ink.R, ink.G, ink.B}]; n < 60 {
			t.Errorf("%s's icon shows in %d pixels of its colour", name, n)
		}
	}
}
