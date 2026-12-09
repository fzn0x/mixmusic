package audio

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/fzn0x/mixmusic/aac"
)

// The AAC of a .aac file kept on a computer: ADTS frames, as HLS packed
// audio holds them (packed.go), after an ID3 tag, as taggers write one.
// Unlike packed audio, which plays as it comes, a file has a length and
// seeks: opening it reads the header of each of its frames, of
// aac.FrameLength samples each, or twice as many at twice the rate for
// HE-AAC, to count them, and keeps where every adtsStride-th starts, a
// table to seek in.

// adtsStride is how many frames apart the frames the table keeps are:
// some 0.7 s at 48 kHz.
const adtsStride = 32

// adtsCodec decodes the AAC-LC or HE-AAC of a .aac file. The frames of
// another config than the first's, as of a file joined from two, and the
// bytes that are no frame, as an ID3v1 tag at the end, are passed over.
type adtsCodec struct {
	src io.ReadSeeker
	r   *bufio.Reader
	// pos is the offset of what r reads next.
	pos int64
	// cfg is the config the first frame's header tells, and dec decodes
	// the stream, of frameLen samples a frame.
	cfg      aac.Config
	dec      *aac.Decoder
	frameLen int
	// table is where the frames 0, adtsStride, 2*adtsStride and so on
	// start, of the frames the file holds, and next is the frame read
	// next.
	table        []int64
	frames, next int64
	// bad counts the frames in a row the decoder failed on.
	bad   int
	frame []byte
	pcm   []float32
}

// onComputer reports whether src is a file kept on this computer, as an
// *os.File, or a Source that tells it is Local: ADTS frames in it are a
// .aac file, which has a length and seeks, not the packed audio of a live
// stream.
func onComputer(src io.ReadSeeker) bool {
	switch s := src.(type) {
	case *os.File:
		return true
	case Local:
		return s.Local()
	}
	return false
}

// onDisk is a file kept on a computer, which Probe and Inspect read
// whatever reads it.
type onDisk struct{ io.ReadSeeker }

func (onDisk) Local() bool { return true }

// openADTS returns the track of a .aac file. Its errors are worded for the
// player. A file of HE-AAC, whose frames hold SBR data, plays at the rate
// SBR doubles the core's to.
func openADTS(src io.ReadSeeker) (track, timing, error) {
	c := &adtsCodec{src: src, r: bufio.NewReaderSize(src, 16<<10)}
	if err := c.scan(); err != nil {
		return nil, timing{}, err
	}
	rate := c.dec.SampleRate()
	tm := timing{
		total: time.Duration(c.frames*int64(c.frameLen)) * time.Second / time.Duration(rate),
		// The decoding after a seek starts some frames before its target,
		// as aacPreRoll tells.
		preRoll: time.Duration(aacPreRoll(c.dec.Config())*c.frameLen) * time.Second / time.Duration(rate),
	}
	return newPCMTrack(c, rate, 2, tm)
}

// scan reads the headers of the file's frames, from its start: their
// config, the first's, and how many there are, of which the table keeps
// where every adtsStride-th starts. It decodes the first, to tell
// HE-AAC, which ADTS signals only in its frames.
func (c *adtsCodec) scan() error {
	if err := c.restart(0); err != nil {
		return readError(err)
	}
	var first []byte
	for {
		h, err := c.header()
		if err == io.EOF {
			break
		}
		if err != nil {
			return readError(err)
		}
		b, _ := c.r.Peek(h.Length)
		if len(b) < h.Length {
			break // the last frame, cut short
		}
		if c.frames == 0 {
			if err := h.Decodable(); err != nil {
				return fmt.Errorf("%w (%v)", errUnsupported, err)
			}
			c.cfg = h.Config
			first = append(first, b[h.HeaderLength:]...)
		}
		if c.frames%adtsStride == 0 {
			c.table = append(c.table, c.pos)
		}
		c.frames++
		c.discard(h.Length)
	}
	if c.frames == 0 {
		return readError(fmt.Errorf("%w: no ADTS frame", aac.ErrFormat))
	}
	dec, err := aac.NewDecoder(aac.ProbeConfig(c.cfg, first))
	if err != nil {
		return fmt.Errorf("%w (%v)", errUnsupported, err)
	}
	c.dec = dec
	c.frameLen = dec.FrameLength()
	c.pcm = make([]float32, 2*c.frameLen)
	return nil
}

// restart reads the file from offset off.
func (c *adtsCodec) restart(off int64) error {
	if _, err := c.src.Seek(off, io.SeekStart); err != nil {
		return err
	}
	c.r.Reset(c.src)
	c.pos = off
	return nil
}

// discard passes over n bytes.
func (c *adtsCodec) discard(n int) {
	k, _ := c.r.Discard(n)
	c.pos += int64(k)
}

// header passes over ID3 tags, bytes that are no frame and frames of
// another config, as packedTrack.header does, and returns the header of
// the next frame, which it leaves to read: io.EOF at the end.
func (c *adtsCodec) header() (aac.ADTSHeader, error) {
	junk := 0
	for {
		b, err := c.r.Peek(id3Header)
		if len(b) < aac.ADTSHeaderSize {
			if err == nil || err == io.EOF {
				err = io.EOF
			}
			return aac.ADTSHeader{}, err
		}
		if n, ok := id3Size(b); ok {
			c.discard(n)
			continue
		}
		h, ferr := aac.ParseADTS(b)
		if ferr == nil && junk > 0 {
			// Past bytes that were no frame, the syncword may be one of
			// them: it starts a frame if another frame, a tag or the end
			// follows.
			b, err = c.r.Peek(h.Length + 2)
			switch {
			case len(b) == h.Length && err == io.EOF:
			case len(b) < h.Length+2 && err != io.EOF:
				return aac.ADTSHeader{}, err
			case len(b) < h.Length+2 || !(b[h.Length] == 0xFF && b[h.Length+1]&0xF6 == 0xF0 || string(b[h.Length:]) == "ID"):
				ferr = aac.ErrFormat
			}
		}
		switch {
		case ferr == nil && (c.cfg.SampleRate == 0 || h.Config == c.cfg):
			return h, nil
		case ferr == nil:
			c.discard(h.Length) // a frame of another config
			junk = 0
			continue
		}
		if junk++; junk > maxJunk {
			return aac.ADTSHeader{}, io.EOF
		}
		c.discard(1)
	}
}

func (c *adtsCodec) seek(f int64) (int64, error) {
	n := int64(c.frameLen)
	k := max(0, min(f/n, c.frames))
	i := min(int(k/adtsStride), len(c.table)-1)
	if err := c.restart(c.table[i]); err != nil {
		return 0, err
	}
	c.next = int64(i) * adtsStride
	for c.next < k {
		h, err := c.header()
		if err != nil {
			return 0, err
		}
		c.discard(h.Length)
		c.next++
	}
	c.dec.Reset()
	c.bad = 0
	return k * n, nil
}

// read decodes the next frame. A frame the decoder fails on is silence,
// as packed audio drops one, unless more than maxBadFrames in a row fail.
func (c *adtsCodec) read() ([]float32, error) {
	if c.next >= c.frames {
		return nil, io.EOF
	}
	h, err := c.header()
	if err != nil {
		return nil, err
	}
	b, err := c.r.Peek(h.Length)
	if len(b) < h.Length {
		if err == nil || err == io.EOF {
			err = io.EOF // cut short since the file was opened
		}
		return nil, err
	}
	c.frame = append(c.frame[:0], b[h.HeaderLength:]...)
	c.discard(h.Length)
	c.next++
	_, err = c.dec.Decode(c.frame, c.pcm)
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return nil, fmt.Errorf("%w (%v)", errUnsupported, err)
	case err != nil:
		if c.bad++; c.bad > maxBadFrames {
			return nil, fmt.Errorf("%w (%v)", errDecode, err)
		}
		clear(c.pcm)
	default:
		c.bad = 0
	}
	return c.pcm, nil
}
