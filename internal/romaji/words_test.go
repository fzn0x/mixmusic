package romaji

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestWords writes the words of lines synced word by word in romaji, each
// as the part of the line's romaji it became: words of the dictionary
// whole, kana a kana at a time, and a word that is part of one of the
// dictionary its share of it.
func TestWords(t *testing.T) {
	r := testRomanizer(t)
	for _, c := range []struct {
		in    string
		words []string
		line  string
		want  []string
	}{
		{"今日は良い天気", []string{"今日", "は", "良い", "天気"}, "kyō wa yoi tenki", []string{"kyō", "wa", "yoi", "tenki"}},
		{"君の名前", []string{"君", "の", "名", "前"}, "kimi no namae", []string{"kimi", "no", "na", "mae"}},
		{"きみのなまえ", []string{"き", "み", "の", "な", "ま", "え"}, "", nil},
		{"Hello 世界", []string{"Hello", "世界"}, "Hello sekai", []string{"Hello", "sekai"}},
		{"愛してる、baby", []string{"愛", "し", "て", "る、", "baby"}, "aishiteru, baby", nil},
	} {
		line, words := r.Words(c.in, c.words)
		if c.line != "" && line != c.line {
			t.Errorf("%q in romaji is %q, want %q", c.in, line, c.line)
		}
		if line != r.Line(c.in) {
			t.Errorf("%q word by word is %q, but line by line %q", c.in, line, r.Line(c.in))
		}
		if len(words) != len(c.words) {
			t.Fatalf("%q's words are %q", c.in, words)
		}
		if c.want != nil && !reflect.DeepEqual(words, c.want) {
			t.Errorf("%q's words in romaji are %q, want %q", c.in, words, c.want)
		}
		// Each is found in the line after the one before, as the lyrics view
		// lights them.
		from := 0
		for _, w := range words {
			at := strings.Index(line[from:], w)
			if at < 0 {
				t.Errorf("%q's word %q isn't in %q after %d", c.in, w, line, from)
				break
			}
			from += at + len(w)
		}
		if strings.Join(words, "") == "" {
			t.Errorf("%q's words are all empty", c.in)
		}
	}
}

// TestWordsKana writes words in romaji without the dictionary: kana a kana
// at a time, kanji as they are.
func TestWordsKana(t *testing.T) {
	line, words := KanaWords("きみの名前", []string{"き", "み", "の", "名前"})
	if want := []string{"ki", "mi", "no", "名前"}; !reflect.DeepEqual(words, want) {
		t.Errorf("words = %q in %q, want %q", words, line, want)
	}
	// A word the line doesn't hold leaves the line lit as a whole.
	if _, words := KanaWords("きみの名前", []string{"き", "だれ"}); words != nil {
		t.Errorf("words of a word not in the line = %q", words)
	}
	// A line with nothing Japanese in it has no romaji.
	if line, words := KanaWords("hello", []string{"hello"}); line != "" || words != nil {
		t.Errorf("hello = %q, %q", line, words)
	}
}

// TestRomanizeWords writes the words of the lines synced word by word, and
// none of the others.
func TestRomanizeWords(t *testing.T) {
	data, err := os.ReadFile(moduleDictionary(t))
	if err != nil {
		t.Fatal(err)
	}
	d := NewDictionary(t.TempDir(), "MixMusic/test")
	if err := os.WriteFile(d.path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out := d.RomanizeWords([]string{"きみの名前", "hello", "愛してる"}, [][]string{{"き", "み", "の", "名前"}, {"hello"}})
	if len(out.Words) != 3 || out.Words[1] != nil || out.Words[2] != nil || len(out.Words[0]) != 4 {
		t.Errorf("words = %q", out.Words)
	}
	if out.Words[0][0] != "ki" {
		t.Errorf("line 0's words = %q", out.Words[0])
	}
}
