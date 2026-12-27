package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// peakContrast returns the highest WCAG contrast ratio between any pixel
// in r and the line's background pixel just above r.
func peakContrast(img *image.RGBA, r ui.Rect) float64 {
	gx := min(max(int(r.X+r.W/2), img.Rect.Min.X), img.Rect.Max.X-1)
	gy := min(max(int(r.Y)-3, img.Rect.Min.Y), img.Rect.Max.Y-1)
	g := img.RGBAAt(gx, gy)
	bg := color.NRGBA{R: g.R, G: g.G, B: g.B, A: 255}
	best := 1.0
	y0 := max(int(r.Y), img.Rect.Min.Y)
	y1 := min(int(r.Y+r.H), img.Rect.Max.Y)
	x0 := max(int(r.X), img.Rect.Min.X)
	x1 := min(int(r.X+r.W), img.Rect.Max.X)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			p := img.RGBAAt(x, y)
			c := color.NRGBA{R: p.R, G: p.G, B: p.B, A: 255}
			if cr := contrast(c, bg); cr > best {
				best = cr
			}
		}
	}
	return best
}

// TestLyricsContrastInvariants checks that active, unsung, past, upcoming
// and Dim-mode synced lyrics inks keep a clear non-inverted contrast
// hierarchy across every built-in theme, layout design, and artwork color
// on both bg and surface (#1245).
func TestLyricsContrastInvariants(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		for _, layout := range settings.Layouts {
			for _, art := range contrastArtworks {
				k := contrastLook(s, th.ID, layout, art)
				bg := nrgba(k.bg)
				surf := over(nrgba(k.surface), bg)
				lit := nrgba(k.lyricsLitInk())
				dim := nrgba(k.lyricsDimInk())
				past := nrgba(k.lyricsPastInk())
				muted := nrgba(k.muted)

				litBg := contrast(over(lit, bg), bg)
				dimBg := contrast(over(dim, bg), bg)
				pastBg := contrast(over(past, bg), bg)
				upcomingBg := contrast(mix(bg, over(dim, bg), restOpacity), bg)
				mutedDim1Bg := contrast(mix(bg, over(muted, bg), 0.6), bg)

				litSurf := contrast(over(lit, surf), surf)
				dimSurf := contrast(over(dim, surf), surf)
				mutedDim1Surf := contrast(mix(surf, over(muted, surf), 0.6), surf)

				what := fmt.Sprintf("%s, %s, artwork %q", th.ID, layout, art)
				if litBg < 4.5 {
					t.Errorf("%s: lit on bg=%.2f < 4.50", what, litBg)
				}
				if litSurf < 4.5 {
					t.Errorf("%s: lit on surface=%.2f < 4.50", what, litSurf)
				}
				if litBg <= dimBg+0.8 {
					t.Errorf("%s: lit on bg=%.2f not clearly above dim=%.2f", what, litBg, dimBg)
				}
				if litSurf <= dimSurf+0.8 {
					t.Errorf("%s: lit on surface=%.2f not clearly above dim=%.2f", what, litSurf, dimSurf)
				}
				if math.Abs(upcomingBg-pastBg) > 0.1 {
					t.Errorf("%s: upcoming=%.2f not balanced with past=%.2f", what, upcomingBg, pastBg)
				}
				if litBg <= mutedDim1Bg {
					t.Errorf("%s: LyricOthersDim dist-1 muted on bg=%.2f >= lit=%.2f", what, mutedDim1Bg, litBg)
				}
				if litSurf <= mutedDim1Surf {
					t.Errorf("%s: LyricOthersDim dist-1 muted on surface=%.2f >= lit=%.2f", what, mutedDim1Surf, litSurf)
				}
			}
		}
	}
}

// TestPhoneLyricsWordContrastNotInverted checks that word-by-word synced
// lyrics on a phone show sung words with stronger contrast than unsung
// words and inactive lines on both light and dark themes, and that a
// finished resting line matches the upcoming line below it (#1245).
func TestPhoneLyricsWordContrastNotInverted(t *testing.T) {
	drawnLines(t)
	lines := []lyrics.Line{
		{TimeMs: 0, Text: "Paper sails", Words: []lyrics.Word{word("Paper", 0, 500), word("sails", 500, 900)}},
		{TimeMs: 1000, Text: "Lanterns drifting home", Words: []lyrics.Word{word("Lanterns", 1000, 2000), word("drifting", 2000, 3000), word("home", 3000, 4000)}},
		{TimeMs: 60000, Text: "Quiet harbour", Words: []lyrics.Word{word("Quiet", 60000, 60500), word("harbour", 60500, 61000)}},
	}
	for _, tc := range []struct {
		name  string
		theme string
		art   string
	}{
		{"daylight", "daylight", ""},
		{"material", "material", ""},
		{"mix-gold", "mix", "#ffe600"},
		{"mix-navy", "mix", "#0a1a6e"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asDevice(t, "android", 393, 873)
			s := newTestShell(t)
			s.setPref(func(st *settings.Settings) {
				st.FollowSystem = false
				st.Theme = tc.theme
				st.Layout = settings.LayoutBlend
				st.DynamicAccent = false
				st.Accent = tc.art
				st.CoverLyrics = false // the same lines, under the cover
			})
			s.restyle()
			s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{
				done:  true,
				value: lyrics.Lyrics{Synced: true, Source: "Better Lyrics", Language: "en", Lines: lines},
			}
			s.p.PlayTracks(testTracks[:1], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, 393, 873)
			at := func(pos time.Duration) {
				t.Helper()
				s.p.Time(pos, 200*time.Second)
				s.settle(t, func(st player.State) bool { return st.Position == pos })
				tt.Frame()
			}
			at(1500 * time.Millisecond)
			s.openNowSheet()
			s.phone.pages.Set(sheetLyrics)
			tt.Frame()
			tt.Advance(time.Second)
			img := tt.Image()
			words := wordsOf(t, s, tt, s.lk.size(2), "Lanterns drifting home", "Lanterns", "drifting", "home")
			sungCR := peakContrast(img, words[0])
			unsungCR := peakContrast(img, words[2])
			pastR := lineAt(t, tt, "Paper sails")
			nextR := lineAt(t, tt, "Quiet harbour")
			pastCR := peakContrast(img, pastR)
			nextCR := peakContrast(img, nextR)
			if sungCR <= unsungCR || sungCR <= pastCR || sungCR <= nextCR {
				t.Errorf("mid-line contrast inverted: sung=%.2f unsung=%.2f past=%.2f next=%.2f", sungCR, unsungCR, pastCR, nextCR)
			}

			// During a >4s break after the line finishes, the resting line
			// must match the upcoming line below it (catches restOpacity=1.0).
			at(12 * time.Second)
			tt.Advance(time.Second)
			img = tt.Image()
			restCR := peakContrast(img, lineAt(t, tt, "Lanterns drifting home"))
			nextCR = peakContrast(img, lineAt(t, tt, "Quiet harbour"))
			if math.Abs(nextCR-restCR) > 0.25 {
				t.Errorf("resting line unbalanced with upcoming line: rest=%.2f next=%.2f", restCR, nextCR)
			}
		})
	}
}

// TestLyricsVocalsDimNotDoubleFaded verifies that background vocals on
// inactive lines under LyricOthersDim use muted ink like their lead line
// instead of double-fading with lyricsDimInk (#1245).
func TestLyricsVocalsDimNotDoubleFaded(t *testing.T) {
	lines := []lyrics.Line{
		{TimeMs: 1000, Text: "Line one", Words: []lyrics.Word{word("Line", 1000, 1500), word("one", 1500, 2000)}},
		{TimeMs: 5000, Text: "Line two"},
		{TimeMs: 9000, Text: "Line three"},
		{TimeMs: 13000, Text: "Paper kites (echo)", Words: []lyrics.Word{word("Paper", 13000, 13500), word("kites", 13500, 14000), word("(echo)", 13800, 14500)},
			Background: []lyrics.Vocal{{Text: "(echo)", Words: []lyrics.Word{word("(echo)", 13800, 14500)}}}},
	}
	s, tt := sungIn(t, "en", lines, 1500*time.Millisecond)
	s.setPref(func(st *settings.Settings) { st.LyricsOthers = settings.LyricOthersDim })
	tt.Frame()
	tt.Advance(time.Second)
	img := tt.Image()
	leadCR := peakContrast(img, lineAt(t, tt, "Paper kites"))
	vocalCR := peakContrast(img, lineAt(t, tt, "(echo)"))
	if vocalCR < leadCR-0.15 {
		t.Errorf("distance-3 background vocal double-faded: vocal=%.2f lead=%.2f", vocalCR, leadCR)
	}
}

// TestLyricsSecondaryAndMiniPanelContrast verifies that romanized and
// translated sub-lines in the panel and the next line in the mini player
// stay softer than sung words on light themes (#1245).
func TestLyricsSecondaryAndMiniPanelContrast(t *testing.T) {
	for _, theme := range []string{"daylight", "material"} {
		t.Run(theme, func(t *testing.T) {
			lines := []lyrics.Line{
				{TimeMs: 1000, Text: "قلب حبيب", Words: []lyrics.Word{word("قلب", 1000, 2000), word("حبيب", 2000, 3000)}},
				{TimeMs: 60000, Text: "بحر", Words: []lyrics.Word{word("بحر", 60000, 61000)}},
			}
			tr := translated{lyrics.Translation{From: "ar", To: "en", Lines: []lyrics.TranslatedLine{
				{Text: "Beloved heart", Romanized: "qalb habib"},
				{Text: "Sea", Romanized: "bahr"},
			}}, true}
			s := newTestShell(t)
			s.setPref(func(st *settings.Settings) {
				st.FollowSystem = false
				st.Theme = theme
				st.Layout = settings.LayoutBlend
				st.LyricsRomanize = map[string]string{"ar": settings.RomanizeUnder}
				st.LyricsTranslate = []string{"ar"}
				st.LyricsTranslateMode = settings.TranslateUnder
				st.LyricsTranslateTo = "en"
			})
			s.restyle()
			s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "ar", Lines: lines}}
			s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: tr}
			s.p.PlayTracks(testTracks[:1], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			s.p.Time(1500*time.Millisecond, 200*time.Second)
			s.settle(t, func(st player.State) bool { return st.Position == 1500*time.Millisecond })
			tt := testerOf(t, s, 1280, 900)
			s.open("/lyrics")
			drain(s)
			tt.Frame()
			img := tt.Image()
			sungCR := peakContrast(img, lineAt(t, tt, "قلب حبيب"))
			romanCR := peakContrast(img, lineAt(t, tt, "qalb habib"))
			meanCR := peakContrast(img, lineAt(t, tt, "Beloved heart"))
			if romanCR >= sungCR || meanCR >= sungCR {
				t.Errorf("panel sub-line contrast inverted: sung=%.2f roman=%.2f meaning=%.2f", sungCR, romanCR, meanCR)
			}

			// Mini player next line must stay softer than the sung word.
			mshell := miniShell(t, nil)
			mshell.setPref(func(st *settings.Settings) {
				st.FollowSystem = false
				st.Theme = theme
				st.Layout = settings.LayoutBlend
			})
			mshell.restyle()
			mtt, mf := miniAt(t, mshell, 100, 100, 420, 132)
			click(t, mshell, mtt, "Lyrics")
			mf.settle(t, mshell)
			mshell.p.Time(1500*time.Millisecond, 200*time.Second)
			mshell.settle(t, func(st player.State) bool { return st.Position == 1500*time.Millisecond })
			mtt.Frame()
			mimg := mtt.Image()
			activeR := lineAt(t, mtt, "Lanterns drifting home")
			nextR := lineAt(t, mtt, "Quiet harbour")
			mwords := miniWordsOf(mshell, activeR, "Lanterns drifting home", "Lanterns", "home")
			mSung := peakContrast(mimg, mwords[0])
			mNext := peakContrast(mimg, nextR)
			if mNext >= mSung {
				t.Errorf("mini panel next line inverted: sung=%.2f next=%.2f", mSung, mNext)
			}
		})
	}
}
