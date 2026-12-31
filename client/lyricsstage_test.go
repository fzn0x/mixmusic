package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/ripple"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// stageSong is made-up lyrics, the fourth line synced word by word.
var stageSong = []lyrics.Line{
	{TimeMs: 0, Text: "Stones remember every tide"},
	{TimeMs: 4000, Text: "Sand keeps the shape of it"},
	{TimeMs: 9000, Text: "Quiet as the harbour light"},
	{TimeMs: 14000, Text: "Slow wind over the pier", Words: []lyrics.Word{
		word("Slow", 14000, 14800), word("wind", 14800, 15600), word("over", 15600, 16400), word("the", 16400, 16800), word("pier", 16800, 18000)}},
	{TimeMs: 19000, Text: "Lifts me, sets me down again"},
	{TimeMs: 24000, Text: "Lantern after lantern"},
	{TimeMs: 29000, Text: "Home is where the tide turns"},
	{TimeMs: 34000, Text: "Carry me back to shore"},
}

// stageCoverURL is the address of the cover stageCover draws.
const stageCoverURL = "https://covers.test/harbour.jpg"

// stageCover is a source that gives every address the same cover: a red
// ground with slanting bands, a little as a record sleeve has.
type stageCover struct {
	// white makes the cover all white, the lightest ground white ink can
	// lie on.
	white bool
}

func (cv stageCover) Image(context.Context, string) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 600, 600))
	for y := range 600 {
		for x := range 600 {
			c := color.RGBA{R: 150, G: 10, B: 14, A: 255}
			if d := (x + y) % 300; d > 170 && d < 240 {
				c = color.RGBA{R: 235, G: 40, B: 40, A: 255}
			}
			if y > 430 {
				c = color.RGBA{R: 20, G: 4, B: 4, A: 255}
			}
			if cv.white {
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img, nil
}

// stageOn plays the first test track, whose made-up lyrics are lines, with
// the song at pos, and shows the stage over the window.
func stageOn(t *testing.T, lines []lyrics.Line, pos time.Duration, cover bool) (*shell, *ui.Tester) {
	t.Helper()
	if cover {
		return stageOnWith(t, lines, pos, stageCover{})
	}
	return stageOnWith(t, lines, pos, nil)
}

// stageOnWith is stageOn, whose track's cover is the image src gives, or
// none, for a nil src.
func stageOnWith(t *testing.T, lines []lyrics.Line, pos time.Duration, src artSource) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	track := testTracks[0]
	if src != nil {
		track.Artwork = []media.Image{{URL: stageCoverURL, Width: 600, Height: 600}}
		s.art.src = src
	}
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: lines}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1280, 820)
	s.toggleStage()
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	s.p.Time(pos, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == pos })
	tt.Frame()
	return s, tt
}

// TestLyricStylesTable keeps the table of styles as the settings list them,
// and each style's fade and blur growing with the distance of a line from
// the one sung, up to the most the style has.
func TestLyricStylesTable(t *testing.T) {
	if len(lyricStyles) != len(settings.LyricStyles) {
		t.Fatalf("%d styles in the table, %d in the settings", len(lyricStyles), len(settings.LyricStyles))
	}
	for i, st := range lyricStyles {
		if st.id != settings.LyricStyles[i] {
			t.Errorf("style %d is %q, the settings' is %q", i, st.id, settings.LyricStyles[i])
		}
		if st.title() == "" || st.description() == "" {
			t.Errorf("%q has no name or no description", st.id)
		}
		if !slices.Contains([]string{face, faceRound, faceMaterial, faceArchivo, faceInter}, st.family) {
			t.Errorf("%q is set in %q, a face MixMusic doesn't bring", st.id, st.family)
		}
		if got := st.depthAt(0, false); got != (lineFade{opacity: 1, scale: 1}) {
			t.Errorf("%q: the line sung is %+v", st.id, got)
		}
		for _, way := range []int{1, -1} {
			was := st.depthAt(0, false)
			for dist := 1; dist <= 9; dist++ {
				d := st.depthAt(way*dist, false)
				if d.opacity > was.opacity || d.opacity > st.dim || d.blur < was.blur || d.blur > st.blur || d.scale >= 1 {
					t.Errorf("%q: %d lines away a line is %+v, after %+v", st.id, way*dist, d, was)
				}
				if flat := st.depthAt(way*dist, true); flat.blur != 0 || flat.opacity != d.opacity || flat.scale != d.scale {
					t.Errorf("%q: %d lines away a line that only fades is %+v, and %+v else", st.id, way*dist, flat, d)
				}
				was = d
			}
			if was.opacity != 0 {
				t.Errorf("%q: a line far away still shows: %+v", st.id, was)
			}
		}
		if lyricStyleOf(st.id).id != st.id {
			t.Errorf("lyricStyleOf(%q) finds %q", st.id, lyricStyleOf(st.id).id)
		}
	}
	if got := lyricStyleOf("nonesuch").id; got != settings.LyricStyles[0] {
		t.Errorf("an unknown style is %q, not the first", got)
	}
	if settings.LyricStyles[0] != settings.LyricStyleSpotlight {
		t.Errorf("the first style, a new install's, is %q, not Spotlight", settings.LyricStyles[0])
	}
}

// TestStageShowsTheLyrics shows the track and its lines over the window,
// the line sung now among them, and plays the song from a line that is
// clicked.
func TestStageShowsTheLyrics(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	if !s.stageOpen().Peek() {
		t.Fatal("the stage didn't open")
	}
	for _, want := range []string{"Midnight City", "Stones remember every tide", "Slow wind over the pier"} {
		if !tt.HasText(want) {
			t.Errorf("the stage doesn't show %q: %q", want, tt.Texts())
		}
	}
	// The line sung comes to the middle of the window, and the next lies
	// below it, in view.
	tt.Advance(time.Second)
	if err := tt.Click("Lifts me, sets me down again"); err != nil {
		t.Fatalf("clicking a line: %v; the window shows %q", err, tt.Texts())
	}
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Position >= 19*time.Second })
}

// TestStageKeys leaves the arrows to seek, as they do outside the stage: the
// stage has no keys for its style or the size of its text, which are
// Settings'. Space still plays and pauses, and Escape closes it. A new
// install's style is Spotlight.
func TestStageKeys(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	if got := s.set.LyricsStyle; got != settings.LyricStyleSpotlight {
		t.Fatalf("the style starts as %q, not Spotlight", got)
	}
	at := s.p.State().Position
	tt.Key(0, ui.KeyRight)
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Position > at })
	tt.Frame()
	forward := s.p.State().Position
	tt.Key(0, ui.KeyLeft)
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Position < forward })
	tt.Frame()
	if !s.stageOpen().Peek() {
		t.Fatal("an arrow closed the stage")
	}
	// The keys that used to change the style and the size do nothing now.
	style, size := s.set.LyricsStyle, s.set.LyricsSize
	for _, key := range []ui.Key{ui.KeyMinus, ui.KeyEqual} {
		tt.Key(0, key)
		drain(s)
		tt.Frame()
	}
	if s.set.LyricsStyle != style || s.set.LyricsSize != size {
		t.Errorf("keys changed the style to %q and the size to %v", s.set.LyricsStyle, s.set.LyricsSize)
	}
	for _, text := range []string{"to switch styles", "text size"} {
		if tt.HasText(text) {
			t.Errorf("the stage still has the hint %q: %q", text, tt.Texts())
		}
	}

	was := s.p.State().Playing
	tt.Key(0, ui.KeySpace)
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Playing != was })
	tt.Frame()
	if !s.stageOpen().Peek() {
		t.Fatal("Space closed the stage")
	}

	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	if s.stageOpen().Peek() {
		t.Error("Escape didn't close the stage")
	}
}

// TestStagePaletteOverStage opens the command palette over the stage, whose
// Escape closes the palette first, and the stage only the next time.
func TestStagePaletteOverStage(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	tt.Key(ui.Cmd, ui.KeyK)
	drain(s)
	tt.Frame()
	if !s.paletteOpen.Peek() {
		t.Fatal("Ctrl+K doesn't open the palette over the stage")
	}
	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	if s.paletteOpen.Peek() || !s.stageOpen().Peek() {
		t.Fatalf("Escape leaves the palette %v and the stage %v: the palette goes first", s.paletteOpen, s.stageOpen().Peek())
	}
	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	if s.stageOpen().Peek() {
		t.Error("a second Escape didn't close the stage")
	}
}

// TestStageOpensFromTheLyrics opens the stage from the button of the lyrics
// panel and from the shortcut the user gave it, as it has none of its own
// (#605), and closes it with the shortcut again.
func TestStageOpensFromTheLyrics(t *testing.T) {
	s, tt := sungIn(t, "en", stageSong, 15200*time.Millisecond)
	stageKeys(s)
	if err := tt.Click("Full-screen lyrics"); err != nil {
		t.Fatalf("the lyrics panel has no button for the stage: %v; the window shows %q", err, tt.Texts())
	}
	drain(s)
	tt.Frame()
	if !s.stageOpen().Peek() {
		t.Fatal("the button didn't open the stage")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
	drain(s)
	tt.Frame()
	if s.stageOpen().Peek() {
		t.Fatal("the shortcut didn't close the stage")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
	drain(s)
	tt.Frame()
	if !s.stageOpen().Peek() {
		t.Fatal("the shortcut didn't open the stage")
	}
}

// stageKeys gives the full-screen lyrics Mod+Alt+F, as Settings › Shortcuts
// does: they have no keys of their own.
func stageKeys(s *shell) {
	if s.set.Shortcuts == nil {
		s.setPref(func(st *settings.Settings) { st.Shortcuts = map[string]string{} })
	}
	s.setPref(func(st *settings.Settings) { st.Shortcuts["view.lyricsStage"] = "Mod+Alt+F" })
}

// TestGlassLyricsInks draws the words to come as faint as the style Glass has
// them, and the next line as faint as those, so that its words don't change
// as it becomes the one sung: less faint in the high contrast form, which the
// stage follows while it shows, in every style.
func TestGlassLyricsInks(t *testing.T) {
	for _, st := range lyricStyles {
		if st.in(false) != st {
			t.Errorf("%q without more contrast is %+v, and not %+v", st.id, st.in(false), st)
		}
		strong := st.in(true)
		for _, a := range []float32{strong.dim * strong.depthAt(1, false).opacity / strong.dim, strong.later} {
			if c := contrast(over(nrgba(stageInk.Alpha(a)), black), black); c < strongText {
				t.Errorf("%q: an ink of %.2f reads at %.2f:1", st.id, a, c)
			}
		}
	}
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	s.setPref(func(st *settings.Settings) { st.LyricsStyle = settings.LyricStyleGlass })
	// shares are how much of white, over the ground beside it, the brightest
	// pixels are of the start of the line text and of its last letters.
	shares := func(text string) (start, end float64) {
		t.Helper()
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("the stage doesn't show %q: %q", text, tt.Texts())
		}
		img := tt.Image()
		column := func(x int) (best float64) {
			for y := int(r.Y); y < int(r.Y+r.H); y++ {
				// The line's box goes on after its words.
				ground := float64(img.RGBAAt(int(r.X+r.W)-2, y).G)
				best = max(best, (float64(img.RGBAAt(x, y).G)-ground)/(255-ground))
			}
			return best
		}
		last := int(r.X + r.W)
		for last > int(r.X) && column(last) < 0.2 {
			last--
		}
		for x := range 40 {
			start, end = max(start, column(int(r.X)+x)), max(end, column(last-x))
		}
		return start, end
	}
	for _, c := range []struct {
		contrast bool
		want     float64
	}{{false, 0.3}, {true, 0.66}, {false, 0.3}} {
		moreContrast(t, s, c.contrast)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		// The song went on meanwhile: back to its second word.
		s.p.Time(15200*time.Millisecond, 200*time.Second)
		drain(s)
		tt.Frame()
		sung, later := shares("Slow wind over the pier")
		if sung < 0.95 || math.Abs(later-c.want) > 0.03 {
			t.Errorf("more contrast %v: the words sung are %.2f of white, and those to come %.2f, not %.2f", c.contrast, sung, later, c.want)
		}
		if next, _ := shares("Lifts me, sets me down again"); math.Abs(next-c.want) > 0.03 {
			t.Errorf("more contrast %v: the next line is %.2f of white, not %.2f", c.contrast, next, c.want)
		}
	}
}

// TestLyricInksAsTheSongGoesOn follows the inks of the next line, its words
// and its background vocals, frame by frame as it becomes the one sung: they
// go from what they were to what they are without a dip between, and those of
// the style Glass stay as faint as they were.
func TestLyricInksAsTheSongGoesOn(t *testing.T) {
	song := slices.Clone(stageSong)
	next, vocal := "Lifts me, sets me down again", "(oh, so slow)"
	song[4].Text = next + " " + vocal
	song[4].Words = []lyrics.Word{word("Lifts", 21000, 21400), word("me,", 21400, 21800), word("sets", 21800, 22200), word("me", 22200, 22600), word("down", 22600, 23000), word("again", 23000, 23500)}
	song[4].Background = []lyrics.Vocal{{Text: vocal, Words: []lyrics.Word{word("(oh,", 22000, 22500), word("so", 22500, 23000), word("slow)", 23000, 23500)}}}
	for _, st := range lyricStyles {
		for _, more := range []bool{false, true} {
			if more && st.id != settings.LyricStyleGlass && st.id != settings.LyricStyleGlow {
				continue
			}
			s, tt := stageOn(t, song, 15200*time.Millisecond, false)
			s.setPref(func(set *settings.Settings) { set.LyricsStyle, set.LyricsBall = st.id, false })
			moreContrast(t, s, more)
			drain(s)
			tt.Frame()
			tt.Advance(2 * time.Second)
			// share is how much of white, over the ground beside it, the
			// brightest pixel of text is, past its first letters, where the "ft"
			// of "Lifts" overlap.
			share := func(text string) (best float64) {
				t.Helper()
				r, ok := tt.Find(text)
				if !ok {
					t.Fatalf("the stage doesn't show %q: %q", text, tt.Texts())
				}
				img := tt.Image()
				for y := int(r.Y); y < int(r.Y+r.H); y++ {
					ground := float64(img.RGBAAt(int(r.X)-4, y).G)
					for x := int(r.X + r.W/4); x < int(r.X+r.W); x++ {
						best = max(best, (float64(img.RGBAAt(x, y).G)-ground)/(255-ground))
					}
				}
				return best
			}
			// The song goes on to the line, none of which is sung for a while.
			s.p.Time(18600*time.Millisecond, 200*time.Second)
			var words, vocals []float64
			for range 24 {
				words, vocals = append(words, share(next)), append(vocals, share(vocal))
				drain(s)
				tt.Advance(33 * time.Millisecond)
			}
			if s.stage.moved.now != 4 {
				t.Fatalf("%q: the song didn't go on to the next line, but is at %d", st.id, s.stage.moved.now)
			}
			for _, is := range []struct {
				of     string
				shares []float64
			}{{"words", words}, {"background vocals", vocals}} {
				first, last := is.shares[0], is.shares[len(is.shares)-1]
				if low := slices.Min(is.shares); low < min(first, last)-0.03 {
					t.Errorf("%q, more contrast %v: the %s of the line that becomes the one sung dip to %.2f of white between %.2f and %.2f", st.id, more, is.of, low, first, last)
				}
				if want := float64(st.in(more).later); st.id == settings.LyricStyleGlass && math.Abs(last-want) > 0.03 {
					t.Errorf("%q, more contrast %v: the %s to come are %.2f of white, not %.2f", st.id, more, is.of, last, want)
				}
			}
		}
	}
}

// TestLyricPreviewKeepsTheLineSung has the line sung in the middle of the
// preview in every style, however big the text and wide its spacing.
func TestLyricPreviewKeepsTheLineSung(t *testing.T) {
	for _, st := range lyricStyles {
		for _, big := range []bool{false, true} {
			s := newTestShell(t)
			s.set.LyricsStyle = st.id
			if big {
				s.set.LyricsSize, s.set.LyricsSpacing = 1.8, 4
			}
			tt := tester(t, s)
			show(s, tt, "/settings/appearance")
			if !reveal(tt, "Preview of the full-screen lyrics") {
				t.Fatalf("Settings has no preview: %q", tt.Texts())
			}
			tt.Frame()
			box, ok := tt.Find("Preview of the full-screen lyrics")
			sung, also := tt.Find(previewLines[0])
			if !ok || !also {
				t.Fatalf("%q: the preview doesn't show its first line: %q", st.id, tt.Texts())
			}
			if off := sung.Y + sung.H/2 - box.Y - box.H/2; math.Abs(float64(off)) > 8 {
				t.Errorf("%q, big %v: the line sung lies %.0f DIPs from the middle of the preview", st.id, big, off)
			}
		}
	}
}

// TestGlassLyricsFarApart lays the lines of the style Glass about twice their
// size apart, with the ball over them and without.
func TestGlassLyricsFarApart(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	// Wide enough for each line to take one row.
	tt.Resize(1700, 900)
	for _, ball := range []bool{true, false} {
		s.setPref(func(st *settings.Settings) { st.LyricsStyle, st.LyricsBall = settings.LyricStyleGlass, ball })
		drain(s)
		tt.Frame()
		tt.Advance(2 * time.Second)
		before, ok := tt.Find("Quiet as the harbour light")
		sung, also := tt.Find("Slow wind over the pier")
		if !ok || !also {
			t.Fatalf("the stage doesn't show the lines: %q", tt.Texts())
		}
		apart := (sung.Y + sung.H/2 - before.Y - before.H/2) / s.lk.size(3)
		if apart < 1.95 || apart > 2.2 {
			t.Errorf("ball %v: the lines lie %.2f times their size apart, not about twice", ball, apart)
		}
	}
}

// TestStageInkReadsOnAnyCover checks the stage's ink, and its quieter one,
// at 4.5:1 on the lightest ground a style can have: that of a white cover
// under its scrim, a bright cover being the worst the stage lies over.
func TestStageInkReadsOnAnyCover(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for _, st := range lyricStyles {
		cover := white
		if st.clear {
			// Its light parts darken as the cover is baked.
			cover = groundReadable(white, st.inks())
		}
		ground := over(color.NRGBA{A: uint8(255 * st.scrim)}, cover)
		for _, ink := range []struct {
			name string
			c    mygostyle.Color
		}{{"ink", stageInk}, {"quieter ink", stageDim}} {
			if got := contrast(over(nrgba(ink.c), ground), ground); got < 4.5 {
				t.Errorf("%s: the stage's %s reads at %.2f:1 on a white cover under a scrim of %v, 4.5:1 at least is needed", st.id, ink.name, got, st.scrim)
			}
		}
	}
}

// TestStageKeyboardOpen opens the stage with a shortcut the user gave it, as
// a user without a pointer does, and finds Space still plays and pauses and
// Enter does nothing: no button of the stage, the close button included,
// takes them.
func TestStageKeyboardOpen(t *testing.T) {
	s, tt := sungIn(t, "en", stageSong, 15200*time.Millisecond)
	stageKeys(s)
	tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
	drain(s)
	tt.Frame()
	if !s.stageOpen().Peek() {
		t.Fatal("the shortcut didn't open the stage")
	}
	for _, key := range []struct {
		name string
		key  ui.Key
	}{{"Space", ui.KeySpace}, {"Enter", ui.KeyEnter}} {
		was := s.p.State().Playing
		tt.Key(0, key.key)
		drain(s)
		tt.Frame()
		if !s.stageOpen().Peek() {
			t.Fatalf("%s closed the stage", key.name)
		}
		if key.key == ui.KeySpace {
			s.settle(t, func(st player.State) bool { return st.Playing != was })
		}
	}
}

// TestLyricStyleSettings lists the styles in Settings › Appearance, in
// the words of the layout, and keeps the one chosen.
func TestLyricStyleSettings(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	// The tests wear the Tiles layout, whose words are lowercase.
	for _, st := range lyricStyles {
		if !tt.HasText(s.lk.words(st.title())) {
			t.Errorf("Settings doesn't list the style %q: %q", st.title(), tt.Texts())
		}
	}
	click(t, s, tt, s.lk.words("Glow"))
	if got := s.set.LyricsStyle; got != settings.LyricStyleGlow {
		t.Errorf("choosing Glow leaves the style %q", got)
	}
	if got := newShell(s.a, s.p).set.LyricsStyle; got != settings.LyricStyleGlow {
		t.Errorf("the style kept is %q", got)
	}
}

// TestLyricBallSwitch sets the bouncing ball from Settings: on in a new
// install, and kept as the user leaves it.
func TestLyricBallSwitch(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	if !s.set.LyricsBall {
		t.Fatal("the ball is off in a new install")
	}
	show(s, tt, "/settings/appearance")
	click(t, s, tt, "Show the bouncing ball")
	if s.set.LyricsBall {
		t.Error("the switch leaves the ball on")
	}
	if newShell(s.a, s.p).set.LyricsBall {
		t.Error("the ball kept is on")
	}
}

// TestLyricPreview builds the preview in Settings › Appearance with nothing
// playing, as it is the first time the page shows: the made-up line sung and
// the lines around it, in the style set, moving on as time passes.
func TestLyricPreview(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	// The preview goes on while it shows: the page scrolls to it.
	if !reveal(tt, "Preview of the full-screen lyrics") {
		t.Fatalf("Settings has no preview: %q", tt.Texts())
	}
	tt.Frame()
	shown := func() (n int) {
		for _, line := range previewLines {
			if tt.HasText(line) {
				n++
			}
		}
		return n
	}
	if got := shown(); got != 3 {
		t.Errorf("the preview shows %d of its lines, not the one sung and the two around it: %q", got, tt.Texts())
	}
	// It asks to be built again as the song goes on, and goes on to the line
	// after.
	first := tt.Texts()
	tt.Advance(previewLineFor + previewTick)
	tt.Frame()
	if got := shown(); got != 3 {
		t.Errorf("a line on, the preview shows %d of its lines", got)
	}
	if slices.Equal(first, tt.Texts()) {
		t.Error("the preview didn't go on to the next line")
	}
	// A style and a size of its own show in it without a reload.
	s.setPref(func(st *settings.Settings) { st.LyricsStyle, st.LyricsSize = settings.LyricStyleBold, 1.5 })
	drain(s)
	tt.Frame()
	if got := shown(); got != 3 {
		t.Errorf("in another style the preview shows %d of its lines", got)
	}
}

// TestGlassLyricsPreviewContrast has the preview's other lines less faint,
// as the full-screen lyrics' are, while the computer asks for more contrast.
func TestGlassLyricsPreviewContrast(t *testing.T) {
	s := newTestShell(t)
	s.set.LyricsStyle = settings.LyricStyleGlass
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	if !reveal(tt, "Preview of the full-screen lyrics") {
		t.Fatalf("Settings has no preview: %q", tt.Texts())
	}
	// The line sung first is in the middle, under the last.
	last := previewLines[len(previewLines)-1]
	tt.Frame()
	faint := brightest(t, tt, last)
	moreContrast(t, s, true)
	drain(s)
	tt.Frame()
	if strong := brightest(t, tt, last); strong < faint+60 {
		t.Errorf("the line before the one sung is %d bright, and %d with more contrast", faint, strong)
	}
}

// brightIn counts the pixels of r in img that are nearly white.
func brightIn(img *image.RGBA, r ui.Rect) int {
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if p := img.RGBAAt(x, y); min(p.R, p.G, p.B) > 170 {
				n++
			}
		}
	}
	return n
}

// TestStageBall puts a ball on the letters of the word being sung, its bottom
// touching their tops, and none with the ball off.
func TestStageBall(t *testing.T) {
	// The line sung follows the song's clock as the window's goes on from the
	// player's time: a second after 14 s, the ball rests on "wind", whose
	// hop to "over" starts at 15.14 s.
	s, tt := stageOn(t, stageSong, 14000*time.Millisecond, false)
	tt.Advance(time.Second)
	if !s.set.LyricsBall {
		t.Fatal("the ball is off in a new install")
	}
	r, ok := tt.Find("Slow wind over the pier")
	if !ok {
		t.Fatalf("the line sung doesn't show: %q", tt.Texts())
	}
	on := tt.Image()
	rig := &s.stage.ball
	if !rig.has || len(rig.cur.spots) != 5 {
		t.Fatalf("the line sung gave the ball's rig %+v", rig.cur)
	}
	spot, size, radius := rig.cur.spots[1], rig.cur.size, rig.cur.radius
	// The ball lies on the spot, in the box just over the tops of the letters:
	// bright, as the lit letters are.
	ball := ui.Rect{X: spot.x - radius - 1, Y: spot.y - 2*radius - 1, W: 2*radius + 2, H: 2*radius + 1}
	withBall := brightIn(on, ball)

	if withBall < int(0.3*ball.W*ball.H) {
		t.Errorf("the pixels of a ball on %+v: %d of %v", spot, withBall, ball.W*ball.H)
	}

	// The ball's bottom is where the tops of the lit capitals and tall letters
	// beside it are: it touches them. They are looked for left of the ball, in
	// the word before it, where it covers nothing.
	left := ui.Rect{X: r.X, Y: spot.y - size/2, W: spot.x - 3*radius - r.X, H: size}
	top := -1
	for y := int(left.Y); y < int(left.Y+left.H) && top < 0; y++ {
		if brightIn(on, ui.Rect{X: left.X, Y: float32(y), W: left.W, H: 1}) > 0 {
			top = y
		}
	}
	if top < 0 || stageAbs(float32(top)-spot.y) > 0.07*size {
		t.Errorf("the ball touches the letters at y %v, where the tops of the letters beside it are at %d, in a font %v high", spot.y, top, size)
	}

	// The ball of a line that no longer gives it goes with it: the line's plan
	// isn't given again.
	was := rig.stamp
	s.setPref(func(st *settings.Settings) { st.LyricsBall = false })
	drain(s)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !rig.stamp.Equal(was) {
		t.Errorf("with the ball off the line gave the ball a plan at %v, after %v", rig.stamp, was)
	}
}

// TestStageBallRoomOnlyWithWordTimes keeps the room above each line for the
// ball only where the lyrics have words with times: most lyrics are timed
// line by line, and never show a ball, so with the ball on, as it is at
// first, they keep their spacing.
func TestStageBallRoomOnlyWithWordTimes(t *testing.T) {
	plain := make([]lyrics.Line, len(stageSong))
	for i, l := range stageSong {
		plain[i] = lyrics.Line{TimeMs: l.TimeMs, Text: l.Text}
	}
	// pitch is how far apart two lines lie, with the ball on or off.
	pitch := func(lines []lyrics.Line, ball bool) float32 {
		t.Helper()
		s, tt := stageOn(t, lines, 15200*time.Millisecond, false)
		s.setPref(func(st *settings.Settings) { st.LyricsBall = ball })
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		return stageMid(t, tt, "Lifts me, sets me down again") - stageMid(t, tt, "Slow wind over the pier")
	}
	if on, off := pitch(plain, true), pitch(plain, false); stageAbs(on-off) > 1 {
		t.Errorf("lyrics timed by line keep room for a ball they don't have: the lines lie %v apart with it on, %v with it off", on, off)
	}
	if on, off := pitch(stageSong, true), pitch(stageSong, false); on <= off+1 {
		t.Errorf("lyrics with words timed keep no room for the ball: the lines lie %v apart with it on, %v with it off", on, off)
	}
}

// stageMid is where the middle of the text shown lies, down the window.
func stageMid(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q doesn't show: %q", text, tt.Texts())
	}
	return r.Y + r.H/2
}

// stageAbs is the size of v.
func stageAbs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// stagePlace is where the middle of the line sung lies in a stage h high.
func stagePlace(h float32) float32 { return ripple.Middle * h }

// stageNoBall is stageOn without the ball, which has the words of each line lie
// a little under its middle.
func stageNoBall(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	s.setPref(func(st *settings.Settings) { st.LyricsBall = false })
	drain(s)
	tt.Frame()
	return s, tt
}

// TestStageRipplesToTheNextLine keeps the line sung at its place, over the
// middle, and, as the song goes on to the next, moves each line up to its own
// rather than have it jump: the farther below, the later, a little too far and
// back.
func TestStageRipplesToTheNextLine(t *testing.T) {
	s, tt := stageNoBall(t)
	tt.Advance(2 * time.Second)
	place := stagePlace(820)
	const sung, next, after, far = "Slow wind over the pier", "Lifts me, sets me down again", "Lantern after lantern", "Home is where the tide turns"
	mids := func() (m [4]float32) {
		for i, text := range []string{sung, next, after, far} {
			m[i] = stageMid(t, tt, text)
		}
		return m
	}
	was := mids()
	if d := was[0] - place; stageAbs(d) > 2 {
		t.Fatalf("the line sung lies %v from its place", d)
	}
	s.p.Time(19500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 19500*time.Millisecond })
	tt.Frame()
	first := mids()
	for i := range first {
		if d := first[i] - was[i]; stageAbs(d) > 3 {
			t.Errorf("line %d jumps %v as the song goes on", i, d)
		}
	}
	way := was[1] - place
	least, prev := first, first
	trails := false
	for range 100 {
		tt.Advance(16 * time.Millisecond)
		now := mids()
		for i := range now {
			if d := now[i] - prev[i]; stageAbs(d) > way/5 {
				t.Fatalf("line %d hops by %v of %v in a frame", i, d, way)
			}
			least[i] = min(least[i], now[i])
		}
		// Half way up, those below have more to go, the farther the more.
		if up := first[1] - now[1]; up > way/3 && up < way*2/3 {
			trails = first[2]-now[2] < up-1 && first[3]-now[3] < first[2]-now[2]-1 && stageAbs(first[0]-now[0]-up) < 2
		}
		prev = now
	}
	if !trails {
		t.Error("the lines below don't trail the one sung")
	}
	if d := prev[1] - place; stageAbs(d) > 1 {
		t.Errorf("the next line ends %v from its place", d)
	}
	for i := range prev {
		if d := first[i] - prev[i] - way; stageAbs(d) > 2 {
			t.Errorf("line %d ends %v from its place", i, d)
		}
		if over := prev[i] - least[i]; over < way*0.02 || over > way*0.06 {
			t.Errorf("line %d goes %v too far of %v, want 4%%", i, over, way)
		}
	}
}

// TestStageRippleCutShort goes on to a third line while the lines still move to
// the second: they go on at the speed they have, and end in their places.
func TestStageRippleCutShort(t *testing.T) {
	s, tt := stageNoBall(t)
	tt.Advance(2 * time.Second)
	const after = "Lantern after lantern"
	at, when, was := stageMid(t, tt, after), tt.Now(), float32(0)
	for i := range 40 {
		if pos := map[int]time.Duration{1: 19500 * time.Millisecond, 11: 24500 * time.Millisecond}[i]; pos > 0 {
			// This may paint a frame or two of its own.
			s.p.Time(pos, 200*time.Second)
			s.settle(t, func(st player.State) bool { return st.Position == pos })
		}
		tt.Frame()
		now := stageMid(t, tt, after)
		// DIPs in a frame of 16 ms.
		speed := (now - at) / float32(tt.Now().Sub(when).Seconds()/0.016)
		if stageAbs(speed-was) > 5 {
			t.Errorf("in frame %d the line goes from %v a frame to %v", i, was, speed)
		}
		if i == 11 && speed > -5 {
			t.Fatalf("the line moves by %v a frame as the song goes on, want it on its way", speed)
		}
		at, when, was = now, tt.Now(), speed
	}
	tt.Advance(2 * time.Second)
	if d := stageMid(t, tt, after) - stagePlace(820); stageAbs(d) > 1 {
		t.Errorf("the line sung ends %v from its place", d)
	}
}

// TestStageRippleOutOfSight has the song go on through three lines while the
// window draws no frame, as one out of sight doesn't: once it draws again, the
// lines go on from where they were, not from three times as far.
func TestStageRippleOutOfSight(t *testing.T) {
	s, tt := stageNoBall(t)
	tt.Advance(2 * time.Second)
	const next = "Lantern after lantern"
	was := stageMid(t, tt, next)
	tt.SetWindowHidden(true)
	for _, pos := range []time.Duration{19500 * time.Millisecond, 24500 * time.Millisecond, 29500 * time.Millisecond} {
		s.p.Time(pos, 200*time.Second)
		deadline := time.Now().Add(5 * time.Second)
		for s.p.State().Position != pos && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		// The window's main thread hears of it, as settle has it do, without
		// the frames settle draws.
		s.playChanged()
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	// The lines are on their way by a frame or two.
	if d := stageMid(t, tt, next) - was; stageAbs(d) > 12 {
		t.Errorf("once the window draws again, a line jumps %v", d)
	}
	tt.Advance(2 * time.Second)
	if d := stageMid(t, tt, "Home is where the tide turns") - stagePlace(820); stageAbs(d) > 1 {
		t.Errorf("the line sung ends %v from its place", d)
	}
}

// TestStageRippleAfterABreak keeps each line where it was as a break ends,
// whose dots under the line before go at once.
func TestStageRippleAfterABreak(t *testing.T) {
	song := []lyrics.Line{
		{TimeMs: 0, Text: "Stones remember every tide", Words: []lyrics.Word{word("Stones", 0, 500), word("remember", 500, 1000), word("every", 1000, 1500), word("tide", 1500, 2000)}},
		{TimeMs: 2000, Text: "Sand keeps the shape", Words: []lyrics.Word{word("Sand", 2000, 2500), word("keeps", 2500, 3000), word("the", 3000, 3500), word("shape", 3500, 4000)}},
		{TimeMs: 14000, Text: "Quiet as the harbour", Words: []lyrics.Word{word("Quiet", 14000, 14500), word("as", 14500, 15000)}},
		{TimeMs: 17000, Text: "Slow wind", Words: []lyrics.Word{word("Slow", 17000, 17500), word("wind", 17500, 18000)}},
	}
	s, tt := stageOn(t, song, 3000*time.Millisecond, false)
	s.setPref(func(st *settings.Settings) { st.LyricsBall = false })
	drain(s)
	at := func(pos time.Duration) {
		s.p.Time(pos, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == pos })
	}
	tops := func() (ys [4]float32) {
		for i, l := range song {
			ys[i] = placeOf(t, tt, l.Text).Y
		}
		return ys
	}
	sung := tops()
	at(9 * time.Second)
	tt.Advance(2 * time.Second)
	at(12 * time.Second)
	tt.Frame()
	was := tops()
	if gap := was[2] - was[1] - (sung[2] - sung[1]); gap < 10 {
		t.Fatalf("the break's dots take %v under the line", gap)
	}
	at(13900 * time.Millisecond)
	tt.Frame()
	for i, y := range tops() {
		if d := y - was[i]; stageAbs(d) > 4 {
			t.Errorf("as the break ends, line %d jumps %v", i, d)
		}
	}
}

// TestStageRippleLongWord keeps the lines where they were as the song goes on,
// next to a line whose one word is wider than the column, and breaks.
func TestStageRippleLongWord(t *testing.T) {
	song := []lyrics.Line{
		{TimeMs: 0, Text: "Stones remember"}, {TimeMs: 9000, Text: "Quiet harbour"}, {TimeMs: 14000, Text: "Slow wind"},
		{TimeMs: 19000, Text: "Lifts me up"}, {TimeMs: 24000, Text: "Misunderstanding"}, {TimeMs: 29000, Text: "Home again"},
	}
	s, tt := stageOn(t, song, 15200*time.Millisecond, false)
	s.setPref(func(st *settings.Settings) { st.LyricsBall = false })
	tt.Resize(800, 600)
	drain(s)
	tt.Advance(2 * time.Second)
	if long, short := placeOf(t, tt, "Misunderstanding"), placeOf(t, tt, "Home again"); long.H < 1.5*short.H {
		t.Fatalf("the long word is %v high, in one row as %v", long.H, short.H)
	}
	was := map[string]float32{}
	for _, l := range song {
		was[l.Text] = placeOf(t, tt, l.Text).Y
	}
	s.p.Time(19500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 19500*time.Millisecond })
	tt.Frame()
	for _, l := range song {
		if d := placeOf(t, tt, l.Text).Y - was[l.Text]; stageAbs(d) > 4 {
			t.Errorf("as the song goes on, %q hops %v", l.Text, d)
		}
	}
}

// TestLyricPreviewOnlyFades has the lines of the preview in Settings blur where
// a GPU draws it, and only fade where none does, as those of the stage.
func TestLyricPreviewOnlyFades(t *testing.T) {
	seen := map[bool][]byte{}
	t.Cleanup(func() { linesOnGPU = (*ui.Painter).Accelerated })
	for _, gpu := range []bool{true, false} {
		linesOnGPU = func(*ui.Painter) bool { return gpu }
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, "/settings/appearance")
		if !reveal(tt, "Preview of the full-screen lyrics") {
			t.Fatalf("Settings has no preview: %q", tt.Texts())
		}
		s.setPref(func(st *settings.Settings) { st.LyricsStyle = settings.LyricStyleGlow })
		drain(s)
		tt.Advance(time.Second)
		seen[gpu] = tt.Image().Pix
	}
	if bytes.Equal(seen[true], seen[false]) {
		t.Error("the lines look the same without a GPU as with one")
	}
}

// TestStageFillsTheWindow makes lines enough to fill the window over and under
// the one sung, where they are the smallest and the window is large.
func TestStageFillsTheWindow(t *testing.T) {
	lines := make([]lyrics.Line, 120)
	for i := range lines {
		lines[i] = lyrics.Line{TimeMs: 2000 * i, Text: fmt.Sprintf("Line %d of the song", i)}
	}
	for _, style := range []settings.LyricStyle{settings.LyricStyleCalm, settings.LyricStyleSpotlight} {
		s, tt := stageOn(t, lines, 120500*time.Millisecond, false)
		s.setPref(func(st *settings.Settings) { st.LyricsStyle, st.LyricsSize = style, 0.6 })
		drain(s)
		tt.Resize(1920, 1080)
		drain(s)
		tt.Advance(time.Second)
		top, foot := float32(1080), float32(0)
		for i := range lines {
			if r, ok := tt.Find(lines[i].Text); ok {
				top, foot = min(top, r.Y), max(foot, r.Y+r.H)
			}
		}
		if top > 0 || foot < 1080 {
			t.Errorf("in %s, the lines made reach from %v to %v of 1080", style, top, foot)
		}
	}
}

// TestStageStill has the lyrics go to the next line at once, as they always
// did, while the system asks for less motion.
func TestStageStill(t *testing.T) {
	s, tt := stageNoBall(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	drain(s)
	tt.Advance(2 * time.Second)
	s.p.Time(19500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 19500*time.Millisecond })
	tt.Frame()
	tt.Frame()
	if d := stageMid(t, tt, "Lifts me, sets me down again") - stagePlace(820); stageAbs(d) > 2 {
		t.Errorf("under Reduce Motion, the next line lies %v from its place", d)
	}
}

// TestStageBlursOnGPU blurs the lines away from the one sung on a GPU, and
// only fades them without one, and on a phone.
func TestStageBlursOnGPU(t *testing.T) {
	for _, c := range []struct{ gpu, phone, flat bool }{{true, false, false}, {false, false, true}, {true, true, true}} {
		t.Run(fmt.Sprintf("GPU %v, phone %v", c.gpu, c.phone), func(t *testing.T) {
			was := linesOnGPU
			linesOnGPU = func(*ui.Painter) bool { return c.gpu }
			t.Cleanup(func() { linesOnGPU = was })
			if c.phone {
				asDevice(t, "android", 360, 800)
			}
			s, tt := stageNoBall(t)
			tt.Advance(time.Second)
			if flat := s.stage.flatLines().Peek(); flat != c.flat {
				t.Errorf("the lines only fade: %v, want %v", flat, c.flat)
			}
			// Lines that blur are painted in layers of their own as they move,
			// and those that only fade in hardly any.
			before := tt.Stats().Layers
			s.p.Time(19500*time.Millisecond, 200*time.Second)
			s.settle(t, func(st player.State) bool { return st.Position == 19500*time.Millisecond })
			tt.Advance(2 * stageFade)
			if n := tt.Stats().Layers - before; (n < 40) != c.flat {
				t.Errorf("%d layers are painted as the lines move, where they only fade: %v", n, c.flat)
			}
		})
	}
}

// TestStageKeepsBlurredLines paints the lines that wait, which blur, no more
// than it must: not for the frames the line sung asks for, and, as the lines
// move, only as their looks change.
func TestStageKeepsBlurredLines(t *testing.T) {
	was := linesOnGPU
	linesOnGPU = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { linesOnGPU = was })
	s, tt := stageNoBall(t)
	tt.Advance(2 * time.Second)
	painted := func(frames int) int {
		before := tt.Stats().Layers
		for range frames {
			tt.Frame()
		}
		return tt.Stats().Layers - before
	}
	if n := painted(20); n > 0 {
		t.Errorf("at rest, 20 frames paint lines %d times", n)
	}
	s.p.Time(19500*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 19500*time.Millisecond })
	if n := painted(1); n == 0 {
		t.Error("the lines take their new looks without being painted")
	}
	// Their looks settle before the last lines do, which trail the others.
	tt.Advance(stageFade)
	const last = "Carry me back to shore"
	at := stageMid(t, tt, last)
	// Once or twice for each as it settles, not in every frame.
	if n := painted(20); n > 40 {
		t.Errorf("as lines move, their looks settled, 20 frames paint them %d times", n)
	}
	if d := stageMid(t, tt, last) - at; d < 1 {
		t.Errorf("the last line moves by %v, want it still on its way back", d)
	}
}

// TestStageHidesFarLines keeps a click on a line too far from the one sung to
// show from seeking there, until the user reads back, when it shows.
func TestStageHidesFarLines(t *testing.T) {
	const far = "Home is where the tide turns"
	s, tt := stageOn(t, stageSong, 200*time.Millisecond, false)
	// Paused, the line sung stays while the test waits.
	s.p.Pause()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	s.setPref(func(st *settings.Settings) { st.LyricsBall, st.LyricsSize = false, 0.6 })
	drain(s)
	tt.Advance(time.Second)
	seek := func() time.Duration {
		r, ok := tt.Find(far)
		if !ok {
			t.Fatalf("%q isn't made: %q", far, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X + 20, Y: r.Y + r.H/2})
		drain(s)
		return s.p.State().Position
	}
	if at := seek(); at >= 29*time.Second {
		t.Errorf("a click where a hidden line lies plays from %v", at)
	}
	tt.Scroll(pt(640, 410), 0, 2)
	tt.Frame()
	tt.Advance(stageFade)
	seek()
	s.settle(t, func(st player.State) bool { return st.Position >= 29*time.Second })
	// A screen reader's press, which IgnoreInput lets through, plays from any
	// line; a Tester can't send one.
}

// TestStageFadesAsTheUserReads fades the lines of the stage away from the
// line sung, rather than jumping, to where they all read as the user
// scrolls the lyrics to read back, and back once they stop.
func TestStageFadesAsTheUserReads(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	// Paused, the line sung stays while the test waits.
	s.p.Pause()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Advance(time.Second)
	const far = "Lantern after lantern"
	at := brightest(t, tt, far)
	tt.Scroll(pt(640, 410), 0, 2)
	tt.Frame()
	tt.Advance(stageFade / 4)
	fading := brightest(t, tt, far)
	tt.Advance(stageFade)
	read := brightest(t, tt, far)
	if !(at < fading && fading < read) {
		t.Errorf("a line two from the one sung goes from %d to %d to %d as the user reads, want it to fade up", at, fading, read)
	}
	// A quarter of the fade after the user stops reading, lyricsPause
	// after their scroll.
	tt.Advance(lyricsPause() - stageFade)
	back := brightest(t, tt, far)
	tt.Advance(stageFade)
	if after := brightest(t, tt, far); !(after < back && back < read) || after > at+at/20 {
		t.Errorf("once the user stops reading, the line goes from %d to %d to %d, want it to fade back to %d", read, back, after, at)
	}
}

// TestStageCentersWhenTheLookChanges centers the line sung again, at once,
// when a style or a size changes the height of the lines.
func TestStageCentersWhenTheLookChanges(t *testing.T) {
	s, tt := stageOn(t, stageSong, 24500*time.Millisecond, false)
	tt.Advance(time.Second)
	middle := stagePlace(820)
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"the ball off", func() { s.setPref(func(st *settings.Settings) { st.LyricsBall = false }) }},
		{"a larger style", func() { s.setPref(func(st *settings.Settings) { st.LyricsStyle = settings.LyricStyleBold }) }},
		{"a larger size", func() { s.setPref(func(st *settings.Settings) { st.LyricsSize = 1.6 }) }},
		{"a smaller size", func() { s.setPref(func(st *settings.Settings) { st.LyricsSize = 0.7 }) }},
	} {
		step.do()
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		if d := stageMid(t, tt, "Lantern after lantern") - middle; stageAbs(d) > 2 {
			t.Errorf("after %s, the line sung lies %v from its place", step.name, d)
		}
	}
}

// TestStageFollowsTheWindow centers the line sung again when the window
// changes size, which wraps the lines anew.
func TestStageFollowsTheWindow(t *testing.T) {
	s, _ := stageNoBall(t)
	narrow := testerOf(t, s, 960, 640)
	narrow.Advance(time.Second)
	if d := stageMid(t, narrow, "Slow wind over the pier") - stagePlace(640); stageAbs(d) > 2 {
		t.Errorf("in a narrow window the line sung lies %v from its place", d)
	}
}

// TestStageLineBetweenReports goes on to the next line at its time while
// a Spotify device plays, between its reports, which come once a second
// (#1034): the line changed only with the next report, its first words
// sung already.
func TestStageLineBetweenReports(t *testing.T) {
	s, tt := stageOn(t, stageSong, 13*time.Second, false)
	s.editPlay(func(st *player.State) { st.Source = &player.Source{Mode: player.ModeConnect} })
	tt.Frame()
	if got := s.lyricsView.stage.scrolled; got != 2 {
		t.Fatalf("at 13 s the stage follows line %d, want 2", got)
	}
	// No report comes: the line of 14 s starts by the song's clock.
	tt.Advance(time.Second)
	if got := s.lyricsView.stage.scrolled; got != 3 {
		t.Errorf("a second on, with no report, the stage follows line %d, want 3", got)
	}
}

// TestStageUpright stacks the stage on a phone held upright: the cover
// small, beside the title, at the top, and the lyrics across the width
// under them, in smaller lines. A computer's stage left the lyrics a column
// a third of the width, a word or two a line. The close button shows, and
// the system's bar goes while the stage shows.
func TestStageUpright(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s, _ := stageOn(t, stageSong, 15200*time.Millisecond, false)
	tt := testerOf(t, s, 360, 800)
	// The status bar over the top, the home bar under the foot.
	tt.SetInsets(24, 0, 48, 0)
	tt.Advance(time.Second)
	// The player bar under the stage shows the title too.
	var head, closer ui.Rect
	for _, a := range tt.AccessAll() {
		switch {
		case a.Name == "Midnight City" && a.Bounds.Y < 200:
			head = a.Bounds
		case a.Name == locales.LyricsStageClose():
			closer = a.Bounds
		}
	}
	if head.H == 0 || head.Y < 24 {
		t.Errorf("the title isn't at the top, under the status bar: at %v", head)
	}
	if closer.H == 0 || closer.Y < 24 || closer.Y+closer.H < head.Y {
		t.Errorf("the close button lies at %v, the title at %v", closer, head)
	}
	if s.router.SystemStack {
		t.Error("the system's bar stays over the stage")
	}
	r, ok := tt.Find("Lifts me, sets me down again")
	if !ok {
		t.Fatalf("the next line doesn't show: %q", tt.Texts())
	}
	// A line of the default style is 51 DIPs high on a computer: on a phone,
	// this one takes two lines at most, from the start of the window.
	if r.X > 40 || r.H > 100 {
		t.Errorf("the line lies at %v, not across the width", r)
	}
	lines := s.lyricsView.stage.list.LayoutBounds()
	// The room for the ball has the text a little under the line's middle.
	if d := stageMid(t, tt, "Slow wind over the pier") - lines.Y - stagePlace(lines.H); stageAbs(d) > 8 {
		t.Errorf("the line sung lies %v from its place", d)
	}
	if err := tt.Click(locales.LyricsStageClose()); err != nil {
		t.Fatalf("closing: %v", err)
	}
	tt.Frame()
	if s.stageOpen().Peek() || !s.router.SystemStack {
		t.Errorf("closed, the stage shows %v, the system's bar %v", s.stageOpen().Peek(), s.router.SystemStack)
	}
}

// TestStageTallWindow stacks the stage in every window taller than it is
// wide, as a portrait monitor's or a tablet's held upright: the cover, with
// the player's buttons and the title, over the lyrics, which start at the
// window's side, with the queue beside them where it fits. A wider window has
// the cover beside the lyrics.
func TestStageTallWindow(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	s.p.AddToQueue(testTracks[1:2])
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	for _, c := range []struct {
		w, h           int
		stacked, queue bool
	}{{700, 1000, true, false}, {820, 1180, true, true}, {1080, 1920, true, true}, {601, 640, true, false},
		{820, 820, false, true}, {1180, 820, false, true}, {700, 600, false, false}} {
		tt.Resize(float32(c.w), float32(c.h))
		tt.Advance(time.Second)
		at := map[string]ui.Rect{}
		for _, a := range tt.AccessAll() {
			// The stage comes after the page and the player bar under it.
			at[a.Name] = a.Bounds
		}
		line, ok := tt.Find("Lifts me, sets me down again")
		if !ok {
			t.Fatalf("%dx%d: the next line doesn't show: %q", c.w, c.h, tt.Texts())
		}
		play, next := at[locales.CmdPlayerNext()], at[locales.TracksPlay(testTracks[1].Title)]
		if play.H == 0 || play.X < 0 || play.Y+play.H > float32(c.h) {
			t.Errorf("%dx%d: the player's buttons lie at %v", c.w, c.h, play)
		}
		if stacked := line.X < 80 && line.Y > play.Y+play.H; stacked != c.stacked {
			t.Errorf("%dx%d: stacked %v, with the buttons at %v and a line at %v", c.w, c.h, stacked, play, line)
		}
		if (next.H > 0) != c.queue || c.queue && (next.X < line.X+line.W || next.X+next.W > float32(c.w) || next.Y+next.H > float32(c.h)) {
			t.Errorf("%dx%d: the queue's cover lies at %v, beside a line at %v", c.w, c.h, next, line)
		}
		if r := s.lyricsView.stage.list.LayoutBounds(); r.Y < 0 || r.Y+r.H > float32(c.h)+0.5 || c.stacked && r.Y < play.Y+play.H {
			t.Errorf("%dx%d: the lyrics lie at %v, with the buttons over them at %v", c.w, c.h, r, play)
		}
		if closer := at[locales.LyricsStageClose()]; closer.H == 0 || closer.Y+closer.H > line.Y {
			t.Errorf("%dx%d: the close button lies at %v, a line at %v", c.w, c.h, closer, line)
		}
	}
}

// TestStageTallWindowSides keeps the player's buttons left to right in a
// window that reads right to left, as media controls are, and what the stage
// shows clear of the window's own buttons.
func TestStageTallWindowSides(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	tt.Resize(1080, 1920)
	for _, dir := range []ui.Direction{ui.LeftToRight, ui.RightToLeft} {
		tt.SetDirection(dir)
		for _, bar := range []ui.TitleBar{{}, macTitleBar} {
			tt.SetTitleBar(bar)
			drain(s)
			tt.Advance(time.Second)
			at := map[string]ui.Rect{}
			for _, a := range tt.AccessAll() {
				at[a.Name] = a.Bounds
			}
			before, after := at[locales.CmdPlayerPrevious()], at[locales.CmdPlayerNext()]
			if before.H == 0 || before.X+before.W > after.X {
				t.Errorf("%v: the previous track's button lies at %v, the next's at %v", dir, before, after)
			}
			// The cover lies as high as its room, under the window's buttons.
			if head := s.lyricsView.stage.list.LayoutBounds().Y - 240 - 16; head < bar.Height || head < 20 {
				t.Errorf("%v: the cover starts %v down, under the window's buttons, %v high", dir, head, bar.Height)
			}
		}
	}
}

// TestStageWithoutATrack shows nothing, and says why.
func TestStageWithoutATrack(t *testing.T) {
	s := newTestShell(t)
	s.toggleStage()
	if s.stageOpen().Peek() {
		t.Error("the stage opened with nothing playing")
	}
	if len(s.notes) == 0 {
		t.Error("nothing says why the stage doesn't open")
	}
}

// TestStageRender draws each style of the stage to MIXMUSIC_RENDER, for a
// look: blur and glow are for the eye.
func TestStageRender(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, true)
	coversLoad(t, s, tt)
	for _, id := range settings.LyricStyles {
		s.setPref(func(st *settings.Settings) { st.LyricsStyle = id })
		renderTo(t, s, tt, dir, "stage-"+string(id))
	}
	// A narrow window, where the sides give way to the lyrics.
	s.setPref(func(st *settings.Settings) { st.LyricsStyle = settings.LyricStyleSpotlight })
	renderSized(t, s, tt, 960, 640, dir, "stage-narrow")
	// Without the ball.
	s.setPref(func(st *settings.Settings) { st.LyricsBall = false })
	renderTo(t, s, tt, dir, "stage-spotlight-noball")
	s.setPref(func(st *settings.Settings) { st.LyricsBall = true })
	// The covers of the queue, with covers in them.
	qs, qtt := stageQueueWith(t, stageCover{})
	coversLoad(t, qs, qtt)
	renderTo(t, qs, qtt, dir, "stage-queue")
	// The preview in Settings.
	s.stageOpen().Set(false)
	for _, id := range []settings.LyricStyle{settings.LyricStyleSpotlight, settings.LyricStyleGlow, settings.LyricStyleCalm, settings.LyricStyleGlass} {
		s.setPref(func(st *settings.Settings) { st.LyricsStyle = id })
		show(s, tt, "/settings/appearance")
		reveal(tt, "Preview of the full-screen lyrics")
		renderTo(t, s, tt, dir, "preview-"+string(id))
	}
	// A white cover is the worst ground for white ink.
	s, tt = stageOnWith(t, stageSong, 15200*time.Millisecond, stageCover{white: true})
	coversLoad(t, s, tt)
	for _, id := range []settings.LyricStyle{settings.LyricStyleGlow, settings.LyricStyleCalm, settings.LyricStyleGlass} {
		s.setPref(func(st *settings.Settings) { st.LyricsStyle = id })
		renderTo(t, s, tt, dir, "stage-white-"+string(id))
	}
}

// coversLoad runs the window until the covers it asked for are loaded.
func coversLoad(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		drain(s)
		tt.Frame()
		ready := len(s.art.m) > 0
		for _, e := range s.art.m {
			ready = ready && e.bmp != nil
		}
		if ready {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the cover didn't load")
		}
	}
}

// TestStageGroundUnderTheLyrics finds the line sung painted white over the
// blurred cover, not hidden under it: absolute elements paint above those in
// the flow unless told otherwise.
func TestStageGroundUnderTheLyrics(t *testing.T) {
	_, tt := stageOn(t, stageSong, 15200*time.Millisecond, true)
	// The stage glides to the line sung after the seek: look once it's
	// there. The glide's first frame has the line between places, its
	// letters above its box: one pixel of them inside on MyGo 0.11, none
	// with beta.15's unhinted text on Linux.
	tt.Advance(time.Second)
	r, ok := tt.Find("Slow wind over the pier")
	if !ok {
		t.Fatalf("the stage doesn't show the line sung: %q", tt.Texts())
	}
	img := tt.Image()
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			if c := img.RGBAAt(x, y); c.R > 240 && c.G > 240 && c.B > 240 {
				return
			}
		}
	}
	t.Error("no white pixel where the line sung is: the ground covers the lyrics")
}

// TestStageBilingualModes renders embedded bilingual lyrics on the full-screen
// stage in under, above, and only modes (and saves PNGs when MIXMUSIC_RENDER is set).
func TestStageBilingualModes(t *testing.T) {
	s := newTestShell(t)
	track := testTracks[0]
	track.Title = "BLOODLUST"
	track.Artwork = []media.Image{{URL: stageCoverURL, Width: 600, Height: 600}}
	s.art.src = stageCover{}
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{
		Synced:   true,
		Source:   "YouTube video & comments",
		Language: "ja",
		Lines: []lyrics.Line{
			{TimeMs: 0, Text: "Jimen ni hizamazuki, namida ni nureru,"},
			{TimeMs: 14000, Text: "Awaremi motome, jibun no kachi wo inoru,"},
			{TimeMs: 24000, Text: "Demo kotae wa shizuka, yabureta sakebi ni,"},
		},
		Translation: &lyrics.Translation{
			From: "ja",
			To:   "en",
			Lines: []lyrics.TranslatedLine{
				{Text: "Kneeling on the ground, drenched in tears,"},
				{Text: "Seeking compassion, praying for my worth,"},
				{Text: "But the answer is silent, in a broken cry,"},
			},
		},
	}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1280, 820)
	s.toggleStage()
	drain(s)
	tt.Frame()
	coversLoad(t, s, tt)

	dir := os.Getenv("MIXMUSIC_RENDER")
	s.setPref(func(st *settings.Settings) { st.LyricsTranslateMode = settings.TranslateUnder })
	drain(s)
	tt.Frame()
	got := tt.Texts()
	if i := slices.Index(got, "Jimen ni hizamazuki, namida ni nureru,"); i < 0 || i+1 >= len(got) || got[i+1] != "Kneeling on the ground, drenched in tears," {
		t.Fatalf("stage under: %q", got)
	}
	if dir != "" {
		renderTo(t, s, tt, dir, "bilingual-stage-under")
	}

	s.setPref(func(st *settings.Settings) { st.LyricsTranslateMode = settings.TranslateAbove })
	drain(s)
	tt.Frame()
	got = tt.Texts()
	if i := slices.Index(got, "Kneeling on the ground, drenched in tears,"); i < 0 || i+1 >= len(got) || got[i+1] != "Jimen ni hizamazuki, namida ni nureru," {
		t.Fatalf("stage above: %q", got)
	}
	if dir != "" {
		renderTo(t, s, tt, dir, "bilingual-stage-above")
	}

	s.setPref(func(st *settings.Settings) { st.LyricsTranslateMode = settings.TranslateOnly })
	drain(s)
	tt.Frame()
	got = tt.Texts()
	if !slices.Contains(got, "Kneeling on the ground, drenched in tears,") || slices.Contains(got, "Jimen ni hizamazuki, namida ni nureru,") {
		t.Fatalf("stage only: %q", got)
	}
	if dir != "" {
		renderTo(t, s, tt, dir, "bilingual-stage-only")
	}
}
