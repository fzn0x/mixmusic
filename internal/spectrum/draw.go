package spectrum

import (
	"image"
	"image/color"
	"math"
)

// drawing is the spectrogram under way. Its columns each hold the mean
// power of per transforms, a row's bins summed: as long as the file's
// length is unknown, each column starts as one transform, and once there
// are twice the width's, each two become one, of twice as many.
type drawing struct {
	width, height int
	tr            *realFFT
	frame         []float64
	filled        int
	// rowOf is the row of each bin, 0 at the lowest frequency, and
	// binsOf the bins of each row.
	rowOf  []int
	binsOf []int
	cols   [][]float32
	// sum is the power of the column under way, of n transforms.
	sum []float64
	n   int
	per int
}

func newDrawing(width, height int) *drawing {
	width, height = max(width, 1), max(height, 1)
	bins := drawSize / 2
	d := &drawing{width: width, height: height, frame: make([]float64, drawSize),
		rowOf: make([]int, bins), binsOf: make([]int, height), sum: make([]float64, height), per: 1}
	d.tr = newRealFFT(drawSize, d.addPower)
	for k := range d.rowOf {
		r := min(k*height/bins, height-1)
		d.rowOf[k] = r
		d.binsOf[r]++
	}
	return d
}

// add takes in the next sample, mixed down to mono.
func (d *drawing) add(x float64) {
	d.frame[d.filled] = x
	d.filled++
	if d.filled < drawSize {
		return
	}
	d.filled = 0
	d.tr.add(d.frame)
}

// addPower adds the power of the bins of a transform to the column under
// way, but the one at half the rate.
func (d *drawing) addPower(power []float64) {
	for k, r := range d.rowOf {
		d.sum[r] += power[k]
	}
	d.n++
	if d.n == d.per {
		d.endColumn()
	}
}

// endColumn ends the column under way, and halves the columns once there
// are twice the width's.
func (d *drawing) endColumn() {
	col := make([]float32, d.height)
	for r, p := range d.sum {
		col[r] = float32(p / float64(d.n*d.binsOf[r]))
		d.sum[r] = 0
	}
	d.cols = append(d.cols, col)
	d.n = 0
	if len(d.cols) < 2*d.width {
		return
	}
	for i := range d.width {
		a, b := d.cols[2*i], d.cols[2*i+1]
		for r := range a {
			a[r] = (a[r] + b[r]) / 2
		}
		d.cols[i] = a
	}
	d.cols = d.cols[:d.width]
	d.per *= 2
}

// image draws the spectrogram: its columns, at most width, each the mean
// of those of its stretch of time, and its rows, the highest frequency at
// the top, in the colour of their level. Nil before a transform.
func (d *drawing) image() *image.RGBA {
	d.tr.flush()
	if d.n > 0 {
		d.endColumn() // the last, of fewer transforms
	}
	n := len(d.cols)
	if n == 0 {
		return nil
	}
	w := min(n, d.width)
	img := image.NewRGBA(image.Rect(0, 0, w, d.height))
	ref := fullScale(drawSize)
	mean := make([]float64, d.height)
	for x := range w {
		from, to := x*n/w, (x+1)*n/w
		clear(mean)
		for _, col := range d.cols[from:to] {
			for r, p := range col {
				mean[r] += float64(p)
			}
		}
		for r, p := range mean {
			c := Colour(decibels(p / float64(to-from) / ref))
			img.SetRGBA(x, d.height-1-r, c)
		}
	}
	return img
}

// stops are the colours of the spectrogram's levels, from Floor to
// Ceiling: black, through indigo, purple, crimson, orange and yellow, to
// near white, each brighter than the last.
var stops = [...]color.RGBA{
	{0, 0, 0, 255},
	{24, 12, 66, 255},
	{88, 22, 128, 255},
	{178, 36, 96, 255},
	{238, 104, 36, 255},
	{252, 204, 72, 255},
	{255, 252, 228, 255},
}

// Colour is the spectrogram's colour of a level, in dB: black at Floor and
// below, near white at Ceiling and above.
func Colour(db float64) color.RGBA {
	t := (db - Floor) / (Ceiling - Floor)
	if math.IsNaN(t) || t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	t *= float64(len(stops) - 1)
	i := int(t)
	f := t - float64(i)
	a, b := stops[i], stops[i+1]
	mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*f + 0.5) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
}

// Scale draws the spectrogram's scale of colours, height pixels high and
// one wide: Ceiling at its top, Floor at its foot.
func Scale(height int) *image.RGBA {
	height = max(height, 2)
	img := image.NewRGBA(image.Rect(0, 0, 1, height))
	for y := range height {
		img.SetRGBA(0, y, Colour(Ceiling-(Ceiling-Floor)*float64(y)/float64(height-1)))
	}
	return img
}
