package coverwash

import (
	"image"
	"image/color"
	"math"
)

// The values a frame is worked out with, which the shader takes too: Lyric
// Glow's warp, and Kawarp's vignette.
const (
	// WarpStrength is how far the noise moves the cover, in shares of the
	// frame.
	WarpStrength = 0.68
	// Vignette is how far the corners go toward Look.Edge, by the square of
	// their distance from the middle.
	Vignette = 0.3
	// Dither is how much noise breaks up the bands of a dark gradient, on
	// the GPU: a level, no more, as the frame shows stretched.
	Dither = 1.0 / 255
	// warpRate is how fast the noise goes by in a frame's time.
	warpRate = 0.05
)

// Look is what a frame lays over the cover.
type Look struct {
	// Edge is what the corners fade toward. Black darkens them, as a
	// vignette does; a light theme's ground keeps them light.
	Edge color.NRGBA
	// Scrim darkens the whole frame, and Foot its bottom on top of that,
	// from nothing at the top: 0 leaves it, and 1 is black.
	Scrim, Foot float32
	// Calm is how much less than WarpStrength the noise moves the cover, from
	// 0, as much, to 1, not at all, and Vivid how much stronger than the
	// cover's its colours are, below 0 for weaker, -1 for grey: a theme's look
	// of the lyrics may set them (#1632).
	Calm, Vivid float32
}

// Strength is how far the noise moves the cover in the look.
func (l Look) Strength() float32 { return WarpStrength * (1 - l.Calm) }

// Saturation is how strong the look's colours are, a share of the cover's.
func (l Look) Saturation() float32 { return 1 + l.Vivid }

// saturate is c with its colours as strong as s says, a share of theirs.
func saturate(c [3]float32, s float32) [3]float32 {
	if s == 1 {
		return c
	}
	grey := 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	for ch := range c {
		c[ch] = min(max(grey+(c[ch]-grey)*s, 0), 1)
	}
	return c
}

// View is a frame to show.
type View struct {
	// From and To are baked covers, From on its way out. They are the same
	// while none is.
	From, To *image.RGBA
	// Mix is how much of To shows. The two blend by their light, so that
	// halfway is no darker and no lighter than both, and what reads on each
	// reads on it.
	Mix float32
	// Time is the frame's time, in seconds (Clock.Time).
	Time float64
	// Zoom is how much larger than its own size the cover is, from the
	// middle, in shares of it (Clock.Zoom).
	Zoom float64
	Look Look
}

// Frame paints v over dst, whatever its size: what the shader draws, but for
// its dither.
func (v View) Frame(dst *image.RGBA) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	edge := [3]float32{float32(v.Look.Edge.R) / 255, float32(v.Look.Edge.G) / 255, float32(v.Look.Edge.B) / 255}
	var moves warpGrid
	moves.set(v.Time, float64(v.Look.Strength()))
	vivid := v.Look.Saturation()
	scale := 1 / (1 + v.Zoom)
	for y := range h {
		row := dst.Pix[y*dst.Stride:]
		fy := (float64(y) + 0.5) / float64(h)
		shade := (1 - v.Look.Scrim) * (1 - v.Look.Foot*float32(fy))
		for x := range w {
			fx := (float64(x) + 0.5) / float64(w)
			zx, zy := 0.5+(fx-0.5)*scale, 0.5+(fy-0.5)*scale
			dx, dy := moves.at(zx, zy)
			px, py := min(max(zx+dx, 0), 1), min(max(zy+dy, 0), 1)
			c := sample(v.To, px, py)
			if v.Mix < 1 {
				from := sample(v.From, px, py)
				for ch := range c {
					c[ch] = blend(from[ch], c[ch], v.Mix)
				}
			}
			c = saturate(c, vivid)
			corner := float32((fx-0.5)*(fx-0.5)+(fy-0.5)*(fy-0.5)) * Vignette
			for ch := range c {
				row[x*4+ch] = level(lerp(c[ch], edge[ch], corner) * shade)
			}
			row[x*4+3] = 255
		}
	}
}

// warpX and warpY are the cells of the grid a warp is worked out on, across
// and down. The noise spans about the whole frame, so blending between so
// many points shows no difference, at a fraction of the time.
const warpX, warpY = 40, 24

// warpGrid is how far the cover moves at each point of the grid, across and
// down, in shares of the frame.
type warpGrid [warpY + 1][warpX + 1][2]float64

// set works the warp out at a time, in seconds, of strength.
func (g *warpGrid) set(time, strength float64) {
	for j := range g {
		for i := range g[j] {
			g[j][i][0], g[j][i][1] = warp(float64(i)/warpX, float64(j)/warpY, time, strength)
		}
	}
}

// at is the warp at x, y, from 0 to 1.
func (g *warpGrid) at(x, y float64) (dx, dy float64) {
	x, y = x*warpX, y*warpY
	i, j := min(int(x), warpX-1), min(int(y), warpY-1)
	x, y = x-float64(i), y-float64(j)
	top, foot := &g[j], &g[j+1]
	blend := func(n int) float64 {
		return (top[i][n]*(1-x)+top[i+1][n]*x)*(1-y) + (foot[i][n]*(1-x)+foot[i+1][n]*x)*y
	}
	return blend(0), blend(1)
}

// warp is how far the cover moves at x, y, from 0 to 1, at a time, of
// strength: two octaves of noise move it, less toward the edges.
func warp(x, y, time, strength float64) (dx, dy float64) {
	r := min(math.Hypot(x-0.5, y-0.5)/0.7, 1)
	by := (1 - r*r*(3-2*r)) * strength
	t := time * warpRate
	dx = 0.65*noise(0.35*x+t, 0.35*y+0.7*t) + 0.35*noise(0.9*x+1.2*t+100, 0.9*y-t)
	dy = 0.65*noise(0.35*x-0.8*t+50, 0.35*y+0.5*t+50) + 0.35*noise(0.9*x-t, 0.9*y+1.1*t+100)
	return dx * by, dy * by
}

// sample is the colour of img at x, y, from 0 to 1, blended between the four
// pixels around it.
func sample(img *image.RGBA, x, y float64) (c [3]float32) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	fx, fy := min(max(x*float64(w)-0.5, 0), float64(w-1)), min(max(y*float64(h)-0.5, 0), float64(h-1))
	x0, y0 := int(fx), int(fy)
	x1, y1 := min(x0+1, w-1), min(y0+1, h-1)
	tx, ty := float32(fx-float64(x0)), float32(fy-float64(y0))
	top, foot := img.Pix[y0*img.Stride:], img.Pix[y1*img.Stride:]
	for ch := range c {
		a := lerp(float32(top[x0*4+ch]), float32(top[x1*4+ch]), tx)
		b := lerp(float32(foot[x0*4+ch]), float32(foot[x1*4+ch]), tx)
		c[ch] = lerp(a, b, ty) / 255
	}
	return c
}

// noise is simplex noise at x, y, from about -1 to 1: the one Kawarp's
// shader has, by Ian McEwan and Stefan Gustavson.
func noise(x, y float64) float64 {
	const (
		skew   = 0.366025403784439  // (√3 - 1) / 2
		unskew = 0.211324865405187  // (3 - √3) / 6
		last   = -0.577350269189626 // 2*unskew - 1
	)
	s := (x + y) * skew
	i, j := math.Floor(x+s), math.Floor(y+s)
	t := (i + j) * unskew
	x0, y0 := x-i+t, y-j+t
	i1, j1 := 0.0, 1.0
	if x0 > y0 {
		i1, j1 = 1, 0
	}
	i, j = mod289(i), mod289(j)
	return 130 * (corner(x0, y0, permute(permute(j)+i)) +
		corner(x0+unskew-i1, y0+unskew-j1, permute(permute(j+j1)+i+i1)) +
		corner(x0+last, y0+last, permute(permute(j+1)+i+1)))
}

// corner is what the corner of a simplex at x, y from the point, of the
// hash p, adds to the noise there.
func corner(x, y, p float64) float64 {
	m := max(0.5-(x*x+y*y), 0)
	m *= m
	m *= m
	g := p * 0.024390243902439 // 1/41
	g = 2*(g-math.Floor(g)) - 1
	h := math.Abs(g) - 0.5
	a := g - math.Floor(g+0.5)
	return m * (1.79284291400159 - 0.85373472095314*(a*a+h*h)) * (a*x + h*y)
}

func mod289(x float64) float64 { return x - math.Floor(x/289)*289 }

func permute(x float64) float64 { return mod289((x*34 + 1) * x) }
