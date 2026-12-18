package sharevideo

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"time"
)

// fade is how long each stretch fades in and out, so that the joins of
// stretches cut from apart don't click.
const fade = 10 * time.Millisecond

// Source is the audio of a song, read a stretch at a time with its
// channels apart at the rate given to WriteAudio, as audio.Stretches reads
// it.
type Source interface {
	Channels() int
	ReadChannels(from, to time.Duration, fn func(pcm []float32, ch int)) error
}

// WriteAudio writes the stretches of src, back to back, to w as a WAV of
// 32-bit floats at rate: each faded in and out over fade, and as long as
// the timeline has it, with silence where the song ends first, so that the
// audio keeps time with the lines lit.
func WriteAudio(w io.WriteSeeker, src Source, rate int, stretches []Stretch) error {
	ch := src.Channels()
	if ch <= 0 {
		return errors.New("sharevideo: audio of no channels")
	}
	out := &wavWriter{w: w, rate: rate, ch: ch}
	if err := out.header(); err != nil {
		return err
	}
	ramp := int64(math.Round(fade.Seconds() * float64(rate)))
	for _, s := range stretches {
		total := framesOf(s.To-s.From, rate)
		var at int64 // the frames of the stretch written
		var werr error
		err := src.ReadChannels(s.From, s.To, func(pcm []float32, c int) {
			if werr != nil || c != ch || at >= total {
				return
			}
			n := min(int64(len(pcm)/ch), total-at)
			buf := out.scratch(int(n) * ch)
			copy(buf, pcm[:int(n)*ch])
			for f := range n {
				g := gain(at+f, total, ramp)
				if g == 1 {
					continue
				}
				for k := range ch {
					buf[int(f)*ch+k] *= g
				}
			}
			at += n
			werr = out.write(buf)
		})
		if err == nil {
			err = werr
		}
		if err != nil {
			return err
		}
		if at < total {
			if err := out.write(make([]float32, int(total-at)*ch)); err != nil {
				return err
			}
		}
	}
	return out.close()
}

// gain is the gain of frame f of a stretch of total frames, faded in and
// out over ramp frames.
func gain(f, total, ramp int64) float32 {
	if ramp <= 0 {
		return 1
	}
	g := float32(1)
	if f < ramp {
		g = float32(f) / float32(ramp)
	}
	if left := total - 1 - f; left < ramp {
		g = min(g, float32(left)/float32(ramp))
	}
	return g
}

// framesOf is how many frames at rate d lasts.
func framesOf(d time.Duration, rate int) int64 {
	return int64(math.Round(d.Seconds() * float64(rate)))
}

// wavWriter writes a WAV of 32-bit floats, whose sizes it sets once all is
// written.
type wavWriter struct {
	w        io.WriteSeeker
	rate, ch int
	data     int64 // bytes of samples written
	buf      []float32
	bytes    []byte
}

const wavHeader = 58

func (o *wavWriter) header() error {
	h := make([]byte, wavHeader)
	copy(h, "RIFF")
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 18)
	binary.LittleEndian.PutUint16(h[20:], 3) // IEEE floats
	binary.LittleEndian.PutUint16(h[22:], uint16(o.ch))
	binary.LittleEndian.PutUint32(h[24:], uint32(o.rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(o.rate*o.ch*4))
	binary.LittleEndian.PutUint16(h[32:], uint16(o.ch*4))
	binary.LittleEndian.PutUint16(h[34:], 32)
	copy(h[38:], "fact")
	binary.LittleEndian.PutUint32(h[42:], 4)
	copy(h[50:], "data")
	_, err := o.w.Write(h)
	return err
}

// scratch returns a buffer of n samples, which the next scratch reuses.
func (o *wavWriter) scratch(n int) []float32 {
	if cap(o.buf) < n {
		o.buf = make([]float32, n)
	}
	return o.buf[:n]
}

func (o *wavWriter) write(pcm []float32) error {
	if cap(o.bytes) < 4*len(pcm) {
		o.bytes = make([]byte, 4*len(pcm))
	}
	b := o.bytes[:4*len(pcm)]
	for i, v := range pcm {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	o.data += int64(len(b))
	_, err := o.w.Write(b)
	return err
}

// close sets the sizes in the header.
func (o *wavWriter) close() error {
	if o.data > math.MaxUint32-wavHeader {
		return errors.New("sharevideo: audio too long for a WAV")
	}
	put := func(at int64, v uint32) error {
		if _, err := o.w.Seek(at, io.SeekStart); err != nil {
			return err
		}
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		_, err := o.w.Write(b[:])
		return err
	}
	if err := put(4, uint32(wavHeader-8+o.data)); err != nil {
		return err
	}
	if err := put(46, uint32(o.data/int64(4*o.ch))); err != nil {
		return err
	}
	if err := put(54, uint32(o.data)); err != nil {
		return err
	}
	_, err := o.w.Seek(0, io.SeekEnd)
	return err
}
