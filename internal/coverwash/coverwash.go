// Package coverwash makes the moving cover ground (#1475): a cover,
// blurred to a wash of its colours, that flows slowly behind the now
// playing page and the full-screen lyrics. It is a port of Kawarp, by
// Better Lyrics, under the MIT license of LICENSE.kawarp, with the values
// Lyric Glow, by MatiuxXcd, sets it to, under that of LICENSE.lyric-glow.
//
// A cover is baked once, as it loads (Bake). A frame then warps the baked
// cover with two octaves of noise, and lays a vignette over it. The GPU
// draws it in two passes, WarpShader into a small canvas and FinishShader
// over the window. Where there is none, Frame works out the same picture on
// the processor, at a small size, for the window to stretch. The package
// knows no window: what a frame shows is all in a View, and Clock and Mix
// tell how far the motion and the change of a cover are.
package coverwash

import (
	_ "embed"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// KawarpLicense and LyricGlowLicense are the licenses of what this package
// ports, whose copies must reproduce them.
var (
	//go:embed LICENSE.kawarp
	KawarpLicense string
	//go:embed LICENSE.lyric-glow
	LyricGlowLicense string
)

// Size is how many pixels a baked cover is across and down: few, as it is
// blurred, so that a frame reads it fast.
const Size = 128

// The values a cover is baked with: Kawarp's tint, and Lyric Glow's blur
// and saturation.
const (
	blurPasses   = 6
	tintStrength = 0.15
	saturation   = 1.35
)

// tint is what the dark parts of a cover are pulled toward, so that a black
// one still has a colour to move.
var tint = [3]float32{0.157, 0.157, 0.235}

// Bake is img ready to move: Size pixels square, whatever its shape, on
// black where it is see-through, its dark parts tinted, blurred to a wash
// and its colours made stronger.
func Bake(img image.Image) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, Size, Size))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, img.Bounds(), draw.Over, nil)
	px := make([]float32, Size*Size*3)
	for i := range Size * Size {
		var c [3]float32
		for ch := range c {
			c[ch] = float32(out.Pix[i*4+ch]) / 255
		}
		dark := (1 - smoothstep(0, 0.5, luma(c))) * tintStrength
		for ch := range c {
			px[i*3+ch] = lerp(c[ch], tint[ch], dark)
		}
	}
	scratch := make([]float32, len(px))
	for i := range blurPasses {
		kawase(px, scratch, i)
	}
	for i := range Size * Size {
		c := [3]float32(px[i*3:])
		gray := luma(c)
		for ch := range c {
			out.Pix[i*4+ch] = level(lerp(gray, c[ch], saturation))
		}
	}
	return out
}

// kawase blurs px in place with pass n of a Kawase blur: each pixel becomes
// the mean of four points n+0.5 pixels from it both ways, each of them
// blended from the four pixels around it. That is the mean of four pixels
// across, then of four down, which scratch holds between the two.
func kawase(px, scratch []float32, n int) {
	at := func(i int) int { return min(max(i, 0), Size-1) }
	for i := range Size {
		taps := [4]int{at(i - n - 1), at(i - n), at(i + n), at(i + n + 1)}
		for y := range Size {
			row := px[y*Size*3 : (y+1)*Size*3]
			for ch := range 3 {
				scratch[(y*Size+i)*3+ch] = (row[taps[0]*3+ch] + row[taps[1]*3+ch] + row[taps[2]*3+ch] + row[taps[3]*3+ch]) / 4
			}
		}
	}
	for y := range Size {
		taps := [4]int{at(y - n - 1), at(y - n), at(y + n), at(y + n + 1)}
		for i := range Size * 3 {
			px[y*Size*3+i] = (scratch[taps[0]*Size*3+i] + scratch[taps[1]*Size*3+i] + scratch[taps[2]*Size*3+i] + scratch[taps[3]*Size*3+i]) / 4
		}
	}
}

// Blend is the baked covers a and b, blended: a at 0, and b at 1.
func Blend(a, b *image.RGBA, mix float32) *image.RGBA {
	out := image.NewRGBA(a.Rect)
	for i := range out.Pix {
		out.Pix[i] = level(blend(float32(a.Pix[i])/255, float32(b.Pix[i])/255, mix))
	}
	return out
}

// blend goes from a, at 0, to b, at 1, by their light: a level's is about
// its square.
func blend(a, b, t float32) float32 {
	return float32(math.Sqrt(float64(lerp(a*a, b*b, t))))
}

// luma is how light c looks, as Kawarp weighs it.
func luma(c [3]float32) float32 { return 0.299*c[0] + 0.587*c[1] + 0.114*c[2] }

// lerp goes from a, at 0, to b, at 1, and on past them.
func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// smoothstep eases from 0, at lo, to 1, at hi.
func smoothstep(lo, hi, x float32) float32 {
	t := min(max((x-lo)/(hi-lo), 0), 1)
	return t * t * (3 - 2*t)
}

// level is a colour's channel, from 0 to 1, in 255 levels.
func level(v float32) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }
