package discord

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// TestWireButtons gives Discord two buttons at most, of labels it takes,
// each opening a web page: a button that would open anything else, or
// with no label, is left out.
func TestWireButtons(t *testing.T) {
	cases := []struct {
		name string
		in   []Button
		want string
	}{
		{"none", nil, `{"type":2}`},
		{"one", []Button{{"Listen on Spotify", "https://open.spotify.com/track/1"}},
			`{"type":2,"buttons":[{"label":"Listen on Spotify","url":"https://open.spotify.com/track/1"}]}`},
		{"the first two", []Button{{"A", "https://a.example/"}, {"B", "http://b.example/"}, {"C", "https://c.example/"}},
			`{"type":2,"buttons":[{"label":"A","url":"https://a.example/"},{"label":"B","url":"http://b.example/"}]}`},
		{"long label", []Button{{strings.Repeat("l", 40), "https://a.example/"}},
			`{"type":2,"buttons":[{"label":"` + strings.Repeat("l", 31) + `…","url":"https://a.example/"}]}`},
		{"not the web", []Button{{"Open", "file:///C:/song.mp3"}, {"Listen", " https://a.example/ "}},
			`{"type":2,"buttons":[{"label":"Listen","url":"https://a.example/"}]}`},
		{"no label", []Button{{"  ", "https://a.example/"}}, `{"type":2}`},
		{"no host", []Button{{"Half typed", "https://"}, {"No host", "http:///a"}}, `{"type":2}`},
		{"long URL", []Button{{"Listen", "https://a.example/" + strings.Repeat("a", 500)}}, `{"type":2}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(Activity{Type: Listening, Buttons: c.in}.wire())
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s\nwant %s", c.name, b, c.want)
		}
	}
}

func TestFit(t *testing.T) {
	a127 := strings.Repeat("a", 127)
	cases := []struct{ in, want string }{
		{"", ""},
		{"   ", ""},
		{"A", "A "},
		{" A ", "A "},
		{"Ab", "Ab"},
		{"界", "界 "},
		{"🎵", "🎵"}, // two UTF-16 code units, as Discord counts
		{strings.Repeat("a", 128), strings.Repeat("a", 128)},
		{strings.Repeat("a", 129), a127 + "…"},
		{strings.Repeat("界", 200), strings.Repeat("界", 127) + "…"},
		{strings.Repeat("🎵", 64), strings.Repeat("🎵", 64)},
		{strings.Repeat("🎵", 65), strings.Repeat("🎵", 63) + "…"},
		{strings.Repeat("a", 126) + " bcd", strings.Repeat("a", 126) + "…"},
	}
	for _, c := range cases {
		got := fit(c.in, utf16.RuneLen)
		if got != c.want {
			t.Errorf("fit(%q) = %q, want %q", c.in, got, c.want)
		}
		if n := lenBy(got, utf16.RuneLen); got != "" && (n < minText || n > maxText) {
			t.Errorf("fit(%q) is %d long", c.in, n)
		}
	}
}

// TestFittedBytes fits a phone's texts to 128 bytes of UTF-8, as Discord's
// Social SDK counts them (#1886): it refused the whole status for the 162
// bytes of a title 100 characters long, as it does here for a cover's address
// and not for a button's label. A computer's texts stay at 128 characters.
func TestFittedBytes(t *testing.T) {
	zh := func(n int) string { return strings.Repeat("界", n) }
	title := "FULL ver. | «仙逆» - 掌緣生滅 | 顛覆這命運 逆行在仙境 為妳喚散天邊匯聚的驟雨 | Renegade Immortal | ED OST | 楊丁子 | EP24 | CHT cc"
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"界", "界 "},
		{zh(42), zh(42)},
		{zh(43), zh(41) + "…"},
		{zh(42) + "ab", zh(42) + "ab"},
		{zh(42) + "abc", zh(41) + "…"},
		{strings.Repeat("a", 128), strings.Repeat("a", 128)},
		{strings.Repeat("a", 129), strings.Repeat("a", 125) + "…"},
		{strings.Repeat("ж", 64), strings.Repeat("ж", 64)},
		{strings.Repeat("ж", 65), strings.Repeat("ж", 62) + "…"},
		{strings.Repeat("🎵", 32), strings.Repeat("🎵", 32)},
		{strings.Repeat("🎵", 33), strings.Repeat("🎵", 31) + "…"},
		{title, "FULL ver. | «仙逆» - 掌緣生滅 | 顛覆這命運 逆行在仙境 為妳喚散天邊匯聚的驟雨 | Renegade Immortal…"},
	} {
		a := Activity{Name: c.in, Details: c.in, State: c.in, LargeText: c.in, SmallText: c.in, LargeImage: "a", SmallImage: "b"}
		f := a.Fitted()
		for field, got := range map[string]string{"name": f.Name, "details": f.Details, "state": f.State, "large text": f.LargeText, "small text": f.SmallText} {
			if got != c.want {
				t.Errorf("the %s of %q is %q, want %q", field, c.in, got, c.want)
			}
			if len(got) > maxText {
				t.Errorf("the %s of %q is %d bytes long", field, c.in, len(got))
			}
		}
		if w := a.wire(); lenBy(c.in, utf16.RuneLen) <= maxText && len(c.in) > 6 && w.Details != c.in {
			t.Errorf("a computer's title is %q, want all of %q", w.Details, c.in)
		}
	}
	label := strings.Repeat("ж", maxLabel)
	f := Activity{LargeImage: "https://a.example/" + zh(80), SmallImage: "https://a.example/" + zh(79), Buttons: []Button{{label, "https://a.example/"}}}.Fitted()
	if f.LargeImage != "" || f.SmallImage == "" || len(f.Buttons) != 1 || f.Buttons[0].Label != label {
		t.Errorf("the pictures and the button are %+v", f)
	}
}

func TestWire(t *testing.T) {
	end := time.UnixMilli(1_700_000_180_000)
	cases := []struct {
		name string
		in   Activity
		want string
	}{
		{"empty", Activity{}, `{"type":0}`},
		{"short and long", Activity{Type: Listening, Details: "X", State: strings.Repeat("b", 200)},
			`{"type":2,"details":"X ","state":"` + strings.Repeat("b", 127) + `…"}`},
		{"end only", Activity{Type: Listening, Details: "Song", End: end},
			`{"type":2,"details":"Song","timestamps":{"end":1700000180000}}`},
		{"image only", Activity{Type: Listening, LargeImage: "https://example.com/a.jpg"},
			`{"type":2,"assets":{"large_image":"https://example.com/a.jpg"}}`},
		{"image too long", Activity{Type: Listening, LargeImage: "https://example.com/" + strings.Repeat("a", 300)},
			`{"type":2}`},
		{"album fitted", Activity{Type: Listening, LargeText: "Z"},
			`{"type":2,"assets":{"large_text":"Z "}}`},
		{"artists in the member list", Activity{Type: Listening, State: "Tame Impala", StatusDisplay: ShowState},
			`{"type":2,"status_display_type":1,"state":"Tame Impala"}`},
		{"custom name", Activity{Type: Listening, Name: "Let It Happen", Details: "Let It Happen"},
			`{"type":2,"name":"Let It Happen","details":"Let It Happen"}`},
		{"short name padded", Activity{Type: Listening, Name: "X"},
			`{"type":2,"name":"X "}`},
		{"whitespace name omitted", Activity{Type: Listening, Name: "   ", Details: "Let It Happen"},
			`{"type":2,"details":"Let It Happen"}`},
		{"long name cut", Activity{Type: Listening, Name: strings.Repeat("n", 200)},
			`{"type":2,"name":"` + strings.Repeat("n", 127) + `…"}`},
		{"title in the member list", Activity{Type: Listening, Details: "Let It Happen", StatusDisplay: ShowDetails},
			`{"type":2,"status_display_type":2,"details":"Let It Happen"}`},
		{"empty details falls back in the member list", Activity{Type: Listening, State: "Tame Impala", StatusDisplay: ShowDetails},
			`{"type":2,"state":"Tame Impala"}`},
		{"nothing to show in the member list", Activity{Type: Listening, Details: "Song", StatusDisplay: ShowState},
			`{"type":2,"details":"Song"}`},
		{"badge", Activity{Type: Listening, LargeImage: "https://example.com/a.jpg", SmallImage: " https://example.com/b.png ", SmallText: "Spotify"},
			`{"type":2,"assets":{"large_image":"https://example.com/a.jpg","small_image":"https://example.com/b.png","small_text":"Spotify"}}`},
		{"badge too long", Activity{Type: Listening, SmallImage: "https://example.com/" + strings.Repeat("a", 300), SmallText: "P"},
			`{"type":2,"assets":{"small_text":"P "}}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.in.wire())
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s\nwant %s", c.name, b, c.want)
		}
	}
}

// TestFitted gives the Social SDK of phones what SetActivity sends a
// computer's Discord (#1151), but for a long title, cut sooner (#1886):
// fitting it again changes nothing, and it keeps what Discord takes and
// leaves out the rest.
func TestFitted(t *testing.T) {
	start, end := time.UnixMilli(1_700_000_000_000), time.UnixMilli(1_700_000_180_000)
	a := Activity{
		Type: Listening, Name: " X ", Details: strings.Repeat("d", 200), State: "", StatusDisplay: ShowState,
		Start: start, End: end,
		LargeImage: " https://example.com/a.jpg ", LargeText: "Album", SmallImage: "https://example.com/" + strings.Repeat("a", 300), SmallText: "Y",
		Buttons: []Button{{"Open", "file:///song.mp3"}, {"Listen", "https://a.example/"}, {"B", "http://b.example/"}, {"C", "https://c.example/"}},
	}
	want := Activity{
		Type: Listening, Name: "X ", Details: strings.Repeat("d", 125) + "…", StatusDisplay: ShowName,
		Start: start, End: end,
		LargeImage: "https://example.com/a.jpg", LargeText: "Album", SmallText: "Y ",
		Buttons: []Button{{"Listen", "https://a.example/"}, {"B", "http://b.example/"}},
	}
	got := a.Fitted()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Fitted() = %+v\nwant %+v", got, want)
	}
	if again := got.Fitted(); !reflect.DeepEqual(again, got) {
		t.Errorf("fitted again: %+v\nwant %+v", again, got)
	}
	a.Details = want.Details
	sent, _ := json.Marshal(a.wire())
	fitted, _ := json.Marshal(got.wire())
	if string(sent) != string(fitted) {
		t.Errorf("the fitted activity is sent as %s\nwant %s", fitted, sent)
	}
}
