package lyrics

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// duet is made-up lyrics of two singers and a group, in the shape of
// TTML's agents: declared in the head, named by each paragraph, or by the
// division its paragraphs are in; and background vocals of their own.
const duet = `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata">
  <head><metadata>
    <ttm:agent type="person" xml:id="v1"><ttm:name type="full">Ada</ttm:name></ttm:agent>
    <ttm:agent type="person" xml:id="v2"/>
    <ttm:agent type="group" xml:id="v1000"/>
    <ttm:agent type="other" xml:id="v9"/>
  </metadata></head>
  <body><div>
    <p begin="1.000" end="3.000" ttm:agent="v1"><span begin="1.000" end="2.000">Paper</span> <span begin="2.000" end="3.000">kites</span><span ttm:role="x-bg"><span begin="2.500" end="3.000">(kites)</span></span></p>
    <p begin="4.000" end="6.000" ttm:agent="v2"><span begin="4.000" end="5.000">Over</span> <span begin="5.000" end="6.000">town</span></p>
  </div>
  <div ttm:agent="v1000">
    <p begin="7.000" end="9.000"><span ttm:role="x-bg"><span begin="7.000" end="7.500">oh</span></span> <span begin="7.500" end="8.000">all</span> <span begin="8.000" end="9.000">together</span><span ttm:role="x-bg"><span begin="8.500" end="9.000">yeah</span></span>, <span begin="9.000" end="9.500">now</span></p>
  </div></body></tt>`

// TestParseTTMLDuet reads who sings each line, the singers the lyrics
// declare, in their order, but one no line names, and the background
// vocals, each as the line's text has it, with its own words.
func TestParseTTMLDuet(t *testing.T) {
	l, err := ParseTTML(duet)
	if err != nil {
		t.Fatal(err)
	}
	wantSingers := []Singer{{ID: "v1", Kind: "person", Name: "Ada"}, {ID: "v2", Kind: "person"}, {ID: "v1000", Kind: "group"}}
	if !reflect.DeepEqual(l.Singers, wantSingers) {
		t.Errorf("singers = %+v, want %+v", l.Singers, wantSingers)
	}
	if len(l.Lines) != 3 {
		t.Fatalf("lines = %+v", l.Lines)
	}
	for i, want := range []string{"v1", "v2", "v1000"} {
		if got := l.Lines[i].Singer; got != want {
			t.Errorf("line %d sung by %q, want %q", i, got, want)
		}
	}
	first := l.Lines[0]
	if first.Text != "Paper kites (kites)" || len(first.Words) != 3 {
		t.Errorf("line 0 = %q, %+v", first.Text, first.Words)
	}
	if want := []Vocal{{Text: "(kites)", Words: []Word{{"(kites)", 2500, 3000}}}}; !reflect.DeepEqual(first.Background, want) {
		t.Errorf("line 0's background = %+v, want %+v", first.Background, want)
	}
	last := l.Lines[2]
	if last.Text != "(oh) all together (yeah), now" || len(last.Background) != 2 {
		t.Fatalf("line 2 = %q, background %+v", last.Text, last.Background)
	}
	if last.Background[0].Text != "(oh)" || last.Background[1].Text != "(yeah)" {
		t.Errorf("line 2's background = %+v", last.Background)
	}
	if w := last.Background[1].Words; len(w) != 1 || w[0] != (Word{"(yeah)", 8500, 9000}) {
		t.Errorf("line 2's second vocal's words = %+v", w)
	}
}

// TestParseTTMLOneSinger leaves out the singer of lyrics all sung by one,
// as most are: there is nobody to set apart.
func TestParseTTMLOneSinger(t *testing.T) {
	l, err := ParseTTML(richsync)
	if err != nil {
		t.Fatal(err)
	}
	if l.Singers != nil {
		t.Errorf("singers = %+v", l.Singers)
	}
	for i, line := range l.Lines {
		if line.Singer != "" {
			t.Errorf("line %d sung by %q", i, line.Singer)
		}
	}
	// The background vocals are there all the same.
	if b := l.Lines[2].Background; len(b) != 1 || b[0].Text != "(hey)" || len(b[0].Words) != 1 || b[0].Words[0].Text != "(hey)" {
		t.Errorf("line 2's background = %+v", b)
	}
}

// TestLead takes a line's background vocals out of its text, with the
// space before each, and their words out of its words, wherever they come.
func TestLead(t *testing.T) {
	l, err := ParseTTML(duet)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct {
		text  string
		words []string
	}{
		{"Paper kites", []string{"Paper", "kites"}},
		{"Over town", []string{"Over", "town"}},
		{"all together, now", []string{"all", "together", "now"}},
	} {
		text, words := l.Lines[i].Lead()
		var got []string
		for _, w := range words {
			got = append(got, w.Text)
			if !strings.Contains(text, w.Text) {
				t.Errorf("line %d's lead %q lacks its word %q", i, text, w.Text)
			}
		}
		if text != want.text || !reflect.DeepEqual(got, want.words) {
			t.Errorf("line %d's lead = %q, %q; want %q, %q", i, text, got, want.text, want.words)
		}
	}
	// A line whose text doesn't hold its vocal, as one edited, is as it is.
	odd := Line{Text: "Paper kites", Words: []Word{{"Paper", 0, 1}}, Background: []Vocal{{Text: "(kites)"}}}
	if text, words := odd.Lead(); text != odd.Text || len(words) != 1 {
		t.Errorf("a line without its vocal leads with %q, %+v", text, words)
	}
}

// TestShiftedBackground moves the background vocals' words with the
// line's, and leaves the lyrics it moved from as they were.
func TestShiftedBackground(t *testing.T) {
	l, err := ParseTTML(duet)
	if err != nil {
		t.Fatal(err)
	}
	moved := l.Shifted(2*time.Second, 1)
	if got := moved.Lines[0].Background[0].Words[0]; got.StartMs != 4500 || got.EndMs != 5000 {
		t.Errorf("the vocal's word moved to %+v", got)
	}
	if got := l.Lines[0].Background[0].Words[0]; got.StartMs != 2500 {
		t.Errorf("the lyrics moved from have the vocal's word at %+v", got)
	}
	if moved.Lines[1].Singer != "v2" || len(moved.Singers) != 3 {
		t.Errorf("moved lyrics lost their singers: %+v", moved)
	}
}

// TestDuetJSON gives plugins the singers and the background vocals as
// fields of their own, which lyrics without them leave out.
func TestDuetJSON(t *testing.T) {
	l, err := ParseTTML(duet)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"singers":[{"id":"v1","kind":"person","name":"Ada"}`, `"singer":"v2"`, `"background":[{"text":"(kites)","words":[{"text":"(kites)","startMs":2500,"endMs":3000}]}]`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the lyrics as JSON lack %s:\n%s", want, data)
		}
	}
	plain, err := json.Marshal(Plain("Paper kites", "LRCLIB"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "singer") || strings.Contains(string(plain), "background") {
		t.Errorf("plain lyrics as JSON: %s", plain)
	}
}
