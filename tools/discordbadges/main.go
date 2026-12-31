// Command discordbadges draws the badges the Discord status can show at the
// corner of the cover (#352): brand/discord's PNGs, which Discord reads
// from GitHub. Spotify's and YouTube Music's are the services' icons, the
// app's marks of their tracks (brand), in the services' colours (#1874); the
// others are marks of MixMusic's own on a dark ground: a record for a file on
// the computer, and two bars for a paused track. Discord shows them round:
// an icon, round itself, fills its badge, and a mark keeps to the middle.
//
//	go run ./tools/discordbadges
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/vector"

	"github.com/fzn0x/mixmusic/brand"
)

// size is the badges' width and height, in pixels: Discord shows them
// small, at twice that on the densest screens.
const size = 256

// samples is how many samples a pixel takes across and down, for smooth
// edges.
const samples = 4

// iconView is the width and height of the icons' view, in their own units.
const iconView = 24

// cutRadius is the radius of the disc behind an icon, as a part of the
// badge's width, in the colour its cut-outs show: wider than the cut-outs
// reach, and under the icon's own edge, which stays the icon's.
const cutRadius = 0.45

// The colours of the badges: a dark grey ground, which shows on Discord's
// dark cards and light ones; the icons in the colours Simple Icons gives
// them, Spotify's cut out to black and YouTube Music's to white, as the
// services show them; and white marks.
var (
	ground       = color.NRGBA{0x30, 0x30, 0x30, 0xff}
	spotify      = color.NRGBA{0x1e, 0xd7, 0x60, 0xff}
	youtubeMusic = color.NRGBA{0xff, 0x00, 0x00, 0xff}
	black        = color.NRGBA{0x00, 0x00, 0x00, 0xff}
	white        = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

// A shape tells whether a point of the badge, from (0, 0) at its top left
// to (1, 1), is in its mark.
type shape func(x, y float64) bool

// A badge is either a service's icon, the path of an SVG of iconView, in
// ink with its cut-outs in cut, or a mark in ink.
type badge struct {
	icon string
	cut  color.NRGBA
	mark shape
	ink  color.NRGBA
}

// badges are the badges, by their files' names.
var badges = map[string]badge{
	"spotify":       {icon: brand.SpotifyIcon, cut: black, ink: spotify},
	"youtube-music": {icon: brand.YouTubeMusicIcon, cut: white, ink: youtubeMusic},
	"computer": {ink: white, mark: func(x, y float64) bool {
		r := math.Hypot(x-0.5, y-0.5)
		return (r >= 0.19 && r <= 0.28) || r <= 0.06
	}},
	"paused": {ink: white, mark: func(x, y float64) bool {
		return rect(0.35, 0.29, 0.45, 0.71)(x, y) || rect(0.55, 0.29, 0.65, 0.71)(x, y)
	}},
}

// disc is the disc of radius r around (cx, cy).
func disc(cx, cy, r float64) shape {
	return func(x, y float64) bool { return math.Hypot(x-cx, y-cy) <= r }
}

// rect is the rectangle from (x0, y0) to (x1, y1).
func rect(x0, y0, x1, y1 float64) shape {
	return func(x, y float64) bool { return x >= x0 && x <= x1 && y >= y0 && y <= y1 }
}

func main() {
	out := flag.String("o", filepath.Join("brand", "discord"), "the folder to write the badges in")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	for name, b := range badges {
		img, err := b.draw()
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		if err := write(filepath.Join(*out, name+".png"), img); err != nil {
			log.Fatal(err)
		}
	}
}

// draw draws the badge: its icon, on a disc of its cut's colour, or its mark,
// on the ground.
func (b badge) draw() (*image.NRGBA, error) {
	if b.icon == "" {
		return draw(b.mark, b.ink), nil
	}
	segs, err := parsePath(b.icon)
	if err != nil {
		return nil, err
	}
	img := draw(disc(0.5, 0.5, cutRadius), b.cut)
	var r vector.Rasterizer
	r.Reset(size, size)
	trace(&r, segs, float64(size)/iconView)
	cover := image.NewAlpha(img.Bounds())
	r.Draw(cover, cover.Bounds(), image.Opaque, image.Point{})
	for i, a := range cover.Pix {
		at := img.PixOffset(i%size, i/size)
		under := color.NRGBA{img.Pix[at], img.Pix[at+1], img.Pix[at+2], 0xff}
		c := mix(under, b.ink, float64(a)/0xff)
		img.Pix[at], img.Pix[at+1], img.Pix[at+2] = c.R, c.G, c.B
	}
	return img, nil
}

// draw draws mark in ink on the ground.
func draw(mark shape, ink color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			in := 0
			for sy := range samples {
				for sx := range samples {
					x := (float64(px) + (float64(sx)+0.5)/samples) / size
					y := (float64(py) + (float64(sy)+0.5)/samples) / size
					if mark(x, y) {
						in++
					}
				}
			}
			img.SetNRGBA(px, py, mix(ground, ink, float64(in)/(samples*samples)))
		}
	}
	return img
}

// mix is a from a to b, by f from 0 to 1.
func mix(a, b color.NRGBA, f float64) color.NRGBA {
	at := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*f)) }
	return color.NRGBA{at(a.R, b.R), at(a.G, b.G), at(a.B, b.B), 0xff}
}

// write writes img to path as a PNG.
func write(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
