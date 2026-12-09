package lyrics

import (
	"reflect"
	"testing"
)

// TestTagText writes synced lyrics as LRC lines without their words'
// times, and plain lyrics a line each, the blank ends trimmed.
func TestTagText(t *testing.T) {
	l := Lyrics{Synced: true, Lines: []Line{
		{TimeMs: 1500, Text: "Paper lanterns", Words: []Word{{"Paper", 1500, 2000}, {"lanterns", 2000, 2500}}},
		{TimeMs: 61230, Text: "Over the bay"},
	}, Translation: &Translation{To: "en", Lines: []TranslatedLine{{Text: "a"}, {Text: "b"}}}}
	if got, want := l.TagText(), "[00:01.50]Paper lanterns\n[01:01.23]Over the bay\n"; got != want {
		t.Errorf("TagText %q, want %q", got, want)
	}
	if got, want := l.FileLRC(), "[00:01.50]<00:01.50>Paper <00:02.00>lanterns\n[01:01.23]Over the bay\n"; got != want {
		t.Errorf("FileLRC %q, want %q", got, want)
	}
	if got, want := l.PlainText(), "Paper lanterns\nOver the bay\n"; got != want {
		t.Errorf("PlainText %q, want %q", got, want)
	}
	p := Plain("\nPaper kites\n\nOver the river\n\n", "LRCLIB")
	if got, want := p.TagText(), "Paper kites\n\nOver the river\n"; got != want {
		t.Errorf("plain TagText %q, want %q", got, want)
	}
	if got := (Lyrics{Instrumental: true}).TagText(); got != "" {
		t.Errorf("instrumental TagText %q, want none", got)
	}
	if got := Plain("  \n ", "x").FileLRC(); got != "" {
		t.Errorf("blank FileLRC %q, want none", got)
	}
}

// TestWithout leaves lines that start in a span out and moves the times
// after it earlier by its length, words and translation with them.
func TestWithout(t *testing.T) {
	l := Lyrics{Synced: true, Lines: []Line{
		{TimeMs: 1000, Text: "one"},
		{TimeMs: 5000, Text: "two"},
		{TimeMs: 9000, Text: "three", Words: []Word{{"three", 9000, 9500}}},
		{TimeMs: 15000, Text: "four"},
	}, Translation: &Translation{To: "en", Lines: []TranslatedLine{{Text: "1"}, {Text: "2"}, {Text: "3"}, {Text: "4"}}}}
	got := l.Without([]Span{{4000, 8000}, {12000, 14000}})
	var times []int
	var texts []string
	for _, line := range got.Lines {
		times, texts = append(times, line.TimeMs), append(texts, line.Text)
	}
	if want := []int{1000, 5000, 11000}; !reflect.DeepEqual(times, want) {
		t.Errorf("times %v, want %v", times, want)
	}
	if want := []string{"one", "three", "four"}; !reflect.DeepEqual(texts, want) {
		t.Errorf("texts %v, want %v", texts, want)
	}
	if w := got.Lines[1].Words[0]; w.StartMs != 5000 || w.EndMs != 5500 {
		t.Errorf("word %+v, want 5000 to 5500", w)
	}
	if tr := got.Translation.Lines; len(tr) != 3 || tr[1].Text != "3" {
		t.Errorf("translation %v follows its lines", tr)
	}
	if l.Lines[1].TimeMs != 5000 || len(l.Lines) != 4 {
		t.Errorf("the lyrics cut were changed")
	}
	// A span to the end leaves out all that follows; overlaps join.
	end := l.Without([]Span{{10000, 1 << 30}, {9000, 12000}, {0, 0}})
	if len(end.Lines) != 2 {
		t.Errorf("a span to the end left %d lines, want 2", len(end.Lines))
	}
	plain := Plain("a\nb", "x")
	if got := plain.Without([]Span{{0, 1000}}); !reflect.DeepEqual(got, plain) {
		t.Errorf("plain lyrics changed: %+v", got)
	}
}
