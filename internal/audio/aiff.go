package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

// errAIFF is wrapped by the errors of an AIFF file MixMusic can't read.
var errAIFF = errors.New("aiff: invalid data")

// openAIFF returns the track of an AIFF or AIFF-C file. Its errors are
// worded for the player.
func openAIFF(src io.ReadSeeker) (track, timing, error) {
	c, rate, err := readAIFF(src)
	if err != nil {
		return nil, timing{}, readError(err)
	}
	total := time.Duration(c.frames) * time.Second / time.Duration(rate)
	return newPCMTrack(c, rate, c.ch, timing{total: total})
}

// readAIFF reads the chunks of an AIFF or AIFF-C file up to its audio, as
// readWAV reads a WAV file's: its COMM chunk, which tells the audio, and
// its SSND chunk, which holds it, in either order, their sizes and
// numbers big-endian. An AIFF file's samples are big-endian integers of
// 1 to 32 bits, those of fewer bits than their bytes hold in the high
// bits. Of AIFF-C, it reads the compressions that are PCM: big-endian
// integers (NONE, twos, in24, in32), little-endian ones (sowt), unsigned
// bytes (raw), and floats of 32 and 64 bits (fl32, fl64); the others,
// as μ-law or IMA ADPCM, are errors.ErrUnsupported.
func readAIFF(src io.ReadSeeker) (*wavCodec, int, error) {
	end, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, 0, err
	}
	var h [12]byte
	if _, err := readAt(src, 0, h[:]); err != nil || string(h[:4]) != "FORM" || string(h[8:]) != "AIFF" && string(h[8:]) != "AIFC" {
		return nil, 0, fmt.Errorf("%w: not an AIFF file", errAIFF)
	}
	aifc := string(h[8:]) == "AIFC"
	c := &wavCodec{src: src, aiff: true}
	rate, bits := 0, 0
	compression := "NONE"
	frames, data, size := int64(-1), int64(-1), int64(0)
	at := int64(12)
	for range maxChunks {
		var ch [8]byte
		if _, err := readAt(src, at, ch[:]); err != nil {
			break
		}
		n := int64(binary.BigEndian.Uint32(ch[4:]))
		body := at + 8
		switch string(ch[:4]) {
		case "COMM":
			if n < 18 || n > 1024 {
				return nil, 0, fmt.Errorf("%w: a COMM of %d bytes", errAIFF, n)
			}
			f := make([]byte, n)
			if _, err := readAt(src, body, f); err != nil {
				return nil, 0, fmt.Errorf("%w: the COMM ends early", errAIFF)
			}
			c.ch = int(int16(binary.BigEndian.Uint16(f)))
			frames = int64(binary.BigEndian.Uint32(f[2:]))
			bits = int(int16(binary.BigEndian.Uint16(f[6:])))
			rate = extendedRate(f[8:18])
			if aifc && n >= 22 {
				compression = string(f[18:22])
			}
		case "SSND":
			var o [8]byte
			if n < 8 {
				return nil, 0, fmt.Errorf("%w: an SSND of %d bytes", errAIFF, n)
			}
			if _, err := readAt(src, body, o[:]); err != nil {
				return nil, 0, fmt.Errorf("%w: the SSND ends early", errAIFF)
			}
			// The audio starts past the offset, as of a file aligned to
			// blocks. A size past the end, as of a file still being
			// written, is the rest of the file.
			data = body + 8 + int64(binary.BigEndian.Uint32(o[:]))
			size = body + n - data
			if n > end-body {
				size = end - data
			}
		}
		if frames >= 0 && data >= 0 {
			break
		}
		at = body + n + n&1
	}
	switch {
	case frames < 0 && data >= 0:
		return nil, 0, fmt.Errorf("%w: audio without its COMM", errAIFF)
	case data < 0:
		return nil, 0, fmt.Errorf("%w: no audio", errAIFF)
	}
	switch compression {
	case "NONE", "twos":
	case "in24":
		bits = 24
	case "in32":
		bits = 32
	case "sowt":
		c.little = true
	case "raw ":
		c.unsigned, bits = true, 8
	case "fl32", "FL32":
		c.float, bits = true, 32
	case "fl64", "FL64":
		c.float, bits = true, 64
	default:
		return nil, 0, fmt.Errorf("%w (AIFF-C of %q)", errors.ErrUnsupported, compression)
	}
	switch {
	case c.ch < 1 || c.ch > 8 || rate < 1000 || rate > 768000:
		return nil, 0, fmt.Errorf("%w (AIFF of %d channels at %d Hz)", errors.ErrUnsupported, c.ch, rate)
	case !c.float && (bits < 1 || bits > 32):
		return nil, 0, fmt.Errorf("%w (AIFF of %d-bit samples)", errors.ErrUnsupported, bits)
	}
	c.size = (bits + 7) / 8
	c.data = data
	c.frames = max(0, size) / int64(c.ch*c.size)
	if frames < c.frames {
		c.frames = frames
	}
	return c, rate, nil
}

// extendedRate reads a sample rate, as an AIFF file's COMM tells it: an
// 80-bit float of IEEE 754's extended precision, of a sign, a 15-bit
// exponent and a 64-bit mantissa with its integer bit. It is 0 for one
// that is no rate.
func extendedRate(b []byte) int {
	exp := int(binary.BigEndian.Uint16(b) & 0x7FFF)
	mant := binary.BigEndian.Uint64(b[2:])
	if b[0]&0x80 != 0 || exp == 0 || exp == 0x7FFF || mant == 0 {
		return 0
	}
	f := math.Ldexp(float64(mant), exp-16383-63)
	if f < 1 || f > math.MaxInt32 {
		return 0
	}
	return int(math.Round(f))
}

// bigEndian converts the samples of b, big-endian as an AIFF file's
// are, into c.pcm.
func (c *wavCodec) bigEndian(b []byte) {
	switch {
	case c.float && c.size == 4:
		for i := range c.pcm {
			c.pcm[i] = finite(math.Float32frombits(binary.BigEndian.Uint32(b[4*i:])))
		}
	case c.float:
		for i := range c.pcm {
			c.pcm[i] = finite(float32(math.Float64frombits(binary.BigEndian.Uint64(b[8*i:]))))
		}
	case c.size == 1 && c.unsigned:
		for i := range c.pcm {
			c.pcm[i] = float32(int(b[i])-128) / 128
		}
	case c.size == 1:
		for i := range c.pcm {
			c.pcm[i] = float32(int8(b[i])) / 128
		}
	default:
		scale := 1 / float32(int64(1)<<(8*c.size-1))
		for i := range c.pcm {
			s := b[c.size*i : c.size*(i+1)]
			v := int32(int8(s[0])) // the sign, of the first byte
			for _, x := range s[1:] {
				v = v<<8 | int32(x)
			}
			c.pcm[i] = float32(v) * scale
		}
	}
}
