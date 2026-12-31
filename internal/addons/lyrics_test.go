package addons

import (
	"image/color"
	"strings"
	"testing"
)

// lyricsTheme is a theme.json whose lyrics part is part, as JSON.
func lyricsTheme(part string) []byte {
	return []byte(`{"id": "lit", "name": "Lit", "version": "1.0.0", "author": "A", "scheme": "dark",
		"colors": {"bg": "#000000", "surface": "#111111", "surface-2": "#222222", "surface-3": "#333333", "border": "#444444",
			"text": "#ffffff", "text-muted": "#cccccc", "accent": "#ff00aa", "accent-text": "#000000", "danger": "#ff5555",
			"success": "#55ff55", "youtube": "#ff0000", "spotify": "#1db954", "tile-1": "#004488", "tile-2": "#448800",
			"tile-3": "#880044", "tile-4": "#884400", "tile-text": "#ffffff"},
		"fonts": {}, "options": [], "lyrics": ` + part + `}`)
}

func number(v float64) *float64 { return &v }

// TestParseLyrics reads a theme's lyrics part, refuses one out of its bounds
// or with a colour that isn't one, and loads the theme without such a part.
func TestParseLyrics(t *testing.T) {
	good := `{"font": "Inter, sans-serif", "weight": 800, "size": 2.4, "lineHeight": 1.2, "sung": "#ffd400", "unsung": "rgba(255,255,255,0.5)",
		"singers": {"first": "#7fdbff", "second": "#ff8fd0"}, "fade": 0.5, "blur": 0, "glow": 12, "cover": 24, "shade": 0.7}`
	th, err := ParseTheme(lyricsTheme(good))
	if err != nil {
		t.Fatal(err)
	}
	l := th.Lyrics
	if l == nil || l.Weight != 800 || l.Size != 2.4 || l.Sung != "#ffd400" || l.Singers == nil || l.Singers.Second != "#ff8fd0" ||
		l.Blur == nil || *l.Blur != 0 || *l.Shade != 0.7 {
		t.Fatalf("the part read is %+v", l)
	}
	for _, c := range []struct{ part, want string }{
		{`{"weight": 1000}`, "lyrics.weight"},
		{`{"size": 9}`, "lyrics.size"},
		{`{"lineHeight": 0.5}`, "lyrics.lineHeight"},
		{`{"fade": 1.5}`, "lyrics.fade"},
		{`{"blur": -1}`, "lyrics.blur"},
		{`{"glow": 40}`, "lyrics.glow"},
		{`{"cover": 100}`, "lyrics.cover"},
		{`{"shade": 0.2}`, "lyrics.shade"},
		{`{"sung": "url(x)"}`, "lyrics.sung"},
		{`{"singers": {"together": "red;"}}`, "lyrics.singers.together"},
		{`{"font": "a{b}"}`, "lyrics.font"},
		{`{"size": "big"}`, "theme.json"},
		{`{"rest": 0.5}`, "lyrics.rest"},
		{`{"motion": "spin"}`, "lyrics.motion"},
		{`{"ground": {"speed": 3}}`, "lyrics.ground.speed"},
		{`{"ground": {"warp": 2}}`, "lyrics.ground.warp"},
		{`{"ground": {"saturation": 0.1}}`, "lyrics.ground.saturation"},
	} {
		if _, err := ParseLyrics(lyricsTheme(c.part)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error of %s", c.part, err, c.want)
		}
		// The theme loads all the same, without the part.
		if th, err := ParseTheme(lyricsTheme(c.part)); err != nil || th.Lyrics != nil {
			t.Errorf("%s: the theme loads with %v, and the part %+v", c.part, err, th.Lyrics)
		}
	}
	moving := `{"ground": {"moving": false, "speed": 0.5, "warp": 0, "saturation": 1.2}, "rest": 0.9, "motion": "wave"}`
	if l, err := ParseLyrics(lyricsTheme(moving)); err != nil || l.Ground == nil || *l.Ground.Moving || *l.Ground.Speed != 0.5 || *l.Ground.Warp != 0 ||
		*l.Ground.Saturation != 1.2 || *l.Rest != 0.9 || l.Motion != "wave" {
		t.Errorf("the ground, rest and motion read are %+v, %v", l, err)
	}
	if l, err := ParseLyrics(lyricsTheme(`null`)); l != nil || err != nil {
		t.Errorf("no part: %+v, %v", l, err)
	}
}

// TestLyricsShade darkens the ground as far as each ink sung needs to read
// on a white cover, and finds none for an ink that reads on no ground.
func TestLyricsShade(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	yellow := color.NRGBA{R: 255, G: 212, A: 255}
	g, ok := Shade(0.6, StageInks...)
	if !ok || g > DefaultLyricsShade || !Reads(white, g) || !Reads(StageInks[1], g) {
		t.Errorf("the stage's inks need a ground of %v, %v", g, ok)
	}
	g, ok = Shade(0.6, yellow)
	if !ok || !Reads(yellow, g) || Reads(yellow, g-1.0/255) {
		t.Errorf("yellow needs a ground of %v, %v", g, ok)
	}
	dark := color.NRGBA{R: 40, G: 40, B: 40, A: 255}
	if g, ok := Shade(0.7, dark); ok || g != 0.7 {
		t.Errorf("a dark ink reads on a ground of %v, %v", g, ok)
	}
	if Reads(dark, 1) {
		t.Error("a dark ink reads on a dark cover")
	}
}

// TestLyricsCheckContrast tells of an ink sung too dark for a dark cover, and
// of a ground too light for the inks sung, with the ground that would do.
func TestLyricsCheckContrast(t *testing.T) {
	for _, c := range []struct {
		part Lyrics
		want string
	}{
		{Lyrics{Sung: "#ffffff"}, ""},
		{Lyrics{Sung: "#ffd400", Shade: number(0.8)}, ""},
		{Lyrics{Sung: "#303030"}, "lyrics.sung, #303030, is too dark"},
		{Lyrics{Singers: &Singers{Second: "#203040"}}, "lyrics.singers.second"},
		{Lyrics{Sung: "#ffd400", Shade: number(0.62)}, "lyrics.shade is 0.62: the words sung read at 4.5:1 on a white cover from a shade of"},
		{Lyrics{Unsung: "#202020"}, ""},
	} {
		err := c.part.CheckContrast(DefaultLyricsShade)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: %v, want %q", c.part, err, c.want)
		}
	}
}
