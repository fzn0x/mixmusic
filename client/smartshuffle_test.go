package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSmartShuffleShows marks a song Smart Shuffle mixed into the queue,
// as screen readers read it too, and keeps the shuffle button's name.
func TestSmartShuffleShows(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/now-playing")
	s.showPanel(panelQueue)
	drain(s)
	tt.Advance(time.Second)
	if _, ok := tt.Find(locales.PlayerShuffle()); !ok {
		t.Fatalf("no button named %q", locales.PlayerShuffle())
	}
	s.setPref(func(set *settings.Settings) { set.SmartShuffle = true })
	drain(s)
	tt.Advance(time.Second)
	if _, ok := tt.Find(locales.PlayerShuffle()); !ok {
		t.Errorf("with Smart Shuffle on, no button named %q", locales.PlayerShuffle())
	}

	s.editPlay(func(st *player.State) {
		st.Queue = slices.Clone(st.Queue)
		st.Queue[2].Suggested = true
	})
	drain(s)
	tt.Advance(time.Second)
	want := locales.PanelSuggestedLine(names(testTracks[2].Artists))
	if !tt.HasText(want) {
		t.Errorf("the queue doesn't tell %q: %q", want, tt.Texts())
	}
	read := false
	for _, a := range tt.AccessAll() {
		if a.Name != "" && strings.Contains(a.Name, want) {
			read = true
		}
	}
	if !read {
		t.Errorf("screen readers aren't told %q", want)
	}
}
