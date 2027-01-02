package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestRelatedLeavesSeekBar has what relates to the song come while the now
// playing page's seek bar is in the user's hand: it shows, and the bar stays
// in the hand, and seeks where it is let go.
func TestRelatedLeavesSeekBar(t *testing.T) {
	holdLoads(t)
	s := newTestShell(t)
	song := testTracks[0]
	s.p.PlayTracks([]media.Track{song}, 0)
	s.p.Time(250*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	bar, ok := tt.Find(locales.PlayerSeek())
	for _, a := range tt.AccessAll() {
		// The player bar's is below it.
		if a.Name == locales.PlayerSeek() && a.Bounds.Y < bar.Y {
			bar = a.Bounds
		}
	}
	if !ok {
		t.Fatalf("no seek bar: %q", tt.Texts())
	}
	y := bar.Y + bar.H/2
	tt.Press(pt(bar.X+bar.W/2, y), 0)
	tt.MoveTo(pt(bar.X+bar.W*0.6, y))
	tt.Frame()

	related := s.loads["related-"+song.ID].(*loaded[[]media.Shelf])
	related.done, related.value = true, []media.Shelf{{Title: "You might also like", Items: []media.Item{{Kind: media.ItemTrack, Track: &testTracks[1]}}}}
	related.changed()
	tt.Frame()
	if !tt.HasText("You might also like") {
		t.Errorf("what relates to the song doesn't show: %q", tt.Texts())
	}

	tt.MoveTo(pt(bar.X+bar.W*0.75, y))
	tt.Release(pt(bar.X+bar.W*0.75, y))
	s.settle(t, nil)
	at, whole := s.p.State().Position, time.Duration(song.DurationMs)*time.Millisecond
	if share := float64(at) / float64(whole); share < 0.7 || share > 0.8 {
		t.Errorf("let go at three quarters, the song is at %v of %v", at, whole)
	}
}
