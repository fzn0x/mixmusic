package main

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"testing"
)

// TestCoverage reads how much of a pixel of the tile the pink covers: none
// of the black, all of the pink, and half of their blend.
func TestCoverage(t *testing.T) {
	for _, c := range []struct {
		px   color.NRGBA
		want float64
	}{
		{color.NRGBA{0, 0, 0, 0xff}, 0},
		{pink, 1},
		{color.NRGBA{0x73, 0x00, 0x3f, 0xff}, 0.5},
	} {
		if got := coverage(c.px); math.Abs(got-c.want) > 0.01 {
			t.Errorf("coverage(%v) = %v, want %v", c.px, got, c.want)
		}
	}
}

// TestRingsOf takes a pink ring out of a black tile with transparent
// corners, cropped to it, as opaque as the pink covers each pixel.
func TestRingsOf(t *testing.T) {
	tile := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			c := color.NRGBA{0, 0, 0, 0xff}
			if x < 2 && y < 2 {
				c = color.NRGBA{} // a corner, rounded off
			}
			if x >= 10 && x < 30 && y >= 15 && y < 25 {
				c = pink
			}
			if x == 9 && y == 20 {
				c = color.NRGBA{0x73, 0x00, 0x3f, 0xff} // an edge, half covered
			}
			tile.SetNRGBA(x, y, c)
		}
	}
	rings, err := ringsOf(tile)
	if err != nil {
		t.Fatal(err)
	}
	if b := rings.Bounds(); b != image.Rect(9, 15, 30, 25) {
		t.Errorf("the rings are cropped to %v", b)
	}
	if c := rings.NRGBAAt(20, 20); c != pink {
		t.Errorf("the middle of the ring is %v", c)
	}
	if c := rings.NRGBAAt(9, 20); c.A < 120 || c.A > 135 || c.R != pink.R {
		t.Errorf("the edge is %v", c)
	}
	if _, err := ringsOf(image.NewNRGBA(image.Rect(0, 0, 4, 4))); err == nil {
		t.Error("an icon without rings gave rings")
	}
}

// TestIcons keeps brand's icons as the tool draws them from brand/icon.png:
// of their sizes, the rings across their width in the middle, with
// transparent corners and edges, where Android's launchers mask, or black
// ones, which iOS masks: a clear pixel there would show white.
func TestIcons(t *testing.T) {
	brand := filepath.Join("..", "..", "brand")
	src, err := readPNG(filepath.Join(brand, "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	rings, err := ringsOf(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, ic := range icons {
		got, err := readPNG(filepath.Join(brand, ic.file))
		if err != nil {
			t.Fatalf("%s: %v; run go run ./tools/phoneicons", ic.file, err)
		}
		if b := got.Bounds(); b.Dx() != ic.size || b.Dy() != ic.size {
			t.Errorf("%s is %v, not %d pixels square", ic.file, b, ic.size)
		}
		want := ic.draw(rings)
		for _, at := range [][2]int{{0, 0}, {ic.size - 1, ic.size / 2}, {ic.size / 2, ic.size / 2}, {ic.size / 4, ic.size / 2}, {ic.size * 3 / 4, ic.size / 2}} {
			wr, wg, wb, wa := want.At(at[0], at[1]).RGBA()
			r, g, b, a := got.At(at[0], at[1]).RGBA()
			if r != wr || g != wg || b != wb || a != wa {
				t.Errorf("%s at %v is %x %x %x %x, not %x %x %x %x: run go run ./tools/phoneicons", ic.file, at, r, g, b, a, wr, wg, wb, wa)
			}
		}
		// Nothing past the rings' width: a launcher's mask cuts none of
		// them.
		edge := int(float64(ic.size) * (1 - ic.width) / 2)
		for y := 0; y < ic.size; y++ {
			for _, x := range []int{edge - 2, ic.size - edge + 1} {
				r, _, _, a := got.At(x, y).RGBA()
				if r != 0 || (a == 0xffff) != ic.filled || (a == 0) == ic.filled {
					t.Fatalf("%s shows at (%d, %d), past the rings' width", ic.file, x, y)
				}
			}
		}
	}
}

// TestStoreIcon keeps the store listing's icon as the tool draws it from
// brand/icon.png (#1465).
func TestStoreIcon(t *testing.T) {
	src, err := readPNG(filepath.Join("..", "..", "brand", "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := readPNG(filepath.Join("..", "..", "fastlane", "metadata", "android", "en-US", "images", "icon.png"))
	if err != nil {
		t.Fatalf("%v; run go run ./tools/phoneicons", err)
	}
	want := storeIcon(src)
	if got.Bounds() != want.Bounds() {
		t.Fatalf("the store's icon is %v, not %v", got.Bounds(), want.Bounds())
	}
	// Scaling rounds otherwise on other processors: a step of a colour is
	// no other icon.
	near := func(a, b uint32) bool { return max(a, b)-min(a, b) <= 2*0x101 }
	for y := 0; y < storeSize; y++ {
		for x := 0; x < storeSize; x++ {
			r, g, b, a := got.At(x, y).RGBA()
			wr, wg, wb, wa := want.At(x, y).RGBA()
			if !near(r, wr) || !near(g, wg) || !near(b, wb) || !near(a, wa) {
				t.Fatalf("the store's icon at (%d, %d) is %x %x %x %x, not %x %x %x %x: run go run ./tools/phoneicons", x, y, r, g, b, a, wr, wg, wb, wa)
			}
		}
	}
}

// TestBanner draws the TV's banner (#1013): 320 by 180, black, the rings at
// the left and the name in white at the right, the two centred together.
func TestBanner(t *testing.T) {
	rings := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			rings.SetNRGBA(x, y, pink)
		}
	}
	f, err := nameFont(filepath.Join("..", "..", "fonts", "robotoflex-bold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := banner(rings, f)
	if err != nil {
		t.Fatal(err)
	}
	if b.Bounds() != image.Rect(0, 0, bannerW, bannerH) {
		t.Fatalf("the banner is %v", b.Bounds())
	}
	if c := b.NRGBAAt(0, 0); c != (color.NRGBA{0, 0, 0, 0xff}) {
		t.Errorf("the banner's corner is %v", c)
	}
	var pinkX, whiteX []int
	for y := 0; y < bannerH; y++ {
		for x := 0; x < bannerW; x++ {
			switch b.NRGBAAt(x, y) {
			case pink:
				pinkX = append(pinkX, x)
			case color.NRGBA{0xff, 0xff, 0xff, 0xff}:
				whiteX = append(whiteX, x)
			}
		}
	}
	if len(pinkX) == 0 || len(whiteX) == 0 {
		t.Fatalf("the banner has %d pixels of the rings and %d of the name", len(pinkX), len(whiteX))
	}
	if slices.Max(pinkX) >= slices.Min(whiteX) {
		t.Errorf("the rings end at %d, after the name starts at %d", slices.Max(pinkX), slices.Min(whiteX))
	}
	if left, right := slices.Min(pinkX), bannerW-1-slices.Max(whiteX); left < bannerMargin || right < bannerMargin || math.Abs(float64(left-right)) > 12 {
		t.Errorf("the rings and the name aren't centred: %d at the left, %d at the right", left, right)
	}
}
