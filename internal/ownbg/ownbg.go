// Package ownbg makes the picture of the user's own behind the window
// (#667): a PNG, JPEG, WebP or GIF they choose, kept as one copy in the
// data folder, scaled down to the screen, with every frame of a GIF, and
// drawn again at the window's size, blurred, for the window to paint.
//
// Nothing here knows the window: Import keeps a copy, Open reads one, and
// Render makes of it the bitmaps the window shows, once for a picture,
// blur and size. A picture is read as it decodes, a GIF frame by frame,
// never whole into memory.
package ownbg

import (
	"bufio"
	"errors"
	"image"
	"image/color"
	"io"
	"time"

	// The formats of a picture.
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// The bounds of what MixMusic takes.
const (
	// MaxFile bounds a picture's file, in bytes.
	MaxFile = 300 << 20
	// MaxPixels bounds a picture's pixels: of a GIF, those of the picture
	// its frames draw into.
	MaxPixels = 80_000_000
	// MaxMemory bounds what the decoded frames of a GIF take, as the copy
	// is kept and as it is drawn: a GIF of more is scaled down further.
	MaxMemory = 128 << 20
	// ScreenW and ScreenH are the box a kept copy is scaled down to fit,
	// a large screen's.
	ScreenW, ScreenH = 2560, 1440
	// leastSide is the least the shorter side of a GIF's frames is scaled
	// down to: one that would need less is refused.
	leastSide = 90
)

// The reasons a picture is refused.
var (
	// ErrNotPicture is a file that is no PNG, JPEG, WebP or GIF, told by
	// its content, or that doesn't decode.
	ErrNotPicture = errors.New("ownbg: not a picture MixMusic reads")
	// ErrTooLarge is a file over MaxFile.
	ErrTooLarge = errors.New("ownbg: the file is too large")
	// ErrTooManyPixels is a picture of more than MaxPixels.
	ErrTooManyPixels = errors.New("ownbg: the picture has too many pixels")
	// ErrTooManyFrames is a GIF whose frames, even scaled down, take more
	// than MaxMemory.
	ErrTooManyFrames = errors.New("ownbg: the GIF has too many frames")
	// ErrAnimated is an animated WebP, which MixMusic has no decoder for.
	ErrAnimated = errors.New("ownbg: an animated WebP can't be read")
)

// Kind is the format of a picture.
type Kind string

const (
	PNG  Kind = "png"
	JPEG Kind = "jpeg"
	WebP Kind = "webp"
	GIF  Kind = "gif"
)

// Sniff tells the format of a picture by its first bytes, or "".
func Sniff(head []byte) Kind {
	switch {
	case len(head) >= 8 && string(head[:8]) == "\x89PNG\r\n\x1a\n":
		return PNG
	case len(head) >= 3 && head[0] == 0xff && head[1] == 0xd8 && head[2] == 0xff:
		return JPEG
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return WebP
	case len(head) >= 6 && (string(head[:6]) == "GIF87a" || string(head[:6]) == "GIF89a"):
		return GIF
	}
	return ""
}

// Frame is a frame of a GIF, drawn into the picture the frames share, with
// how long it shows.
type Frame struct {
	Image *image.RGBA
	Delay time.Duration
}

// Info is what a picture's file tells before it decodes.
type Info struct {
	Kind          Kind
	Width, Height int
	// Frames counts a GIF's frames, one for a still.
	Frames int
}

// Animated tells whether the picture has more than one frame.
func (i Info) Animated() bool { return i.Frames > 1 }

// probe reads what src tells of its picture, checked against the bounds,
// and leaves src at its start.
func probe(src io.ReadSeeker) (Info, error) {
	br := bufio.NewReader(src)
	head, _ := br.Peek(32)
	info := Info{Kind: Sniff(head), Frames: 1}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return info, err
	}
	switch info.Kind {
	case "":
		return info, ErrNotPicture
	case WebP:
		// An animated WebP's header says so: no decoder reads its frames.
		if len(head) >= 21 && string(head[12:16]) == "VP8X" && head[20]&0x02 != 0 {
			return info, ErrAnimated
		}
		fallthrough
	case PNG, JPEG:
		cfg, _, err := image.DecodeConfig(bufio.NewReader(src))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return info, ErrNotPicture
		}
		info.Width, info.Height = cfg.Width, cfg.Height
	case GIF:
		var err error
		if info, err = scanGIF(src); err != nil {
			return info, err
		}
	}
	if int64(info.Width)*int64(info.Height) > MaxPixels {
		return info, ErrTooManyPixels
	}
	_, err := src.Seek(0, io.SeekStart)
	return info, err
}

// Params say how a copy is drawn.
type Params struct {
	// Width and Height are the window's size, in pixels; the bitmaps are
	// no larger.
	Width, Height int
	// Blur is the blur's radius, in pixels of that window.
	Blur int
	// Contrast and Brightness are in per cent, 100 for none.
	Contrast, Brightness int
	// Fit shows the whole picture, instead of filling the window around
	// the focal point (FocalX, FocalY), each from 0 to 1.
	Fit            bool
	FocalX, FocalY float64
	// First draws only the first frame.
	First bool
}

// Rendered is a copy drawn for a window.
type Rendered struct {
	// Frames are the bitmaps, one for a still, and Delays how long each
	// shows. They are all of one size, which is Width by Height.
	Frames        []*image.RGBA
	Delays        []time.Duration
	Width, Height int
	// Bright and Dark are the colours of the lightest and the darkest
	// parts of the picture as it shows, over all its frames, as a small
	// thumbnail of it holds them.
	Bright, Dark color.NRGBA
}

// Memory is the bytes the frames take.
func (r *Rendered) Memory() int64 { return int64(len(r.Frames)) * 4 * int64(r.Width) * int64(r.Height) }
