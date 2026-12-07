package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// vocalLines are made-up lyrics synced word by word whose first line has a
// background vocal, as TTML's spans of the role x-bg give them.
var vocalLines = []lyrics.Line{
	{TimeMs: 1000, Text: "Paper kites (kites)", Words: []lyrics.Word{word("Paper", 1000, 2000), word("kites", 2000, 3000), word("(kites)", 2500, 3500)},
		Background: []lyrics.Vocal{{Text: "(kites)", Words: []lyrics.Word{word("(kites)", 2500, 3500)}}}},
	{TimeMs: 5000, Text: "Over town", Words: []lyrics.Word{word("Over", 5000, 6000), word("town", 6000, 7000)}},
}

// TestVocalRow shows a line's background vocals in a row of their own,
// under it, smaller, in the panel.
func TestVocalRow(t *testing.T) {
	s, tt := sungIn(t, "en", vocalLines, 2600*time.Millisecond)
	lead, vocal := lineAt(t, tt, "Paper kites"), lineAt(t, tt, "(kites)")
	if vocal.Y < lead.Y+lead.H-1 {
		t.Errorf("the vocals are at %v, the line at %v to %v", vocal.Y, lead.Y, lead.Y+lead.H)
	}
	if vocal.H >= lead.H {
		t.Errorf("the vocals are %v high, as large as the line, %v", vocal.H, lead.H)
	}
	if tt.HasText("Paper kites (kites)") {
		t.Error("the panel shows the vocals in the line too")
	}
	if !firstWordLit(t, s, tt, "Paper kites", "Paper") {
		t.Error("the line sung isn't lit")
	}
}

// firstWordLit tells whether the first word of the line text, sung,
// shows lit, as lit reads a word: the glyphs' colour, fringes and all,
// rather than a count of pixels of the accent, which a line half sung
// tips the other way with Linux's fonts.
func firstWordLit(t *testing.T, s *shell, tt *ui.Tester, text, first string) bool {
	t.Helper()
	return lit(t, s, tt.Image(), wordsAt(t, s, tt, text, first)[0], first)
}

// TestLeadOf splits a line into its lead and its background vocals only
// when it shows its own words.
func TestLeadOf(t *testing.T) {
	line := vocalLines[0]
	text, words, v := leadOf(line, line.Text, line.Words)
	if text != "Paper kites" || len(words) != 2 || v == nil || v.text != "(kites)" || len(v.words) != 1 {
		t.Errorf("the line splits into %q, %+v and %+v", text, words, v)
	}
	if text, words, v := leadOf(line, line.Text, nil); text != "Paper kites" || words != nil || v == nil {
		t.Errorf("a line not sung splits into %q, %+v and %+v", text, words, v)
	}
	if text, _, v := leadOf(line, "paper kites (kites)", nil); text != "paper kites (kites)" || v != nil {
		t.Errorf("a line shown otherwise splits into %q and %+v", text, v)
	}
	if text, _, v := leadOf(vocalLines[1], vocalLines[1].Text, nil); text != "Over town" || v != nil {
		t.Errorf("a line without vocals splits into %q and %+v", text, v)
	}
}

// TestTimedRomaji times the romaji of a line's words with their own times:
// a word whose romaji went with the next's is sung with the word before
// it, or after it, the first.
func TestTimedRomaji(t *testing.T) {
	line := lyrics.Line{TimeMs: 1000, Text: "今日は", Words: []lyrics.Word{word("今", 1000, 1200), word("日", 1200, 1400), word("は", 1400, 1600)}}
	if got, want := timedRomaji(line, []string{"kyō", "", "wa"}), []lyrics.Word{word("kyō", 1000, 1400), word("wa", 1400, 1600)}; !reflect.DeepEqual(got, want) {
		t.Errorf("romaji words = %+v, want %+v", got, want)
	}
	if got, want := timedRomaji(line, []string{"", "kyō", "wa"}), []lyrics.Word{word("kyō", 1000, 1400), word("wa", 1400, 1600)}; !reflect.DeepEqual(got, want) {
		t.Errorf("romaji words = %+v, want %+v", got, want)
	}
	if got := timedRomaji(line, []string{"kyō"}); got != nil {
		t.Errorf("romaji of other words = %+v", got)
	}
}

// TestRomajiWordsLight lights the romaji under a Japanese line word by
// word, and the romaji in its place too.
func TestRomajiWordsLight(t *testing.T) {
	line := lyrics.Line{TimeMs: 1000, Text: "きみの声", Words: []lyrics.Word{word("き", 1000, 1200), word("み", 1200, 1400), word("の", 1400, 1600), word("声", 1600, 2000)}}
	x := lyricsExtra{ja: true, romanize: settings.RomanizeUnder, romaji: []string{"kimino koe"}, romajiWords: [][]string{{"ki", "mi", "no", "koe"}}}
	text, roman, _ := x.line(0, line.Text)
	shown, under := x.words(0, line, text, roman)
	if want := []lyrics.Word{word("ki", 1000, 1200), word("mi", 1200, 1400), word("no", 1400, 1600), word("koe", 1600, 2000)}; !reflect.DeepEqual(under, want) || len(shown) != 4 || shown[0].Text != "き" {
		t.Errorf("under: %+v; shown: %+v", under, shown)
	}
	x.romanize = settings.RomanizeOnly
	text, roman, _ = x.line(0, line.Text)
	if shown, under := x.words(0, line, text, roman); len(shown) != 4 || shown[3].Text != "koe" || under != nil {
		t.Errorf("romaji only: shown %+v, under %+v", shown, under)
	}
}
