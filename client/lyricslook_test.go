package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// numberedLines are 40 made-up lines synced line by line, "Line number one"
// on, each sung for two seconds.
func numberedLines() []lyrics.Line {
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{TimeMs: i * 2000, Text: "Line number " + count(i)})
	}
	return lines
}

// lineAt returns where the line of lyrics text shows, failing the test
// when it doesn't.
func lineAt(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q doesn't show: %q", text, tt.Texts())
	}
	return r
}

// drawnLines has the tester find the lines of a phone's lyrics as they are drawn,
// and not their rows, which tell a screen reader the same words.
func drawnLines(t *testing.T) {
	lyricsRowsTell = false
	t.Cleanup(func() { lyricsRowsTell = true })
}

// nearly tells whether a and b are within 1% of each other.
func nearly(a, b float32) bool { return a-b < 0.01*max(a, b, 1) && b-a < 0.01*max(a, b, 1) }

// TestLyricsSize sets the lyrics' text larger in the panel, on top of
// Text size and Zoom, the room around each line as it was.
func TestLyricsSize(t *testing.T) {
	s, tt := sungIn(t, "en", numberedLines(), 20*time.Second)
	was := lineAt(t, tt, "Line number 5").H - 8
	s.setPref(func(st *settings.Settings) { st.LyricsTextSize = 2 })
	tt.Frame()
	now := lineAt(t, tt, "Line number 5").H - 8
	if now < 1.8*was || now > 2.2*was {
		t.Errorf("at 200%%, a line's text is %v high, at 100%% %v", now, was)
	}
}

// TestLyricsSpacing puts more room between the lines of the panel's
// lyrics: at 3×, three times the 8 DIPs between them.
func TestLyricsSpacing(t *testing.T) {
	s, tt := sungIn(t, "en", numberedLines(), 20*time.Second)
	gap := func() float32 { return lineAt(t, tt, "Line number 6").Y - lineAt(t, tt, "Line number 5").Y }
	was := gap()
	s.setPref(func(st *settings.Settings) { st.LyricsSpacing = 3 })
	tt.Frame()
	if now := gap(); !nearly(now-was, 16) {
		t.Errorf("at 3×, the lines are %v apart, at 1× %v: want 16 more", now, was)
	}
}

// TestOthersAt fades the lines away from the line sung, and shrinks them,
// or blurs them, the more the farther they lie; nothing shrinks or blurs
// while the system asks for less motion.
func TestOthersAt(t *testing.T) {
	for _, c := range []struct {
		way   settings.LyricOthers
		dist  int
		still bool
		want  lineDraw
	}{
		{settings.LyricOthersSame, 3, false, asItIs},
		{settings.LyricOthersDim, 0, false, asItIs},
		{settings.LyricOthersDim, 1, false, lineDraw{0.9, 0.6, 0}},
		{settings.LyricOthersDim, 2, false, lineDraw{0.8, 0.4, 0}},
		{settings.LyricOthersDim, 3, false, lineDraw{0.7, 0.2, 0}},
		{settings.LyricOthersDim, 9, false, lineDraw{0.6, 0.2, 0}},
		{settings.LyricOthersDim, 2, true, lineDraw{1, 0.4, 0}},
		{settings.LyricOthersBlur, 1, false, lineDraw{1, 1, 1}},
		{settings.LyricOthersBlur, 2, false, lineDraw{1, 1, 2}},
		{settings.LyricOthersBlur, 7, false, lineDraw{1, 1, 3}},
		{settings.LyricOthersBlur, 7, true, asItIs},
	} {
		got := othersAt(c.way, c.dist, c.still)
		if !nearly(got.scale, c.want.scale) || !nearly(got.opacity, c.want.opacity) || !nearly(got.blur, c.want.blur) {
			t.Errorf("%s, %d lines away, still %v: %+v, want %+v", c.way, c.dist, c.still, got, c.want)
		}
	}
}

// TestLyricsDim shrinks the panel's lines away from the line sung as
// Other lines' Dim says, about the start of their words; while the box
// that finds lines holds words, none.
func TestLyricsDim(t *testing.T) {
	s, tt := sungIn(t, "en", numberedLines(), 20*time.Second)
	s.setPref(func(st *settings.Settings) { st.LyricsOthers = settings.LyricOthersDim })
	tt.Frame()
	tt.Advance(time.Second)
	full := lineAt(t, tt, "Line number 10").W
	for i, want := range []float32{1, 0.9, 0.8, 0.7} {
		r := lineAt(t, tt, "Line number "+count(10+i))
		if !nearly(r.W/full, want) {
			t.Errorf("line %d is drawn at %v of its size, want %v", 10+i, r.W/full, want)
		}
		if start := r.X + 24*r.W/full; !nearly(start, lineAt(t, tt, "Line number 10").X+24) {
			t.Errorf("line %d's words start at %v", 10+i, start)
		}
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	if r := lineAt(t, tt, "Line number 12"); !nearly(r.W, full) {
		t.Errorf("with less motion, line 12 is drawn at %v of its size", r.W/full)
	}
}

// inkCentre is where the ink of the glyphs in r shows across it, from 0
// at its left to 1 at its right: the ground is the colour at its corner.
func inkCentre(img *image.RGBA, r ui.Rect) float32 {
	ground := img.RGBAAt(int(r.X)+1, int(r.Y)+1)
	var sum, n float32
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			p := img.RGBAAt(x, y)
			d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
			if d(p.R, ground.R)+d(p.G, ground.G)+d(p.B, ground.B) > 90 {
				sum += float32(x) - r.X
				n++
			}
		}
	}
	if n == 0 {
		return -1
	}
	return sum / n / r.W
}

// TestLyricsAlign lines the lines up on the side Alignment says: the line
// sung, lit word by word, as the others, so that its lit words stay on its
// text; a duet's singers each on a side of their own, whatever it says.
func TestLyricsAlign(t *testing.T) {
	lines := []lyrics.Line{
		{TimeMs: 1000, Text: "Lanterns home", Words: []lyrics.Word{word("Lanterns", 1000, 2000), word("home", 2000, 3000)}, Singer: "v1"},
		{TimeMs: 6000, Text: "Quiet bay", Singer: "v2"},
		{TimeMs: 9000, Text: "All of us", Singer: "v9"},
	}
	s, tt := sungIn(t, "en", lines, 1500*time.Millisecond)
	side := func(text string) float32 {
		t.Helper()
		return inkCentre(tt.Image(), lineAt(t, tt, text))
	}
	if l, q := side("Lanterns home"), side("Quiet bay"); l > 0.3 || q > 0.3 {
		t.Errorf("at the start, the lines' ink is at %v and %v of their width", l, q)
	}
	s.setPref(func(st *settings.Settings) { st.LyricsAlign = settings.LyricAlignEnd })
	tt.Frame()
	if l, q := side("Lanterns home"), side("Quiet bay"); l < 0.7 || q < 0.7 {
		t.Errorf("at the end, the lines' ink is at %v and %v of their width", l, q)
	}
	s.setPref(func(st *settings.Settings) { st.LyricsAlign = settings.LyricAlignCenter })
	tt.Frame()
	if l, q := side("Lanterns home"), side("Quiet bay"); l < 0.4 || l > 0.6 || q < 0.4 || q > 0.6 {
		t.Errorf("in the middle, the lines' ink is at %v and %v of their width", l, q)
	}
	// A duet: v1 on the start side, v2 on the end side, the group in the
	// middle.
	ly := shownLyrics(s)
	ly.Singers = []lyrics.Singer{{ID: "v1", Kind: "person"}, {ID: "v2", Kind: "person"}, {ID: "v9", Kind: "group"}}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	drain(s)
	tt.Frame()
	if l, q, a := side("Lanterns home"), side("Quiet bay"), side("All of us"); l > 0.3 || q < 0.7 || a < 0.4 || a > 0.6 {
		t.Errorf("in a duet, the singers' ink is at %v, %v and %v of their width", l, q, a)
	}
	s.setPref(func(st *settings.Settings) { st.LyricsDuets = false })
	tt.Frame()
	if l, q := side("Lanterns home"), side("Quiet bay"); l < 0.4 || l > 0.6 || q < 0.4 || q > 0.6 {
		t.Errorf("with duets not set apart, the singers' ink is at %v and %v of their width", l, q)
	}
}

// TestAlignedSide mirrors Start and End for a line that reads right to
// left in a view that reads left to right, and for no other.
func TestAlignedSide(t *testing.T) {
	for _, c := range []struct {
		a    settings.LyricAlign
		text string
		dir  ui.Direction
		want style.Alignment
	}{
		{settings.LyricAlignStart, "Hello", ui.LeftToRight, style.Start},
		{settings.LyricAlignEnd, "Hello", ui.LeftToRight, style.End},
		{settings.LyricAlignCenter, "שלום", ui.LeftToRight, style.Center},
		{settings.LyricAlignStart, "שלום", ui.LeftToRight, style.End},
		{settings.LyricAlignEnd, "«مرحبا»", ui.LeftToRight, style.Start},
		{settings.LyricAlignStart, "مرحبا", ui.RightToLeft, style.Start},
		{settings.LyricAlignStart, "Hello", ui.RightToLeft, style.Start},
		{settings.LyricAlignStart, "123 ♪", ui.LeftToRight, style.Start},
	} {
		if got := alignedSide(c.a, c.text, c.dir); got != c.want {
			t.Errorf("%s %q in a view of direction %v lines up at %v, want %v", c.a, c.text, c.dir, got, c.want)
		}
	}
}

// TestLyricsAlignRightToLeft lines Hebrew and Arabic up on the right in a
// window that reads left to right, as such text starts there, and on the
// left at the end: the line sung, lit word by word, as the others, its
// background vocals, the translation under each, whichever way it reads, and
// a line without words, among them.
func TestLyricsAlignRightToLeft(t *testing.T) {
	lines := []lyrics.Line{
		{TimeMs: 1000, Text: "שלום לך (היי)", Words: []lyrics.Word{word("שלום", 1000, 2000), word("לך", 2000, 3000), word("(היי)", 2500, 3500)},
			Background: []lyrics.Vocal{{Text: "(היי)", Words: []lyrics.Word{word("(היי)", 2500, 3500)}}}},
		{TimeMs: 5000},
		{TimeMs: 6000, Text: "مرحبا"},
		{TimeMs: 9000, Text: "Good night"},
	}
	s, tt := sungIn(t, "he", lines, 1500*time.Millisecond)
	s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: translated{lyrics.Translation{From: "he", To: "en", Lines: []lyrics.TranslatedLine{
		{Text: "Peace to you"}, {}, {Text: "Hello"}, {Text: "לילה טוב"},
	}}, true}}
	s.setPref(func(st *settings.Settings) {
		st.LyricsTranslate, st.LyricsTranslateMode, st.LyricsTranslateTo = []string{"he"}, settings.TranslateUnder, "en"
	})
	tt.Frame()
	check := func(when string, right bool, texts ...string) {
		t.Helper()
		img := tt.Image()
		for _, text := range texts {
			if at := inkCentre(img, lineAt(t, tt, text)); at < 0 || (at > 0.5) != right {
				t.Errorf("%s, %q has its ink at %v of its width, want it on the right: %v", when, text, at, right)
			}
		}
	}
	check("at the start", true, "שלום לך", "(היי)", "Peace to you", "♪", "مرحبا", "Hello")
	check("at the start", false, "Good night", "לילה טוב")
	s.setPref(func(st *settings.Settings) { st.LyricsAlign = settings.LyricAlignEnd })
	tt.Frame()
	check("at the end", false, "שלום לך", "(היי)", "Peace to you", "♪", "مرحبا", "Hello")
	check("at the end", true, "Good night", "לילה טוב")
}

// TestDuetRightToLeft sets the singers of a duet apart where one sings in
// Arabic and the other in English, from the side the lyrics start on.
func TestDuetRightToLeft(t *testing.T) {
	s, tt := sungIn(t, "ar", []lyrics.Line{
		{TimeMs: 1000, Text: "مرحبا", Singer: "v1"}, {TimeMs: 6000, Text: "Quiet bay", Singer: "v2"},
	}, 1500*time.Millisecond)
	ly := shownLyrics(s)
	ly.Singers = []lyrics.Singer{{ID: "v1", Kind: "person"}, {ID: "v2", Kind: "person"}}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	drain(s)
	tt.Frame()
	img := tt.Image()
	if a, q := inkCentre(img, lineAt(t, tt, "مرحبا")), inkCentre(img, lineAt(t, tt, "Quiet bay")); a < 0.7 || q < 0 || q > 0.3 {
		t.Errorf("the singers' ink is at %v and %v of their width", a, q)
	}
}

// TestMirrored swaps Start and End for a text that reads right to left in
// a view that reads left to right, and nothing else.
func TestMirrored(t *testing.T) {
	for _, c := range []struct {
		side style.Alignment
		text string
		dir  ui.Direction
		want style.Alignment
	}{
		{style.Start, "Hello", ui.LeftToRight, style.Start},
		{style.End, "Hello", ui.LeftToRight, style.End},
		{style.Start, "שלום", ui.LeftToRight, style.End},
		{style.End, "שלום", ui.LeftToRight, style.Start},
		{style.Center, "שלום", ui.LeftToRight, style.Center},
		{style.Start, "שלום", ui.RightToLeft, style.Start},
		{style.End, "Hello", ui.RightToLeft, style.End},
	} {
		if got := mirrored(c.side, c.text, c.dir); got != c.want {
			t.Errorf("the side %v of %q in a view of direction %v is %v, want %v", c.side, c.text, c.dir, got, c.want)
		}
	}
}

// TestDuetSide sets the first singer's lines on the start side, the
// second's on the end side, the others' by turns, and a group's in the
// middle; lines of lyrics of one singer, or of none, as Alignment says.
func TestDuetSide(t *testing.T) {
	ly := lyrics.Lyrics{Singers: []lyrics.Singer{{ID: "v1", Kind: "person"}, {ID: "v1000", Kind: "group"}, {ID: "v2", Kind: "person"}, {ID: "v3"}}}
	for id, want := range map[string]style.Alignment{"v1": style.Start, "v2": style.End, "v3": style.Start, "v1000": style.Center} {
		if got, ok := duetSide(ly, id); !ok || got != want {
			t.Errorf("%s sings at %v (%v), want %v", id, got, ok, want)
		}
	}
	for _, id := range []string{"", "v7"} {
		if _, ok := duetSide(ly, id); ok {
			t.Errorf("%q has a side", id)
		}
	}
	if _, ok := duetSide(lyrics.Lyrics{Singers: ly.Singers[:1]}, "v1"); ok {
		t.Error("a song of one singer has its sides")
	}
}

// TestLyricsGlide has the panel's lyrics glide to the line sung as the
// song goes on to it, rather than jump; while the system asks for less
// motion, they jump.
func TestLyricsGlide(t *testing.T) {
	for _, still := range []bool{false, true} {
		s, tt := sungIn(t, "en", numberedLines(), 20*time.Second)
		tt.SetPreferences(ui.Preferences{ReduceMotion: still})
		tt.Advance(time.Second)
		s.p.Time(22*time.Second, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == 22*time.Second })
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		soon := lineAt(t, tt, "Line number 11").Y
		tt.Advance(2 * time.Second)
		later := lineAt(t, tt, "Line number 11").Y
		if moving := soon-later > 2; moving == still {
			t.Errorf("less motion %v: line 11 at %v, then at %v", still, soon, later)
		}
	}
	// On the now playing page, the lyrics glide in their box, and the page
	// stays where it is.
	s, tt := sungOn(t, "/now-playing", "en", numberedLines(), 20*time.Second)
	tt.Advance(time.Second)
	button, ok := tt.AccessByRole(ui.RoleButton, "Full-screen lyrics")
	if !ok {
		t.Fatalf("no full-screen button on the page: %q", tt.Texts())
	}
	was := lineAt(t, tt, "Line number 11").Y
	s.p.Time(22*time.Second, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 22*time.Second })
	tt.Frame()
	tt.Advance(2 * time.Second)
	if now, _ := tt.AccessByRole(ui.RoleButton, "Full-screen lyrics"); now.Bounds != button.Bounds {
		t.Errorf("the page moved as the lyrics glided: its button went from %v to %v", button.Bounds, now.Bounds)
	}
	if now := lineAt(t, tt, "Line number 11").Y; now >= was-2 {
		t.Errorf("the page's lyrics didn't move on: line 11 from %v to %v", was, now)
	}
}
