package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// floatingSong is a song's timed lyrics, the first two lines timed word
// by word.
var floatingSong = lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
	{TimeMs: 0, Text: "Paper boats on the river", Words: []lyrics.Word{
		{Text: "Paper", StartMs: 0, EndMs: 800}, {Text: "boats", StartMs: 800, EndMs: 1600},
		{Text: "on", StartMs: 1600, EndMs: 2000}, {Text: "the", StartMs: 2000, EndMs: 2400}, {Text: "river", StartMs: 2400, EndMs: 4000}}},
	{TimeMs: 30000, Text: "Carry what the morning said"},
	{TimeMs: 60000, Text: "Lanterns lean across the water"},
}}

// floatingTest is the floating lyrics of a test shell, in a Tester of the
// size the strip first opens at, which keeps the locks it gives.
type floatingTest struct {
	t     *testing.T
	s     *shell
	f     *floating
	tt    *ui.Tester
	locks []bool
}

// newFloatingTest is the floating lyrics of a shell playing testTracks,
// the first with the lyrics ly.
func newFloatingTest(t *testing.T, ly lyrics.Lyrics) *floatingTest {
	t.Helper()
	s := newTestShell(t)
	for _, tr := range testTracks {
		s.loads["lyrics:"+tr.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Instrumental: true}}
	}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	x := &floatingTest{t: t, s: s}
	x.f = &floating{s: s, lock: func(locked bool) { x.locks = append(x.locks, locked) }}
	x.tt = ui.NewTester(x.f.view, floatingWidth, floatingHeight)
	x.frame()
	return x
}

func (x *floatingTest) frame() {
	drain(x.s)
	x.tt.Frame()
	drain(x.s)
	x.tt.Frame()
}

// set changes the settings, as another window would.
func (x *floatingTest) set(fn func(s *shell)) {
	fn(x.s)
	x.s.save()
	x.frame()
}

func (x *floatingTest) click(label string) {
	x.t.Helper()
	if err := x.tt.Click(label); err != nil {
		x.t.Fatalf("clicking %q: %v; the strip shows %q", label, err, x.tt.Texts())
	}
	x.frame()
}

// hover moves the pointer over the strip, or away from it.
func (x *floatingTest) hover(over bool) {
	if over {
		x.tt.MoveTo(pt(floatingWidth/2, floatingHeight-10))
	} else {
		x.tt.MoveTo(pt(-50, -50))
	}
	x.frame()
	x.tt.Advance(time.Second)
}

// TestFloatingPlace opens the strip centred 40 DIPs above the foot of the
// work area, 880 by 144 at 100%, larger at a larger zoom, and no wider
// than the work area.
func TestFloatingPlace(t *testing.T) {
	work := mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1040}
	for _, c := range []struct {
		work mygo.Rectangle
		z    float64
		want mygo.Rectangle
	}{
		{work, 1, mygo.Rectangle{X: 1920 + 520, Y: 1040 - 144 - 40, Width: 880, Height: 144}},
		{work, 1.25, mygo.Rectangle{X: 1920 + 410, Y: 1040 - 180 - 50, Width: 1100, Height: 180}},
		{mygo.Rectangle{Y: 25, Width: 800, Height: 600}, 1, mygo.Rectangle{X: 0, Y: 25 + 600 - 144 - 40, Width: 800, Height: 144}},
	} {
		if got := floatingPlace(c.work, c.z); got != c.want {
			t.Errorf("in %+v at %v: %+v, want %+v", c.work, c.z, got, c.want)
		}
	}
}

// TestFloatingLines shows the line sung and the next line, which Next
// line turns off, with the credit of the lyrics for a song's first 5
// seconds; then, as the song goes on, the line sung then.
func TestFloatingLines(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	for _, want := range []string{"Paper boats on the river", "Carry what the morning said", "lyrics from LRCLIB"} {
		if !x.tt.HasText(want) {
			t.Errorf("at the start, the strip doesn't show %q: %q", want, x.tt.Texts())
		}
	}
	if x.tt.HasText("Lanterns lean across the water") || x.tt.HasText(testTracks[0].Title) {
		t.Errorf("at the start, the strip shows more: %q", x.tt.Texts())
	}
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsNext = false }) })
	if x.tt.HasText("Carry what the morning said") {
		t.Errorf("without the next line, the strip shows it: %q", x.tt.Texts())
	}
	x.s.p.Seek(31 * time.Second)
	x.s.settle(t, func(st player.State) bool { return st.Position >= 31*time.Second })
	x.frame()
	if !x.tt.HasText("Carry what the morning said") || x.tt.HasText("Paper boats on the river") || x.tt.HasText("lyrics from LRCLIB") {
		t.Errorf("after a seek, the strip shows %q", x.tt.Texts())
	}
}

// TestFloatingUntimed shows the title and the artists of a track without
// timed lyrics, with why: plain lyrics, a track the source says is
// instrumental.
func TestFloatingUntimed(t *testing.T) {
	plain := lyrics.Lyrics{Source: "LRCLIB", Lines: []lyrics.Line{{Text: "Paper boats on the river"}}}
	x := newFloatingTest(t, plain)
	for _, want := range []string{testTracks[0].Title, "M83", "No timed lyrics."} {
		if !x.tt.HasText(want) {
			t.Errorf("plain lyrics: the strip doesn't show %q: %q", want, x.tt.Texts())
		}
	}
	x.s.p.Next()
	x.s.settle(t, func(st player.State) bool { return st.Index == 1 })
	x.frame()
	for _, want := range []string{testTracks[1].Title, "Massive Attack", "This track is instrumental."} {
		if !x.tt.HasText(want) {
			t.Errorf("an instrumental: the strip doesn't show %q: %q", want, x.tt.Texts())
		}
	}
}

// TestFloatingSeeThrough draws only the words at first, with nothing
// around them; the backdrop as opaque as set; and under the pointer, a
// backdrop of at least 40%, with the toolbar.
func TestFloatingSeeThrough(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	corner := func() uint8 { return x.tt.Image().RGBAAt(floatingRadius+4, floatingRadius+4).A }
	if a := corner(); a != 0 {
		t.Errorf("at first, the strip draws %d of alpha away from its words", a)
	}
	if _, ok := x.tt.Find("Lock floating lyrics"); ok {
		t.Error("the toolbar shows without the pointer")
	}
	x.hover(true)
	if a := corner(); a < 100 || a > 104 {
		t.Errorf("under the pointer, the backdrop's alpha is %d, not 40%%", a)
	}
	for _, want := range []string{"Lock floating lyrics", "Smaller text", "Larger text", "Backdrop opacity", "Previous", "Pause", "Next",
		"Hide floating lyrics"} {
		if _, ok := x.tt.Find(want); !ok {
			t.Errorf("the toolbar has no %q: %q", want, x.tt.Texts())
		}
	}
	x.hover(false)
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsBackdrop = 100 }) })
	x.tt.Advance(time.Second)
	if a := corner(); a != 255 {
		t.Errorf("at 100%%, the backdrop's alpha is %d", a)
	}
}

// TestFloatingToolbar sizes the words from the toolbar, in their range,
// plays from it, and hides the strip.
func TestFloatingToolbar(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	x.hover(true)
	x.click("Larger text")
	if got := x.s.svc.Preferences.Get().FloatingLyricsSize; got != 34 {
		t.Errorf("larger: %d px", got)
	}
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsSize = 16 }) })
	x.click("Smaller text")
	if got := x.s.svc.Preferences.Get().FloatingLyricsSize; got != 16 {
		t.Errorf("smaller than the least: %d px", got)
	}
	x.click("Pause")
	x.s.settle(t, func(st player.State) bool { return !st.Playing })
	x.click("Next")
	x.s.settle(t, func(st player.State) bool { return st.Index == 1 })
	x.frame()
	x.click("Hide floating lyrics")
	if x.s.svc.Preferences.Get().FloatingLyrics {
		t.Error("Hide left the floating lyrics on")
	}
}

// TestFloatingLock locks the strip from its toolbar, which then hides, and
// gives the window the lock after the frame; unlocking it from elsewhere
// gives the window that.
func TestFloatingLock(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	x.hover(true)
	x.click("Lock floating lyrics")
	x.frame()
	if !x.s.svc.Preferences.Get().FloatingLyricsLocked {
		t.Fatal("the lock didn't lock")
	}
	if !slices.Equal(x.locks, []bool{true}) {
		t.Errorf("the window was given %v", x.locks)
	}
	x.hover(true)
	if _, ok := x.tt.Find("Lock floating lyrics"); ok {
		t.Error("locked, the toolbar shows under the pointer")
	}
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsLocked = false }) })
	if !slices.Equal(x.locks, []bool{true, false}) {
		t.Errorf("unlocked, the window was given %v", x.locks)
	}
}

// TestFloatingColour lights the words sung in the accent, white or the
// listener's colour.
func TestFloatingColour(t *testing.T) {
	x := newFloatingTest(t, floatingSong)
	if got := x.f.lit(); got != x.s.lk.accent {
		t.Errorf("at first, the words sung are %v, not the accent %v", got, x.s.lk.accent)
	}
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsColor = "white" }) })
	if got := x.f.lit(); got != floatingWhite {
		t.Errorf("white: %v", got)
	}
	x.set(func(s *shell) { s.setPref(func(st *settings.Settings) { st.FloatingLyricsColor = "#ff8800" }) })
	if got := x.f.lit(); got != style.RGB(255, 136, 0) {
		t.Errorf("#ff8800: %v", got)
	}
}

// TestFloatingEpisode shows the chapter of an episode that plays, and the
// next, in place of lyrics.
func TestFloatingEpisode(t *testing.T) {
	s := detailsShell(t, &loaded[media.EpisodeDetails]{done: true, value: testDetails()})
	f := &floating{s: s, lock: func(bool) {}}
	tt := newTester(t, f, f.view, floatingWidth, floatingHeight)
	drain(s)
	tt.Frame()
	if !tt.HasText("Dusk") || !tt.HasText("The barn") || tt.HasText("Paper boats on the river") {
		t.Errorf("an episode: the strip shows %q", tt.Texts())
	}
}

// TestRenderFloating draws the strip to MIXMUSIC_RENDER, for a look: at
// first, and under the pointer.
func TestRenderFloating(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	write := func(x *floatingTest, name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, x.tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	x := newFloatingTest(t, floatingSong)
	x.tt.Advance(1200 * time.Millisecond)
	write(x, "floating")
	x.hover(true)
	write(x, "floating-hover")
}

// TestSungLook lays out a line lit word by word in the middle of its
// width, as the floating lyrics do, and at its start by default, with
// its words where its glyphs are either way.
func TestSungLook(t *testing.T) {
	line := floatingSong.Lines[0]
	key := sungKey{line.Text, ui.Font{Size: 32}, 800, ui.LeftToRight}
	start := shapeSung(key, line.Words)
	// TODO(mygo 1.0): ui.NewTextShadow(x, y, blur, color) is the attribute ui.TextShadow(x, y, blur, color) in 1.0, given to Style
	middle := shapeSungWith(key, sungLook{shadow: ui.NewTextShadow(0, 1, 3, floatingShadow), align: style.Center}, line.Words)
	if len(start.rows) != 1 || len(middle.rows) != 1 {
		t.Fatalf("%d and %d rows", len(start.rows), len(middle.rows))
	}
	a, b := start.rows[0], middle.rows[0]
	if a.box.X > 1 || b.box.X < 100 || b.box.X+b.box.W > 800 {
		t.Errorf("at the start from %v, in the middle from %v", a.box.X, b.box.X)
	}
	if len(b.cells) != len(line.Words) || b.cells[0].x0-a.cells[0].x0 != b.box.X-a.box.X {
		t.Errorf("the words in the middle: %+v", b.cells)
	}
}
