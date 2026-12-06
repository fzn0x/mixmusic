// Package alac decodes Apple Lossless (ALAC), as music bought or ripped
// with Apple's apps often is, in M4A files: the ALACSpecificConfig of a
// stream, the "magic cookie" of its MP4 sample entry, which tells its
// audio, and its packets, into the samples of each channel. It decodes as
// Apple's reference decoder, open source since 2011, does: the adaptive
// Golomb coding of the residuals, the adaptive prediction that undoes
// them, the mixing of a pair of channels, and the low bytes of 24 and
// 32-bit samples kept apart, of 16, 20, 24 and 32-bit streams of 1 to 8
// channels.
//
// A packet decodes on its own: nothing carries from one to the next, so
// that a seek needs no decoding before its target. The decoder checks what
// it reads against the bounds of the stream's config, so that malformed
// packets make errors, never panics.
package alac

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrFormat is wrapped by the errors of data that is not ALAC, or is
// corrupt.
var ErrFormat = errors.New("alac: invalid data")

const (
	// MaxChannels is the most channels a stream has: 7.1.
	MaxChannels = 8
	// maxFrameLength bounds the samples of a packet: Apple's encoder
	// writes 4096.
	maxFrameLength = 1 << 16
	// configSize is the size of an ALACSpecificConfig.
	configSize = 24
)

// Config is what an ALACSpecificConfig tells of a stream.
type Config struct {
	// FrameLength is the samples of each channel a packet holds, but the
	// last, which may hold fewer.
	FrameLength int
	// BitDepth is the bits of a sample: 16, 20, 24 or 32.
	BitDepth int
	// Channels is how many channels the stream has, from 1 to 8.
	Channels int
	// SampleRate is the samples of each channel in a second, in Hz.
	SampleRate int
	// The parameters of the adaptive Golomb coding of the residuals: the
	// multiplier of its history (pb), its first value (mb), and the limit
	// of its parameter (kb).
	historyMult, initialHistory, riceLimit int
	maxRun                                 int
}

// ParseConfig reads an ALACSpecificConfig, as the payload of the alac box
// of an MP4 file's sample entry holds it, after its version and flags.
// A cookie that starts with the frma and alac atoms of a QuickTime file's
// sound description, as some do, is read past them; a channel layout
// after the config is left out, as the channels' count tells their
// layout. It returns errors.ErrUnsupported for a stream this package
// doesn't decode.
func ParseConfig(cookie []byte) (Config, error) {
	b := cookie
	for _, atom := range []string{"frma", "alac"} {
		if len(b) >= 12 && string(b[4:8]) == atom {
			b = b[12:]
		}
	}
	if len(b) < configSize {
		return Config{}, fmt.Errorf("%w: a config of %d bytes", ErrFormat, len(b))
	}
	c := Config{
		FrameLength:    int(binary.BigEndian.Uint32(b)),
		BitDepth:       int(b[5]),
		historyMult:    int(b[6]),
		initialHistory: int(b[7]),
		riceLimit:      int(b[8]),
		Channels:       int(b[9]),
		maxRun:         int(binary.BigEndian.Uint16(b[10:])),
		SampleRate:     int(binary.BigEndian.Uint32(b[20:])),
	}
	switch {
	case b[4] != 0:
		return Config{}, fmt.Errorf("alac: compatible version %d: %w", b[4], errors.ErrUnsupported)
	case c.BitDepth != 16 && c.BitDepth != 20 && c.BitDepth != 24 && c.BitDepth != 32:
		return Config{}, fmt.Errorf("alac: samples of %d bits: %w", c.BitDepth, errors.ErrUnsupported)
	case c.Channels < 1 || c.Channels > MaxChannels:
		return Config{}, fmt.Errorf("alac: %d channels: %w", c.Channels, errors.ErrUnsupported)
	case c.FrameLength < 1 || c.FrameLength > maxFrameLength:
		return Config{}, fmt.Errorf("%w: frames of %d samples", ErrFormat, c.FrameLength)
	case c.riceLimit < 1 || c.riceLimit > 24:
		return Config{}, fmt.Errorf("%w: a Rice limit of %d", ErrFormat, c.riceLimit)
	case c.SampleRate < 1:
		return Config{}, fmt.Errorf("%w: a sample rate of %d Hz", ErrFormat, c.SampleRate)
	}
	return c, nil
}

// The syntactic elements of a packet, as of AAC's raw data blocks.
const (
	elemSCE = 0 // single channel element
	elemCPE = 1 // channel pair element
	elemCCE = 2 // coupling channel element
	elemLFE = 3 // LFE channel element
	elemDSE = 4 // data stream element
	elemPCE = 5 // program config element
	elemFIL = 6 // fill element
	elemEND = 7
)

// order is where each channel a packet holds goes in the samples Decode
// returns, by the count of the stream's channels. A packet holds them in
// the order of ALAC's layouts, the center first: C; L R; C L R; C L R Cs;
// C L R Ls Rs; C L R Ls Rs LFE; C L R Ls Rs Cs LFE; C Lc Rc L R Ls Rs LFE.
// Decode returns them as WAV and FLAC order their channels, and ffmpeg's
// decoder does: L R C LFE, then the surround pairs, then the back center,
// or for 7.1 the pair beside the center.
var order = [MaxChannels][]int{
	{0},
	{0, 1},
	{2, 0, 1},
	{2, 0, 1, 3},
	{2, 0, 1, 3, 4},
	{2, 0, 1, 4, 5, 3},
	{2, 0, 1, 4, 5, 6, 3},
	{2, 6, 7, 0, 1, 4, 5, 3},
}

// Decoder decodes an ALAC stream. It is not safe for concurrent use.
type Decoder struct {
	cfg Config
	r   bitReader
	// pc holds a channel's residuals, u and v the two channels of an
	// element as its prediction leaves them, and low the low bytes of
	// their samples, which were kept apart, a pair's interleaved.
	pc, u, v []int32
	low      []uint16
	coefs    [2][32]int16
	out      [][]int32
}

// NewDecoder returns a decoder of the streams of cfg, as ParseConfig read
// it.
func NewDecoder(cfg Config) (*Decoder, error) {
	if cfg.Channels < 1 || cfg.Channels > MaxChannels || cfg.FrameLength < 1 || cfg.FrameLength > maxFrameLength {
		return nil, fmt.Errorf("%w: a config of %d channels of frames of %d samples", ErrFormat, cfg.Channels, cfg.FrameLength)
	}
	n := cfg.FrameLength
	d := &Decoder{
		cfg: cfg,
		pc:  make([]int32, n), u: make([]int32, n), v: make([]int32, n),
		low: make([]uint16, 2*n),
		out: make([][]int32, cfg.Channels),
	}
	for c := range d.out {
		d.out[c] = make([]int32, n)
	}
	return d, nil
}

// Config returns the config of the decoder's stream.
func (d *Decoder) Config() Config { return d.cfg }

// Decode decodes a packet into the samples of each channel, in the order
// of WAV's channels (order), each of BitDepth bits, right-aligned: as
// many in each as the packet holds, FrameLength but in the last. They are
// the decoder's until the next Decode. A packet whose channels end before
// the stream's has the others silent, as Apple's decoder has them.
func (d *Decoder) Decode(packet []byte) ([][]int32, error) {
	d.r.init(packet)
	r := &d.r
	channels := d.cfg.Channels
	at, n := 0, -1
	for at < channels {
		id := r.read(3)
		if r.over() {
			return nil, fmt.Errorf("%w: the packet ends before its END element", ErrFormat)
		}
		switch id {
		case elemSCE, elemLFE, elemCPE:
			pair := id == elemCPE
			if pair && at+2 > channels {
				return nil, fmt.Errorf("%w: a channel pair past the stream's %d channels", ErrFormat, channels)
			}
			k, err := d.element(pair, at)
			if err != nil {
				return nil, err
			}
			if n >= 0 && k != n {
				return nil, fmt.Errorf("%w: channels of %d and %d samples", ErrFormat, n, k)
			}
			n = k
			at++
			if pair {
				at++
			}
		case elemDSE:
			r.skip(4) // element_instance_tag
			align := r.read(1) != 0
			count := int(r.read(8))
			if count == 255 {
				count += int(r.read(8))
			}
			if align {
				r.align()
			}
			r.skip(8 * count)
		case elemFIL:
			count := int(r.read(4))
			if count == 15 {
				count += int(r.read(8)) - 1
			}
			r.skip(8 * count)
		case elemCCE, elemPCE:
			return nil, fmt.Errorf("alac: syntactic element %d: %w", id, errors.ErrUnsupported)
		case elemEND:
			if n < 0 {
				return nil, fmt.Errorf("%w: a packet without audio", ErrFormat)
			}
			for ; at < channels; at++ {
				clear(d.out[order[channels-1][at]][:n])
			}
		}
		if r.over() {
			return nil, fmt.Errorf("%w: an element past the packet", ErrFormat)
		}
	}
	out := d.out
	for c := range out {
		out[c] = out[c][:n]
	}
	return out, nil
}

// element decodes a single channel, or a pair, the channels at and at+1
// of the packet, after the element's ID, and returns how many samples
// each holds.
func (d *Decoder) element(pair bool, at int) (int, error) {
	r := &d.r
	cfg := &d.cfg
	r.skip(4) // element_instance_tag
	if r.read(12) != 0 {
		return 0, fmt.Errorf("%w: an element's unused bits are set", ErrFormat)
	}
	head := r.read(4)
	partial, shifted, escape := head>>3 != 0, int(head>>1&3), head&1 != 0
	if shifted == 3 {
		return 0, fmt.Errorf("%w: 3 bytes shifted off", ErrFormat)
	}
	n := cfg.FrameLength
	if partial {
		k := r.read(32)
		if k < 1 || k > uint32(cfg.FrameLength) {
			return 0, fmt.Errorf("%w: a packet of %d samples, in frames of %d", ErrFormat, k, cfg.FrameLength)
		}
		n = int(k)
	}
	channels := 1
	if pair {
		channels = 2
	}
	var mixBits, mixRes int32
	if escape {
		// The samples as they are, interleaved.
		size := cfg.BitDepth
		shift := uint(32 - size)
		for i := range n {
			d.u[i] = int32(r.read(size)) << shift >> shift
			if pair {
				d.v[i] = int32(r.read(size)) << shift >> shift
			}
		}
		shifted = 0
	} else {
		mixBits, mixRes = int32(r.read(8)), int32(int8(r.read(8)))
		size := cfg.BitDepth - 8*shifted
		if pair {
			size++ // a pair's mix takes a bit more
		}
		if size > 32 {
			return 0, fmt.Errorf("alac: residuals of %d bits: %w", size, errors.ErrUnsupported)
		}
		var mode, denShift, pbFactor, taps [2]int
		for c := range channels {
			h := r.read(8)
			mode[c], denShift[c] = int(h>>4), int(h&15)
			h = r.read(8)
			pbFactor[c], taps[c] = int(h>>5), int(h&31)
			for k := range taps[c] {
				d.coefs[c][k] = int16(r.read(16))
			}
		}
		// The low bytes come before the residuals: they're read after.
		lowAt := r.pos
		r.skip(8 * shifted * channels * n)
		for c, dst := range [][]int32{d.u, d.v}[:channels] {
			if err := d.residuals(d.pc, n, size, uint32(cfg.historyMult*pbFactor[c]/4)); err != nil {
				return 0, err
			}
			if mode[c] != 0 {
				// The first difference, then the filter.
				predict(d.pc, d.pc, n, nil, 31, size, 0)
			}
			predict(d.pc, dst, n, d.coefs[c][:taps[c]], taps[c], size, denShift[c])
		}
		if shifted > 0 {
			end := r.pos
			r.pos = lowAt
			for i := range channels * n {
				d.low[i] = uint16(r.read(8 * shifted))
			}
			r.pos = end
		}
	}
	if r.over() {
		return 0, fmt.Errorf("%w: an element past the packet", ErrFormat)
	}

	// The samples, unmixed, with their low bytes back, cut to the
	// stream's bits as Apple's decoder writes them out.
	shift := uint(8 * shifted)
	cut := uint(32 - cfg.BitDepth)
	place := order[cfg.Channels-1]
	left := d.out[place[at]][:n]
	if !pair {
		for i := range n {
			s := d.u[i]
			if shifted > 0 {
				s = s<<shift | int32(d.low[i])
			}
			left[i] = s << cut >> cut
		}
		return n, nil
	}
	right := d.out[place[at+1]][:n]
	for i := range n {
		u, v := d.u[i], d.v[i]
		l, rt := u, v
		if mixRes != 0 {
			l = u + v - (mixRes*v)>>mixBits
			rt = l - v
		}
		if shifted > 0 {
			l = l<<shift | int32(d.low[2*i])
			rt = rt<<shift | int32(d.low[2*i+1])
		}
		left[i], right[i] = l<<cut>>cut, rt<<cut>>cut
	}
	return n, nil
}
