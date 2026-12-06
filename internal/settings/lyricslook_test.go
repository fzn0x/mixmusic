package settings

import (
	"testing"
)

// TestLyricsLookSettings starts a new install with the lyrics as they
// always showed, keeps the sizes, sides, spacings and ways the settings
// allow, rounded to their steps, and puts the others back.
func TestLyricsLookSettings(t *testing.T) {
	d := Default()
	if d.LyricsTextSize != 1 || d.LyricsAlign != LyricAlignStart || d.LyricsSpacing != 1 || d.LyricsOthers != LyricOthersSame || !d.LyricsDuets {
		t.Errorf("a new install's lyrics look %v, %q, %v, %q, duets %v", d.LyricsTextSize, d.LyricsAlign, d.LyricsSpacing, d.LyricsOthers, d.LyricsDuets)
	}
	for _, c := range []struct{ in, want float64 }{
		{MinLyricsTextSize, MinLyricsTextSize}, {MaxLyricsTextSize, MaxLyricsTextSize}, {1.45, 1.45}, {1.46, 1.45}, {1.48, 1.5},
		{0.7, 1}, {2.6, 1}, {0, 1}, {-1, 1},
	} {
		s := Default()
		s.LyricsTextSize = c.in
		if got := s.Clean().LyricsTextSize; got != c.want {
			t.Errorf("Clean makes the lyrics' text size %v %v, not %v", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want float64 }{
		{MinLyricsSpacing, MinLyricsSpacing}, {MaxLyricsSpacing, MaxLyricsSpacing}, {2.5, 2.5}, {2.54, 2.5}, {2.56, 2.6},
		{0.9, 1}, {4.1, 1}, {0, 1},
	} {
		s := Default()
		s.LyricsSpacing = c.in
		if got := s.Clean().LyricsSpacing; got != c.want {
			t.Errorf("Clean makes the lyrics' spacing %v %v, not %v", c.in, got, c.want)
		}
	}
	for _, a := range LyricAligns {
		s := Default()
		s.LyricsAlign = a
		if got := s.Clean().LyricsAlign; got != a {
			t.Errorf("Clean changes the side %q to %q", a, got)
		}
	}
	for _, o := range LyricOthersWays {
		s := Default()
		s.LyricsOthers = o
		if got := s.Clean().LyricsOthers; got != o {
			t.Errorf("Clean changes the way %q to %q", o, got)
		}
	}
	for _, bad := range []string{"", "left", "Center", "middle "} {
		s := Default()
		s.LyricsAlign, s.LyricsOthers = LyricAlign(bad), LyricOthers(bad)
		if c := s.Clean(); c.LyricsAlign != LyricAligns[0] || c.LyricsOthers != LyricOthersWays[0] {
			t.Errorf("Clean makes %q the side %q and the way %q", bad, c.LyricsAlign, c.LyricsOthers)
		}
	}
}

// TestTranslateToRegion keeps a language of a region lyrics translate to,
// as Portugal's Portuguese, and of a script, and leaves out what isn't one.
func TestTranslateToRegion(t *testing.T) {
	for _, to := range []string{"pt-PT", "fr-CA", "mni-Mtei", "pa-Arab", "ace"} {
		if got := (Settings{Translation: Translation{LyricsTranslateTo: to}}).Clean().LyricsTranslateTo; got != to {
			t.Errorf("translate to %q kept as %q", to, got)
		}
	}
	for _, to := range []string{"pt-pt", "pt-PRT", "pt-P", "pt-PT-x", "pt_PT"} {
		if got := (Settings{Translation: Translation{LyricsTranslateTo: to}}).Clean().LyricsTranslateTo; got != "" {
			t.Errorf("translate to %q kept as %q", to, got)
		}
	}
}
