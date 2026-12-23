package main

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestMessageParts splits a message said with marked parts back into its
// own words and its parts, in the order the message puts them.
func TestMessageParts(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want string
	}{
		{"You played " + mark(0, "3 tracks") + " for " + mark(1, "12 min") + ".", `[{You played  -1} {3 tracks 0} { for  -1} {12 min 1} {. -1}]`},
		// A translation may put the parts first, last or the other way
		// round.
		{mark(1, "12 min") + "、" + mark(0, "3 tracks"), `[{12 min 1} {、 -1} {3 tracks 0}]`},
		{"plain", `[{plain -1}]`},
		// A value that holds markers can't start a part of its own.
		{"x " + mark(0, "a"+string(rune(markStart+1))+"b"+string(rune(markEnd))), `[{x  -1} {ab 0}]`},
	} {
		if got := fmt.Sprint(messageParts(tc.msg)); got != tc.want {
			t.Errorf("messageParts(%q) = %s, want %s", tc.msg, got, tc.want)
		}
	}
}

// TestSpansOf gives the message's own words the base span and each part
// its own, with the same size and weight.
func TestSpansOf(t *testing.T) {
	base, bold := ui.Span{Style: s.Of(s.FontSize(20), s.FontWeight(300))}, ui.Span{Style: s.Of(s.FontSize(20), s.FontWeight(400))}
	got := spansOf("In 2025 you played "+mark(0, "3 tracks")+" for "+mark(1, "12 minutes")+".", base, bold, bold)
	want := []ui.Span{{Text: "In 2025 you played ", Style: s.Of(s.FontSize(20), s.FontWeight(300))}, {Text: "3 tracks", Style: s.Of(s.FontSize(20), s.FontWeight(400))},
		{Text: " for ", Style: s.Of(s.FontSize(20), s.FontWeight(300))}, {Text: "12 minutes", Style: s.Of(s.FontSize(20), s.FontWeight(400))}, {Text: ".", Style: s.Of(s.FontSize(20), s.FontWeight(300))}}
	// A style tells what it sets only as it's laid out: two of the same are
	// told by what they were made of.
	if len(got) != len(want) {
		t.Fatalf("spans %+v, want %+v", got, want)
	}
	for i, sp := range got {
		wants := base
		if i%2 == 1 {
			wants = bold
		}
		if sp.Text != want[i].Text || sp.Style != wants.Style {
			t.Errorf("span %d is %+v, want %q with %+v", i, sp, want[i].Text, wants.Style)
		}
	}
}
