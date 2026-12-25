package artwork

import (
	"image"
	"math"
)

// Scale draws the part sr of img, which is inside it, over the whole of
// dst, pixel for pixel as draw.CatmullRom does. That keeps every row of sr
// at dst's width in memory while it works, 18 MB for a cover of 1280 by
// 720; Scale keeps only the rows the next row of dst is made of, a few
// hundred KB.
func Scale(dst *image.RGBA, img image.Image, sr image.Rectangle) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	if w <= 0 || h <= 0 || sr.Empty() {
		return
	}
	across, down := mixes(w, sr.Dx()), mixes(h, sr.Dy())
	most := 0
	for _, m := range down {
		most = max(most, len(m.weights))
	}
	// Row y of sr, scaled across, is at y%most: the rows a row of dst is
	// made of follow each other, so no two of them share a place.
	rows := make([][4]float64, most*w)
	line := make([][4]float64, sr.Dx())
	sum := make([][4]float64, w)
	next := 0 // the first row of sr not scaled across yet
	for y, m := range down {
		for next = max(next, m.first); next < m.first+len(m.weights); next++ {
			readRow(line, img, sr.Min.X, sr.Min.Y+next)
			row := rows[next%most*w:][:w]
			for x, c := range across {
				var p [4]float64
				for i, v := range line[c.first:][:len(c.weights)] {
					k := c.weights[i]
					p[0] += float64(v[0] * k)
					p[1] += float64(v[1] * k)
					p[2] += float64(v[2] * k)
					p[3] += float64(v[3] * k)
				}
				k := c.scale / 0xffff
				row[x] = [4]float64{p[0] * k, p[1] * k, p[2] * k, p[3] * k}
			}
		}
		clear(sum)
		for i, k := range m.weights {
			for x, v := range rows[(m.first+i)%most*w:][:w] {
				p := &sum[x]
				p[0] += float64(v[0] * k)
				p[1] += float64(v[1] * k)
				p[2] += float64(v[2] * k)
				p[3] += float64(v[3] * k)
			}
		}
		out := dst.Pix[y*dst.Stride:][:4*w]
		for x, p := range sum {
			o := out[4*x:][:4]
			// A premultiplied channel is at most the alpha.
			o[0] = channel(min(p[0], p[3]) * m.scale)
			o[1] = channel(min(p[1], p[3]) * m.scale)
			o[2] = channel(min(p[2], p[3]) * m.scale)
			o[3] = channel(p[3] * m.scale)
		}
	}
}

// mix is what one pixel is made of along an axis: of the pixels from first
// on, each by its weight, and scale over their sum.
type mix struct {
	first   int
	weights []float64
	scale   float64
}

// mixes are the mixes of n pixels made of size, by the Catmull-Rom kernel,
// widened as it shrinks so that every pixel counts.
func mixes(n, size int) []mix {
	step := float64(size) / float64(n)
	reach, narrow := 2.0, 1.0
	if step > 1 {
		reach, narrow = 2*step, 1/step
	}
	out := make([]mix, n)
	for i := range out {
		center := float64((float64(i)+0.5)*step) - 0.5
		first := max(int(math.Floor(center-reach)), 0)
		last := min(int(math.Ceil(center+reach)), size)
		m := mix{first: first, weights: make([]float64, 0, max(last-first, 0))}
		total := 0.0
		for at := first; at < last; at++ {
			k := catmullRom(math.Abs((center - float64(at)) * narrow))
			if k == 0 && len(m.weights) == 0 {
				m.first++
				continue
			}
			m.weights = append(m.weights, k)
			total += k
		}
		m.scale = 1 / total
		out[i] = m
	}
	return out
}

// catmullRom is the weight of a pixel t pixels away.
func catmullRom(t float64) float64 {
	switch {
	case t < 1:
		return float64((float64(1.5*t)-2.5)*t*t) + 1
	case t < 2:
		return float64((float64(float64(float64(-0.5*t)+2.5)*t)-4)*t) + 2
	}
	return 0
}

// channel is v, from 0 to 1, as 8 bits.
func channel(v float64) uint8 {
	return uint8(uint32(min(max(float64(0xffff*v)+0.5, 0), 0xffff)) >> 8)
}

// readRow reads the pixels of img from (x, y) on into line, premultiplied,
// each channel up to 0xffff, as color.Color's RGBA gives them.
func readRow(line [][4]float64, img image.Image, x, y int) {
	switch img := img.(type) {
	case *image.RGBA:
		pix := img.Pix[img.PixOffset(x, y):][:4*len(line)]
		for i := range line {
			p := pix[4*i:][:4]
			line[i] = [4]float64{float64(uint32(p[0]) * 0x101), float64(uint32(p[1]) * 0x101), float64(uint32(p[2]) * 0x101), float64(uint32(p[3]) * 0x101)}
		}
	case *image.YCbCr:
		for i := range line {
			r, g, b, a := img.YCbCrAt(x+i, y).RGBA()
			line[i] = [4]float64{float64(r), float64(g), float64(b), float64(a)}
		}
	case cropped:
		readRow(line, img.Image, x, y)
	case image.RGBA64Image:
		for i := range line {
			c := img.RGBA64At(x+i, y)
			line[i] = [4]float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)}
		}
	default:
		for i := range line {
			r, g, b, a := img.At(x+i, y).RGBA()
			line[i] = [4]float64{float64(r), float64(g), float64(b), float64(a)}
		}
	}
}
