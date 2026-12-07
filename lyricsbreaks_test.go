package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestBreakBefore finds the breaks in the singing longer than breakGap:
// from breakHold after the end of the words of the line before, its
// background vocals' with them, or from the song's start before the first
// line; a line timed line by line tells no end.
func TestBreakBefore(t *testing.T) {
	lines := []lyrics.Line{
		{TimeMs: 6000, Text: "Paper kites", Words: []lyrics.Word{word("Paper", 6000, 7000), word("kites", 7000, 8000)}},
		{TimeMs: 12500, Text: "Over town", Words: []lyrics.Word{word("Over", 12500, 13000), word("town", 13000, 14000), word("(town)", 13500, 15000)}},
		{TimeMs: 19500, Text: "Lanterns"},
		{TimeMs: 30000, Text: "Home"},
	}
	for i, want := range []struct {
		ok       bool
		from, to time.Duration
	}{
		{true, 0, 6 * time.Second},
		{true, 9 * time.Second, 12500 * time.Millisecond},
		{true, 16 * time.Second, 19500 * time.Millisecond},
		{false, 0, 0},
	} {
		b, ok := breakBefore(lines, i)
		if ok != want.ok || ok && (b.before != i || b.from != want.from || b.to != want.to) {
			t.Errorf("the break before line %d is %+v (%v), want %+v", i, b, ok, want)
		}
	}
	// 4 seconds is no break.
	if _, ok := breakBefore([]lyrics.Line{{TimeMs: 4000, Text: "Soon"}}, 0); ok {
		t.Error("a break of 4 seconds shows its dots")
	}
}

// TestLyricsBreak shows a break's dots under the line sung, once its words
// end, and the line goes out as one sung; before the first line, the dots
// show over it.
func TestLyricsBreak(t *testing.T) {
	lines := []lyrics.Line{
		{TimeMs: 6000, Text: "Paper kites", Words: []lyrics.Word{word("Paper", 6000, 7000), word("kites", 7000, 8000)}},
		{TimeMs: 20000, Text: "Over town", Words: []lyrics.Word{word("Over", 20000, 21000), word("town", 21000, 22000)}},
	}
	s, tt := sungIn(t, "en", lines, 2*time.Second)
	at := func(pos time.Duration) {
		t.Helper()
		s.p.Time(pos, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == pos })
		tt.Frame()
	}
	// How far the next line is from the first.
	apart := func() float32 { return lineAt(t, tt, "Over town").Y - lineAt(t, tt, "Paper kites").Y }
	intro, introApart := lineAt(t, tt, "Paper kites"), apart()
	at(7 * time.Second)
	sung, sungApart := lineAt(t, tt, "Paper kites"), apart()
	if intro.Y < sung.Y+6 || introApart > sungApart+1 {
		t.Errorf("before the first line, it is at %v, and %v as it's sung: no dots over it", intro.Y, sung.Y)
	}
	if !firstWordLit(t, s, tt, "Paper kites", "Paper") {
		t.Error("the line sung isn't lit")
	}
	at(12 * time.Second)
	if restApart := apart(); restApart < sungApart+6 {
		t.Errorf("in the break, the next line is %v under the line sung, as it's sung %v: no dots between them", restApart, sungApart)
	}
	if lineLit(t, s, tt, "Paper kites") {
		t.Error("in the break, the line sung is still lit")
	}
	at(20 * time.Second)
	if a := apart(); a > sungApart+1 {
		t.Errorf("once the next line is sung, it is %v under the line before, the dots still between them", a)
	}
}
