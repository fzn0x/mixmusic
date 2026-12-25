package artwork

import (
	"bytes"
	"image"
	"image/color"
	"runtime"
	"testing"

	"golang.org/x/image/draw"
)

// speckled fills img with pixels that differ from each to the next, in
// colour and alpha.
func speckled(img interface {
	image.Image
	Set(x, y int, c color.Color)
}) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			n := x*7919 + y*104729
			img.Set(x, y, color.NRGBA{R: uint8(n), G: uint8(n >> 3), B: uint8(n >> 7), A: uint8(n>>5) | 0x3f})
		}
	}
}

// TestScaleIsCatmullRoms scales pictures of each kind the decoders give,
// smaller and larger, whole and in part, to the pixels draw.CatmullRom
// scales them to.
func TestScaleIsCatmullRoms(t *testing.T) {
	const w, h = 97, 61
	at := image.Rect(3, 5, 3+w, 5+h)
	rgba, nrgba, gray := image.NewRGBA(at), image.NewNRGBA(at), image.NewGray(at)
	deep, cmyk := image.NewNRGBA64(at), image.NewCMYK(at)
	paletted := image.NewPaletted(at, color.Palette{color.Transparent, color.Black, color.NRGBA{R: 200, G: 30, B: 90, A: 255}, color.White})
	speckled(rgba)
	speckled(nrgba)
	speckled(gray)
	speckled(paletted)
	speckled(deep)
	speckled(cmyk)
	pictures := map[string]image.Image{
		"RGBA": rgba, "NRGBA": nrgba, "Gray": gray, "Paletted": paletted, "NRGBA64": deep, "CMYK": cmyk,
		"a picture without its bars": cropped{rgba, at}, "a picture of its own kind": struct{ image.Image }{nrgba},
	}
	alpha := image.NewNYCbCrA(at, image.YCbCrSubsampleRatio420)
	for _, plane := range [][]uint8{alpha.Y, alpha.Cb, alpha.Cr, alpha.A} {
		for i := range plane {
			plane[i] = uint8(i * 37)
		}
	}
	pictures["NYCbCrA"] = alpha
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411} {
		p := image.NewYCbCr(at, ratio)
		for _, plane := range [][]uint8{p.Y, p.Cb, p.Cr} {
			for i := range plane {
				plane[i] = uint8(i * 31)
			}
		}
		pictures["YCbCr "+ratio.String()] = p
	}
	for name, img := range pictures {
		for _, sr := range []image.Rectangle{at, image.Rect(20, 6, 71, 57)} {
			for _, size := range []image.Point{{64, 40}, {9, 7}, {1, 1}, {97, 61}, {130, 200}} {
				got, want := image.NewRGBA(image.Rectangle{Max: size}), image.NewRGBA(image.Rectangle{Max: size})
				Scale(got, img, sr)
				draw.CatmullRom.Scale(want, want.Bounds(), img, sr, draw.Src, nil)
				if !bytes.Equal(got.Pix, want.Pix) {
					t.Errorf("%s, %v of it to %v, isn't scaled as CatmullRom scales it", name, sr, size)
				}
			}
		}
	}
}

// TestScaleKeepsFewRows scales the largest stills covers come in with
// little memory beside the picture made: CatmullRom takes 18 MB for the
// first, and 42 for the second.
func TestScaleKeepsFewRows(t *testing.T) {
	for _, c := range []struct{ from, to image.Rectangle }{
		{image.Rect(0, 0, 1280, 720), image.Rect(0, 0, 768, 432)},
		{image.Rect(0, 0, 1200, 1200), image.Rect(0, 0, 1024, 1024)},
	} {
		src, dst := image.NewYCbCr(c.from, image.YCbCrSubsampleRatio420), image.NewRGBA(c.to)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		Scale(dst, src, src.Rect)
		runtime.ReadMemStats(&after)
		if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
			t.Errorf("scaling %v to %v took %d KB beside the picture", c.from.Max, c.to.Max, n>>10)
		}
	}
}

func BenchmarkScale(b *testing.B) {
	src, dst := image.NewYCbCr(image.Rect(0, 0, 1280, 720), image.YCbCrSubsampleRatio420), image.NewRGBA(image.Rect(0, 0, 768, 432))
	b.Run("Scale", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Scale(dst, src, src.Rect)
		}
	})
	b.Run("CatmullRom", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			draw.CatmullRom.Scale(dst, dst.Rect, src, src.Rect, draw.Src, nil)
		}
	})
}
