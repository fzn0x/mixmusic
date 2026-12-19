package main

import (
	"fmt"
	"image"
	"image/color"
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

// TestLyricsContrastInvariants checks that active, unsung, past and
// upcoming synced lyrics inks keep a clear non-inverted contrast hierarchy
// on every built-in theme and dynamic artwork color (#1245).
func TestLyricsContrastInvariants(t *testing.T) {
	s := newTestShell(t)
	for _, th := range s.inv.Themes {
		for _, layout := range []settings.Layout{settings.LayoutBlend, settings.LayoutExpressive} {
			for _, art := range contrastArtworks {
				k := contrastLook(s, th.ID, layout, art)
				bg := nrgba(k.bg)
				litCR := contrast(over(nrgba(k.lyricsLitInk()), bg), bg)
				dim := nrgba(k.lyricsDimInk())
				dimCR := contrast(over(dim, bg), bg)
				pastCR := contrast(over(nrgba(k.lyricsPastInk()), bg), bg)
				upcoming := over(dim, bg)
				upcoming = mix(bg, upcoming, restOpacity)
				upcomingCR := contrast(upcoming, bg)
				what := fmt.Sprintf("%s, %s, artwork %q", th.ID, layout, art)
				if litCR < 4.5 {
					t.Errorf("%s: lit=%.2f < 4.50", what, litCR)
				}
				if litCR <= dimCR+0.8 {
					t.Errorf("%s: lit=%.2f not clearly above dim=%.2f", what, litCR, dimCR)
				}
				if dimCR < pastCR {
					t.Errorf("%s: dim=%.2f < past=%.2f", what, dimCR, pastCR)
				}
				if dimCR < upcomingCR {
					t.Errorf("%s: dim=%.2f < upcoming=%.2f", what, dimCR, upcomingCR)
				}
			}
		}
	}
}

// TestPhoneLyricsWordContrastNotInverted checks that word-by-word synced
// lyrics on a phone show sung words with stronger contrast than unsung
// words and inactive lines on both light and dark themes, and that a
// finished resting line is not dimmer than the line below it (#1245).
func TestPhoneLyricsWordContrastNotInverted(t *testing.T) {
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
			s.set.FollowSystem = false
			s.set.Theme = tc.theme
			s.set.Layout = settings.LayoutBlend
			s.set.DynamicAccent = false
			s.set.Accent = tc.art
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
			s.phone.pages.Page = sheetLyrics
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
			// must not look dimmer than the upcoming line below it.
			at(12 * time.Second)
			tt.Advance(time.Second)
			img = tt.Image()
			restCR := peakContrast(img, lineAt(t, tt, "Lanterns drifting home"))
			nextCR = peakContrast(img, lineAt(t, tt, "Quiet harbour"))
			if nextCR > restCR+0.5 {
				t.Errorf("resting line dimmer than upcoming line: rest=%.2f next=%.2f", restCR, nextCR)
			}
		})
	}
}
