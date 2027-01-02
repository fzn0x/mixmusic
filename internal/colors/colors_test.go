package colors

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"slices"
	"testing"
)

// TestParseCases reads the colours of testdata/parse.json as they say: the
// Make a theme page reads them the same (site/static/theme-colors.js), which
// the site's tests check. A hue that is NaN or infinite is no colour.
func TestParseCases(t *testing.T) {
	data, err := os.ReadFile("testdata/parse.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		In  string  `json:"in"`
		Out *string `json:"out"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got, ok := Parse(c.In)
		switch {
		case c.Out == nil && ok:
			t.Errorf("%q read as %v, want no colour", c.In, got)
		case c.Out != nil && !ok:
			t.Errorf("%q isn't read, want %s", c.In, *c.Out)
		case c.Out != nil && fmt.Sprintf("#%02x%02x%02x%02x", got.R, got.G, got.B, got.A) != *c.Out:
			t.Errorf("%q read as %v, want %s", c.In, got, *c.Out)
		}
	}
	for _, s := range []string{"hsl(nan 50% 50%)", "hsl(infdeg 50% 50%)", "oklch(0.6 0.1 -inf)"} {
		if c, ok := Parse(s); ok {
			t.Errorf("%q read as %v", s, c)
		}
	}
}

// TestNearest finds the shade nearest to a colour that reads: one that reads
// stays, it goes to the nearer side, one step less wouldn't read, and there
// is none where the grounds need opposite inks.
func TestNearest(t *testing.T) {
	on := func(grounds ...color.NRGBA) func(color.NRGBA) bool {
		return func(c color.NRGBA) bool {
			return !slices.ContainsFunc(grounds, func(g color.NRGBA) bool { return Contrast(c, g) < 4.5 })
		}
	}
	mid := color.NRGBA{0x77, 0x77, 0x77, 255}
	pink, paper := color.NRGBA{0x8d, 0x6b, 0x78, 255}, color.NRGBA{0xff, 0xf5, 0xf7, 255}
	for _, c := range []struct {
		name    string
		c       color.NRGBA
		grounds []color.NRGBA
		darker  bool
		ok      bool
	}{
		{"reads already", black, []color.NRGBA{white}, false, true},
		{"muted pink on paper", pink, []color.NRGBA{paper}, true, true},
		{"muted pink on two grounds", pink, []color.NRGBA{paper, {0xff, 0xed, 0xf2, 255}}, true, true},
		{"white on a middle grey, across it", white, []color.NRGBA{mid}, true, true},
		{"grey on black", color.NRGBA{0x50, 0x50, 0x50, 255}, []color.NRGBA{black}, false, true},
		{"light grey on a grey both sides read on, nearer to white", color.NRGBA{0xcc, 0xcc, 0xcc, 255}, []color.NRGBA{{0x75, 0x75, 0x75, 255}}, false, true},
		{"no shade reads on both", mid, []color.NRGBA{black, white, mid}, false, false},
	} {
		got, ok := Nearest(c.c, on(c.grounds...))
		if ok != c.ok {
			t.Errorf("%s: found %v, want %v", c.name, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		for _, g := range c.grounds {
			if r := Contrast(got, g); r < 4.5 {
				t.Errorf("%s: %v reads at %.2f:1 on %v", c.name, got, r, g)
			}
		}
		if (Luminance(got) < Luminance(c.c)) != c.darker {
			t.Errorf("%s: %v became %v", c.name, c.c, got)
		}
	}
	if got, _ := Nearest(black, on(white)); got != black {
		t.Errorf("black on white became %v", got)
	}
	// Nearer than Readable's steps go.
	got, _ := Nearest(pink, on(paper))
	if step := Readable(pink, paper, 4.5); apart(pink, got) > apart(pink, step) {
		t.Errorf("%v is farther from %v than %v is", got, pink, step)
	}
	if r := Contrast(got, paper); r > 4.6 {
		t.Errorf("%v reads at %.2f:1, more than it needs", got, r)
	}
}
