package addons

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/colors"
)

// MinContrast is the contrast ratio the words of a theme need with what
// MixMusic sets them on: WCAG's for text, at level AA.
const MinContrast = 4.5

// inkedPairs are the pairs of colours a theme's words are read in: each ink,
// on its grounds. text-muted isn't measured on surface-3, where MixMusic
// sets it only as it reads there (newLook).
var inkedPairs = []struct {
	ink     string
	grounds []string
	// fills tells that the grounds are fills of their own, which a theme
	// may change rather than the ink. Another ground is named only where no
	// one ink reads on them all.
	fills bool
}{
	{ink: "text", grounds: []string{"bg", "surface", "surface-2", "surface-3"}},
	{ink: "text-muted", grounds: []string{"bg", "surface", "surface-2"}},
	{ink: "danger", grounds: []string{"bg"}},
	{ink: "success", grounds: []string{"bg"}},
	{ink: "accent-text", grounds: []string{"accent"}, fills: true},
	{ink: "tile-text", grounds: []string{"tile-1", "tile-2", "tile-3", "tile-4"}, fills: true},
}

// CheckContrast measures the colours a theme's words are read in, and tells
// of every pair under MinContrast: which it is, its ratio, and the nearest
// colour that reads. A translucent colour is taken as it shows over bg.
// Validate doesn't call it: a theme of the user's own may look as they like.
func (t Theme) CheckContrast() error {
	shown, err := t.shown()
	if err != nil {
		return err
	}
	bg := shown["bg"]
	var errs []error
	for _, p := range inkedPairs {
		grounds := make([]color.NRGBA, len(p.grounds))
		inks := make([]color.NRGBA, len(p.grounds))
		for i, g := range p.grounds {
			grounds[i] = colors.Over(shown[g], bg)
			inks[i] = colors.Over(shown[p.ink], grounds[i])
		}
		for i, g := range p.grounds {
			ratio := colors.Contrast(inks[i], grounds[i])
			if ratio >= MinContrast {
				continue
			}
			var fixes []string
			ink, inkReads := colors.Nearest(inks[i], func(ink color.NRGBA) bool {
				return !slices.ContainsFunc(grounds, func(g color.NRGBA) bool { return colors.Contrast(ink, g) < MinContrast })
			})
			if inkReads {
				fixes = append(fixes, p.ink+" "+Hex(ink))
			}
			if p.fills || !inkReads {
				// A translucent ink changes with the ground under it.
				ground, ok := colors.Nearest(grounds[i], func(g color.NRGBA) bool {
					return colors.Contrast(colors.Over(shown[p.ink], g), g) >= MinContrast
				})
				if ok {
					fixes = append(fixes, g+" "+Hex(ground))
				}
			}
			err := fmt.Sprintf("%s %s on %s %s has a contrast of %s:1, under %v:1", p.ink, t.Colors[p.ink], g, t.Colors[g], floored(ratio), MinContrast)
			if len(fixes) > 0 {
				err += "; the nearest that reads: " + strings.Join(fixes, ", or ")
			}
			errs = append(errs, errors.New(err))
		}
	}
	return errors.Join(errs...)
}

// shown are the colours of t as MixMusic shows them: bg opaque, as the
// window's ground is, whatever a theme says.
func (t Theme) shown() (map[string]color.NRGBA, error) {
	var errs []error
	shown := map[string]color.NRGBA{}
	for _, key := range ColorKeys {
		c, ok := colors.Parse(t.Colors[key])
		if !ok {
			errs = append(errs, fmt.Errorf("colors.%s, %q, can't be read as a color", key, t.Colors[key]))
			continue
		}
		shown[key] = c
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	bg := shown["bg"]
	bg.A = 255
	shown["bg"] = bg
	return shown, nil
}

// Pair is a pair of colours a theme's words are read in, Ink on Ground, by
// their names in theme.json, and its contrast ratio, floored to two
// decimals as CheckContrast tells it.
type Pair struct {
	Ink, Ground string
	Ratio       float64
}

// Reads tells whether the pair's words read: at MinContrast at least.
func (p Pair) Reads() bool { return p.Ratio >= MinContrast }

// Pairs are the pairs of colours the words of t are read in, each with its
// contrast, in the order CheckContrast measures them, for the pages that show
// a theme: none where a colour can't be read.
func (t Theme) Pairs() []Pair {
	shown, err := t.shown()
	if err != nil {
		return nil
	}
	bg := shown["bg"]
	var out []Pair
	for _, p := range inkedPairs {
		for _, g := range p.grounds {
			ground := colors.Over(shown[g], bg)
			ratio := colors.Contrast(colors.Over(shown[p.ink], ground), ground)
			out = append(out, Pair{Ink: p.ink, Ground: g, Ratio: math.Floor(ratio*100) / 100})
		}
	}
	return out
}

// floored is a ratio to two decimals, never rounded up: one just under a
// minimum doesn't show as the minimum.
func floored(ratio float64) string { return fmt.Sprintf("%.2f", math.Floor(ratio*100)/100) }

// Hex is a colour as themes write it: #rrggbb, or #rrggbbaa where it lets what
// is under it through.
func Hex(c color.NRGBA) string {
	if c.A < 255 {
		return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
