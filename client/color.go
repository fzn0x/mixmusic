package main

import (
	"image/color"
	"math"

	"github.com/fzn0x/mixmusic/internal/colors"
)

// The colour functions the interface uses most, by short names.

// parseColor reads a colour as themes write it.
func parseColor(s string) (color.NRGBA, bool) { return colors.Parse(s) }

// mix mixes b into a by t, from 0 (a) to 1 (b).
func mix(a, b color.NRGBA, t float64) color.NRGBA { return colors.Mix(a, b, t) }

// over composites c over an opaque ground.
func over(c, ground color.NRGBA) color.NRGBA { return colors.Over(c, ground) }

// contrast is the contrast ratio of a and b, as WCAG computes it.
func contrast(a, b color.NRGBA) float64 { return colors.Contrast(a, b) }

// luminance is the relative luminance of c, from 0 to 1.
func luminance(c color.NRGBA) float64 { return colors.Luminance(c) }

// readableAt shifts c until it reads on the ground at ratio, which can be
// at most 4.5, as colors.Readable does.
func readableAt(c, ground color.NRGBA, ratio float64) color.NRGBA {
	return colors.Readable(c, ground, ratio)
}

// readableOn shifts an accent toward white or black until it reads on the
// ground at 3:1, as large text and controls need, keeping its hue, as the
// web interface did.
func readableOn(accent, ground color.NRGBA) color.NRGBA { return readableAt(accent, ground, 3) }

// inkOn picks black or white, whichever reads better on c.
func inkOn(c color.NRGBA) color.NRGBA {
	if luminance(c) > 0.179 {
		return black
	}
	return white
}

// toned is c with its hue, its lightness brought between lo and hi and
// its saturation up to sat at least, unless c is a gray: the colour a
// cover lends a ground, which a near-black or a washed-out cover would
// leave unseen.
func toned(c color.NRGBA, lo, hi, sat float64) color.NRGBA {
	h, s, l := colors.RGBToHSL(c)
	if s > 0.08 {
		s = max(s, sat)
	}
	r, g, b := colors.HSLToRGB(h, s, min(max(l, lo), hi))
	return color.NRGBA{R: unit(r), G: unit(g), B: unit(b), A: 255}
}

// alpha returns c at an opacity of a, of its own.
func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(math.Round(float64(c.A) * clamp01(a)))
	return c
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func unit(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }
