// Package colors reads colours as MixMusic's themes write them, and
// measures how they read on one another, as WCAG does: for the interface,
// which keeps the colours it's given readable, and for the check of the
// themes (addons.Theme.CheckContrast).
package colors

import (
	"image/color"
	"math"
	"strconv"
	"strings"
)

var (
	black = color.NRGBA{A: 255}
	white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
)

// Parse reads a colour as themes write it: #rgb, #rgba, #rrggbb,
// #rrggbbaa, rgb(), rgba(), hsl(), hsla(), oklch(), oklab() or
// transparent, the forms addons accepts.
func Parse(s string) (color.NRGBA, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" {
		return color.NRGBA{}, true
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		return parseHex(hex)
	}
	name, args, ok := strings.Cut(s, "(")
	if !ok || !strings.HasSuffix(args, ")") {
		return color.NRGBA{}, false
	}
	parts, alpha, ok := colorArgs(strings.TrimSuffix(args, ")"))
	if !ok || len(parts) != 3 {
		return color.NRGBA{}, false
	}
	var r, g, b float64
	switch name {
	case "rgb", "rgba":
		var vals [3]float64
		for i, p := range parts {
			v, pct, ok := number(p)
			if !ok {
				return color.NRGBA{}, false
			}
			if pct {
				v *= 255.0 / 100
			}
			vals[i] = v / 255
		}
		r, g, b = vals[0], vals[1], vals[2]
	case "hsl", "hsla":
		h, okH := angle(parts[0])
		sat, _, okS := number(parts[1])
		lit, _, okL := number(parts[2])
		if !okH || !okS || !okL {
			return color.NRGBA{}, false
		}
		r, g, b = HSLToRGB(h, sat/100, lit/100)
	case "oklch", "oklab":
		l, pct, okL := number(parts[0])
		if !okL {
			return color.NRGBA{}, false
		}
		if pct {
			l /= 100
		}
		var a, bb float64
		if name == "oklch" {
			c, cPct, okC := number(parts[1])
			h, okH := angle(parts[2])
			if !okC || !okH {
				return color.NRGBA{}, false
			}
			if cPct {
				c *= 0.4 / 100
			}
			a, bb = c*math.Cos(h*math.Pi/180), c*math.Sin(h*math.Pi/180)
		} else {
			var okA, okB, aPct, bPct bool
			a, aPct, okA = number(parts[1])
			bb, bPct, okB = number(parts[2])
			if !okA || !okB {
				return color.NRGBA{}, false
			}
			if aPct {
				a *= 0.4 / 100
			}
			if bPct {
				bb *= 0.4 / 100
			}
		}
		r, g, b = OklabToRGB(l, a, bb)
	default:
		return color.NRGBA{}, false
	}
	// Numbers so far out of range that the conversion gives none read as
	// nothing: uint8 of NaN is whatever the machine makes of it.
	if math.IsNaN(r) || math.IsNaN(g) || math.IsNaN(b) {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: unit(r), G: unit(g), B: unit(b), A: unit(alpha)}, true
}

func parseHex(hex string) (color.NRGBA, bool) {
	switch len(hex) {
	case 3, 4:
		var d []byte
		for _, c := range hex {
			d = append(d, byte(c), byte(c))
		}
		hex = string(d)
	case 6, 8:
	default:
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(hex) == 6 {
		v = v<<8 | 0xff
	}
	return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
}

// colorArgs splits the arguments of a colour function, with commas or
// spaces and an alpha after a slash or as a fourth argument.
func colorArgs(s string) (parts []string, alpha float64, ok bool) {
	alpha = 1
	main, slash, hasSlash := strings.Cut(s, "/")
	parts = strings.FieldsFunc(main, func(r rune) bool { return r == ',' || r == ' ' })
	a := ""
	switch {
	case hasSlash:
		a = strings.TrimSpace(slash)
	case len(parts) == 4:
		a, parts = parts[3], parts[:3]
	}
	if a != "" {
		v, pct, ok := number(a)
		if !ok {
			return nil, 0, false
		}
		if pct {
			v /= 100
		}
		alpha = v
	}
	return parts, alpha, true
}

// number reads a number, which may end in %.
func number(s string) (v float64, pct bool, ok bool) {
	s, pct = strings.CutSuffix(strings.TrimSpace(s), "%")
	v, err := strconv.ParseFloat(s, 64)
	return v, pct, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// angleUnits are the units of hues, in degrees; grad before rad, which it
// ends with.
var angleUnits = []struct {
	suffix string
	scale  float64
}{{"deg", 1}, {"turn", 360}, {"grad", 0.9}, {"rad", 180 / math.Pi}}

// angle reads a hue in degrees, which may say deg, turn, grad or rad: a
// number, not NaN nor infinite, as number reads.
func angle(s string) (float64, bool) {
	scale := 1.0
	for _, u := range angleUnits {
		if v, ok := strings.CutSuffix(s, u.suffix); ok {
			s, scale = v, u.scale
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	h := f * scale
	return h, err == nil && !math.IsNaN(h) && !math.IsInf(h, 0)
}

// HSLToRGB converts a hue in degrees, and a saturation and a lightness from
// 0 to 1, to sRGB.
func HSLToRGB(h, s, l float64) (r, g, b float64) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 360
	s, l = clamp01(s), clamp01(l)
	if s == 0 {
		return l, l, l
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		t = math.Mod(t+1, 1)
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return hue(h + 1.0/3), hue(h), hue(h - 1.0/3)
}

// OklabToRGB converts a colour of Björn Ottosson's Oklab to sRGB.
func OklabToRGB(L, a, b float64) (float64, float64, float64) {
	l := L + 0.3963377774*a + 0.2158037573*b
	m := L - 0.1055613458*a - 0.0638541728*b
	s := L - 0.0894841775*a - 1.2914855480*b
	l, m, s = l*l*l, m*m*m, s*s*s
	gamma := func(c float64) float64 {
		if c <= 0.0031308 {
			return 12.92 * c
		}
		return 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return gamma(+4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		gamma(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		gamma(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s)
}

// RGBToHSL is HSLToRGB's inverse: c's hue in degrees, and its saturation
// and lightness from 0 to 1.
func RGBToHSL(c color.NRGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return 60 * h, clamp01(s), l
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func unit(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }

// Mix mixes b into a by t, from 0 (a) to 1 (b), as CSS's color-mix in sRGB.
func Mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}

// Over composites c over an opaque ground.
func Over(c, ground color.NRGBA) color.NRGBA {
	t := float64(c.A) / 255
	out := Mix(ground, color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}, t)
	out.A = 255
	return out
}

// Luminance is the relative luminance of c, as WCAG computes it.
func Luminance(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// Contrast is the contrast ratio of a and b, as WCAG computes it.
func Contrast(a, b color.NRGBA) float64 {
	la, lb := Luminance(a), Luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// Readable shifts c toward white or black, keeping its hue, until it
// reads on the ground at ratio, which can be at most 4.5: on its own side
// of the ground, lighter or darker, where that side's extreme reaches the
// ratio, else across the ground to the other, which always does. A colour
// that reads already stays; one that is translucent is taken as it shows
// on the ground.
func Readable(c, ground color.NRGBA, ratio float64) color.NRGBA {
	ground = Over(ground, black)
	c = Over(c, ground)
	if Contrast(c, ground) >= ratio {
		return c
	}
	toward, other := white, black
	if Luminance(c) < Luminance(ground) {
		toward, other = black, white
	}
	if Contrast(toward, ground) < ratio {
		toward = other
	}
	for range 40 {
		if c = Mix(c, toward, 0.15); Contrast(c, ground) >= ratio {
			return c
		}
	}
	// The steps round short of the extreme, which reads.
	return toward
}

// Nearest is the colour nearest to c, an opaque one, that reads, as reads
// tells: c shifted toward white or toward black, whichever changes it less.
// ok is false where no shade of c reads.
func Nearest(c color.NRGBA, reads func(color.NRGBA) bool) (nearest color.NRGBA, ok bool) {
	const steps = 255
	least := math.Inf(1)
	for _, toward := range []color.NRGBA{white, black} {
		for i := range steps + 1 {
			shade := Mix(c, toward, float64(i)/steps)
			if !reads(shade) {
				continue
			}
			if d := apart(c, shade); d < least {
				nearest, ok, least = shade, true, d
			}
			break
		}
	}
	return nearest, ok
}

// apart is how far a is from b in sRGB, squared.
func apart(a, b color.NRGBA) float64 {
	d := func(x, y uint8) float64 { return (float64(x) - float64(y)) * (float64(x) - float64(y)) }
	return d(a.R, b.R) + d(a.G, b.G) + d(a.B, b.B)
}
