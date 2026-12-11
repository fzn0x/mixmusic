package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/player"
)

// TestNowPlayingMoreHoldsTheTrackMenuAndTheLoop has the now playing page's
// More button open the track's usual menu, then the loop's three items.
func TestNowPlayingMoreHoldsTheTrackMenuAndTheLoop(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	show(s, tt, "/now-playing")
	tt.Frame()
	if err := tt.Click("More for " + testTracks[0].Title); err != nil {
		t.Fatalf("%v: shown %q", err, tt.Texts())
	}
	menu := tt.Menu()
	for _, want := range []string{"Add to queue", "Set loop start (A)", "Set loop end (B)", "Clear loop"} {
		if !slices.Contains(menu, want) {
			t.Errorf("the menu holds %q, not %q", menu, want)
		}
	}
}

// TestNowPlayingMoreFitsTheRow keeps the More button, and the buttons
// before it, inside the window at narrow widths.
func TestNowPlayingMoreFitsTheRow(t *testing.T) {
	for _, w := range []int{420, 700, 1280} {
		s := newTestShell(t)
		tt := testerOf(t, s, w, 900)
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
		show(s, tt, "/now-playing")
		tt.Frame()
		for _, name := range []string{"More for " + testTracks[0].Title, "Next"} {
			el, ok := tt.Find(name)
			if !ok {
				t.Errorf("width %d: no %q in %q", w, name, tt.Texts())
				continue
			}
			if b := el; b.X < 0 || b.X+b.W > float32(w) {
				t.Errorf("width %d: %q is at %v, outside the window", w, name, b)
			}
		}
	}
}
