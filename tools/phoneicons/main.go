// Command phoneicons draws the icons of phones and tablets (#908) from
// brand/icon.png, the app's icon, whose pink rings lie on a black tile:
//
//   - brand/android-foreground.png, the foreground of Android's adaptive
//     icon, the rings alone on transparency, inside the middle of the square
//     that launchers mask to a circle, a squircle or a rounded square, over
//     the black of android.adaptiveIcon.background;
//   - brand/launch.png, the logo iOS shows centred on black while
//     MixMusic starts (ios.launchScreen.image).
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
)

// pink is the rings' colour, brand/mark.svg's fill.
var pink = color.NRGBA{0xe6, 0x00, 0x7e, 0xff}

// An icon is a square PNG of the rings on transparency: size pixels, the
// rings across width of it, centred.
type icon struct {
	file  string
	size  int
	width float64
}

// icons are the icons drawn. Android's launchers show the middle 72 of the
// foreground's 108, and mask that to a circle at most: the rings' widest
// points, on their middle line, stay within 0.56 of it, well inside the
// circle's 0.67. iOS shows the launch image at a third of its pixels, a
// logo 200 points across on any screen.
var icons = []icon{
	{"android-foreground.png", 1024, 0.56},
	{"launch.png", 600, 0.9},
}

func main() {
	brand := flag.String("brand", "brand", "the folder of icon.png, where the icons go")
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
		if err := writePNG(filepath.Join(*brand, ic.file), place(rings, ic.size, ic.width)); err != nil {
			log.Fatal(err)
		}
	}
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
