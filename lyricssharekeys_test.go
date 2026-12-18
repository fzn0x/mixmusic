package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestLyricsShareByKeys reaches a line by the keyboard while lines are
// chosen to share, and chooses it with Enter, as a TV's remote does with
// OK (#1299).
func TestLyricsShareByKeys(t *testing.T) {
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Source: "LRCLIB",
		Lines: []lyrics.Line{{Text: "Paper kites"}, {Text: "Over the river"}, {Text: "Under the bridge"}}}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	tt.Frame()
	click(t, s, tt, "share lines")
	for i := 0; i < 200 && !tt.Focused("Over the river"); i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !tt.Focused("Over the river") {
		t.Fatal("no key reaches a line while lines are chosen to share")
	}
	tt.Key(0, ui.KeyEnter)
	s.drain()
	tt.Frame()
	if got := s.lyricPick.chosen(); !slices.Equal(got, []string{"Over the river"}) {
		t.Errorf("Enter on a line chose %q", got)
	}
}
