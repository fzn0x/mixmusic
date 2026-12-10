package ownbg

import (
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// scaled is the part sr of src drawn into a picture of w by h.
func scaled(src image.Image, sr image.Rectangle, w, h int, s xdraw.Interpolator) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	s.Scale(dst, dst.Bounds(), src, sr, xdraw.Src, nil)
	return dst
}

// within is w by h scaled down to fit a box of bw by bh, and never up.
func within(w, h, bw, bh int) (int, int) {
	if w <= bw && h <= bh {
		return w, h
	}
	f := min(float64(bw)/float64(w), float64(bh)/float64(h))
	return max(int(math.Round(float64(w)*f)), 1), max(int(math.Round(float64(h)*f)), 1)
}

// layout is where a picture of sw by sh goes in a window, as Render draws
// it: the part of the picture drawn (crop), the size of the bitmap that
// holds it (w by h, which a blur's radius is of, r), and how many times
// smaller than the window it is (k).
type layout struct {
	crop image.Rectangle
	w, h int
	r    int
}

// layoutOf places a picture of sw by sh as p says, for frames frames,
// which together take MaxMemory at most: a blurred picture is drawn
// smaller than the window, which the GPU stretches smoothly, as a
// bitmap needs no more pixels than the blur leaves it detail.
func layoutOf(sw, sh int, p Params, frames int) (layout, error) {
	tw, th := max(p.Width, 1), max(p.Height, 1)
	k := 1
	if p.Blur > 0 {
		k = min(max(p.Blur/6, 1), 10)
	}
	var l layout
	if p.Fit {
		scale := min(float64(tw)/float64(sw), float64(th)/float64(sh))
		l.crop = image.Rect(0, 0, sw, sh)
		l.w, l.h = int(math.Round(float64(sw)*scale)/float64(k)), int(math.Round(float64(sh)*scale)/float64(k))
	} else {
		scale := max(float64(tw)/float64(sw), float64(th)/float64(sh))
		cw, ch := min(float64(tw)/scale, float64(sw)), min(float64(th)/scale, float64(sh))
		x := min(max(p.FocalX*float64(sw)-cw/2, 0), float64(sw)-cw)
		y := min(max(p.FocalY*float64(sh)-ch/2, 0), float64(sh)-ch)
		l.crop = image.Rect(int(x), int(y), min(int(x+cw+0.5), sw), min(int(y+ch+0.5), sh))
		l.w, l.h = int(float64(tw)/float64(k)), int(float64(th)/float64(k))
	}
	// Never more pixels than the picture has there.
	l.w, l.h = within(max(l.w, 1), max(l.h, 1), l.crop.Dx(), l.crop.Dy())
	l.r = p.Blur / k
	// Frames that take more than MaxMemory are drawn smaller.
	if frames > 1 {
		if need := float64(frames) * 4 * float64(l.w) * float64(l.h); need > MaxMemory {
			f := sqrtRatio(MaxMemory, need)
			l.w, l.h = max(int(float64(l.w)*f), 1), max(int(float64(l.h)*f), 1)
			if min(l.w, l.h) < leastSide {
				return l, ErrTooManyFrames
			}
		}
	}
	return l, nil
}

// draw makes the bitmap of the part of src that l lays out: scaled,
// brightened, contrasted and blurred.
func (l layout) draw(src image.Image, p Params, adjust *[256]uint8) *image.RGBA {
	img := scaled(src, l.crop, l.w, l.h, xdraw.BiLinear)
	if adjust != nil {
		lookup(img, adjust)
	}
	if l.r > 0 {
		blur(img, l.r)
	}
	return img
}

// adjustment is the table of a brightness and a contrast, in per cent, or
// nil for neither: a value is made brighter first, then spread from the
// middle grey.
func adjustment(contrast, brightness int) *[256]uint8 {
	if contrast == 100 && brightness == 100 {
		return nil
	}
	var t [256]uint8
	for i := range t {
		v := float64(i) / 255 * float64(brightness) / 100
		v = (v-0.5)*float64(contrast)/100 + 0.5
		t[i] = uint8(math.Round(255 * min(max(v, 0), 1)))
	}
	return &t
}

// lookup maps the colours of img by t, where it covers what a pixel
// shows: a partly clear pixel's colours are premultiplied, so none goes
// above its alpha.
func lookup(img *image.RGBA, t *[256]uint8) {
	px := img.Pix
	for i := 0; i+3 < len(px); i += 4 {
		a := px[i+3]
		if a == 0 {
			continue
		}
		for j := range 3 {
			if a == 255 {
				px[i+j] = t[px[i+j]]
			} else {
				px[i+j] = min(t[min(int(px[i+j])*255/int(a), 255)]*a/255, a)
			}
		}
	}
}

// blur blurs img by three passes of a box of radius r, which is a
// Gaussian's of about that sigma, in place. Its edges repeat.
func blur(img *image.RGBA, r int) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	r = min(r, max(w, h))
	if r < 1 || w < 1 || h < 1 {
		return
	}
	line := make([]uint8, 4*max(w, h))
	out := make([]uint8, len(line))
	pass := func(n, stride, count, step int) {
		// n pixels a line, stride bytes apart; count lines, step bytes apart.
		for l := range count {
			base := l * step
			for i := range n {
				copy(line[4*i:4*i+4], img.Pix[base+i*stride:base+i*stride+4])
			}
			var sum [4]int
			for i := -r; i <= r; i++ {
				at := min(max(i, 0), n-1)
				for c := range 4 {
					sum[c] += int(line[4*at+c])
				}
			}
			d := 2*r + 1
			for i := range n {
				for c := range 4 {
					out[4*i+c] = uint8((sum[c] + d/2) / d)
				}
				add, drop := min(i+r+1, n-1), max(i-r, 0)
				for c := range 4 {
					sum[c] += int(line[4*add+c]) - int(line[4*drop+c])
				}
			}
			for i := range n {
				copy(img.Pix[base+i*stride:base+i*stride+4], out[4*i:4*i+4])
			}
		}
	}
	for range 3 {
		pass(w, 4, h, img.Stride)
		pass(h, img.Stride, w, 4)
	}
}

// thumbSide is the longer side of the thumbnail the lightest and darkest
// parts of a picture are found in: a cell of it is a few words wide on a
// window.
const thumbSide = 48

// extremes finds the lightest and the darkest colours of img in its
// thumbnail, beside lightest and darkest so far, with their luminance.
type extremes struct {
	bright, dark       color.NRGBA
	brightLum, darkLum float64
	seen               bool
}

// see takes the colours of img in.
func (e *extremes) see(img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	tw, th := within(w, h, thumbSide, thumbSide)
	t := scaled(img, img.Rect, tw, th, xdraw.ApproxBiLinear)
	for i := 0; i+3 < len(t.Pix); i += 4 {
		a := int(t.Pix[i+3])
		// What the picture leaves clear shows the ground.
		if a < 128 {
			continue
		}
		c := color.NRGBA{R: uint8(int(t.Pix[i]) * 255 / a), G: uint8(int(t.Pix[i+1]) * 255 / a), B: uint8(int(t.Pix[i+2]) * 255 / a), A: 255}
		l := luminance(c)
		if !e.seen || l > e.brightLum {
			e.bright, e.brightLum = c, l
		}
		if !e.seen || l < e.darkLum {
			e.dark, e.darkLum = c, l
		}
		e.seen = true
	}
}

// luminance is c's relative luminance, as WCAG defines it.
func luminance(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// sqrtRatio is the square root of a over b, the factor that takes a
// picture's sides down when its area must go from b to a.
func sqrtRatio(a, b float64) float64 { return math.Sqrt(a / b) }
