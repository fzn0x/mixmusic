package ownbg

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
)

// Import keeps a copy of the picture at path in dir, scaled down to fit
// the screen (ScreenW by ScreenH): a still as a JPEG, or a PNG where it has
// clear parts, a GIF as a GIF of every frame. It returns the copy's name,
// which is new every time. Nothing is kept for a picture that is refused.
func Import(path, dir string) (name string, info Info, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", info, err
	}
	defer f.Close()
	st, err := f.Stat()
	switch {
	case err != nil:
		return "", info, err
	case !st.Mode().IsRegular():
		return "", info, ErrNotPicture
	case st.Size() > MaxFile:
		return "", info, ErrTooLarge
	}
	if info, err = probe(f); err != nil {
		return "", info, err
	}
	var data func(io.Writer) error
	ext := ".png"
	if info.Animated() {
		frames, err := keepFrames(f, info)
		if err != nil {
			return "", info, err
		}
		ext = ".gif"
		data = func(w io.Writer) error { return encodeGIF(w, frames) }
	} else {
		img, err := decodeStill(f, info)
		if err != nil {
			return "", info, err
		}
		w, h := within(img.Bounds().Dx(), img.Bounds().Dy(), ScreenW, ScreenH)
		still := scaled(img, img.Bounds(), w, h, xdraw.CatmullRom)
		if still.Opaque() {
			ext = ".jpg"
			data = func(w io.Writer) error { return jpeg.Encode(w, still, &jpeg.Options{Quality: 92}) }
		} else {
			data = func(w io.Writer) error { return png.Encode(w, still) }
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", info, err
	}
	b := make([]byte, 6)
	rand.Read(b)
	name = "picture-" + hex.EncodeToString(b) + ext
	tmp := filepath.Join(dir, name+".tmp")
	out, err := os.Create(tmp)
	if err != nil {
		return "", info, err
	}
	w := bufio.NewWriter(out)
	err = data(w)
	if err == nil {
		err = w.Flush()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(dir, name))
	}
	if err != nil {
		os.Remove(tmp)
		return "", info, err
	}
	return name, info, nil
}

// decodeStill decodes the one picture of f, which is at its start.
func decodeStill(f io.Reader, info Info) (image.Image, error) {
	if info.Kind == GIF {
		var first *image.RGBA
		err := eachFrame(f, func(pic *image.RGBA, _ time.Duration) error {
			first = image.NewRGBA(pic.Rect)
			copy(first.Pix, pic.Pix)
			return io.EOF
		})
		if err != nil && err != io.EOF {
			return nil, err
		}
		if first == nil {
			return nil, ErrNotPicture
		}
		return first, nil
	}
	img, _, err := image.Decode(bufio.NewReader(f))
	if err != nil {
		return nil, ErrNotPicture
	}
	return img, nil
}

// keepFrames decodes the GIF in f, which is at its start, into the frames
// a copy keeps: scaled down to the screen, and further until every frame
// takes MaxMemory at most together, or ErrTooManyFrames.
func keepFrames(f io.Reader, info Info) ([]Frame, error) {
	w, h := within(info.Width, info.Height, ScreenW, ScreenH)
	if need := float64(info.Frames) * 4 * float64(w) * float64(h); need > MaxMemory {
		s := sqrtRatio(MaxMemory, need)
		w, h = max(int(float64(w)*s), 1), max(int(float64(h)*s), 1)
	}
	if min(w, h) < leastSide && min(info.Width, info.Height) >= leastSide {
		return nil, ErrTooManyFrames
	}
	frames := make([]Frame, 0, info.Frames)
	err := eachFrame(f, func(pic *image.RGBA, delay time.Duration) error {
		img := pic
		if w != info.Width || h != info.Height {
			img = scaled(pic, pic.Rect, w, h, xdraw.CatmullRom)
		} else {
			img = image.NewRGBA(pic.Rect)
			copy(img.Pix, pic.Pix)
		}
		frames = append(frames, Frame{img, delay})
		return nil
	})
	return frames, err
}

// encodeGIF writes frames as a GIF that loops, all of one palette of 255
// colours and a clear one, which is made of the colours of all frames.
func encodeGIF(w io.Writer, frames []Frame) error {
	pal := paletteOf(frames)
	clear := uint8(len(pal) - 1)
	out := &gif.GIF{LoopCount: 0}
	var d draw.Drawer = draw.FloydSteinberg
	for _, fr := range frames {
		// The clear colour is left out of the dither, which would take
		// black for it.
		img := image.NewPaletted(fr.Image.Rect, pal[:clear])
		d.Draw(img, img.Rect, flat(fr.Image), image.Point{})
		img.Palette = pal
		for i := 0; i+3 < len(fr.Image.Pix); i += 4 {
			if fr.Image.Pix[i+3] < 128 {
				img.Pix[i/4] = clear
			}
		}
		out.Image = append(out.Image, img)
		out.Delay = append(out.Delay, int((fr.Delay+5*time.Millisecond)/(10*time.Millisecond)))
		out.Disposal = append(out.Disposal, gif.DisposalBackground)
	}
	return gif.EncodeAll(w, out)
}

// flat is img over black, which a palette's colours dither.
func flat(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Rect)
	draw.Draw(out, out.Rect, image.Black, image.Point{}, draw.Src)
	draw.Draw(out, out.Rect, img, img.Rect.Min, draw.Over)
	return out
}

// paletteOf is 255 colours that stand for the frames' by a median cut of a
// sample of their pixels, then a clear one.
func paletteOf(frames []Frame) color.Palette {
	const most = 200000
	pixels := 0
	for _, f := range frames {
		pixels += len(f.Image.Pix) / 4
	}
	step := max(pixels/most, 1)
	var sample [][3]uint8
	n := 0
	for _, f := range frames {
		for i := 0; i+3 < len(f.Image.Pix); i, n = i+4, n+1 {
			if n%step != 0 || f.Image.Pix[i+3] < 128 {
				continue
			}
			a := int(f.Image.Pix[i+3])
			sample = append(sample, [3]uint8{uint8(int(f.Image.Pix[i]) * 255 / a), uint8(int(f.Image.Pix[i+1]) * 255 / a), uint8(int(f.Image.Pix[i+2]) * 255 / a)})
		}
	}
	boxes := [][][3]uint8{sample}
	for len(boxes) < 255 {
		// Split the box of the widest range, at its median.
		at, widest, along := -1, 0, 0
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			for c := range 3 {
				lo, hi := uint8(255), uint8(0)
				for _, p := range b {
					lo, hi = min(lo, p[c]), max(hi, p[c])
				}
				if r := int(hi) - int(lo); r > widest {
					at, widest, along = i, r, c
				}
			}
		}
		if at < 0 {
			break
		}
		b := boxes[at]
		sort.Slice(b, func(i, j int) bool { return b[i][along] < b[j][along] })
		boxes[at] = b[:len(b)/2]
		boxes = append(boxes, b[len(b)/2:])
	}
	pal := make(color.Palette, 0, 256)
	for _, b := range boxes {
		if len(b) == 0 {
			continue
		}
		var sum [3]int
		for _, p := range b {
			for c := range 3 {
				sum[c] += int(p[c])
			}
		}
		pal = append(pal, color.RGBA{uint8(sum[0] / len(b)), uint8(sum[1] / len(b)), uint8(sum[2] / len(b)), 255})
	}
	if len(pal) == 0 {
		pal = append(pal, color.RGBA{A: 255})
	}
	// The clear colour is the last of 256, whatever the others number.
	for len(pal) < 255 {
		pal = append(pal, pal[0])
	}
	return append(pal, color.RGBA{})
}

// Copy is a copy MixMusic keeps, opened to draw.
type Copy struct {
	path string
	info Info

	mu    sync.Mutex
	still *image.RGBA
}

// Open opens the copy at path, as Import wrote it, and reads what it tells
// of the picture: it fails for a file that is missing or no longer reads.
func Open(path string) (*Copy, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := probe(f)
	if err != nil {
		return nil, err
	}
	return &Copy{path: path, info: info}, nil
}

// Info is what the copy tells of its picture.
func (c *Copy) Info() Info { return c.info }

// Release lets go of the picture decoded.
func (c *Copy) Release() {
	c.mu.Lock()
	c.still = nil
	c.mu.Unlock()
}

// decoded is the copy's still, decoded the first time and kept for the
// next sizes it is drawn at.
func (c *Copy) decoded() (*image.RGBA, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.still != nil {
		return c.still, nil
	}
	f, err := os.Open(c.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := decodeStill(f, c.info)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	c.still = rgba
	return rgba, nil
}

// Render draws the copy for a window as p says. A still is drawn at once;
// a GIF is read frame by frame, and each frame is drawn as it comes.
func (c *Copy) Render(p Params) (*Rendered, error) {
	frames := c.info.Frames
	if p.First {
		frames = 1
	}
	l, err := layoutOf(c.info.Width, c.info.Height, p, frames)
	if err != nil {
		return nil, err
	}
	adjust := adjustment(p.Contrast, p.Brightness)
	r := &Rendered{Width: l.w, Height: l.h}
	var ext extremes
	add := func(img *image.RGBA, delay time.Duration) {
		img = l.draw(img, p, adjust)
		ext.see(img)
		r.Frames, r.Delays = append(r.Frames, img), append(r.Delays, delay)
	}
	if !c.info.Animated() {
		still, err := c.decoded()
		if err != nil {
			return nil, err
		}
		add(still, 0)
	} else {
		f, err := os.Open(c.path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		err = eachFrame(f, func(pic *image.RGBA, delay time.Duration) error {
			add(pic, delay)
			if p.First {
				return io.EOF
			}
			return nil
		})
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
	}
	r.Bright, r.Dark = ext.bright, ext.dark
	return r, nil
}
