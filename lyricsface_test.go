package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// faceSong is a made-up song whose first line, sung for a minute and a half,
// has the words' times, background vocals, a translation, and, once they are
// made, its Latin letters: MixMusic's faces hold no Cyrillic ones.
var faceSong = lyrics.Lyrics{Synced: true, Source: "Unison", Language: "ru", Lines: []lyrics.Line{
	{TimeMs: 0, Text: "Дом by the harbour (far away)", Words: []lyrics.Word{word("Дом", 0, 30000), word("by the harbour", 30000, 60000), word("(far away)", 60000, 85000)},
		Background: []lyrics.Vocal{{Text: "(far away)", Words: []lyrics.Word{word("(far away)", 60000, 85000)}}}},
	{TimeMs: 90000, Text: "Lanterns lean across the water"},
	{TimeMs: 120000, Text: "Дом with the lanterns on the river"},
}, Translation: &lyrics.Translation{From: "ru", To: "en", Lines: []lyrics.TranslatedLine{{Text: "Quiet harbour in the distance"}, {Text: "Lanterns lean across the water"}, {Text: "Home on the river"}}}}

// inkWide is how wide the letters of the text shown are as drawn, and how high
// its box is: of what stands under it, down lines of its height, for a text
// that shows twice.
func inkWide(t *testing.T, tt *ui.Tester, text string, down int) (wide int, high float32) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q doesn't show: %q", text, tt.Texts())
	}
	r.Y += float32(down) * r.H
	img := tt.Image()
	first, last := -1, -1
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y) + 1; y < int(r.Y+r.H)-1; y++ {
			// Beside the letters: the ground can change down the line.
			if levelsApart(img.RGBAAt(x, y), img.RGBAAt(int(r.X)-3, y)) > 24 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
	}
	return last - first, r.H
}

// saveFaces saves the text's and the lyrics' faces, and shows them, as the
// window does once the app tells of the change.
func saveFaces(s *shell, tt *ui.Tester, text, lyrics string) {
	s.set.TextFont, s.set.LyricsFont = text, lyrics
	s.save()
	s.update(s.refresh)
	for range 3 {
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
	}
}

// miniLyrics opens the lyrics of a mini player, with ly and the settings that
// set changes.
func miniLyrics(t *testing.T, ly lyrics.Lyrics, set ...func(*settings.Settings)) (*shell, *ui.Tester) {
	t.Helper()
	s := miniShell(t, nil)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	for _, fn := range set {
		s.setPref(fn)
	}
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	click(t, s, tt, "Lyrics")
	f.settle(t, s)
	return s, tt
}

// TestLyricsFace sets every line of lyrics in the face chosen for them, in
// each place that shows some, as wide as it is with all text in that face, and
// leaves them in the text's without one (#1484).
func TestLyricsFace(t *testing.T) {
	registerFonts()
	translated := func(st *settings.Settings) {
		st.LyricsTranslate, st.LyricsTranslateMode, st.LyricsTranslateTo = []string{"ru"}, settings.TranslateUnder, "en"
		st.LyricsRomanize = map[string]string{"ru": settings.RomanizeUnder}
	}
	for name, c := range map[string]struct {
		open  func(t *testing.T) (*shell, *ui.Tester)
		lines []string
	}{
		"the panel": {func(t *testing.T) (*shell, *ui.Tester) {
			s, tt := sungIn(t, "ru", faceSong.Lines, 400*time.Millisecond)
			s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics]).value = faceSong
			s.setPref(translated)
			return s, tt
		}, []string{"Дом by the harbour", "(far away)", "Dom by the harbour (far away)", "Quiet harbour in the distance", "Lanterns lean across the water", "Dom with the lanterns on the river"}},
		"the floating lyrics": {func(t *testing.T) (*shell, *ui.Tester) {
			x := newFloatingTest(t, faceSong)
			x.s.setPref(translated)
			return x.s, x.tt
		}, []string{"Quiet harbour in the distance"}},
		"the floating lyrics' line": {func(t *testing.T) (*shell, *ui.Tester) {
			x := newFloatingTest(t, floatingSong)
			return x.s, x.tt
		}, []string{"Paper boats on the river"}},
		"the mini player": {func(t *testing.T) (*shell, *ui.Tester) {
			return miniLyrics(t, floatingSong)
		}, []string{"Paper boats on the river", "Carry what the morning said"}},
		"the mini player's Latin letters": {func(t *testing.T) (*shell, *ui.Tester) {
			return miniLyrics(t, faceSong, translated)
		}, []string{"Dom by the harbour (far away)"}},
		"the mini player's plain lyrics": {func(t *testing.T) (*shell, *ui.Tester) {
			return miniLyrics(t, lyrics.Lyrics{Source: "LRCLIB", Lines: []lyrics.Line{{Text: "Paper boats on the river"}}})
		}, []string{"Paper boats on the river"}},
		"the phone's cover": {func(t *testing.T) (*shell, *ui.Tester) {
			asDevice(t, "android", 390, 844)
			s, tt := coverSheet(t, 390, 844, "Night drive", floatingSong)
			sungAtTime(t, s, tt, 12*time.Second) // past the credit, which takes the place of the line after
			return s, tt
		}, []string{"Paper boats on the river", ""}}, // "" for the line under it, which the lyrics beside the cover show too
		"a music video": {func(t *testing.T) (*shell, *ui.Tester) {
			s, tt, page, _ := videoShell(t, musicVideo())
			s.loads["lyrics:"+musicVideo().ID] = &loaded[lyrics.Lyrics]{done: true, value: faceSong}
			s.setPref(translated)
			waitScript(t, s, page, "mv.load(")
			return s, tt
		}, []string{"Dom by the harbour (far away)", "Quiet harbour in the distance"}},
	} {
		t.Run(name, func(t *testing.T) {
			s, tt := c.open(t)
			type drawn struct {
				wide int
				high float32
			}
			wide := func(text, lyrics string) []drawn {
				t.Helper()
				saveFaces(s, tt, text, lyrics)
				var out []drawn
				for i, line := range c.lines {
					var d drawn
					if line == "" {
						d.wide, d.high = inkWide(t, tt, c.lines[i-1], 1)
					} else {
						d.wide, d.high = inkWide(t, tt, line, 0)
					}
					out = append(out, d)
				}
				return out
			}
			alike := func(a, b drawn) bool {
				d, h := a.wide-b.wide, a.high-b.high
				return d >= -2 && d <= 2 && h > -0.5 && h < 0.5
			}
			plain, all, chosen, over := wide("", ""), wide(faceRound, ""), wide("", faceRound), wide(faceRound, face)
			for i, line := range c.lines {
				if d := all[i].wide - plain[i].wide; d > -4 && d < 4 {
					t.Fatalf("%q is as wide in both faces: %v and %v", line, plain[i], all[i])
				}
				if !alike(chosen[i], all[i]) {
					t.Errorf("%q is %v wide and high in the lyrics' face, not %v", line, chosen[i], all[i])
				}
				if !alike(over[i], plain[i]) {
					t.Errorf("%q is %v wide and high in Selawik under text in another face, not %v", line, over[i], plain[i])
				}
			}
		})
	}
}

// TestLyricsFaceOnStage sets the full-screen lyrics, and Settings' preview of
// them, in the face chosen, in the style's weight and size, and at once as it
// is chosen; without one, or with one the computer lacks, each style keeps its
// own.
func TestLyricsFaceOnStage(t *testing.T) {
	registerFonts()
	for _, st := range lyricStyles {
		for font, want := range map[string]string{"": st.family, "No Such Face 7": st.family, "quicksand": faceRound} {
			got := (&look{lyrics: chosenFace(font)}).lyricStyle(st.id)
			if got.family != want {
				t.Errorf("%s with %q is set in %q, not %q", st.id, font, got.family, want)
			}
			if got.family = st.family; got != st {
				t.Errorf("%s with %q changes more than its face: %+v", st.id, font, got)
			}
		}
	}
	if got := newLook(settings.Settings{Lyrics: settings.Lyrics{LyricsFont: "No Such Face 7"}}, nil, true, "", colorfile.Colors{}).lyrics; got != "" {
		t.Errorf("a face the computer lacks leaves the lyrics in %q", got)
	}
	follows := func(name string, s *shell, tt *ui.Tester, drawn func() string) {
		t.Helper()
		at := func(font string) string {
			saveFaces(s, tt, "", font)
			return drawn()
		}
		own, round := at(""), at(faceRound)
		if own == round {
			t.Errorf("%s: the lines are as wide in both faces: %s", name, own)
		}
		if again := at(""); again != own {
			t.Errorf("%s: back in the style's face, they are %s wide, not %s", name, again, own)
		}
	}
	s, tt := stageOn(t, faceSong.Lines, 400*time.Millisecond, false)
	follows("the stage", s, tt, func() string {
		line, _ := inkWide(t, tt, "Дом by the harbour", 0)
		vocal, _ := inkWide(t, tt, "(far away)", 0)
		return fmt.Sprint(line, vocal)
	})
	s = newTestShell(t)
	tt = tester(t, s)
	show(s, tt, "/settings/appearance")
	if !reveal(tt, "Preview of the full-screen lyrics") {
		t.Fatalf("Settings has no preview: %q", tt.Texts())
	}
	follows("the preview", s, tt, func() string {
		s.lyricsView.previewAt = time.Time{} // from its first line again
		redraw(s)
		tt.Frame()
		line, _ := inkWide(t, tt, previewLines[0], 0)
		return fmt.Sprint(line)
	})
}

// TestLyricsFaceLeavesTitles keeps what the floating lyrics show where there
// are none to follow, the song's title, in the text's face.
func TestLyricsFaceLeavesTitles(t *testing.T) {
	registerFonts()
	x := newFloatingTest(t, lyrics.Lyrics{Source: "LRCLIB", Lines: []lyrics.Line{{Text: "Paper boats on the river"}}})
	title := testTracks[0].Title
	wide := func(text, lyrics string) int {
		saveFaces(x.s, x.tt, text, lyrics)
		w, _ := inkWide(t, x.tt, title, 0)
		return w
	}
	plain, chosen, all := wide("", ""), wide("", faceRound), wide(faceRound, "")
	if plain == all {
		t.Fatalf("%q is as wide in both faces: %d", title, plain)
	}
	if chosen != plain {
		t.Errorf("%q is %d wide with a face for the lyrics, not %d", title, chosen, plain)
	}
}

// TestLyricsFaceMenu offers the style's face first, then MixMusic's own, the
// Glass style's among them, and sets the lyrics alone in the one chosen.
func TestLyricsFaceMenu(t *testing.T) {
	registerFonts()
	first, file := locales.LyricsLookFaceDefault(), locales.AppearanceTypefaceFile()
	got := faceChoices(first, file, "", lyricFaces)
	if got[0] != first || got[1] != face || got[5] != faceInter || got[len(got)-1] != file {
		t.Errorf("the faces are %q", got)
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/settings/playback")
	pick := func(from, to string) settings.Settings {
		t.Helper()
		if !reveal(tt, "Lyrics typeface") {
			t.Fatal("the menu's row doesn't show")
		}
		all := tt.AccessAll()
		i := slices.IndexFunc(all, func(a ui.AccessInfo) bool { return a.Name == "Lyrics typeface" && a.Value == from })
		if i < 0 {
			t.Fatalf("no menu of the lyrics' faces shows %q", from)
		}
		menu := all[i]
		tt.ClickAt(pt(menu.UnclippedBounds.X+menu.UnclippedBounds.W/2, menu.UnclippedBounds.Y+menu.UnclippedBounds.H/2))
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		if to == file { // the last of a long list
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyEnter)
		} else {
			click(t, s, tt, to)
		}
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
		return s.svc.Preferences.Get()
	}
	if st := pick(first, faceMaterial); st.LyricsFont != faceMaterial || st.TextFont != "" || st.TitleFont != "" {
		t.Errorf("the menu sets the lyrics in %q, the text in %q and the titles in %q", st.LyricsFont, st.TextFont, st.TitleFont)
	}
	// A font file not chosen, or that isn't one, leaves the menu as it was, to
	// be asked for again.
	dialog := openFileDialog
	t.Cleanup(func() { openFileDialog = dialog })
	asked := make(chan struct{}, 1)
	bad := filepath.Join(t.TempDir(), "words.ttf")
	if err := os.WriteFile(bad, []byte("not a font"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{nil, {bad}, nil} {
		openFileDialog = func(mygo.OpenDialogOptions) ([]string, error) {
			asked <- struct{}{}
			return paths, nil
		}
		st := pick(faceMaterial, file)
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatalf("Font file… didn't ask for a file, before %q", paths)
		}
		if st.LyricsFont != faceMaterial {
			t.Errorf("without a font file, the lyrics are in %q", st.LyricsFont)
		}
	}
	if st := pick(faceMaterial, first); st.LyricsFont != "" {
		t.Errorf("the style's face leaves the lyrics in %q", st.LyricsFont)
	}
}
