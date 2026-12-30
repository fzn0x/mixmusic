package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/locales"
)

// TestLoopMixRows names a loop mix in Track info, with its loop's bars and
// the blend's, and how far Match keys moves the pitch (#653).
func TestLoopMixRows(t *testing.T) {
	plan := automix.Plan{Kind: automix.Loops, Out: 150 * time.Second, Beat: 500 * time.Millisecond, Beats: 80,
		Loop: automix.Loop{Bars: 4, NextBars: 2, Glide: 12}, Shift: -1}
	s := &shell{}
	s.setPlay(automixState(plan, true))
	rows := s.automixRows(s.st.Queue[0].Track)
	if len(rows) != 3 || rows[1].value != locales.TrackInfoMixLoops("2:30", 4, 20) || rows[2].value != locales.TrackInfoMixKeys("down", 1) {
		t.Errorf("rows %+v", rows)
	}
	if got := automixKeys(2); got != locales.TrackInfoMixKeys("up", 2) {
		t.Errorf("two up: %q", got)
	}
	if got := automixMark(s.st); got != plan.Out {
		t.Errorf("marked at %v, want %v", got, plan.Out)
	}
}
