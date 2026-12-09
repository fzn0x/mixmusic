package ownbg

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/gif"
	"io"
	"time"
)

// A GIF is read one frame at a time: its blocks are walked as they stream
// in, and each frame's blocks, with the header and palette they need, are
// decoded alone as a GIF of one frame, by the standard library. The frames
// are laid on the picture they share, as their disposal says, here, so
// that no more than the picture and one frame is ever in memory.

// gifFrame is the blocks of one frame, as they lie in the file.
type gifFrame struct {
	// control is its graphic control extension, whole, or nil.
	control []byte
	// image is its image descriptor, local palette and data.
	image []byte
}

// gifHead is a GIF's header, logical screen and global palette, which each
// frame's own GIF repeats.
type gifHead struct {
	raw           []byte
	width, height int
}

// readGIF walks the blocks of the GIF in r, and calls frame for each of
// its frames, in order, stopping at the first error it returns.
func readGIF(r io.Reader, frame func(head gifHead, f gifFrame) error) error {
	br := bufio.NewReaderSize(r, 1<<16)
	raw := make([]byte, 13)
	if _, err := io.ReadFull(br, raw); err != nil || Sniff(raw) != GIF {
		return ErrNotPicture
	}
	if flags := raw[10]; flags&0x80 != 0 {
		table := make([]byte, 3<<(flags&7+1))
		if _, err := io.ReadFull(br, table); err != nil {
			return ErrNotPicture
		}
		raw = append(raw, table...)
	}
	head := gifHead{raw: raw, width: int(binary.LittleEndian.Uint16(raw[6:])), height: int(binary.LittleEndian.Uint16(raw[8:]))}
	// blocks appends the sub-blocks that follow, to the one of no bytes.
	blocks := func(out []byte) ([]byte, error) {
		for {
			n, err := br.ReadByte()
			if err != nil {
				return out, ErrNotPicture
			}
			out = append(out, n)
			if n == 0 {
				return out, nil
			}
			at := len(out)
			out = append(out, make([]byte, n)...)
			if _, err := io.ReadFull(br, out[at:]); err != nil {
				return out, ErrNotPicture
			}
		}
	}
	var control []byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			return ErrNotPicture
		}
		switch b {
		case 0x3b:
			return nil
		case 0x21:
			label, err := br.ReadByte()
			if err != nil {
				return ErrNotPicture
			}
			data, err := blocks([]byte{0x21, label})
			if err != nil {
				return err
			}
			if label == 0xf9 {
				control = data
			}
		case 0x2c:
			desc := make([]byte, 9)
			if _, err := io.ReadFull(br, desc); err != nil {
				return ErrNotPicture
			}
			f := gifFrame{control: control, image: append([]byte{0x2c}, desc...)}
			control = nil
			if flags := desc[8]; flags&0x80 != 0 {
				table := make([]byte, 3<<(flags&7+1))
				if _, err := io.ReadFull(br, table); err != nil {
					return ErrNotPicture
				}
				f.image = append(f.image, table...)
			}
			min, err := br.ReadByte()
			if err != nil {
				return ErrNotPicture
			}
			if f.image, err = blocks(append(f.image, min)); err != nil {
				return err
			}
			if err := frame(head, f); err != nil {
				return err
			}
		default:
			return ErrNotPicture
		}
	}
}

// scanGIF counts the frames of the GIF in r without decoding them.
func scanGIF(r io.Reader) (Info, error) {
	info := Info{Kind: GIF}
	err := readGIF(r, func(head gifHead, _ gifFrame) error {
		info.Width, info.Height = head.width, head.height
		info.Frames++
		return nil
	})
	if err == nil && (info.Frames == 0 || info.Width == 0 || info.Height == 0) {
		err = ErrNotPicture
	}
	return info, err
}

// eachFrame decodes the GIF in r frame by frame, each laid over the ones
// before as its disposal says, and calls fn with the picture so far, which
// fn must not keep: the same one is drawn into again.
func eachFrame(r io.Reader, fn func(pic *image.RGBA, delay time.Duration) error) error {
	var pic, saved *image.RGBA
	var last image.Rectangle
	var disposal byte
	return readGIF(r, func(head gifHead, f gifFrame) error {
		if pic == nil {
			pic = image.NewRGBA(image.Rect(0, 0, head.width, head.height))
		}
		// What the frame before it asked for happens before this one
		// draws.
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(pic, last, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if saved != nil {
				copy(pic.Pix, saved.Pix)
			}
		}
		one := bytes.NewBuffer(make([]byte, 0, len(head.raw)+len(f.control)+len(f.image)+1))
		one.Write(head.raw)
		one.Write(f.control)
		one.Write(f.image)
		one.WriteByte(0x3b)
		g, err := gif.DecodeAll(one)
		if err != nil || len(g.Image) != 1 {
			return ErrNotPicture
		}
		frame := g.Image[0]
		disposal = 0
		if len(g.Disposal) > 0 {
			disposal = g.Disposal[0]
		}
		if disposal == gif.DisposalPrevious {
			if saved == nil {
				saved = image.NewRGBA(pic.Rect)
			}
			copy(saved.Pix, pic.Pix)
		}
		last = frame.Bounds().Intersect(pic.Rect)
		draw.Draw(pic, last, frame, frame.Bounds().Min, draw.Over)
		delay := time.Duration(0)
		if len(g.Delay) > 0 {
			delay = time.Duration(g.Delay[0]) * 10 * time.Millisecond
		}
		// As browsers show them, a frame of no delay, or of one hundredth
		// of a second, shows a tenth of one.
		if delay <= 10*time.Millisecond {
			delay = 100 * time.Millisecond
		}
		return fn(pic, delay)
	})
}
