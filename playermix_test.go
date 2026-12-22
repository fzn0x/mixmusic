package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// automixState is a state playing a, which blends into b as plan has it.
func automixState(plan automix.Plan, measured bool) player.State {
	a := media.Track{ID: "yt:a", Title: "A", DurationMs: 200000}
	b := media.Track{ID: "yt:b", Title: "B", DurationMs: 200000}
	return player.State{
		Queue:    []player.Item{{UID: "1", Track: a}, {UID: "2", Track: b}},
		Index:    0,
		Position: 150 * time.Second,
		Duration: 200 * time.Second,
		Mix:      &player.Mix{Plan: plan, UID: "1", Measured: measured, Tempo: 124},
	}
}

func TestMixMark(t *testing.T) {
	plan := automix.Plan{Kind: automix.Matched, Out: 183 * time.Second, Beat: 484 * time.Millisecond, Beats: 32}
	st := automixState(plan, true)
	if got := automixMark(st); got != plan.Out {
		t.Errorf("marked at %v, want %v", got, plan.Out)
	}
	// Not both measured, Automix off, or another entry's: no mark.
	for _, st := range []player.State{
		automixState(plan, false),
		automixState(automix.Plan{Why: automix.AutomixOff, Out: 183 * time.Second}, true),
		func() player.State { st := automixState(plan, true); st.Index = 1; return st }(),
	} {
		if got := automixMark(st); got != 0 {
			t.Errorf("marked at %v", got)
		}
	}
	m := seekMarks{mix: plan.Out}
	if tip, ok := m.at(183.0/200, 200*time.Second, 0.01); !ok || tip != locales.SeekMixTip("3:03") {
		t.Errorf("the mark tells %q, %v", tip, ok)
	}
}

func TestMixRows(t *testing.T) {
	plan := automix.Plan{Kind: automix.Matched, Out: 183 * time.Second, Beats: 32}
	s := &shell{}
	s.setPlay(automixState(plan, true))
	rows := s.automixRows(s.st.Queue[0].Track)
	if len(rows) != 2 || rows[0].value != locales.TrackInfoTempoValue(124) || rows[1].value != locales.TrackInfoMixMatched("3:03", 8) {
		t.Errorf("rows %+v", rows)
	}
	if rows := s.automixRows(s.st.Queue[1].Track); rows != nil {
		t.Errorf("the next track has rows %+v", rows)
	}
	s.setPlay(automixState(automix.Plan{Kind: automix.OnBeat, Why: automix.TempoApart, Out: 190 * time.Second}, true))
	rows = s.automixRows(s.st.Queue[0].Track)
	if n := len(rows); n != 3 || rows[1].value != locales.TrackInfoMixOnBeat("3:10") || rows[2].value != locales.TrackInfoMixWhyApart() {
		t.Errorf("rows %+v", rows)
	}
	s.setPlay(automixState(automix.Plan{Kind: automix.Fade, Why: automix.Unmeasured, Out: 194 * time.Second, Fade: 6 * time.Second}, false))
	rows = s.automixRows(s.st.Queue[0].Track)
	if rows[1].value != locales.TrackInfoMixFade("3:14", 6) || rows[2].value != locales.TrackInfoMixWhyUnmeasured() {
		t.Errorf("rows %+v", rows)
	}
	for why := automix.Unmeasured; why <= automix.NoRoom; why++ {
		if automixWhy(why) == "" {
			t.Errorf("no words for %d", why)
		}
	}
}
