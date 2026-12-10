package ownbg

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// write writes a file of the test's folder.
func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// solid is an image of one colour.
func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

// gifOf is a GIF of frames of the colours, each a frame of its own delay,
// the middle one drawn over only a corner of the picture.
func gifOf(t *testing.T, w, h int, colours []color.RGBA, delays []int) []byte {
	t.Helper()
	pal := color.Palette{color.RGBA{}, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}}
	g := &gif.GIF{LoopCount: 0}
	for i, c := range colours {
		r := image.Rect(0, 0, w, h)
		if i == 1 {
			r = image.Rect(0, 0, w/2, h/2)
		}
		img := image.NewPaletted(r, pal)
		draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, delays[i])
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	g.Config = image.Config{ColorModel: pal, Width: w, Height: h}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSniffTellsByContent(t *testing.T) {
	var j bytes.Buffer
	jpeg.Encode(&j, solid(4, 4, color.White), nil)
	for _, c := range []struct {
		head []byte
		want Kind
	}{
		{pngOf(t, solid(2, 2, color.White)), PNG},
		{j.Bytes(), JPEG},
		{[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), WebP},
		{[]byte("GIF89a\x01\x00"), GIF},
		{[]byte("not a picture at all"), ""},
	} {
		if got := Sniff(c.head); got != c.want {
			t.Errorf("Sniff(%q) = %q, want %q", c.head[:min(len(c.head), 8)], got, c.want)
		}
	}
}

// TestImportRefusesWhatIsNoPicture keeps nothing of a file that is told
// to be a picture by its extension alone, of a folder, or of a missing
// file, and of a picture with too many pixels.
func TestImportRefusesWhatIsNoPicture(t *testing.T) {
	dir := t.TempDir()
	fake := write(t, "photo.png", []byte("this is text"))
	if _, _, err := Import(fake, dir); !errors.Is(err, ErrNotPicture) {
		t.Errorf("text named .png: %v", err)
	}
	if _, _, err := Import(filepath.Dir(fake), dir); !errors.Is(err, ErrNotPicture) {
		t.Errorf("a folder: %v", err)
	}
	if _, _, err := Import(filepath.Join(dir, "none.png"), dir); err == nil {
		t.Error("a missing file was taken")
	}
	// 9000 x 9000 of one colour is a small file of 81 million pixels.
	big := image.NewPaletted(image.Rect(0, 0, 9000, 9000), color.Palette{color.White})
	if _, _, err := Import(write(t, "big.png", pngOf(t, big)), dir); !errors.Is(err, ErrTooManyPixels) {
		t.Errorf("81 million pixels: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused picture left %d files", len(entries))
	}
}

// TestAnimatedWebPIsRefused tells an animated WebP by its header.
func TestAnimatedWebPIsRefused(t *testing.T) {
	head := append([]byte("RIFF\x30\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00"), 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if _, _, err := Import(write(t, "a.webp", head), t.TempDir()); !errors.Is(err, ErrAnimated) {
		t.Errorf("an animated WebP: %v", err)
	}
}

// TestImportScalesAStillToTheScreen keeps a JPEG of its own copy, no
// larger than the screen, under a new name each time, and a PNG of clear
// parts as a PNG.
func TestImportScalesAStillToTheScreen(t *testing.T) {
	dir := t.TempDir()
	name, info, err := Import(write(t, "wide.png", pngOf(t, solid(5120, 2880, color.RGBA{200, 30, 30, 255}))), dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Kind != PNG || info.Animated() || filepath.Ext(name) != ".jpg" {
		t.Errorf("kept %q of %+v", name, info)
	}
	c, err := Open(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Info(); got.Width != ScreenW || got.Height != ScreenH {
		t.Errorf("the copy is %dx%d, want %dx%d", got.Width, got.Height, ScreenW, ScreenH)
	}
	again, _, _ := Import(write(t, "wide.png", pngOf(t, solid(40, 30, color.RGBA{1, 2, 3, 255}))), dir)
	if again == name {
		t.Error("a new picture took the old name")
	}
	clear := solid(40, 30, color.RGBA{10, 10, 10, 255})
	clear.SetRGBA(3, 3, color.RGBA{})
	name, _, err = Import(write(t, "clear.png", pngOf(t, clear)), dir)
	if err != nil || filepath.Ext(name) != ".png" {
		t.Errorf("a picture with clear parts is %q, %v", name, err)
	}
}

// TestGIFKeepsEveryFrame keeps a GIF as a GIF of all its frames and their
// delays, drawn on the picture they share, and a frame with no delay shows
// a tenth of a second.
func TestGIFKeepsEveryFrame(t *testing.T) {
	red, green, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}
	src := write(t, "move.gif", gifOf(t, 40, 20, []color.RGBA{red, green, blue}, []int{5, 20, 0}))
	dir := t.TempDir()
	name, info, err := Import(src, dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Frames != 3 || filepath.Ext(name) != ".gif" {
		t.Fatalf("kept %q of %+v", name, info)
	}
	c, err := Open(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Render(Params{Width: 40, Height: 20, Brightness: 100, Contrast: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Frames) != 3 || len(r.Delays) != 3 {
		t.Fatalf("%d frames, %d delays", len(r.Frames), len(r.Delays))
	}
	wantDelay := []time.Duration{50 * time.Millisecond, 200 * time.Millisecond, 100 * time.Millisecond}
	if r.Delays[1] != wantDelay[1] || r.Delays[2] != wantDelay[2] {
		t.Errorf("delays %v, want %v", r.Delays, wantDelay)
	}
	// The second frame covers the picture's top left quarter only: the
	// rest of it still shows the first, red.
	near := func(c color.RGBA, want color.RGBA) bool {
		d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
		return d(c.R, want.R) < 40 && d(c.G, want.G) < 40 && d(c.B, want.B) < 40
	}
	at := func(i, x, y int) color.RGBA { return r.Frames[i].RGBAAt(x, y) }
	if !near(at(0, 30, 15), red) || !near(at(1, 5, 5), green) || !near(at(1, 30, 15), red) || !near(at(2, 5, 5), blue) {
		t.Errorf("frames drawn wrong: %v %v %v %v", at(0, 30, 15), at(1, 5, 5), at(1, 30, 15), at(2, 5, 5))
	}
}

// TestRenderOfAGIFLeavesTheFirstFrameAlone draws only its first frame
// for First.
func TestRenderFirst(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	dir := t.TempDir()
	name, _, err := Import(write(t, "m.gif", gifOf(t, 20, 20, []color.RGBA{red, red, red}, []int{5, 5, 5})), dir)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := Open(filepath.Join(dir, name))
	r, err := c.Render(Params{Width: 20, Height: 20, First: true, Brightness: 100, Contrast: 100})
	if err != nil || len(r.Frames) != 1 {
		t.Fatalf("%d frames, %v", len(r.Frames), err)
	}
}

// TestLayout fills the window around the focal point, shows the whole
// picture for Fit, draws a blurred picture smaller, never larger than the
// picture has, and scales a GIF of too many frames down, or refuses it.
func TestLayout(t *testing.T) {
	// A 400x200 picture in a 100x100 window: Fill takes a square of it.
	l, err := layoutOf(400, 200, Params{Width: 100, Height: 100, FocalX: 0, FocalY: 0}, 1)
	if err != nil || l.crop != image.Rect(0, 0, 200, 200) || l.w != 100 || l.h != 100 {
		t.Errorf("fill at the left: %+v, %v", l, err)
	}
	if l, _ = layoutOf(400, 200, Params{Width: 100, Height: 100, FocalX: 1, FocalY: 1}, 1); l.crop != image.Rect(200, 0, 400, 200) {
		t.Errorf("fill at the right: %+v", l)
	}
	if l, _ = layoutOf(400, 200, Params{Width: 100, Height: 100, FocalX: 0.5, FocalY: 0.5}, 1); l.crop != image.Rect(100, 0, 300, 200) {
		t.Errorf("fill in the middle: %+v", l)
	}
	// Fit shows all of it, its shape.
	if l, _ = layoutOf(400, 200, Params{Width: 100, Height: 100, Fit: true}, 1); l.crop != image.Rect(0, 0, 400, 200) || l.w != 100 || l.h != 50 {
		t.Errorf("fit: %+v", l)
	}
	// A blur of 24 draws a window of 1280x720 at 320x180, with a radius of 6.
	if l, _ = layoutOf(2560, 1440, Params{Width: 1280, Height: 720, Blur: 24}, 1); l.w != 320 || l.h != 180 || l.r != 6 {
		t.Errorf("blur 24: %+v", l)
	}
	// The picture has fewer pixels than the window.
	if l, _ = layoutOf(100, 50, Params{Width: 1280, Height: 720}, 1); l.w > 100 || l.h > 50 {
		t.Errorf("a small picture is drawn %dx%d", l.w, l.h)
	}
	// 100 frames of 1920x1080 take 800 MB: scaled down to MaxMemory.
	l, err = layoutOf(2560, 1440, Params{Width: 1920, Height: 1080}, 100)
	if err != nil || int64(100*4*l.w*l.h) > MaxMemory {
		t.Errorf("many frames: %+v, %v", l, err)
	}
	if _, err = layoutOf(2560, 1440, Params{Width: 1920, Height: 1080}, 100000); !errors.Is(err, ErrTooManyFrames) {
		t.Errorf("a hundred thousand frames: %v", err)
	}
}

// TestBlurSpreadsAndKeepsLight blurs a bright stripe into its sides and
// keeps the picture's light, as three box blurs do, and edges repeat.
func TestBlurSpreadsAndKeepsLight(t *testing.T) {
	img := solid(41, 5, color.RGBA{0, 0, 0, 255})
	for y := range 5 {
		img.SetRGBA(20, y, color.RGBA{255, 255, 255, 255})
	}
	blur(img, 4)
	if img.RGBAAt(20, 2).R >= 255 || img.RGBAAt(14, 2).R == 0 {
		t.Errorf("not spread: %v %v", img.RGBAAt(20, 2), img.RGBAAt(14, 2))
	}
	sum := 0
	for x := range 41 {
		sum += int(img.RGBAAt(x, 2).R)
	}
	if sum < 240 || sum > 270 {
		t.Errorf("the stripe's light is %d, want about 255", sum)
	}
	flat := solid(8, 8, color.RGBA{90, 120, 200, 255})
	blur(flat, 30)
	if got := flat.RGBAAt(0, 0); got != (color.RGBA{90, 120, 200, 255}) {
		t.Errorf("a flat picture blurred became %v", got)
	}
}

// TestAdjustment brightens and spreads colours from the middle grey, and
// does nothing at 100%.
func TestAdjustment(t *testing.T) {
	if adjustment(100, 100) != nil {
		t.Error("100% and 100% adjust")
	}
	if a := adjustment(100, 200); a[100] != 200 || a[200] != 255 {
		t.Errorf("brightness 200%%: %d %d", a[100], a[200])
	}
	if a := adjustment(200, 100); a[128] < 126 || a[128] > 130 || a[200] <= 200 || a[60] >= 60 {
		t.Errorf("contrast 200%%: %d %d %d", a[128], a[200], a[60])
	}
	if a := adjustment(50, 100); a[0] <= 50 || a[255] >= 205 {
		t.Errorf("contrast 50%%: %d %d", a[0], a[255])
	}
}

// TestRenderFindsTheLightAndTheDark finds the lightest and the darkest
// parts of a picture as it is shown, after its brightness changed.
func TestRenderFindsTheLightAndTheDark(t *testing.T) {
	img := solid(200, 100, color.RGBA{20, 20, 20, 255})
	draw.Draw(img, image.Rect(100, 0, 200, 100), image.NewUniform(color.RGBA{200, 200, 200, 255}), image.Point{}, draw.Src)
	dir := t.TempDir()
	name, _, err := Import(write(t, "halves.png", pngOf(t, img)), dir)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := Open(filepath.Join(dir, name))
	r, err := c.Render(Params{Width: 200, Height: 100, Contrast: 100, Brightness: 100})
	if err != nil {
		t.Fatal(err)
	}
	if r.Bright.R < 190 || r.Dark.R > 30 {
		t.Errorf("light %v, dark %v", r.Bright, r.Dark)
	}
	r, _ = c.Render(Params{Width: 200, Height: 100, Contrast: 100, Brightness: 50})
	if r.Bright.R < 90 || r.Bright.R > 110 {
		t.Errorf("light at half brightness is %v", r.Bright)
	}
}
