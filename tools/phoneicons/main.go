// Command phoneicons draws the icons of phones and tablets (#908) from
// brand/icon.png, the app's icon, whose pink rings lie on a black tile:
//
//   - brand/android-foreground.png, the foreground of Android's adaptive
//     icon, the rings alone on transparency, inside the middle of the square
//     that launchers mask to a circle, a squircle or a rounded square, over
//     the black of android.adaptiveIcon.background;
//   - brand/ios-icon.png, the icon of iPhones and iPads (#1463), the rings
//     on black to the square's edges, whose corners iOS rounds itself: the
//     app's icon has a clear margin, which showed white there;
//   - brand/launch.png, the logo iOS shows centred on black while
//     MixMusic starts (ios.launchScreen.image);
//   - the TV's banner, which Android TV's home screen shows (#1013), the
//     rings beside MixMusic's name, in internal/phonetv's resources;
//   - the icon of the store listing (#1465), the tile itself at the size
//     stores take, which tools/storelisting checks.
//
// It takes the rings out of the tile by their colour: each pixel of the
// tile is the pink over the black by some coverage, which its red and blue
// tell. So the rings keep their smooth edges, and the icons follow the
// app's icon whenever this runs again.
//
//	go run ./tools/phoneicons
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// pink is the rings' colour, brand/mark.svg's fill.
var pink = color.NRGBA{0xe6, 0x00, 0x7e, 0xff}

// An icon is a square PNG of the rings, on transparency or, filled, on the
// black of the icon's tile: size pixels, the rings across width of it,
// centred.
type icon struct {
	file   string
	size   int
	width  float64
	filled bool
}

// draw draws the icon.
func (ic icon) draw(rings *image.NRGBA) *image.NRGBA {
	img := place(rings, ic.size, ic.width)
	if !ic.filled {
		return img
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, image.Point{}, draw.Over)
	return out
}

// icons are the icons drawn. Android's launchers show the middle 72 of the
// foreground's 108, and mask that to a circle at most: the rings' widest
// points, on their middle line, stay within 0.56 of it, well inside the
// circle's 0.67. On iPhones the rings are as wide as on the icon's own tile.
// iOS shows the launch image at a third of its pixels, a logo 200 points
// across on any screen.
var icons = []icon{
	{"android-foreground.png", 1024, 0.56, false},
	{"ios-icon.png", 1024, 0.58, true},
	{"launch.png", 600, 0.9, false},
}

func main() {
	brand := flag.String("brand", "brand", "the folder of icon.png, where the icons go")
	tv := flag.String("tv", "internal/phonetv/kotlin/src/main/res/drawable-xhdpi/mixmusic_tv_banner.png", "where the TV's banner goes")
	store := flag.String("store", "fastlane/metadata/android/en-US/images/icon.png", "where the store listing's icon goes")
	fontFile := flag.String("font", "fonts/robotoflex-bold.ttf", "the font of the banner's name")
	flag.Parse()
	src, err := readPNG(filepath.Join(*brand, "icon.png"))
	if err != nil {
		log.Fatal(err)
	}
	rings, err := ringsOf(src)
	if err != nil {
		log.Fatal(err)
	}
	for _, ic := range icons {
		if err := writePNG(filepath.Join(*brand, ic.file), ic.draw(rings)); err != nil {
			log.Fatal(err)
		}
	}
	f, err := nameFont(*fontFile)
	if err != nil {
		log.Fatal(err)
	}
	b, err := banner(rings, f)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(*tv), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := writePNG(*tv, b); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(*store), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := writePNG(*store, storeIcon(src)); err != nil {
		log.Fatal(err)
	}
}

// storeSize is the width and height of the store listing's icon.
const storeSize = 512

// storeIcon draws the store listing's icon: the app's icon, smaller.
func storeIcon(src image.Image) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, storeSize, storeSize))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// The TV's banner (#1013), which Android TV's home screen shows for
// MixMusic: 320 by 180 pixels, its size for xhdpi, on the black of the
// icon's tile, the rings at the left of MixMusic's name, in white, the two
// centred together, within a margin all round.
const (
	bannerW, bannerH = 320, 180
	bannerMargin     = 24
	// The rings' height, and the name's size, by the rings' height: as
	// large as the width between the margins holds.
	bannerRingsH = 72
	bannerName   = 0.6
	bannerGap    = 0.2
)

// nameFont is the font of the banner's name, from a TrueType file.
func nameFont(path string) (*opentype.Font, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// banner draws the TV's banner.
func banner(rings *image.NRGBA, f *opentype.Font) (*image.NRGBA, error) {
	rb := rings.Bounds()
	aspect := float64(rb.Dx()) / float64(rb.Dy())
	// The rings, the gap and the name grow alike with the rings' height:
	// measured at one height, they scale to fit the width.
	layout := func(h float64) (rw, gap, nameW int, face font.Face, err error) {
		face, err = opentype.NewFace(f, &opentype.FaceOptions{Size: h * bannerName, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return 0, 0, 0, nil, err
		}
		nameW = font.MeasureString(face, "MixMusic").Ceil()
		return int(math.Round(h * aspect)), int(math.Round(h * bannerGap)), nameW, face, nil
	}
	h := float64(bannerRingsH)
	rw, gap, nameW, face, err := layout(h)
	if err != nil {
		return nil, err
	}
	if room := bannerW - 2*bannerMargin; rw+gap+nameW > room {
		h = math.Floor(h * float64(room) / float64(rw+gap+nameW))
		if rw, gap, nameW, face, err = layout(h); err != nil {
			return nil, err
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, bannerW, bannerH))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.NRGBA{0, 0, 0, 0xff}), image.Point{}, draw.Src)
	x := (bannerW - rw - gap - nameW) / 2
	rh := int(h)
	y := (bannerH - rh) / 2
	draw.CatmullRom.Scale(out, image.Rect(x, y, x+rw, y+rh), rings, rb, draw.Over, nil)
	// The name's capitals, centred on the rings' middle.
	m := face.Metrics()
	capH := m.CapHeight.Ceil()
	if capH == 0 {
		capH = m.Ascent.Ceil() * 7 / 10
	}
	d := &font.Drawer{Dst: out, Src: image.NewUniform(color.NRGBA{0xff, 0xff, 0xff, 0xff}), Face: face,
		Dot: fixed.P(x+rw+gap, bannerH/2+capH/2)}
	d.DrawString("MixMusic")
	return out, nil
}

// ringsOf takes the rings out of the icon's black tile: the pink, each
// pixel as opaque as the pink covers it, cropped to the rings.
func ringsOf(src image.Image) (*image.NRGBA, error) {
	b := src.Bounds()
	out := image.NewNRGBA(b)
	box := image.Rectangle{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			if c.A != 0xff {
				// The tile's rounded corners, and around them.
				continue
			}
			a := coverage(c)
			if a == 0 {
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{pink.R, pink.G, pink.B, uint8(math.Round(a * 0xff))})
			box = box.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	if box.Empty() {
		return nil, fmt.Errorf("the icon has no pink rings")
	}
	return out.SubImage(box).(*image.NRGBA), nil
}

// coverage is how much of a pixel of the tile the pink covers, from 0 to
// 1: the pink over black by a, its red and blue are a of the pink's.
func coverage(c color.NRGBA) float64 {
	a := max(float64(c.R)/float64(pink.R), float64(c.B)/float64(pink.B))
	return min(max(a, 0), 1)
}

// place draws the rings centred in a square of size pixels, width of it
// across, on transparency.
func place(rings *image.NRGBA, size int, width float64) *image.NRGBA {
	rb := rings.Bounds()
	w := int(math.Round(float64(size) * width))
	h := int(math.Round(float64(w) * float64(rb.Dy()) / float64(rb.Dx())))
	x, y := (size-w)/2, (size-h)/2
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(out, image.Rect(x, y, x+w, y+h), rings, rb, draw.Over, nil)
	return out
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func writePNG(path string, img image.Image) error {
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
