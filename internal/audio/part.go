package audio

import (
	"fmt"
	"io"
	"math"
	"time"
)

// Parted is a Source whose track is a part of its file, as a track of an
// album kept as one file is, whose cue sheet tells where it starts and
// ends: a deck plays the part as a file of its own, with its length, and
// seeks in it alone. FLAC and WAV files play so; the others play whole.
type Parted interface {
	// Part returns where in the file the track starts and ends: an end of
	// 0 is the file's end, and a start and an end of 0 the whole file.
	Part() (from, to time.Duration)
}

// partOf returns the part of its file src plays, 0 and 0 for all of it.
func partOf(src io.ReadSeeker) (from, to time.Duration) {
	if d, ok := src.(onDisk); ok {
		src = d.ReadSeeker
	}
	if p, ok := src.(Parted); ok {
		return p.Part()
	}
	return 0, 0
}

// newFileTrack is newPCMTrack of the whole file src that codec decodes, of
// total, or of the part of it that src plays. The part starts and ends at
// samples of the file, so that it goes on into the next as the file does.
func newFileTrack(src io.ReadSeeker, codec pcmCodec, rate, in int, total time.Duration) (track, timing, error) {
	from, to := partOf(src)
	if from <= 0 && to <= 0 || rate <= 0 || in <= 0 {
		return newPCMTrack(codec, rate, in, timing{total: total})
	}
	if to <= 0 || total > 0 && to > total {
		to = total
	}
	if to > 0 && from >= to {
		// The file isn't the one the sheet was of.
		return nil, timing{}, fmt.Errorf("%w (it ends before the track starts)", errFile)
	}
	c := &partCodec{pcmCodec: codec, ch: in, from: framesAt(from, int64(rate)), to: math.MaxInt64}
	tm := timing{}
	if to > 0 {
		c.to, tm.total = framesAt(to, int64(rate)), to-from
	}
	return newPCMTrack(c, rate, in, tm)
}

// partCodec decodes the frames from from to to of the file of a codec, as
// a file of their own, which starts at frame 0.
type partCodec struct {
	pcmCodec
	ch       int // the codec's channels
	from, to int64
	// at is the frame of the file that the packet the codec reads next
	// starts at.
	at int64
}

func (c *partCodec) seek(f int64) (int64, error) {
	target := c.to
	if f < c.to-c.from {
		target = c.from + max(0, f)
	}
	first, err := c.pcmCodec.seek(target)
	if err != nil {
		return 0, err
	}
	c.at = first
	// What the packet holds from before the part, read passes over.
	return max(first, c.from) - c.from, nil
}

func (c *partCodec) read() ([]float32, error) {
	for c.at < c.to {
		pcm, err := c.pcmCodec.read()
		if err != nil {
			return nil, err
		}
		n := int64(len(pcm) / c.ch)
		a, b := max(0, c.from-c.at), min(n, c.to-c.at)
		c.at += n
		if a < b {
			return pcm[a*int64(c.ch) : b*int64(c.ch)], nil
		}
	}
	return nil, io.EOF
}
