package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/image/vector"
)

// TestBadges keeps a badge in brand/discord for each the tool draws, of its
// size and as the tool draws it: the app names them in internal/app, and
// Discord reads them from GitHub. A sample that falls the other way on
// another machine's arithmetic changes an edge's pixel by a sixteenth.
func TestBadges(t *testing.T) {
	for name, b := range badges {
		f, err := os.Open(filepath.Join("..", "..", "brand", "discord", name+".png"))
		if err != nil {
			t.Fatalf("%s: %v; run go run ./tools/discordbadges", name, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r := img.Bounds(); r.Dx() != size || r.Dy() != size {
			t.Fatalf("%s is %v, not %d pixels square", name, r, size)
		}
		drawn, err := b.draw()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		off := 0
		for y := range size {
			for x := range size {
				r, g, bl, _ := img.At(x, y).RGBA()
				wr, wg, wb, _ := drawn.At(x, y).RGBA()
				if far(r, wr) || far(g, wg) || far(bl, wb) {
					if off++; off <= 3 {
						t.Errorf("%s at (%d, %d) is %x %x %x, not %x %x %x: run go run ./tools/discordbadges", name, x, y, r>>8, g>>8, bl>>8, wr>>8, wg>>8, wb>>8)
					}
				}
			}
		}
		if off > 3 {
			t.Errorf("%s: %d pixels in all", name, off)
		}
	}
}

// far tells whether two channels, of 16 bits, are more than 16 apart in 8.
func far(a, b uint32) bool { return math.Abs(float64(a>>8)-float64(b>>8)) > 16 }

// TestServiceBadges looks at the shapes of Spotify's and YouTube Music's
// badges, the services' icons (#1874), where the dot and the square they
// were differ: the ground at the corners, the icon to the badge's edge, and
// its cut-outs, Spotify's sound waves and YouTube Music's ring and play.
func TestServiceBadges(t *testing.T) {
	for name, points := range map[string][]struct {
		x, y float64 // in the icon's view, 24 across
		want color.NRGBA
	}{
		"spotify": {
			{0.3, 0.3, ground}, {23.7, 23.7, ground},
			{12, 1, spotify}, {12, 3, spotify}, {1, 12, spotify}, {12, 23, spotify}, {12, 9.6, spotify}, {12, 18, spotify},
			{12, 7.5, black}, {12, 11.5, black}, {12, 15.3, black},
		},
		"youtube-music": {
			{0.3, 0.3, ground}, {23.7, 23.7, ground},
			{12, 1, youtubeMusic}, {12, 3, youtubeMusic}, {1, 12, youtubeMusic}, {7.5, 12, youtubeMusic},
			{12, 12 - 6.67, white}, {12 + 6.67, 12, white}, {11.7, 12, white},
		},
	} {
		img, err := badges[name].draw()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, p := range points {
			x, y := int(p.x*size/iconView), int(p.y*size/iconView)
			if got := img.NRGBAAt(x, y); far(uint32(got.R)<<8, uint32(p.want.R)<<8) || far(uint32(got.G)<<8, uint32(p.want.G)<<8) || far(uint32(got.B)<<8, uint32(p.want.B)<<8) {
				t.Errorf("%s at (%g, %g) is %v, want %v", name, p.x, p.y, got, p.want)
			}
		}
	}
}

// TestIconCutsInside keeps each icon's cut-outs inside the disc of their
// colour that the badge draws behind it, and the disc's edge under the icon:
// the ring from the disc to the icon's edge is the icon's ink alone.
func TestIconCutsInside(t *testing.T) {
	for name, b := range badges {
		if b.icon == "" {
			continue
		}
		segs, err := parsePath(b.icon)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var r vector.Rasterizer
		r.Reset(size, size)
		trace(&r, segs, float64(size)/iconView)
		cover := image.NewAlpha(image.Rect(0, 0, size, size))
		r.Draw(cover, cover.Bounds(), image.Opaque, image.Point{})
		inside := 0
		for y := range size {
			for x := range size {
				d := math.Hypot(float64(x)+0.5-size/2, float64(y)+0.5-size/2)
				if d < cutRadius*size-2 || d > size/2-2 {
					continue
				}
				if a := cover.AlphaAt(x, y).A; a != 0xff {
					t.Fatalf("%s at (%d, %d), %.1f from the middle, is covered %d of 255", name, x, y, d, a)
				}
				inside++
			}
		}
		if inside < 1000 {
			t.Errorf("%s: only %d pixels between the disc and the edge", name, inside)
		}
	}
}

// TestParsePath reads the data of paths as Simple Icons writes them.
func TestParsePath(t *testing.T) {
	m := func(x, y float64) segment { return segment{op: 'M', pts: []float64{x, y}} }
	l := func(x, y float64) segment { return segment{op: 'L', pts: []float64{x, y}} }
	c := func(p ...float64) segment { return segment{op: 'C', pts: p} }
	z := segment{op: 'Z'}
	for _, tc := range []struct {
		name, d string
		want    []segment
	}{
		{"absolute lines", "M1 2L3 4H5V6z", []segment{m(1, 2), l(3, 4), l(5, 4), l(5, 6), z}},
		{"relative, and numbers after a move", "m1 2 3 4h1v-1Z", []segment{m(1, 2), l(4, 6), l(5, 6), l(5, 5), z}},
		{"numbers run together", "M-.5.5-1-1", []segment{m(-0.5, 0.5), l(-1, -1)}},
		{"commas and exponents", "M1e1,2E-1 3,4", []segment{m(10, 0.2), l(3, 4)}},
		{"a curve repeated", "M0 0c1 1 2 2 3 3 1 1 2 2 3 3", []segment{m(0, 0), c(1, 1, 2, 2, 3, 3), c(4, 4, 5, 5, 6, 6)}},
		{"a smooth curve mirrors the one before", "M0 0C1 0 2 1 2 2s1 2 2 2", []segment{m(0, 0), c(1, 0, 2, 1, 2, 2), c(2, 3, 3, 4, 4, 4)}},
		{"a smooth curve after a line starts at the point", "M0 0L1 1S2 2 3 3", []segment{m(0, 0), l(1, 1), c(1, 1, 2, 2, 3, 3)}},
		{"a move after a close is from the start", "M5 5l1 0z m1 1", []segment{m(5, 5), l(6, 5), z, m(6, 6)}},
	} {
		got, err := parsePath(tc.d)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q is\n%v, want\n%v", tc.name, tc.d, got, tc.want)
		}
	}
	for _, d := range []string{"M0 0A1 1 0 0 0 2 2", "M0 0Q1 1 2 2", "1 2", "M0 0z 1 2", "M0", "M0 -"} {
		if segs, err := parsePath(d); err == nil {
			t.Errorf("%q is %v, not an error", d, segs)
		}
	}
}
