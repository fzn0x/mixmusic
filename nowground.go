package main

// The now playing ground (#602): in every theme, the now playing page laid
// on the cover of what plays, in one of the ways Settings › Appearance ›
// Colour and type offers, and the player bar too, on every page, while
// Under the player bar too is on. The cover's colour is toned for the
// theme's ground, dark or light, as Greenroom's and Glasshouse's are, then
// moved toward the ground as far as it takes for the text and the muted
// text to read on it at 4.5:1 (groundReadable); a blurred cover is so moved
// pixel by pixel, once, as it loads. A new cover fades in over tintFade, as
// the themes' effects do, at once while the computer asks for less motion.
// Each ground is a fill, a gradient or one small bitmap stretched, drawn
// once for its colours, as Aurora's lights are (#325), but for the moving
// cover's (movingground.go). Only the drifting lights move, a step every
// auroraFrame, and the moving cover. The Glass layout has a ground of its own
// (settings.Appearance.LayoutGround), which stays there as the user goes to
// another layout.

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colors"
	"github.com/fzn0x/mixmusic/internal/coverwash"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// groundRatio is the least contrast the text and the muted text keep on a
// ground of the cover.
const groundRatio = 4.5

// groundInks are a theme's ground, and the inks a ground of the cover keeps
// readable on it: the text and the muted text.
type groundInks struct{ bg, text, muted color.NRGBA }

// inksOf are the look's ground and inks.
func inksOf(k *look) groundInks {
	return groundInks{bg: over(nrgba(k.bg), black), text: nrgba(k.text), muted: nrgba(k.muted)}
}

// readOn tells whether g's inks read on c, which is opaque.
func (g groundInks) readOn(c color.NRGBA) bool {
	l := colors.Luminance(c)
	reads := func(ink color.NRGBA) bool {
		li := colors.Luminance(over(ink, c))
		return (max(l, li)+0.05)/(min(l, li)+0.05) >= groundRatio
	}
	return reads(g.text) && reads(g.muted)
}

// groundReadable moves c toward g's ground as little as it takes for g's
// inks to read on it: c itself where they do, and the ground where even
// they don't read on it.
func groundReadable(c color.NRGBA, g groundInks) color.NRGBA {
	c.A = 255
	if g.readOn(c) {
		return c
	}
	lo, hi := 0.0, 1.0
	for range 10 {
		mid := (lo + hi) / 2
		if g.readOn(mix(c, g.bg, mid)) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return mix(c, g.bg, hi)
}

// readableGround is img with each pixel moved toward g's ground as
// groundReadable moves a colour: the blurred cover of the now playing
// ground, whose light parts darken on a dark ground, or dark ones lighten
// on a light ground, while the rest keeps its colour.
func readableGround(img image.Image, g groundInks) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	px := out.Pix
	for i := 0; i+3 < len(px); i += 4 {
		a := float64(px[i+3])
		if a == 0 {
			continue
		}
		// The pixels are premultiplied by their alpha: the ground shows
		// under what isn't opaque.
		un := func(v uint8) uint8 { return uint8(math.Round(float64(v) * 255 / a)) }
		c := over(color.NRGBA{R: un(px[i]), G: un(px[i+1]), B: un(px[i+2]), A: px[i+3]}, g.bg)
		c = groundReadable(c, g)
		px[i], px[i+1], px[i+2], px[i+3] = c.R, c.G, c.B, 255
	}
	return out
}

// coverGround is what the now playing ground keeps from frame to frame:
// the cover's colour as it fades, the lights drawn for their colours, the
// blurred cover shown, and the one before it while it fades in, and the
// moving cover.
type coverGround struct {
	tint   tint
	lights groundLights
	blur   blurFade
	moving movingGround
}

// blurFade is a blurred cover fading in over the one before, since at.
type blurFade struct {
	cur, prev *ui.Bitmap
	at        time.Time
}

// show has b fade in from now over the cover shown, at once while still is
// set: while the computer asks for less motion, or runs on battery.
func (f *blurFade) show(b *ui.Bitmap, still bool) blurFade {
	c := ui.Current()
	now := c.Now()
	switch {
	case b == nil, b == f.cur:
	case f.cur == nil, still:
		f.cur, f.prev, f.at = b, nil, now.Add(-tintFade)
	default:
		f.cur, f.prev, f.at = b, f.cur, now
	}
	if now.Before(f.at) {
		f.at = now.Add(-tintFade)
	}
	return *f
}

// shown is how far the cover has faded in at now, from 0 to 1.
func (f blurFade) shown(now time.Time) float32 {
	if f.prev == nil {
		return 1
	}
	return ui.EaseOut(min(max(float32(now.Sub(f.at))/float32(tintFade), 0), 1))
}

// nowGroundPaint paints the ground of the cover the settings choose on the
// window's box: nil for the theme's, and while nothing plays.
func (s *shell) nowGroundPaint() func(p *ui.Painter, r ui.Rect) {
	cur, ok := s.st.Current()
	ground := *s.set.LayoutGround()
	if ground == settings.GroundTheme || !ok || s.lk.strong {
		return nil
	}
	k := &s.lk
	inks := inksOf(k)
	bg := col(inks.bg)
	from := nrgba(k.accentRaw)
	if art, ok := parseColor(s.artColor); ok && s.artColor != "" {
		from = art
	}
	tone := groundTone(k.dark)
	t := s.coverGround.tint.follow(col(groundReadable(toned(from, tone.lo, tone.hi, tone.sat), inks)), s.still())
	fade := func(p *ui.Painter) {
		if t.changing(p.Now()) {
			p.AnimationFrame()
		}
	}
	switch ground {
	case settings.GroundColor:
		return func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, t.color(p.Now()), 0)
			p.FillGradient(r, ui.LinearGradient{From: withAlpha(bg, 0), To: withAlpha(bg, 0.35), Angle: 180, Oklab: true}, 0)
			fade(p)
		}
	case settings.GroundGradient:
		return func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: t.color(p.Now()), To: bg, Angle: 165, Oklab: true}, 0)
			fade(p)
		}
	case settings.GroundBlur, settings.GroundBlurGradient:
		var b *ui.Bitmap
		if len(cur.Track.Artwork) > 0 {
			b = s.art.blurredOn(artworkURL(cur.Track.Artwork, 96), 96, inks)
		}
		f := s.coverGround.blur.show(b, s.still())
		foot := ground == settings.GroundBlurGradient
		return func(p *ui.Painter, r ui.Rect) {
			// The cover's colour, until its blur comes.
			p.Fill(r, t.color(p.Now()), 0)
			shown := f.shown(p.Now())
			if f.prev != nil && shown < 1 {
				p.ImageRegion(f.prev, coverCrop(f.prev, r), r, ui.ImageOptions{})
			}
			if f.cur != nil {
				tint := style.Transparent
				if shown < 1 {
					tint = col(color.NRGBA{R: 255, G: 255, B: 255, A: uint8(255 * shown)})
					p.AnimationFrame()
				}
				p.ImageRegion(f.cur, coverCrop(f.cur, r), r, ui.ImageOptions{Tint: tint})
			}
			if foot {
				p.FillGradient(r, ui.LinearGradient{From: withAlpha(bg, 0), To: bg, Angle: 180, Oklab: true}, 0)
			}
			fade(p)
		}
	}
	if ground == settings.GroundMoving {
		g := &s.coverGround.moving
		c, none := s.nowBakedCover(cur.Track, inks)
		if g.in(k.dark); none {
			g.clear()
		}
		moves, still := s.nowGroundFlows(), s.still()
		return func(p *ui.Painter, r ui.Rect) {
			if g.show(c, p.Now(), still); g.cur == nil {
				// The cover's colour, until the cover comes.
				p.Fill(r, t.color(p.Now()), 0)
				fade(p)
				return
			}
			g.paint(p, r, coverwash.Look{Edge: inks.bg}, s.groundBeats(), moves, still)
		}
	}
	// The lights: the cover's colour in two, the accent, as it reads on
	// the ground, in a third.
	accent := col(groundReadable(nrgba(k.accentRaw), inks))
	drift := ground == settings.GroundDrifting && !s.still() && s.groundMoves()
	lights := &s.coverGround.lights
	return func(p *ui.Painter, r ui.Rect) {
		cc := t.color(p.Now())
		ground := lights.of(bg, [3]groundLight{
			{0.12, 0.04, 0.85, 0.80, withAlpha(cc, 0.8)},
			{0.94, 0.32, 0.60, 0.70, withAlpha(accent, 0.4)},
			{0.55, 1.04, 0.95, 0.55, withAlpha(cc, 0.6)},
		})
		fade(p)
		if !drift {
			p.Image(ground, r, ui.FillBox)
			return
		}
		// As Aurora's: a ground 140% of the window's, drifting across and
		// back.
		phase := float32(math.Mod(float64(p.Now().Sub(auroraStart))/float64(auroraPeriod), 2))
		if phase > 1 {
			phase = 2 - phase
		}
		phase = ui.EaseInOut(phase)
		x, y := phase, 0.6*phase
		p.RepaintAfter(auroraFrame)
		w, h := 1.4*r.W, 1.4*r.H
		p.Clip(r, 0, func() { p.Image(ground, ui.Rect{X: r.X - (w-r.W)*x, Y: r.Y - (h-r.H)*y, W: w, H: h}, ui.FillBox) })
	}
}

// nowBakedCover is t's cover, baked for the moving ground of a theme of
// inks, or nil while it loads, and none where it has none to load. An
// effect that reads it follows it.
func (s *shell) nowBakedCover(t media.Track, inks groundInks) (c *bakedCover, none bool) {
	if len(t.Artwork) == 0 {
		return nil, true
	}
	return s.art.baked(artworkURL(t.Artwork, coverwash.Size), inks)
}

// nowGroundFlows tells whether the moving cover moves behind the now
// playing page, or the full-screen player, or every page of the Glass
// layout: while music plays, and the
// full-screen lyrics, whose ground moves then, don't cover it. Under the
// player bar on another page, it holds still.
func (s *shell) nowGroundFlows() bool {
	return s.st.Playing && !s.stageOpen().Peek() && (s.full.open || s.glassGround() || ui.Untrack(s.router.Path) == "/now-playing")
}

// followBakedCover has the effect that calls it run again as the moving
// ground's cover loads, and as the full-screen lyrics open over it and
// close, while that is the ground the settings choose.
func (s *shell) followBakedCover() {
	if *s.set.LayoutGround() != settings.GroundMoving {
		return
	}
	s.stageOpen().Get()
	if cur, ok := s.st.Current(); ok {
		s.nowBakedCover(cur.Track, inksOf(&s.lk))
	}
}

// coverCrop is the part of b that covers r, as ui.Cover fits an image: its
// middle, of r's shape.
func coverCrop(b *ui.Bitmap, r ui.Rect) ui.Rect {
	w, h := b.Size()
	bw, bh := float32(w), float32(h)
	if bw <= 0 || bh <= 0 || r.W <= 0 || r.H <= 0 {
		return ui.Rect{}
	}
	aspect := r.W / r.H
	if bw/bh > aspect {
		cw := bh * aspect
		return ui.Rect{X: (bw - cw) / 2, W: cw, H: bh}
	}
	ch := bw / aspect
	return ui.Rect{Y: (bh - ch) / 2, W: bw, H: ch}
}

// groundUnderBar lays the now playing ground under the player bar, as the
// window shows it there, while Under the player bar too is on.
func (s *shell) groundUnderBar(bar ui.Element) {
	size := ui.Current().Size()
	// The ground is worked out as it paints, from what plays and the
	// settings.
	ui.Effect(func() {
		s.play.Get()
		s.prefs.Get()
		s.look.Get()
		if s.set.GroundUnderBar {
			// The moving cover flows on the now playing page alone.
			s.router.Path()
			s.followBakedCover()
		}
		bar.Repaint()
	})
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		if !s.set.GroundUnderBar || s.glassGround() {
			return // the Glass layout has it behind the whole window
		}
		paint := s.nowGroundPaint()
		if paint == nil {
			return
		}
		radius := float32(0)
		if s.lk.floating {
			radius = s.lk.radius
		}
		if s.lk.glass {
			radius = glassBarRadius
		}
		w := size.Peek()
		window := s.beside(ui.Rect{W: w.Width, H: w.Height})
		p.Clip(r, radius, func() { paint(p, window) })
	})
}

// groundChoices are the labels of settings.Grounds, in their order.
func groundChoices() []string {
	return []string{locales.AppearanceGroundTheme(), locales.AppearanceGroundColor(), locales.AppearanceGroundGradient(),
		locales.AppearanceGroundBlur(), locales.AppearanceGroundBlurGradient(), locales.AppearanceGroundLights(),
		locales.AppearanceGroundDrifting(), locales.AppearanceGroundMoving()}
}

func init() { addSettings(colorTypeRows, 25, (*shell).groundRows) }

// groundRows choose the now playing ground of the layout, whether it lies under
// the player bar too, but for the Glass layout's moving cover, which lies under
// all of the window, and whether the moving cover, which the full-screen lyrics
// have whatever the ground, follows the beat.
func (s *shell) groundRows() {
	labels := groundChoices()
	chosen := ui.NewSignal(labels[max(slices.Index(settings.Grounds, *s.set.LayoutGround()), 0)])
	s.row(locales.AppearanceGround(), locales.AppearanceGroundDescription(), func() {
		s.selectOf(chosen, labels).Key("now-playing-ground").Style(s.lk.wideField(240)).Label(locales.AppearanceGround()).OnChange(func() {
			if i := slices.Index(labels, chosen.Peek()); i >= 0 {
				*s.set.LayoutGround() = settings.Grounds[i]
				s.save()
			}
		})
	}, "background", "blur", "cover")
	if *s.set.LayoutGround() != settings.GroundTheme && !s.glassGround() {
		s.row(locales.AppearanceGroundUnderBar(), locales.AppearanceGroundUnderBarDescription(), func() {
			s.toggle(func(x *settings.Settings) *bool { return &x.GroundUnderBar }, locales.AppearanceGroundUnderBar()).Key("ground-under-bar")
		})
	}
	s.row(locales.AppearanceGroundBeat(), locales.AppearanceGroundBeatDescription(), func() {
		s.toggle(func(x *settings.Settings) *bool { return &x.GroundBeat }, locales.AppearanceGroundBeat()).Key("ground-beat")
	}, "music", "pulse")
}
