package lyrics

import (
	"reflect"
	"testing"
)

// TestChecked holds lyrics from outside MixMusic to what its own sources
// give: credited to the source, synced only when they can be followed in
// time, in the order of their times, and their words timed only where
// their lines hold them.
func TestChecked(t *testing.T) {
	in := Lyrics{Synced: true, Source: "Someone else", SourceURL: "https://example.com/song", By: " Ann ", ByURL: "javascript:alert(1)",
		Language: "ja", Lines: []Line{
			{TimeMs: 4000, Text: " Second line ", Words: []Word{{Text: "Second", StartMs: 4000, EndMs: 4500}, {Text: "line", StartMs: 4500, EndMs: 5000}}},
			{TimeMs: -20, Text: "First", Words: []Word{{Text: "Furst", StartMs: 0, EndMs: 900}}},
			{TimeMs: 2000, Text: "Middle", Words: []Word{{Text: "Middle", StartMs: 2500, EndMs: 2000}}},
		},
		Translation: &Translation{From: "ja", To: "en", Lines: []TranslatedLine{{Text: "two"}, {Text: "one"}, {Text: "mid"}}},
	}
	got, ok := Checked(in, "Archive")
	want := Lyrics{Synced: true, Source: "Archive", SourceURL: "https://example.com/song", By: "Ann", Language: "ja", Lines: []Line{
		{TimeMs: 0, Text: "First"},
		{TimeMs: 2000, Text: "Middle"},
		{TimeMs: 4000, Text: "Second line", Words: []Word{{Text: "Second", StartMs: 4000, EndMs: 4500}, {Text: "line", StartMs: 4500, EndMs: 5000}}},
	}, Translation: &Translation{From: "ja", To: "en", Lines: []TranslatedLine{{Text: "one"}, {Text: "mid"}, {Text: "two"}}}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("checked to\n%+v, %v; want\n%+v", got, ok, want)
	}
}

// TestCheckedPlain makes lyrics plain that can't be followed in time
// (#277), keeps plain ones as they come, and finds none in lyrics of no
// words, but an instrumental track's.
func TestCheckedPlain(t *testing.T) {
	one := Lyrics{Synced: true, Lines: []Line{{TimeMs: 0, Text: "probe"}, {TimeMs: 0, Text: "again"}}}
	if got, ok := Checked(one, "X"); !ok || got.Synced || got.Lines[0].TimeMs != 0 || got.Lines[1].Text != "again" {
		t.Errorf("lines all at one time: %+v, %v", got, ok)
	}
	plain := Lyrics{Lines: []Line{{TimeMs: 9000, Text: "b", Words: []Word{{Text: "b", StartMs: 1, EndMs: 2}}}, {TimeMs: 1000, Text: "a"}}}
	if got, ok := Checked(plain, "X"); !ok || got.Synced || got.Lines[0].Text != "b" || got.Lines[0].TimeMs != 0 || got.Lines[0].Words != nil {
		t.Errorf("plain lyrics: %+v, %v", got, ok)
	}
	if _, ok := Checked(Lyrics{Synced: true, Lines: []Line{{TimeMs: 5, Text: "  "}}}, "X"); ok {
		t.Error("lyrics of no words found")
	}
	if got, ok := Checked(Lyrics{Instrumental: true}, "X"); !ok || !got.Instrumental || got.Lines == nil || got.Source != "X" {
		t.Errorf("an instrumental track: %+v, %v", got, ok)
	}
	// A translation of another number of lines doesn't pair with them.
	tr := Lyrics{Lines: []Line{{Text: "a"}, {Text: "b"}}, Translation: &Translation{Lines: []TranslatedLine{{Text: "x"}}}}
	if got, _ := Checked(tr, "X"); got.Translation != nil {
		t.Errorf("a translation of one line for two: %+v", got.Translation)
	}
}
