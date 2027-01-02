// Package ape decodes Monkey's Audio, as music ripped to one file per
// album often is: the headers of a file, which tell its audio, and its
// frames, into the samples of each channel, with seeking by its seek
// table. It reads the files of Monkey's Audio 3.98 and later, of every
// compression level, of 16 and 24 bits, in mono and stereo.
//
// It is a port of the decoder of Monkey's Audio's SDK, by Matthew T.
// Ashland, under the BSD license of LICENSE.monkeysaudio: a range coder
// gives the residuals, which pass through adaptive filters, more and
// longer ones at a higher level, and then through a predictor of a few
// taps, which sees the other channel.
//
// Nothing carries from a frame to the next, but a frame is long: 1.7
// seconds of a CD's audio, 6.7 at Extra High and 26.7 at Insane. So a
// Reader decodes one in runs, and a seek decodes its frame up to where it
// lands. The sizes it reads are bounded, so that a corrupt one cannot
// allocate much memory, and malformed files make errors, never panics. The
// rest of a frame that turns out damaged is silence, so that what follows
// it plays at its time.
package ape

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"time"
)

// License is the license of Monkey's Audio's SDK, which copies of this
// package must reproduce.
//
//go:embed LICENSE.monkeysaudio
var License string

// ErrFormat is wrapped by the errors of data that is not Monkey's Audio,
// or is corrupt.
var ErrFormat = errors.New("ape: invalid data")

const (
	// Run is the most samples of each channel Read returns at once.
	Run = 4096
	// minVersion is the first version this package reads, 3.98, whose
	// files start with a descriptor.
	minVersion = 3980
	// newCoder is the version, 3.99, from which the range coder splits a
	// residual by a pivot rather than by bits.
	newCoder = 3990
	// descriptorSize and headerSize are what this package reads of the two
	// structures a file starts with, which tell their own sizes.
	descriptorSize = 52
	headerSize     = 24
	// maxFrames bounds the frames of a file, whose starts are kept: 20 days
	// of a CD's audio.
	maxFrames = 1 << 20
)

// The flags of a frame that start it when it has any.
const (
	leftSilent   = 1 // or the only channel of mono
	rightSilent  = 2
	pseudoStereo = 4 // both channels are the same
)

// Info is what the headers of a file tell of its audio.
type Info struct {
	// Version is the version of the format, 3990 for 3.99.
	Version int
	// Level is the compression level: 1000 for Fast, 2000 for Normal, 3000
	// for High, 4000 for Extra High and 5000 for Insane.
	Level int
	// SampleRate is the samples of each channel in a second, in Hz.
	SampleRate int
	// Channels is how many channels the audio has, 1 or 2.
	Channels int
	// BitsPerSample is the bits of a sample, 16 or 24.
	BitsPerSample int
	// Samples is how many samples each channel holds.
	Samples int64
	// FrameSamples is the samples of each channel in a frame, but the last.
	FrameSamples int
}

// Duration returns how long the audio plays.
func (i Info) Duration() time.Duration {
	s, rest := i.Samples/int64(i.SampleRate), i.Samples%int64(i.SampleRate)
	return time.Duration(s)*time.Second + time.Duration(rest)*time.Second/time.Duration(i.SampleRate)
}

// Reader reads the samples of a Monkey's Audio file. It is not safe for
// concurrent use.
type Reader struct {
	src  source
	info Info
	// starts are where the frames start, in bytes from the first, and then
	// where the last ends.
	starts []int64
	rc     rangeCoder
	pred   [2]*predictor
	state  [2]residuals
	// frame is the frame being read, pos the samples of each channel read
	// of it, and size those it holds.
	frame, pos, size int
	// flags and crc are those the frame starts with.
	flags uint32
	crc   uint32
	// lastX is the last sample of the first coded channel, which the other
	// one's next is predicted from.
	lastX int32
	// damaged is set once the frame turns out so: its rest is silence.
	damaged bool
	// told is set once wide is known to be right, of a file of 24 bits
	// where it matters (tellWide).
	told bool
	out  [2][]int32
}

// NewReader reads the headers of a file, from the start of r, and tries its
// first samples, which a file that isn't whole often lacks: an ID3v2 tag
// before the headers is passed over, as some programs write one. It returns
// an error that wraps errors.ErrUnsupported for a file this package doesn't
// decode.
func NewReader(r io.ReadSeeker) (*Reader, error) {
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	at, err := skipID3(r)
	if err != nil {
		return nil, err
	}
	var d [descriptorSize]byte
	if err := readAt(r, at, d[:]); err != nil {
		return nil, short(err)
	}
	id, version := string(d[:4]), int(binary.LittleEndian.Uint16(d[4:]))
	switch {
	case id == "MACF":
		return nil, fmt.Errorf("ape: floating-point samples: %w", errors.ErrUnsupported)
	case id != "MAC ":
		return nil, fmt.Errorf("%w: not a Monkey's Audio file", ErrFormat)
	case version < minVersion:
		return nil, fmt.Errorf("ape: a file of version %d.%02d: %w", version/1000, version%1000/10, errors.ErrUnsupported)
	}
	u32 := func(b []byte) int64 { return int64(binary.LittleEndian.Uint32(b)) }
	descriptor, header, table := u32(d[8:]), u32(d[12:]), u32(d[16:])
	if descriptor < descriptorSize || header < headerSize {
		return nil, fmt.Errorf("%w: headers of %d and %d bytes", ErrFormat, descriptor, header)
	}
	var h [headerSize]byte
	if err := readAt(r, at+descriptor, h[:]); err != nil {
		return nil, short(err)
	}
	level, flags := int(binary.LittleEndian.Uint16(h[:])), binary.LittleEndian.Uint16(h[2:])
	perFrame, final, frames := u32(h[4:]), u32(h[8:]), u32(h[12:])
	i := Info{
		Version:       version,
		Level:         level,
		BitsPerSample: int(binary.LittleEndian.Uint16(h[16:])),
		Channels:      int(binary.LittleEndian.Uint16(h[18:])),
		SampleRate:    int(u32(h[20:])),
		FrameSamples:  int(perFrame),
		Samples:       (frames-1)*perFrame + final,
	}
	most := int64(1_000_000)
	if level >= 5000 {
		most = 10_000_000
	}
	const floats = 1 << 12
	switch {
	case i.BitsPerSample != 16 && i.BitsPerSample != 24, flags&floats != 0:
		return nil, fmt.Errorf("ape: samples of %d bits: %w", i.BitsPerSample, errors.ErrUnsupported)
	case i.Channels != 1 && i.Channels != 2:
		return nil, fmt.Errorf("ape: %d channels: %w", i.Channels, errors.ErrUnsupported)
	case filtersOf[level] == nil:
		return nil, fmt.Errorf("ape: compression level %d: %w", level, errors.ErrUnsupported)
	case i.SampleRate < 1:
		return nil, fmt.Errorf("%w: a sample rate of %d Hz", ErrFormat, i.SampleRate)
	case frames < 1 || frames > maxFrames || perFrame < 1 || perFrame > most || final < 1 || final > perFrame:
		return nil, fmt.Errorf("%w: %d frames of %d samples, the last of %d", ErrFormat, frames, perFrame, final)
	case frames > table/4:
		return nil, fmt.Errorf("%w: %d frames in a seek table of %d bytes", ErrFormat, frames, table)
	}
	tableAt := at + descriptor + header
	first := tableAt + table + u32(d[20:]) // past the header of the WAV file it was made from
	if first >= size {
		return nil, fmt.Errorf("%w: no frames", ErrFormat)
	}
	b := make([]byte, 4*frames)
	if err := readAt(r, tableAt, b); err != nil {
		return nil, short(err)
	}
	rd := &Reader{info: i, starts: make([]int64, frames+1), told: i.BitsPerSample == 16}
	var high, last int64
	for k := range frames {
		// The offsets are of 32 bits: one less than the last is past 4 GB.
		off := u32(b[4*k:])
		if off < last {
			high += 1 << 32
		}
		last = off
		rd.starts[k] = at + high + off
	}
	base := rd.starts[0]
	if base < first {
		return nil, fmt.Errorf("%w: a seek table that starts at %d", ErrFormat, base-at)
	}
	end := first + u32(d[24:]) + u32(d[28:])<<32
	if end <= rd.starts[frames-1] || end > size {
		end = size
	}
	rd.starts[frames] = end
	for k := range rd.starts {
		rd.starts[k] -= base
	}
	rd.src = source{r: r, base: base, size: size - base}
	for c := range i.Channels {
		rd.pred[c] = newPredictor(level)
		rd.out[c] = make([]int32, Run)
	}
	rd.start(0)
	if _, err := rd.run(); err != nil && err != io.EOF {
		return nil, err
	} else if err == io.EOF || rd.damaged {
		return nil, fmt.Errorf("%w: its first frame is damaged", ErrFormat)
	}
	rd.start(0)
	return rd, nil
}

// Info returns what the file's headers tell of its audio.
func (r *Reader) Info() Info { return r.info }

// Read returns the next samples of each channel, up to Run, which are the
// Reader's until the next call: io.EOF after the last, and where a file
// that was cut ends.
func (r *Reader) Read() ([][]int32, error) {
	if r.pos == r.size {
		if r.frame+1 >= len(r.starts)-1 {
			return nil, io.EOF
		}
		r.start(r.frame + 1)
	}
	if r.pos == 0 && r.starts[r.frame] >= r.src.size {
		return nil, io.EOF
	}
	n, err := r.run()
	if err != nil {
		return nil, err
	}
	out := make([][]int32, r.info.Channels)
	for c := range out {
		out[c] = r.out[c][:n]
	}
	return out, nil
}

// SeekSample moves to the samples that hold sample s, the number of a
// sample of each channel, or to the last ones for a sample past the end,
// and returns the number of their first: Read reads them next. It decodes
// the frame that holds them from its start, or from where the Reader is,
// when that is before them in the same frame.
func (r *Reader) SeekSample(s int64) (int64, error) {
	s = max(0, min(s, r.info.Samples-1))
	frame, in := int(s/int64(r.info.FrameSamples)), int(s%int64(r.info.FrameSamples))
	if frame != r.frame || in < r.pos || r.src.err != nil {
		r.start(frame)
	}
	for r.pos+r.next() <= in {
		if _, err := r.run(); err == io.EOF {
			break // the file was cut before it: Read tells so
		} else if err != nil {
			return 0, err
		}
	}
	return int64(frame)*int64(r.info.FrameSamples) + int64(r.pos), nil
}

// next returns how many samples of each channel the next run has.
func (r *Reader) next() int { return min(Run, r.size-r.pos) }

// start goes to the start of frame f, whose head the first run reads.
func (r *Reader) start(f int) {
	r.frame, r.pos, r.size, r.damaged = f, 0, r.info.FrameSamples, false
	if f == len(r.starts)-2 {
		r.size = int(r.info.Samples - int64(f)*int64(r.info.FrameSamples))
	}
}

// head reads the head of a frame: its checksum, its flags, when the
// checksum's first bit tells it has any, and the start of its range coder.
func (r *Reader) head() {
	r.src.seekTo(r.starts[r.frame], r.starts[r.frame+1])
	r.crc, r.flags, r.lastX = r.src.uint32(), 0, 0
	if r.crc>>31 != 0 {
		r.flags = r.src.uint32()
		r.crc &= 1<<31 - 1
	}
	for c := range r.info.Channels {
		r.pred[c].reset()
		r.state[c] = newResiduals
	}
	r.rc.start(&r.src)
}

// run decodes the next samples of the frame into out, and returns how many
// each channel has. It returns io.EOF where the file ends before the frame
// does.
func (r *Reader) run() (int, error) {
	if r.pos == 0 {
		r.head()
	}
	n := r.next()
	if !r.damaged {
		r.damaged = !r.decode(n)
		switch {
		case r.src.err != nil:
			return 0, r.src.err
		case r.src.cut():
			return 0, io.EOF
		case !r.told && (r.pred[0].wrapped || r.info.Channels == 2 && r.pred[1].wrapped):
			if err := r.tellWide(); err != nil {
				return 0, err
			}
			return r.run()
		}
	}
	if r.damaged {
		for c := range r.info.Channels {
			clear(r.out[c][:n])
		}
	}
	r.pos += n
	return n, nil
}

// decode decodes the next n samples of each channel into out, and reports
// whether they could be: the range coder gave what a sound frame holds,
// and every sample is within its bits.
func (r *Reader) decode(n int) bool {
	a := r.out[0][:n]
	stereo := r.info.Channels == 2
	if !stereo && r.flags&leftSilent != 0 || r.flags&(leftSilent|rightSilent) == leftSilent|rightSilent {
		clear(a)
		clear(r.out[1])
		return true
	}
	old := r.info.Version < newCoder
	limit := int32(1) << (r.info.BitsPerSample - 1)
	if !stereo || r.flags&pseudoStereo != 0 {
		for i := range a {
			v, ok := r.rc.residual(&r.state[0], old)
			if !ok {
				return false
			}
			a[i] = r.pred[0].next(v, 0)
			if a[i] < -limit || a[i] >= limit {
				return false
			}
		}
		if stereo {
			copy(r.out[1], a)
		}
		return !r.src.over()
	}
	b := r.out[1][:n]
	for i := range a {
		vy, ok := r.rc.residual(&r.state[1], old)
		if !ok {
			return false
		}
		vx, ok := r.rc.residual(&r.state[0], old)
		if !ok {
			return false
		}
		y := r.pred[1].next(vy, r.lastX)
		x := r.pred[0].next(vx, y)
		r.lastX = x
		// x is the middle of the two channels, and y their difference.
		first := x - y/2
		second := first + y
		if first < -limit || first >= limit || second < -limit || second >= limit {
			return false
		}
		a[i], b[i] = first, second
	}
	return !r.src.over()
}

// tellWide finds which of two ways the file's filters were computed, once
// a sum of them passes 32 bits, as loud audio of 24 bits can make it: the
// SDK wraps it, but for a while, up to version 8.50, wrote files that
// don't. The checksum of the frame being read tells them apart. It goes
// back to where the frame was. After an error, as of a network folder's
// file closed while it read, it is asked again.
func (r *Reader) tellWide() (err error) {
	frame, pos := r.frame, r.pos
	r.told = true
	defer func() {
		if err != nil {
			r.told = false
			r.setWide(false)
		}
	}()
	for _, wide := range []bool{false, true} {
		r.setWide(wide)
		sound, err := r.sound(frame)
		if err != nil {
			return err
		}
		if sound {
			break
		}
		r.setWide(false) // damaged either way
	}
	r.start(frame)
	for r.pos < pos {
		if _, err := r.run(); err != nil {
			return err
		}
	}
	return nil
}

func (r *Reader) setWide(wide bool) {
	for c := range r.info.Channels {
		r.pred[c].setWide(wide)
	}
}

// sound decodes frame f whole, and reports whether its samples are those
// its checksum tells.
func (r *Reader) sound(f int) (bool, error) {
	r.start(f)
	var crc uint32
	width := r.info.BitsPerSample / 8
	b := make([]byte, 0, Run*r.info.Channels*width)
	for r.pos < r.size {
		n, err := r.run()
		if err == io.EOF {
			return false, nil
		}
		if err != nil || r.damaged {
			return false, err
		}
		b = b[:0]
		for i := range n {
			for c := range r.info.Channels {
				v := r.out[c][i]
				b = append(b, byte(v), byte(v>>8))
				if width == 3 {
					b = append(b, byte(v>>16))
				}
			}
		}
		crc = crc32.Update(crc, crc32.IEEETable, b)
	}
	return crc>>1 == r.crc, nil
}

// skipID3 returns the offset of what follows the ID3v2 tag at the start of
// r: 0 for a file without one.
func skipID3(r io.ReadSeeker) (int64, error) {
	var h [10]byte
	if err := readAt(r, 0, h[:]); err != nil {
		return 0, short(err)
	}
	if string(h[:3]) != "ID3" || h[6]|h[7]|h[8]|h[9] >= 0x80 {
		return 0, nil
	}
	size := int64(h[6])<<21 | int64(h[7])<<14 | int64(h[8])<<7 | int64(h[9])
	if h[5]&0x10 != 0 {
		size += 10 // a footer
	}
	return 10 + size, nil
}

// readAt reads len(b) bytes at offset off of r.
func readAt(r io.ReadSeeker, off int64, b []byte) error {
	if _, err := r.Seek(off, io.SeekStart); err != nil {
		return err
	}
	_, err := io.ReadFull(r, b)
	return err
}

// short words the error of a file that ends before its headers do.
func short(err error) error {
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return fmt.Errorf("%w: it ends within its headers", ErrFormat)
	}
	return err
}
