package coverwash

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// cover is a picture of four colours, a white bar and a black one, w by h.
func cover(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: 220, G: 30, B: 40, A: 255}
			switch u, v := float64(x)/float64(w), float64(y)/float64(h); {
			case v > 0.45 && v < 0.55:
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			case u > 0.45 && u < 0.55:
				c = color.RGBA{A: 255}
			case u > 0.5 && v < 0.5:
				c = color.RGBA{R: 20, G: 120, B: 230, A: 255}
			case u < 0.5 && v > 0.5:
				c = color.RGBA{R: 250, G: 200, B: 20, A: 255}
			case v > 0.5:
				c = color.RGBA{R: 30, G: 160, B: 90, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// plain is a picture of one colour.
func plain(c color.Color, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

// apart is the most any channel of a and b differ by, and where.
func apart(a, b *image.RGBA) (most int, at image.Point) {
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); max(d, -d) > most {
			most, at = max(d, -d), image.Pt(i%a.Stride/4, i/a.Stride)
		}
	}
	return most, at
}

// TestKawase holds the blur, which takes four pixels across and four down,
// to Kawarp's: four points blended from the pixels around them.
func TestKawase(t *testing.T) {
	src := cover(Size, Size)
	px := make([]float32, Size*Size*3)
	for i := range Size * Size {
		for ch := range 3 {
			px[i*3+ch] = float32(src.Pix[i*4+ch]) / 255
		}
	}
	at := func(px []float32, x, y float64, ch int) float64 {
		x, y = min(max(x, 0), Size-1), min(max(y, 0), Size-1)
		x0, y0 := int(x), int(y)
		x1, y1 := min(x0+1, Size-1), min(y0+1, Size-1)
		fx, fy := x-float64(x0), y-float64(y0)
		v := func(x, y int) float64 { return float64(px[(y*Size+x)*3+ch]) }
		return (v(x0, y0)*(1-fx)+v(x1, y0)*fx)*(1-fy) + (v(x0, y1)*(1-fx)+v(x1, y1)*fx)*fy
	}
	for pass := range blurPasses {
		before := append([]float32(nil), px...)
		kawase(px, make([]float32, len(px)), pass)
		o := float64(pass) + 0.5
		for i := range px {
			x, y, ch := float64(i/3%Size), float64(i/3/Size), i%3
			want := (at(before, x-o, y-o, ch) + at(before, x+o, y-o, ch) + at(before, x-o, y+o, ch) + at(before, x+o, y+o, ch)) / 4
			if got := float64(px[i]); math.Abs(got-want) > 1e-5 {
				t.Fatalf("pass %d at %v, %v: %v, want %v", pass, x, y, got, want)
			}
		}
	}
}

// TestBake bakes covers of any shape square and opaque, gives a black one
// a colour to move, and keeps greys grey.
func TestBake(t *testing.T) {
	for _, src := range []image.Image{cover(300, 300), cover(320, 180), cover(64, 90), plain(color.Transparent, 40, 40), cover(200, 200).SubImage(image.Rect(50, 20, 180, 190))} {
		b := Bake(src)
		if b.Rect != image.Rect(0, 0, Size, Size) {
			t.Errorf("a cover of %v bakes to %v", src.Bounds(), b.Rect)
		}
		for i := 3; i < len(b.Pix); i += 4 {
			if b.Pix[i] != 255 {
				t.Fatalf("a cover of %v bakes see-through", src.Bounds())
			}
		}
	}
	if c := Bake(plain(color.Black, 100, 100)).RGBAAt(64, 64); c.B <= c.R || c.R == 0 || c.B > 20 {
		t.Errorf("black bakes to %v, want a dark blue", c)
	}
	if c := Bake(plain(color.White, 100, 100)).RGBAAt(5, 5); c != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("white bakes to %v", c)
	}
	if c := Bake(plain(color.Gray{Y: 160}, 100, 100)).RGBAAt(5, 5); c != (color.RGBA{160, 160, 160, 255}) {
		t.Errorf("a grey bakes to %v", c)
	}
}

// TestBlend blends two covers into one that goes on as they do.
func TestBlend(t *testing.T) {
	a, b := Bake(cover(100, 100)), Bake(plain(color.White, 10, 10))
	if d, _ := apart(Blend(a, b, 0), a); d != 0 {
		t.Error("at 0, a blend isn't its first cover")
	}
	if d, _ := apart(Blend(a, b, 1), b); d != 0 {
		t.Error("at 1, a blend isn't its second cover")
	}
	faded := View{From: a, To: b, Mix: 0.4, Time: 30}
	both := Blend(a, b, 0.4)
	blended := View{From: both, To: both, Mix: 1, Time: 30}
	got, want := image.NewRGBA(image.Rect(0, 0, 40, 30)), image.NewRGBA(image.Rect(0, 0, 40, 30))
	blended.Frame(got)
	faded.Frame(want)
	if d, at := apart(got, want); d > 1 {
		t.Errorf("a frame of the blend is %d levels off the one it stands for, at %v", d, at)
	}
}

// TestNoise keeps the noise in its range, smooth, and moving.
func TestNoise(t *testing.T) {
	lo, hi := 0.0, 0.0
	for i := range 200 {
		for j := range 200 {
			x, y := float64(i)*0.13-7, float64(j)*0.11+90
			n := noise(x, y)
			lo, hi = min(lo, n), max(hi, n)
			if d := math.Abs(n - noise(x+1e-4, y)); d > 1e-2 {
				t.Fatalf("the noise jumps by %v at %v, %v", d, x, y)
			}
		}
	}
	if lo < -1.01 || hi > 1.01 || lo > -0.7 || hi < 0.7 {
		t.Errorf("the noise runs from %.2f to %.2f, want about -1 to 1", lo, hi)
	}
}

// TestFrameEdges keeps the corners where the cover's are, darkens them
// toward Look.Edge, and shades the foot more than the top.
func TestFrameEdges(t *testing.T) {
	white := Bake(plain(color.White, 10, 10))
	dst := image.NewRGBA(image.Rect(0, 0, 80, 80))
	frame := func(l Look) *image.RGBA {
		View{From: white, To: white, Mix: 1, Time: stillAt, Look: l}.Frame(dst)
		return dst
	}
	black := color.NRGBA{A: 255}
	img := frame(Look{Edge: black})
	if mid, corner := img.RGBAAt(40, 40).R, img.RGBAAt(0, 0).R; mid < 254 || corner < 214 || corner > 222 {
		t.Errorf("under a vignette, white is %d in the middle and %d at a corner, want 255 and about 218", mid, corner)
	}
	if corner := frame(Look{Edge: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}).RGBAAt(0, 0).R; corner != 255 {
		t.Errorf("toward white, a white corner is %d", corner)
	}
	img = frame(Look{Edge: black, Scrim: 0.5, Foot: 0.5})
	if top, foot := img.RGBAAt(40, 0).R, img.RGBAAt(40, 79).R; top < 115 || top > 125 || foot < 55 || foot > 63 {
		t.Errorf("shaded by half, and half again at the foot, white is %d at the top and %d at the foot", top, foot)
	}
}

// TestFrameCalmGrey has a look of no warp leave the cover where it is as time
// goes by, and one of no colour paint it grey (#1632).
func TestFrameCalmGrey(t *testing.T) {
	c := Bake(cover(120, 120))
	frame := func(l Look, time float64) *image.RGBA {
		dst := image.NewRGBA(image.Rect(0, 0, 64, 40))
		View{From: c, To: c, Mix: 1, Time: time, Look: l}.Frame(dst)
		return dst
	}
	if d, at := apart(frame(Look{Calm: 1}, 40), frame(Look{Calm: 1}, 400)); d > 0 {
		t.Errorf("unwarped, the cover moves %d levels at %v as time goes by", d, at)
	}
	if d, _ := apart(frame(Look{}, 40), frame(Look{}, 400)); d < 10 {
		t.Errorf("warped, the cover moves only %d levels", d)
	}
	grey := frame(Look{Vivid: -1}, 40)
	for i := 0; i < len(grey.Pix); i += 4 {
		if r, g, b := int(grey.Pix[i]), int(grey.Pix[i+1]), int(grey.Pix[i+2]); max(r, g, b)-min(r, g, b) > 1 {
			t.Fatalf("without its colours, a pixel is %d, %d, %d", r, g, b)
		}
	}
}

// TestShaderDrawsFrames holds the shader to Frame: MyGo's processor runs it
// as a GPU does, within rounding.
func TestShaderDrawsFrames(t *testing.T) {
	wash, err := shader.Compile(Shader)
	if err != nil {
		t.Fatal(err)
	}
	const w, h = 48, 30
	a, b := Bake(cover(200, 200)), Bake(cover(160, 90))
	for i := range b.Pix {
		if i%4 != 3 {
			b.Pix[i] = 255 - b.Pix[i]
		}
	}
	for _, v := range []View{
		{From: a, To: a, Mix: 1, Time: stillAt, Look: Look{Edge: color.NRGBA{A: 255}}},
		{From: a, To: b, Mix: 0.3, Time: 95.7, Look: Look{Edge: color.NRGBA{R: 240, G: 230, B: 250, A: 255}}},
		{From: b, To: a, Mix: 0.8, Time: 5400, Look: Look{Edge: color.NRGBA{A: 255}, Scrim: 0.4, Foot: 0.3}},
		{From: a, To: a, Mix: 1, Time: 40, Zoom: swells, Look: Look{Edge: color.NRGBA{A: 255}}},
		// A theme's calmer ground, its colours weaker or stronger (#1632).
		{From: a, To: b, Mix: 0.6, Time: 70, Look: Look{Edge: color.NRGBA{A: 255}, Calm: 0.5, Vivid: -0.6}},
		{From: a, To: a, Mix: 1, Time: 300, Look: Look{Edge: color.NRGBA{A: 255}, Vivid: 0.3}},
	} {
		from, to := ui.NewBitmap(v.From), ui.NewBitmap(v.To)
		e := v.Look.Edge
		tt := ui.NewTester(func() {
			ui.Box().Draw(func(p *ui.Painter, _ ui.Rect) {
				wash.Draw(p, ui.Rect{W: w, H: h}, shader.Options{Images: [4]*ui.Bitmap{from, to}, Uniforms: map[string]any{
					"Time": v.Time, "Mix": v.Mix, "Zoom": v.Zoom, "Strength": v.Look.Strength(), "Saturation": v.Look.Saturation(), "Vignette": Vignette, "Scrim": v.Look.Scrim, "Foot": v.Look.Foot,
					"Edge": []float32{float32(e.R) / 255, float32(e.G) / 255, float32(e.B) / 255},
				}})
			})
		}, w, h)
		tt.Frame()
		want := image.NewRGBA(image.Rect(0, 0, w, h))
		v.Frame(want)
		if d, at := apart(tt.Image(), want); d > 2 {
			t.Errorf("at %v s, the shader is %d levels off the frame at %v: %v, want %v", v.Time, d, at, tt.Image().RGBAAt(at.X, at.Y), want.RGBAAt(at.X, at.Y))
		}
		if v.Zoom > 0 {
			v.Zoom = 0
			v.Frame(want)
			if d, _ := apart(tt.Image(), want); d < 10 {
				t.Errorf("a cover %v larger is only %d levels from one that isn't", swells, d)
			}
		}
		// The frames move enough for the check above to tell them apart.
		v.Time += 20
		v.Frame(want)
		if d, _ := apart(tt.Image(), want); d < 10 {
			t.Errorf("20 s later, the frame is only %d levels from the one before", d)
		}
	}
}

func BenchmarkBake(b *testing.B) {
	src := cover(128, 128)
	for b.Loop() {
		Bake(src)
	}
}

func BenchmarkFrame(b *testing.B) {
	c, dst := Bake(cover(128, 128)), image.NewRGBA(image.Rect(0, 0, 160, 90))
	v := View{From: c, To: c, Mix: 1, Time: 40}
	for b.Loop() {
		v.Time += 0.02
		v.Frame(dst)
	}
}

// TestFrameAllocates works a frame out in the picture it is given alone:
// one comes many times a second.
func TestFrameAllocates(t *testing.T) {
	a := Bake(image.NewRGBA(image.Rect(0, 0, Size, Size)))
	dst := image.NewRGBA(image.Rect(0, 0, 32, 18))
	v := View{From: a, To: a, Mix: 1, Time: 20}
	if n := testing.AllocsPerRun(20, func() { v.Frame(dst) }); n > 0 {
		t.Errorf("a frame makes %v allocations", n)
	}
}
