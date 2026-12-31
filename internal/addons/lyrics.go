package addons

import (
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/fzn0x/mixmusic/internal/colors"
)

// Lyrics is a theme's own look of the full-screen lyrics, the "lyrics" part of
// theme.json: one more style of them, under the theme's name, which the
// listener may choose with any theme of the app. Every field may be left out,
// for that of MixMusic's first style, Spotlight. No CSS: MixMusic draws its
// lyrics itself, and a theme stays data that runs nothing. The versions of
// MixMusic that don't know the part pass over it.
type Lyrics struct {
	// Font is a font-family list, of which the lyrics take the first the
	// computer has, and Weight its weight.
	Font   string `json:"font,omitempty"`
	Weight int    `json:"weight,omitempty"`
	// Size is that of the line sung, in rem, before the listener's own Lyrics
	// size, and LineHeight its line height, a multiple of its size.
	Size       float64 `json:"size,omitempty"`
	LineHeight float64 `json:"lineHeight,omitempty"`
	// Sung is the colour of the words sung, and Unsung that of the words to
	// come and of the other lines, before those fade.
	Sung   string `json:"sung,omitempty"`
	Unsung string `json:"unsung,omitempty"`
	// Singers are the colours of the words a duet's singers sing, where the
	// listener has them set apart.
	Singers *Singers `json:"singers,omitempty"`
	// Fade is how strong the line next to the one sung is, the others fainter
	// the farther they lie, and Blur how far the farthest blur, in DIPs. Glow
	// is the blur of the glow behind the words sung, in DIPs, 0 for none.
	Fade *float64 `json:"fade,omitempty"`
	Blur *float64 `json:"blur,omitempty"`
	Glow *float64 `json:"glow,omitempty"`
	// Cover is the corner radius of the cover, in DIPs, and Ground how dark
	// the blurred cover is under the lyrics, from 0 to 1: dark enough, at
	// least, for every colour sung to read (Ground).
	Cover  *float64 `json:"cover,omitempty"`
	Ground *float64 `json:"ground,omitempty"`
}

// Singers are the colours of the words sung by the first singer of a duet, by
// the second and by them together. Each may be left out, for Sung.
type Singers struct {
	First    string `json:"first,omitempty"`
	Second   string `json:"second,omitempty"`
	Together string `json:"together,omitempty"`
}

// Bound is the range a number of Lyrics keeps to.
type Bound struct{ Min, Max float64 }

// Clamp is v kept in b.
func (b Bound) Clamp(v float64) float64 { return min(max(v, b.Min), b.Max) }

// The bounds of the numbers of Lyrics, about those of MixMusic's own styles.
var (
	LyricsWeight     = Bound{300, 900}
	LyricsSize       = Bound{1.4, 3.4}
	LyricsLineHeight = Bound{1, 1.6}
	LyricsFade       = Bound{0.3, 0.8}
	LyricsBlur       = Bound{0, 12}
	LyricsGlow       = Bound{0, 16}
	LyricsCover      = Bound{0, 32}
	LyricsGround     = Bound{0.6, 1}
)

// DefaultLyricsGround is the darkness of the ground of the first of
// MixMusic's own styles of the lyrics, Spotlight, which a part that sets none
// takes: a test of the app keeps the two the same.
const DefaultLyricsGround = 0.64

// StageInks are the colours the stage of the lyrics sets its own words in,
// whatever the style: its ink, white, and its quieter one, white at 0.8. They
// read on the ground of every style.
var StageInks = []color.NRGBA{{R: 255, G: 255, B: 255, A: 255}, {R: 255, G: 255, B: 255, A: 204}}

// Validate checks the part: each number in its bounds, and each colour and the
// font list one a theme may set.
func (l Lyrics) Validate() error {
	var errs []error
	if l.Font != "" && !ValidFonts(l.Font) {
		errs = append(errs, errors.New("lyrics.font must be a font-family list"))
	}
	if l.Weight != 0 && !in(LyricsWeight, float64(l.Weight)) {
		errs = append(errs, bounded("weight", LyricsWeight))
	}
	if l.Size != 0 && !in(LyricsSize, l.Size) {
		errs = append(errs, bounded("size", LyricsSize))
	}
	if l.LineHeight != 0 && !in(LyricsLineHeight, l.LineHeight) {
		errs = append(errs, bounded("lineHeight", LyricsLineHeight))
	}
	for _, n := range []struct {
		name string
		v    *float64
		b    Bound
	}{{"fade", l.Fade, LyricsFade}, {"blur", l.Blur, LyricsBlur}, {"glow", l.Glow, LyricsGlow}, {"cover", l.Cover, LyricsCover}, {"ground", l.Ground, LyricsGround}} {
		if n.v != nil && !in(n.b, *n.v) {
			errs = append(errs, bounded(n.name, n.b))
		}
	}
	for name, c := range l.colors() {
		if !ValidColor(c) {
			errs = append(errs, fmt.Errorf("lyrics.%s must be a color", name))
		}
	}
	return errors.Join(errs...)
}

// in tells whether v, a number, is in b.
func in(b Bound, v float64) bool { return !math.IsNaN(v) && v >= b.Min && v <= b.Max }

// bounded is the error of a number of the part out of b.
func bounded(name string, b Bound) error {
	return fmt.Errorf("lyrics.%s must be from %v to %v", name, b.Min, b.Max)
}

// colors are the colours the part sets, by their names in theme.json.
func (l Lyrics) colors() map[string]string {
	out := map[string]string{}
	add := func(name, c string) {
		if c != "" {
			out[name] = c
		}
	}
	add("sung", l.Sung)
	add("unsung", l.Unsung)
	if sg := l.Singers; sg != nil {
		add("singers.first", sg.First)
		add("singers.second", sg.Second)
		add("singers.together", sg.Together)
	}
	return out
}

// SungInks are the colours the part sets words sung in, by their names in
// theme.json: Sung and the singers', those it sets and that read as colours.
func (l Lyrics) SungInks() map[string]color.NRGBA {
	out := map[string]color.NRGBA{}
	for name, c := range l.colors() {
		if name == "unsung" {
			continue
		}
		if parsed, ok := colors.Parse(c); ok {
			out[name] = parsed
		}
	}
	return out
}

// GroundUnder is the ground of the lyrics on a white cover, the lightest one,
// under a ground of darkness ground: as the stage paints it, in steps of 1/255.
func GroundUnder(ground float64) color.NRGBA {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	return colors.Over(color.NRGBA{A: uint8(255 * LyricsGround.Clamp(ground))}, white)
}

// Reads tells whether ink reads at MinContrast on every cover under a ground
// of darkness ground: on a white one, and on a black one, where a dark ink
// can't.
func Reads(ink color.NRGBA, ground float64) bool {
	black := color.NRGBA{A: 255}
	for _, g := range []color.NRGBA{GroundUnder(ground), black} {
		if colors.Contrast(colors.Over(ink, g), g) < MinContrast {
			return false
		}
	}
	return true
}

// Ground is the least darkness of the ground, from want up, under which every
// one of inks reads on any cover (Reads). ok is false where one reads on none,
// being too dark: the ground is want then.
func Ground(want float64, inks ...color.NRGBA) (ground float64, ok bool) {
	want = LyricsGround.Clamp(want)
	for g := want; g <= LyricsGround.Max+1e-9; g += 1.0 / 255 {
		if allRead(inks, g) {
			return g, true
		}
	}
	if allRead(inks, LyricsGround.Max) {
		return LyricsGround.Max, true
	}
	return want, false
}

// allRead tells whether every one of inks reads under a ground of darkness g.
func allRead(inks []color.NRGBA, g float64) bool {
	for _, ink := range inks {
		if !Reads(ink, g) {
			return false
		}
	}
	return true
}

// CheckContrast tells of each colour sung that doesn't read at MinContrast on
// every cover under the part's ground, the default's when it sets none, with
// the stage's own words: a colour too dark to read on a black cover, and the
// ground the others need. Validate doesn't call it, as a theme of the user's
// own may look as they like: MixMusic darkens the ground itself as far as the
// colours need, and sets the words in white where that isn't enough.
func (l Lyrics) CheckContrast(defaultGround float64) error {
	want := defaultGround
	if l.Ground != nil {
		want = *l.Ground
	}
	var errs []error
	inks := append([]color.NRGBA(nil), StageInks...)
	for name, c := range l.colors() {
		parsed, ok := colors.Parse(c)
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("lyrics.%s, %q, can't be read as a color", name, c))
			continue
		case name == "unsung":
			continue
		case !Reads(parsed, LyricsGround.Max):
			errs = append(errs, fmt.Errorf("lyrics.%s, %s, is too dark to read at %v:1 on a dark cover", name, Hex(colors.Over(parsed, color.NRGBA{A: 255})), MinContrast))
			continue
		}
		inks = append(inks, parsed)
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if need, _ := Ground(want, inks...); need > want+1e-9 {
		return fmt.Errorf("lyrics.ground is %v: the words sung read at %v:1 on a white cover from a ground of %.2f", want, MinContrast, math.Ceil(need*100)/100)
	}
	return nil
}
