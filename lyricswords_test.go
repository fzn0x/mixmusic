package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/wordlight"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lanterns are made-up lyrics synced word by word, and lanternLines the
// same synced line by line.
var (
	lanterns = []lyrics.Line{
		{TimeMs: 1000, Text: "Lanterns drifting home", Words: []lyrics.Word{word("Lanterns", 1000, 2000), word("drifting", 2000, 3000), word("home", 3000, 4000)}},
		{TimeMs: 60000, Text: "Quiet harbour", Words: []lyrics.Word{word("Quiet", 60000, 60500), word("harbour", 60500, 61000)}},
	}
	lanternLines = []lyrics.Line{{TimeMs: 1000, Text: "Lanterns drifting home"}, {TimeMs: 60000, Text: "Quiet harbour"}}
)

// word is a word sung from start to end, in milliseconds.
func word(text string, start, end int) lyrics.Word {
	return lyrics.Word{Text: text, StartMs: start, EndMs: end}
}

// sungIn shows made-up lyrics in the language lang in the lyrics panel,
// the track playing at pos.
func sungIn(t *testing.T, lang string, lines []lyrics.Line, pos time.Duration) (*shell, *ui.Tester) {
	return sungOn(t, "/lyrics", lang, lines, pos)
}

// sungOn shows made-up lyrics as sungIn does, in the lyrics panel or on
// the page at path.
func sungOn(t *testing.T, path, lang string, lines []lyrics.Line, pos time.Duration) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: lang, Lines: lines}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1280, 900)
	s.open(path)
	drain(s)
	tt.Frame()
	// The page slides in.
	tt.Advance(time.Second)
	s.p.Time(pos, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == pos })
	tt.Frame()
	return s, tt
}

// wordsAt returns where the words of the line text show in the panel,
// laid out apart from it: the words given, from the left.
func wordsAt(t *testing.T, s *shell, tt *ui.Tester, text string, words ...string) []ui.Rect {
	t.Helper()
	return wordsOf(t, s, tt, s.lk.bodySize(), text, words...)
}

// wordsOf is wordsAt of a line of lyrics at size.
func wordsOf(t *testing.T, s *shell, tt *ui.Tester, size float32, text string, words ...string) []ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q doesn't show: %q", text, tt.Texts())
	}
	k := &s.lk
	font := style.Of(style.Font(k.body), style.FontSize(size), style.FontWeight(style.Weight(k.leadWeight())))
	width := func(s string) float32 { return ui.ShapeText(s, font, 0).Width }
	var out []ui.Rect
	before := ""
	for _, w := range words {
		x0, x1 := width(before), width(before+w)
		// The panel pads lines by 24 and 4.
		out = append(out, ui.Rect{X: r.X + 24 + x0 + 1, Y: r.Y + 4, W: x1 - x0 - 2, H: r.H - 8})
		before += w + " "
	}
	return out
}

// inkIn counts the pixels of r close to c.
func inkIn(img *image.RGBA, r ui.Rect, c style.Color) int {
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			p := img.RGBAAt(x, y)
			d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
			if d(p.R, c.R)+d(p.G, c.G)+d(p.B, c.B) < 60 {
				n++
			}
		}
	}
	return n
}

// lit tells whether r shows lit, in the accent, or dim, in the colour of
// the lines to come, and fails the test when it shows neither. Glyphs
// drawn with subpixel smoothing have fringes of other colours: their ink,
// summed, is that of the text, on the ground above r, which the line
// pads.
func lit(t *testing.T, s *shell, img *image.RGBA, r ui.Rect, what string) bool {
	t.Helper()
	ground := img.RGBAAt(int(r.X+r.W/2), int(r.Y)-3)
	off := func(c color.RGBA) [3]float64 {
		return [3]float64{float64(c.R) - float64(ground.R), float64(c.G) - float64(ground.G), float64(c.B) - float64(ground.B)}
	}
	var ink [3]float64
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			for i, v := range off(img.RGBAAt(x, y)) {
				ink[i] += v
			}
		}
	}
	// ink is a of the lit ink and b of the dim ink, at least squares.
	bg := color.NRGBA{R: ground.R, G: ground.G, B: ground.B, A: 255}
	u, v := off(color.RGBA(over(nrgba(s.lk.lyricsLitInk()), bg))), off(color.RGBA(over(nrgba(s.lk.lyricsDimInk()), bg)))
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	uu, uv, vv, iu, iv := dot(u, u), dot(u, v), dot(v, v), dot(ink, u), dot(ink, v)
	det := uu*vv - uv*uv
	a, b := (iu*vv-iv*uv)/det, (iv*uu-iu*uv)/det
	switch {
	case a > 0 && b < a/4:
		return true
	case b > 0 && a < b/4:
		return false
	}
	t.Fatalf("%s is neither lit nor dim: %.1f of the accent, %.1f of the text", what, a, b)
	return false
}

// TestSungWordsLight lights the words of the line sung now as they are
// sung: those sung, and the part sung of the word being sung, as the song
// plays on between the player's reports; on a GPU, and without one.
func TestSungWordsLight(t *testing.T) {
	for _, gpu := range []bool{false, true} {
		t.Run(fmt.Sprint("gpu=", gpu), func(t *testing.T) {
			lettersOn(t, gpu)
			testSungWordsLight(t)
		})
	}
}

func testSungWordsLight(t *testing.T) {
	s, tt := sungIn(t, "en", lanterns, 2500*time.Millisecond)
	at := wordsAt(t, s, tt, "Lanterns drifting home", "Lanterns", "drifting", "home")
	half := func(r ui.Rect, right bool) ui.Rect {
		r.W *= 0.4
		if right {
			r.X += r.W * 1.5
		}
		return r
	}
	img := tt.Image()
	if !lit(t, s, img, at[0], "Lanterns, sung") || !lit(t, s, img, half(at[1], false), "drifting's start") {
		t.Error("what was sung isn't lit")
	}
	if lit(t, s, img, half(at[1], true), "drifting's end") || lit(t, s, img, at[2], "home, to come") {
		t.Error("what is to come is lit")
	}

	// A second on, the player has said nothing since.
	tt.Advance(time.Second)
	img = tt.Image()
	if !lit(t, s, img, at[1], "drifting, sung") || !lit(t, s, img, half(at[2], false), "home's start") || lit(t, s, img, half(at[2], true), "home's end") {
		t.Error("the words don't light as the song plays on")
	}
}

// TestSungWordsOnThePage lights the words on the now playing page too, at
// its size.
func TestSungWordsOnThePage(t *testing.T) {
	s, tt := sungOn(t, "/now-playing", "en", lanterns, 2500*time.Millisecond)
	// The lyrics are under the player, beside the queue: the page scrolls
	// to them.
	if !reveal(tt, "Lanterns drifting home") {
		t.Fatalf("the lyrics don't come into view: %q", tt.Texts())
	}
	tt.Frame()
	at := wordsOf(t, s, tt, s.lk.size(2), "Lanterns drifting home", "Lanterns", "drifting", "home")
	if img := tt.Image(); !lit(t, s, img, at[0], "Lanterns") || lit(t, s, img, at[2], "home") {
		t.Error("the words don't light as sung on the page")
	}
}

// TestSungWordsStill lights each word whole as it starts while the computer
// saves its battery, and has it fill on under Reduce Motion.
func TestSungWordsStill(t *testing.T) {
	s, tt := sungIn(t, "en", lanterns, 2100*time.Millisecond)
	at := wordsAt(t, s, tt, "Lanterns drifting home", "Lanterns", "drifting", "home")
	end := at[1]
	end.X, end.W = end.X+end.W/2, end.W/2
	shows := func(what string, whole bool) {
		t.Helper()
		drain(s)
		tt.Frame()
		img := tt.Image()
		if !lit(t, s, img, at[0], "Lanterns") || lit(t, s, img, end, "drifting's end") != whole || lit(t, s, img, at[2], "home") {
			t.Errorf("%s, the word sung lights whole as it starts: %v, want %v", what, !whole, whole)
		}
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	shows("under Reduce Motion", false)
	s.setPref(func(st *settings.Settings) { st.LighterOnBattery = true })
	plugOf(t, s)(true)
	shows("on battery", true)
}

// TestSungWordsSettle asks for no frames once the words of the line are
// sung, or while the track is paused; on a GPU, and without one.
func TestSungWordsSettle(t *testing.T) {
	for _, gpu := range []bool{false, true} {
		t.Run(fmt.Sprint("gpu=", gpu), func(t *testing.T) {
			lettersOn(t, gpu)
			testSungWordsSettle(t)
		})
	}
}

func testSungWordsSettle(t *testing.T) {
	s, tt := sungIn(t, "en", lanterns, 4500*time.Millisecond)
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("frames go on with the line sung")
	}
	s.p.Time(2500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 2500*time.Millisecond })
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("frames go on while paused")
	}
	at := wordsAt(t, s, tt, "Lanterns drifting home", "Lanterns", "drifting", "home")
	if img := tt.Image(); lit(t, s, img, at[2], "home") {
		t.Error("the words light on while paused")
	}
}

// TestSungWordsAsLines shows a line whose words are all sung as a line
// synced line by line shows, glyph for glyph, on one row or wrapped on
// several; and lyrics synced line by line as they did: the line sung now
// lit whole.
func TestSungWordsAsLines(t *testing.T) {
	s, tt := sungIn(t, "en", lanternLines, 2500*time.Millisecond)
	at := wordsAt(t, s, tt, "Lanterns drifting home", "Lanterns", "drifting", "home")
	if img := tt.Image(); !lit(t, s, img, at[0], "Lanterns") || !lit(t, s, img, at[2], "home") {
		t.Error("the line sung now isn't lit whole")
	}

	long := "Lanterns drifting home across the quiet harbour, while the long night comes down"
	var words []lyrics.Word
	for i, w := range strings.Fields(long) {
		words = append(words, word(w, 1000+100*i, 1100+100*i))
	}
	for _, line := range []lyrics.Line{lanterns[0], {TimeMs: 1000, Text: long, Words: words}} {
		shown := func(lines []lyrics.Line) (*image.RGBA, ui.Rect) {
			_, tt := sungIn(t, "en", lines, 4500*time.Millisecond)
			r, ok := tt.Find(line.Text)
			if !ok {
				t.Fatalf("%q doesn't show: %q", line.Text, tt.Texts())
			}
			return tt.Image().SubImage(image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H))).(*image.RGBA), r
		}
		plain := line
		plain.Words = nil
		// The next line comes soon after: a break in the singing would show
		// its dots under the line (lyricsbreaks.go).
		next := lyrics.Line{TimeMs: 5000, Text: "Quiet harbour"}
		whole, r := shown([]lyrics.Line{plain, next})
		sung, r2 := shown([]lyrics.Line{line, next})
		if r != r2 {
			t.Fatalf("%q moved: %v, %v", line.Text, r2, r)
		}
		if r.H < 2*s.lk.bodySize() && line.Text == long {
			t.Fatalf("%q doesn't wrap: %v", line.Text, r)
		}
	pixels:
		for py := whole.Rect.Min.Y; py < whole.Rect.Max.Y; py++ {
			for px := whole.Rect.Min.X; px < whole.Rect.Max.X; px++ {
				if a, b := whole.RGBAAt(px, py), sung.RGBAAt(px, py); a != b {
					t.Errorf("%q sung word by word differs at (%d, %d): %v, %v", line.Text, px, py, b, a)
					break pixels
				}
			}
		}
	}
}

// TestSungWordsRomanized lights a line shown in Unison's Latin letters in
// their place as a whole, as their words aren't those sung, and the line
// as written word by word with them under it: Arabic's, which Unison
// romanizes better than MixMusic. Those MixMusic makes light word by word
// (lyricsromanize_test.go).
func TestSungWordsRomanized(t *testing.T) {
	lines := []lyrics.Line{
		{TimeMs: 1000, Text: "قلب حبيب", Words: []lyrics.Word{word("قلب", 1000, 2000), word("حبيب", 2000, 3000)}},
		{TimeMs: 60000, Text: "بحر", Words: []lyrics.Word{word("بحر", 60000, 61000)}},
	}
	tr := translated{lyrics.Translation{From: "ar", To: "en", Lines: []lyrics.TranslatedLine{
		{Text: "Beloved heart", Romanized: "qalb habib"}, {Text: "Sea", Romanized: "bahr"}}}, true}
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "ar", Lines: lines}}
	s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: tr}
	s.setPref(func(st *settings.Settings) { st.LyricsRomanize = map[string]string{"ar": settings.RomanizeOnly} })
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	s.p.Time(1500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 1500*time.Millisecond })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	drain(s)
	tt.Frame()
	at := wordsAt(t, s, tt, "qalb habib", "qalb", "habib")
	if img := tt.Image(); !lit(t, s, img, at[1], "habib") {
		t.Error("a line in Latin letters doesn't light whole")
	}

	s.setPref(func(st *settings.Settings) { st.LyricsRomanize = map[string]string{"ar": settings.RomanizeUnder} })
	drain(s)
	tt.Frame()
	under, ok := tt.Find("qalb habib")
	if !ok {
		t.Fatalf("no Latin letters under the line: %q", tt.Texts())
	}
	if img := tt.Image(); inkIn(img, under, s.lk.lyricsLitInk()) > 0 {
		t.Error("the Latin letters under the line light")
	}
	if _, ok := tt.Find("قلب حبيب"); !ok {
		t.Fatalf("the line doesn't show: %q", tt.Texts())
	}
}

// TestSungLight tells how far the light is in each word as the song plays, a
// tenth past its end once its soft edge is through, or there at once for words
// that light whole; and when it changes next.
func TestSungLight(t *testing.T) {
	words := []lyrics.Word{word("one", 1000, 2000), word("two", 2000, 2000), word("three", 2500, 3500)}
	var l sungLine
	for _, c := range []struct {
		at    int
		whole bool
		fill  []float32
		next  time.Duration
	}{
		{500, false, []float32{0, 0, 0}, 500 * time.Millisecond},
		{1250, false, []float32{0.25, 0, 0}, 0},
		{2000, false, []float32{1, 1.1, 0}, 0},
		{2200, false, []float32{1.1, 1.1, 0}, 300 * time.Millisecond},
		{3000, false, []float32{1.1, 1.1, 0.5}, 0},
		{3600, false, []float32{1.1, 1.1, 1.1}, -1},
		{1250, true, []float32{1.1, 0, 0}, 750 * time.Millisecond},
		{2600, true, []float32{1.1, 1.1, 1.1}, -1},
	} {
		fill, next := l.light(words, ms(c.at), c.whole)
		for i := range fill {
			if fill[i] != c.fill[i] || next != c.next {
				t.Errorf("at %d ms (whole %v): %v, next in %v; want %v, next in %v", c.at, c.whole, fill, next, c.fill, c.next)
				break
			}
		}
	}
}

// TestSongClock moves the song's time on from what the player told, at
// its speed, while it plays, for a while at most.
func TestSongClock(t *testing.T) {
	now := time.Now()
	var l sungLine
	c := l.follow(player.State{Playing: true, Position: 10 * time.Second, Speed: 1.5}, now)
	for d, want := range map[time.Duration]time.Duration{
		0: 10 * time.Second, time.Second: 11500 * time.Millisecond, 10 * time.Second: 10*time.Second + glide*3/2, -time.Second: 10 * time.Second,
	} {
		if got := c.at(now.Add(d)); got != want {
			t.Errorf("%v on: %v, want %v", d, got, want)
		}
	}
	// The same position seen later keeps when the player told it.
	if c := l.follow(player.State{Playing: true, Position: 10 * time.Second, Speed: 1.5}, now.Add(time.Second)); c.at(now.Add(time.Second)) != 11500*time.Millisecond {
		t.Errorf("seen again: %+v", c)
	}
	for _, st := range []player.State{{Position: 12 * time.Second}, {Playing: true, Buffering: true, Position: 12 * time.Second}} {
		if c := l.follow(st, now); c.at(now.Add(time.Second)) != 12*time.Second {
			t.Errorf("%+v: the time moves", st)
		}
	}
}

// TestSongClockCatchesUp keeps the song's time from going back as a
// Spotify device's report puts it a little behind where the clock showed
// it (#1034): the clock goes on at half speed until the song catches up,
// then at speed. A report further back, as a seek, and a step back of
// MixMusic's own player, jump.
func TestSongClockCatchesUp(t *testing.T) {
	device := &player.Source{Mode: player.ModeConnect}
	now := time.Now()
	var c songClock
	c.follow(player.State{Playing: true, Position: 10 * time.Second, Source: device}, now)
	// The engine moved the time a second on, and the device's report, 1.2 s
	// after, puts it at 10.6 s, 0.6 s behind the clock.
	now = now.Add(1200 * time.Millisecond)
	c.follow(player.State{Playing: true, Position: 10600 * time.Millisecond, Source: device}, now)
	last := time.Duration(0)
	for d := time.Duration(0); d <= time.Second+200*time.Millisecond; d += 50 * time.Millisecond {
		got := c.at(now.Add(d))
		if got < last {
			t.Fatalf("%v after the report, the time went back from %v to %v", d, last, got)
		}
		last = got
	}
	for d, want := range map[time.Duration]time.Duration{
		0:                       11200 * time.Millisecond,
		600 * time.Millisecond:  11500 * time.Millisecond,
		1200 * time.Millisecond: 11800 * time.Millisecond,
	} {
		if got := c.at(now.Add(d)); got != want {
			t.Errorf("%v after the report: %v, want %v", d, got, want)
		}
	}
	c.follow(player.State{Playing: true, Position: 5 * time.Second, Source: device}, now.Add(time.Second))
	if got := c.at(now.Add(time.Second)); got != 5*time.Second {
		t.Errorf("a seek back to 5 s shows %v", got)
	}
	var own songClock
	own.follow(player.State{Playing: true, Position: 10 * time.Second}, now)
	own.follow(player.State{Playing: true, Position: 10600 * time.Millisecond}, now.Add(1200*time.Millisecond))
	if got := own.at(now.Add(1200 * time.Millisecond)); got != 10600*time.Millisecond {
		t.Errorf("MixMusic's own player's step back shows %v", got)
	}
}

// TestSungStretches cuts the rows of a line where the words sung end:
// each word's stretch reaches to the next word's, and a word on two rows
// lights the first before the second; rows reading right to left light
// from the right. The light ends in a soft edge a tenth of the word wide, in
// steps, which count for as much as they are lit.
func TestSungStretches(t *testing.T) {
	g := &sungLayout{
		rows: []sungRow{
			{box: ui.Rect{W: 100, H: 20}, cells: []sungCell{{word: 0, x0: 0, x1: 40}, {word: 1, x0: 50, x1: 100}}},
			{box: ui.Rect{Y: 20, W: 60, H: 20}, cells: []sungCell{{word: 1, x0: 0, x1: 30, before: 50}, {word: 2, x0: 40, x1: 60}}},
			{box: ui.Rect{Y: 40, W: 60, H: 20}},
			{box: ui.Rect{Y: 60, X: 40, W: 60, H: 20}, rtl: true, cells: []sungCell{{word: 3, x0: 70, x1: 100}, {word: 4, x0: 40, x1: 60}}},
		},
		width: []float32{40, 80, 20, 30, 20},
	}
	litWidth := func(row int, fill []float32) float32 {
		var s stretches
		s.on = fill[2] >= wordlight.Done // as the row before ends
		g.stretchesOf(row, fill, 0, &s)
		w := float32(0)
		for _, st := range s.out {
			w += (st.x1 - st.x0) * st.light
		}
		return w
	}
	for _, c := range []struct {
		row  int
		fill []float32
		want float32
	}{
		{0, []float32{0, 0, 0, 0, 0}, 0},
		{0, []float32{0.5, 0, 0, 0, 0}, 16 + 4.0/2},
		{0, []float32{1.1, 0, 0, 0, 0}, 50},
		{0, []float32{1.1, 0.25, 0, 0, 0}, 50 + 12 + 8.0/2},
		{0, []float32{1.1, 0.75, 0, 0, 0}, 100},
		{1, []float32{1.1, 0.75, 0, 0, 0}, 2 + 8.0/2},
		{1, []float32{1.1, 1.1, 0, 0, 0}, 40},
		{1, []float32{1.1, 1.1, 1.1, 0, 0}, 60},
		{2, []float32{1.1, 1.1, 1.1, 0, 0}, 60},
		{2, []float32{1.1, 1.1, 0.5, 0, 0}, 0},
		{3, []float32{1.1, 1.1, 1.1, 0.5, 0}, 12 + 3.0/2},
		{3, []float32{1.1, 1.1, 1.1, 1.1, 0}, 40},
		{3, []float32{1.1, 1.1, 1.1, 1.1, 1.1}, 60},
	} {
		if got := litWidth(c.row, c.fill); math.Abs(float64(got-c.want)) > 0.01 {
			t.Errorf("row %d lit by %v: %v wide, want %v", c.row, c.fill, got, c.want)
		}
	}
}

// TestSungLayoutFollowsWords lays a line out again when its words change
// and its text doesn't, as when another source splits the same line into
// fewer words: painted with the layout of the words before, the line read
// past the end of the new ones, and MixMusic crashed (#1324).
func TestSungLayoutFollowsWords(t *testing.T) {
	key := sungKey{"Lanterns drifting home", ui.Font{Size: 32}, 800, ui.LeftToRight}
	three := []lyrics.Word{word("Lanterns", 1000, 2000), word("drifting", 2000, 3000), word("home", 3000, 4000)}
	two := []lyrics.Word{word("Lanterns drifting", 1000, 3000), word("home", 3000, 4000)}
	var l sungLine
	l.layout(key, sungLook{}, three)
	g := l.layout(key, sungLook{}, two)
	if len(g.width) != len(two) {
		t.Fatalf("the layout of %d words has %d", len(two), len(g.width))
	}
	fill, _ := l.light(two, ms(2000), false)
	for i := range g.rows {
		g.stretchesOf(i, fill, 0, &l.buf)
	}
	if again := l.layout(key, sungLook{}, two); again != g {
		t.Error("the same words laid the line out again")
	}
	// As many words, split elsewhere, are other words: their own layout.
	elsewhere := []lyrics.Word{word("Lanterns", 1000, 2000), word("drifting home", 2000, 4000)}
	if moved := l.layout(key, sungLook{}, elsewhere); moved == g || slices.Equal(moved.words, g.words) {
		t.Errorf("the words split elsewhere kept the layout of %q", g.words)
	}
}
