package sharecard

import (
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Style is how a card is laid out.
type Style int

const (
	// StylePoster fills the card with its ground, the cover and the lines
	// on it.
	StylePoster Style = iota
	// StyleSticker sets a rounded panel in the middle of the card, with
	// the cover, the lines and the mark in it, on a ground made from the
	// cover's own colours, blurred, as a story's sticker is. The first
	// line is the title, in the panel's text colour, and the others are
	// in its muted one; the foot and the Colors' Text and Muted are not
	// used, the Mark's name takes the muted colour. A card with no cover
	// has the Colors' ground behind the panel.
	StyleSticker
)

// stickerLayout is where a sticker's parts were drawn, in pixels of the
// card.
type stickerLayout struct {
	panel, cover, mark image.Rectangle
	// text holds the box of each line's rows.
	text []image.Rectangle
	// light reports whether the panel is light, with dark text.
	light bool
}

// Measurements of a sticker, for a card 1080 wide.
const (
	stickerWidth  = 800.0
	stickerPad    = 56.0
	stickerRadius = 52.0
	stickerShadow = 46.0
)

// renderSticker draws c as a sticker.
func (c Card) renderSticker(fam Family) (*image.NRGBA, stickerLayout, error) {
	img := image.NewNRGBA(image.Rect(0, 0, c.Size.W, c.Size.H))
	w, h := float64(c.Size.W), float64(c.Size.H)
	scale := w / design
	avg := paintStickerGround(img, c)
	light := luminance(avg) > 0.55
	panelInk, mutedInk := color.NRGBA{250, 250, 252, 255}, color.NRGBA{250, 250, 252, 255}
	panelBg := mix(color.NRGBA{22, 22, 28, 255}, avg, 0.16)
	if light {
		panelInk = color.NRGBA{24, 24, 28, 255}
		panelBg = mix(color.NRGBA{255, 255, 255, 255}, avg, 0.07)
	}
	mutedInk = mix(panelBg, panelInk, 0.66)

	panelW := math.Min(math.Round(stickerWidth*scale), w*0.9)
	pad := math.Round(stickerPad * scale)
	inner := panelW - 2*pad
	r := newTypesetter(fam)
	defer r.keep()

	lines := make([]Line, len(c.Lines))
	copy(lines, c.Lines)
	for i := range lines {
		lines[i].Ink = mutedInk
		if i == c.Lit {
			lines[i].Ink = panelInk
		}
	}
	card := c
	card.Colors.Text = panelInk
	mark := Card{}
	if c.Mark != nil {
		m := *c.Mark
		m.Name.Ink = mutedInk
		card.Mark = &m
		mark = card
	}
	setMk := r.setMark(mark, scale, inner)
	markGap := math.Round(40 * scale)

	// The cover gives way, then the text shrinks, until the panel fits the
	// card with its shadow's room around it.
	side := inner
	coverGap := math.Round(46 * scale)
	if c.Cover == nil {
		// Without a cover the lines have the panel to themselves.
		side, coverGap = 0, 0
	}
	height := func(set []setLine) float64 {
		out := pad + side + coverGap + blockHeight(set) + pad
		if setMk.height > 0 {
			out += markGap + setMk.height
		}
		return out
	}
	room := h * 0.9
	var set []setLine
	for shrink := 1.0; ; shrink -= 0.05 {
		set = r.set(card, lines, scale*shrink, inner, true)
		if height(set) <= room || shrink-0.05 < minShrink {
			break
		}
	}
	if over := height(set) - room; over > 0 && side > 0 {
		side = math.Max(side-over, inner*0.3)
	}
	set = r.fitHeight(set, math.Max(room-height(nil), 0))
	panelH := height(set)
	left := math.Round((w - panelW) / 2)
	top := math.Round((h - panelH) / 2)
	var lay stickerLayout
	lay.light = light
	lay.panel = image.Rect(int(left), int(top), int(left+panelW), int(top+panelH))
	radius := math.Round(stickerRadius * scale)
	drawShadow(img, lay.panel, radius, stickerShadow*scale)
	fillRounded(img, lay.panel, radius, panelBg)

	y := top + pad
	if c.Cover != nil {
		cx := left + (panelW-side)/2
		lay.cover = image.Rect(int(cx), int(y), int(cx+side), int(y+side))
		drawCover(img, c.Cover, lay.cover, scale)
		y += side + coverGap
	}
	// Each line's box, then the lines themselves.
	ly := y
	for _, l := range set {
		ly += l.gap
		var minX, maxX = math.MaxFloat64, 0.0
		for _, rw := range l.rows {
			x := left + pad
			if l.rtl {
				x = left + pad + inner - rw.width
			}
			minX, maxX = math.Min(minX, x), math.Max(maxX, x+rw.width)
		}
		lay.text = append(lay.text, image.Rect(int(math.Floor(minX)), int(ly), int(math.Ceil(maxX)), int(ly+l.height*float64(len(l.rows)))))
		ly += l.height * float64(len(l.rows))
	}
	r.draw(img, set, left+pad, y, inner, AlignAuto)
	if setMk.width > 0 {
		bottom := top + panelH - pad
		right := left + (panelW+setMk.width)/2
		r.drawMark(img, card.Mark, setMk, right, bottom)
		lay.mark = image.Rect(int(right-setMk.width), int(bottom-setMk.height), int(right), int(bottom))
	}
	return img, lay, nil
}

// paintStickerGround fills img with the cover's colours, blurred, and
// returns the cover's average colour. Without a cover it is the card's
// ground, whose average is the background.
func paintStickerGround(img *image.NRGBA, c Card) color.NRGBA {
	if c.Cover == nil {
		paintGround(img, c.Colors)
		return c.Colors.Background
	}
	b := img.Bounds()
	// The cover's middle, cut to the card's shape, shrunk to a few dozen
	// pixels, which blurs it; the blur then spreads, and the stretch back
	// up to the card is smooth.
	cb := c.Cover.Bounds()
	sw, sh := cb.Dx(), cb.Dy()
	if sw*b.Dy() > sh*b.Dx() {
		sw = sh * b.Dx() / b.Dy()
	} else {
		sh = sw * b.Dy() / b.Dx()
	}
	src := image.Rect(cb.Min.X+(cb.Dx()-sw)/2, cb.Min.Y+(cb.Dy()-sh)/2, cb.Min.X+(cb.Dx()-sw)/2+sw, cb.Min.Y+(cb.Dy()-sh)/2+sh)
	tw := 36
	th := max(tw*b.Dy()/b.Dx(), 2)
	small := image.NewNRGBA(image.Rect(0, 0, tw, th))
	xdraw.CatmullRom.Scale(small, small.Bounds(), c.Cover, src, xdraw.Src, nil)
	for range 3 {
		small = boxBlur(small)
	}
	var sr, sg, sb float64
	for i := 0; i < len(small.Pix); i += 4 {
		sr += float64(small.Pix[i])
		sg += float64(small.Pix[i+1])
		sb += float64(small.Pix[i+2])
	}
	n := float64(tw * th)
	avg := color.NRGBA{uint8(sr / n), uint8(sg / n), uint8(sb / n), 255}
	xdraw.BiLinear.Scale(img, b, small, small.Bounds(), xdraw.Src, nil)
	// A little deeper and richer than the cover's own, so the panel stands
	// out of it.
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, bl := float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])
		l := 0.299*r + 0.587*g + 0.114*bl
		for k, v := range [3]float64{r, g, bl} {
			v = l + (v-l)*1.25
			img.Pix[i+k] = uint8(math.Min(math.Max(v*0.88, 0), 255))
		}
	}
	return avg
}

// boxBlur is img blurred with a 3 by 3 box, its edges taking their own
// pixels.
func boxBlur(img *image.NRGBA) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := range b.Dy() {
		for x := range b.Dx() {
			var sum [3]int
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					xx, yy := x+dx, y+dy
					if xx < 0 || yy < 0 || xx >= b.Dx() || yy >= b.Dy() {
						continue
					}
					p := img.Pix[yy*img.Stride+xx*4:]
					sum[0] += int(p[0])
					sum[1] += int(p[1])
					sum[2] += int(p[2])
					n++
				}
			}
			o := out.Pix[y*out.Stride+x*4:]
			o[0], o[1], o[2], o[3] = uint8(sum[0]/n), uint8(sum[1]/n), uint8(sum[2]/n), 255
		}
	}
	return out
}

// luminance is how bright c is, from 0 to 1.
func luminance(c color.NRGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

// roundedDistance is how far (x, y) is outside the rounded rectangle at
// that is, negative inside it.
func roundedDistance(at image.Rectangle, radius, x, y float64) float64 {
	cx, cy := float64(at.Min.X+at.Max.X)/2, float64(at.Min.Y+at.Max.Y)/2
	hx, hy := float64(at.Dx())/2-radius, float64(at.Dy())/2-radius
	dx, dy := math.Abs(x-cx)-hx, math.Abs(y-cy)-hy
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - radius
}

// fillRounded fills the rounded rectangle at with ink, its edge
// antialiased.
func fillRounded(img *image.NRGBA, at image.Rectangle, radius float64, ink color.NRGBA) {
	for y := at.Min.Y; y < at.Max.Y; y++ {
		for x := at.Min.X; x < at.Max.X; x++ {
			a := math.Min(math.Max(0.5-roundedDistance(at, radius, float64(x)+0.5, float64(y)+0.5), 0), 1)
			if a > 0 {
				blend(img, x, y, ink, a)
			}
		}
	}
}

// drawShadow darkens the card round the rounded rectangle at, softly,
// lower than higher.
func drawShadow(img *image.NRGBA, at image.Rectangle, radius, spread float64) {
	off := spread * 0.35
	box := at.Inset(-int(spread * 2)).Intersect(img.Bounds())
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			d := roundedDistance(at, radius, float64(x)+0.5, float64(y)+0.5-off)
			if d >= spread*2 {
				continue
			}
			t := math.Max(1-math.Max(d, 0)/(spread*2), 0)
			blend(img, x, y, color.NRGBA{0, 0, 0, 255}, 0.42*t*t*t)
		}
	}
}

// blend lays ink over the pixel at (x, y) with opacity a.
func blend(img *image.NRGBA, x, y int, ink color.NRGBA, a float64) {
	p := img.Pix[(y-img.Rect.Min.Y)*img.Stride+(x-img.Rect.Min.X)*4:]
	p[0] = uint8(math.Round(float64(p[0])*(1-a) + float64(ink.R)*a))
	p[1] = uint8(math.Round(float64(p[1])*(1-a) + float64(ink.G)*a))
	p[2] = uint8(math.Round(float64(p[2])*(1-a) + float64(ink.B)*a))
	p[3] = 255
}
