package main

import (
	"bytes"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lightAt is the colour the stylesheets' radial-gradient(c, transparent
// 70%) of each light gives at (u, v) of a ground of bg, in shares of its
// width and height.
func lightAt(bg style.Color, lights []groundLight, u, v float64) color.RGBA {
	c := [3]float64{float64(bg.R), float64(bg.G), float64(bg.B)}
	for _, l := range lights {
		a := float64(l.c.A) / 255 * max(1-math.Hypot((u-l.x)/(0.7*l.rx), (v-l.y)/(0.7*l.ry)), 0)
		for i, to := range [3]uint8{l.c.R, l.c.G, l.c.B} {
			c[i] += (float64(to) - c[i]) * a
		}
	}
	return color.RGBA{R: uint8(math.Round(c[0])), G: uint8(math.Round(c[1])), B: uint8(math.Round(c[2])), A: 255}
}

// levelsApart is how many levels of a channel a and b are apart, at most.
func levelsApart(a, b color.RGBA) int {
	d := func(x, y uint8) int { return int(max(x, y) - min(x, y)) }
	return max(d(a.R, b.R), d(a.G, b.G), d(a.B, b.B))
}

// TestLightsFade draws each light of a ground as its stylesheet's
// radial-gradient(c, transparent 70%): c at its opacity at the center,
// fading evenly across and down the ellipse, nothing past 70% of its
// radii, and the lights over each other.
func TestLightsFade(t *testing.T) {
	bg := style.RGB(7, 10, 22)
	lights := []groundLight{
		{0.3, 0.4, 0.5, 0.6, style.RGBA(200, 100, 50, 128.0/255)},
		{0.9, 1.1, 0.4, 0.3, style.RGBA(40, 90, 255, 64.0/255)},
	}
	img := drawLights(bg, lights)
	for y := range lightsH {
		for x := range lightsW {
			want := lightAt(bg, lights, (float64(x)+0.5)/lightsW, (float64(y)+0.5)/lightsH)
			if got := img.RGBAAt(x, y); levelsApart(got, want) > 0 {
				t.Fatalf("at %d,%d the lights are %v, want %v", x, y, got, want)
			}
		}
	}
	// The center of the first light, and past its reach.
	if got, want := img.RGBAAt(77, 64), lightAt(bg, lights[:1], 0.3, 0.4); levelsApart(got, want) > 1 {
		t.Errorf("at the first light's center, %v, want %v", got, want)
	}
	if got := img.RGBAAt(0, lightsH-1); got != (color.RGBA{R: 7, G: 10, B: 22, A: 255}) {
		t.Errorf("past the lights, %v, want the ground", got)
	}
}

// TestAuroraGround paints Aurora's lights still as its stylesheet's
// gradients over its ground: the bitmap they are drawn into stretches over
// a ground 140% of the window's size.
func TestAuroraGround(t *testing.T) {
	s := newTestShell(t)
	wear(s, "aurora", map[string]string{"motion": "false"})
	const w, h = 640, 400
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.lk.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.ground(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.lk.bg)))
	}, w, h)
	tt.Frame()
	img := tt.Image()
	k := &s.lk
	lights := []groundLight{
		{0.15, 0.10, 0.60, 0.50, withAlpha(k.fx.tint, 0.45)},
		{0.85, 0.25, 0.50, 0.45, withAlpha(k.accent, 0.30)},
		{0.50, 1, 0.70, 0.60, style.RGBA(40, 90, 255, 64.0/255)},
	}
	for _, pt := range [][2]int{{0, 0}, {134, 56}, {200, 100}, {320, 200}, {500, 90}, {639, 140}, {320, 399}, {600, 380}} {
		u, v := (float64(pt[0])+0.5)/(1.4*w), (float64(pt[1])+0.5)/(1.4*h)
		want := lightAt(k.bg, lights, u, v)
		if got := img.RGBAAt(pt[0], pt[1]); levelsApart(got, want) > 2 {
			t.Errorf("at %v Aurora's ground is %v, want %v", pt, got, want)
		}
	}
}

// TestAuroraDrift has Aurora's lights drift in frames that paint the
// ground again five times a second, without building the view or drawing
// the lights again.
func TestAuroraDrift(t *testing.T) {
	s := newTestShell(t)
	wear(s, "aurora", nil)
	builds, paints := 0, 0
	tt := ui.NewTester(func() {
		builds++
		paint := s.groundPaint()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			paints++
			paint(p, r)
		})
	}, 320, 200)
	// The lights drift across and back, so the 10 s below must not span
	// a turn, where they would end where they started: they start a
	// quarter of the way across, not wherever the clock put them.
	start := auroraStart
	auroraStart = tt.Now().Add(-auroraPeriod / 4)
	t.Cleanup(func() { auroraStart = start })
	tt.Frame()
	before, drawn := append([]byte(nil), tt.Image().Pix...), s.lights.bmp
	builds, paints = 0, 0
	tt.Advance(10 * time.Second)
	if builds != 0 {
		t.Errorf("drifting, the lights built the view %d times in 10 s", builds)
	}
	if paints < 45 || paints > 51 {
		t.Errorf("drifting, the lights painted %d times in 10 s, want 50", paints)
	}
	if bytes.Equal(before, tt.Image().Pix) {
		t.Error("the lights stood still")
	}
	if s.lights.bmp != drawn {
		t.Error("drifting, the lights were drawn again")
	}
}
