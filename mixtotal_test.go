package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestMixTotalNeedsEveryLength: a mix holding a track without a length
// tells no total, which would leave that track out ("2 tracks · 5 min" for
// a first track of 4:42, #1232); with every length known, it tells the
// total.
func TestMixTotalNeedsEveryLength(t *testing.T) {
	total := func(texts []string) bool {
		for _, x := range texts {
			if strings.HasSuffix(x, " min") || strings.Contains(x, " min ") {
				return true
			}
		}
		return false
	}
	s := newTestShell(t)
	long, bare := testTracks[0], testTracks[1]
	long.DurationMs, bare.DurationMs = 282000, 0
	mix, err := s.svc.Collection.CreatePlaylist("Tes", "", []media.Track{long, bare})
	if err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's page", func() bool { return tt.HasText(long.Title) })
	if texts := tt.Texts(); total(texts) {
		t.Fatalf("a mix with a track of no length shows a total: %q", texts)
	}

	mix2, err := s.svc.Collection.CreatePlaylist("Known", "", []media.Track{long, testTracks[2]})
	if err != nil {
		t.Fatal(err)
	}
	show(s, tt, playlistPath(mix2.ID))
	until(t, s, tt, "the second mix's page", func() bool { return tt.HasText("Known") && !tt.HasText("Loading") })
	if texts := tt.Texts(); !total(texts) {
		t.Errorf("a mix whose lengths are all known shows no total: %q", texts)
	}
}
