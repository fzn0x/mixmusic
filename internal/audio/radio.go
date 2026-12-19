package audio

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/hajimehoshi/go-mp3"
)

// Radio is a Source that is the stream of a radio station (#924): it plays
// on as it comes, with no length, and can't seek but within a window it
// keeps of what it read. The codecs of a station's stream are those of
// files, MP3, Ogg Opus and Vorbis, and AAC and HE-AAC in ADTS frames, read
// as they arrive.
//
// A stream that dropped and connected again goes on with the bytes of the
// new connection, which a codec doesn't read as the old one's: Restarts
// tells where each starts, and no Read returns bytes from both sides of
// one.
type Radio interface {
	Source
	// Live is true: it marks the Source as a radio station's.
	Live() bool
	// Pos is where the next Read reads, in the stream's bytes.
	Pos() int64
	// Announce tells the stream what a new stream of it says is on air, as
	// the comments of an Ogg stream do, which have no ICY metadata beside
	// them: "" says nothing.
	Announce(title string)
	// Restarts returns the offsets where the bytes of a connection made
	// after a drop start, in order.
	Restarts() []int64
}

// openRadio returns the track of a radio station's stream, by what it
// starts with: Ogg, or a frame of MP3 or ADTS, at the start or past some
// bytes that are none, as a station sends from where it is.
func openRadio(src Radio) (track, timing, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, timing{}, readError(err)
	}
	var head [4]byte
	n, err := io.ReadFull(src, head[:])
	if err != nil && n == 0 {
		return nil, timing{}, readError(err)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, timing{}, readError(err)
	}
	if string(head[:]) == "OggS" {
		return openChained(src, func(seg io.ReadSeeker) (track, timing, error) {
			return openOggAs(seg, true, func(title string) {
				if title != "" {
					src.Announce(title)
				}
			})
		})
	}
	_, kind, ok := firstFrame(src, 0)
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, timing{}, readError(err)
	}
	switch {
	case ok && kind == mp3File:
		return openChained(src, openMP3At)
	case ok && kind == packedAudio:
		// ADTS frames come with no container, and the track passes over
		// what isn't one, as at a new connection.
		return openPackedAs(src, true)
	}
	return nil, timing{}, fmt.Errorf("%w (the stream is none of MP3, Ogg or AAC in ADTS frames)", errUnsupported)
}

// segment is a stream from where a connection's bytes start to where the
// next connection's do: a codec reads each connection as a stream of its
// own. Its offsets are from its start.
type segment struct {
	src   Radio
	start int64
}

// end returns where the segment ends, once the stream connected again.
func (s *segment) end() (int64, bool) {
	for _, at := range s.src.Restarts() {
		if at > s.start {
			return at, true
		}
	}
	return 0, false
}

func (s *segment) Read(p []byte) (int, error) {
	at := s.src.Pos()
	if end, ok := s.end(); ok && at >= end {
		return 0, io.EOF
	}
	n, err := s.src.Read(p)
	// The read waited for the stream to connect again, and gave the new
	// connection's first bytes: they are the next segment's.
	if end, ok := s.end(); ok && at >= end {
		if _, serr := s.src.Seek(at, io.SeekStart); serr != nil {
			return 0, serr
		}
		return 0, io.EOF
	}
	return n, err
}

func (s *segment) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart {
		offset += s.start
	}
	n, err := s.src.Seek(offset, whence)
	return n - s.start, err
}

// readOnly hides the Seek of a reader, for a decoder that would find the
// length of what it reads with it.
type readOnly struct{ io.Reader }

// openChained returns the track of the stream's first segment, which goes
// on in the next as the stream connects again.
func openChained(src Radio, open func(io.ReadSeeker) (track, timing, error)) (track, timing, error) {
	c := &chained{src: src, open: open}
	tm, err := c.reopen(0)
	if err != nil {
		return nil, timing{}, err
	}
	return c, tm, nil
}

// chained is the track of a radio station's stream, which a drop breaks
// into segments, each read as a stream of its own, with headers.
type chained struct {
	src  Radio
	open func(io.ReadSeeker) (track, timing, error)
	cur  track
	// from is where the segment the track reads starts, and rate the rate
	// retune asked for, 0 for none.
	from int64
	rate int
}

// reopen opens the track of the segment that starts at from.
func (c *chained) reopen(from int64) (timing, error) {
	seg := &segment{src: c.src, start: from}
	if _, err := seg.Seek(0, io.SeekStart); err != nil {
		return timing{}, readError(err)
	}
	tr, tm, err := c.open(seg)
	if err != nil {
		return timing{}, err
	}
	if c.rate != 0 {
		if err := tr.retune(c.rate); err != nil {
			return timing{}, err
		}
	}
	c.cur, c.from = tr, from
	tm.live = true
	return tm, nil
}

// next is where the segment after the one read starts, if the stream
// connected again.
func (c *chained) next() (int64, bool) {
	seg := &segment{src: c.src, start: c.from}
	return seg.end()
}

func (c *chained) channels() int { return c.cur.channels() }

// seek does nothing: a live stream plays on from where it is.
func (c *chained) seek(time.Duration) error { return nil }

// chainer is a track that tells where a stream chained after its own
// starts, as an Ogg stream's does once it ended: its offset from where the
// track's segment starts.
type chainer interface{ chainAt() (int64, bool) }

func (c *chained) read() error {
	for {
		err := c.cur.read()
		if err == nil {
			return nil
		}
		// A station's mount of Ogg streams chains one for each song, in the
		// same connection: the next starts where this one ended.
		if ch, ok := c.cur.(chainer); ok {
			if off, ok := ch.chainAt(); ok && errors.Is(err, io.EOF) {
				// Whether another stream comes is told by its first byte,
				// which a live stream waits for: the end of a stream that
				// ended is the track's.
				if err := c.await(c.from + off); err != nil {
					return err
				}
				if rerr := c.advance(c.from + off); rerr != nil {
					return rerr
				}
				continue
			}
		}
		// The segment ended, whether its last packet was cut short or not:
		// the stream goes on in the next, once it connected, which a
		// drop's end waits for.
		at, ok := c.next()
		if !ok || c.src.Pos() < at {
			return err
		}
		if rerr := c.advance(at); rerr != nil {
			return rerr
		}
	}
}

// advance opens the track of the stream that starts at at. A connection
// that dropped inside the headers of the stream chained there has nothing to
// open: the stream goes on in the next connection, the one after at.
func (c *chained) advance(at int64) error {
	for {
		_, err := c.reopen(at)
		if err == nil {
			return nil
		}
		var next int64
		found := false
		for _, r := range c.src.Restarts() {
			if r > at {
				next, found = r, true
				break
			}
		}
		if !found {
			return err
		}
		at = next
	}
}

// await waits for the byte at offset at of the stream, which is where the
// next of a chain starts, and leaves the reader there: io.EOF when the
// stream ends before.
func (c *chained) await(at int64) error {
	if _, err := c.src.Seek(at, io.SeekStart); err != nil {
		return err
	}
	var b [1]byte
	if _, err := io.ReadFull(c.src, b[:]); err != nil {
		return err
	}
	_, err := c.src.Seek(at, io.SeekStart)
	return err
}

func (c *chained) decode() (decoded, error) { return c.cur.decode() }

func (c *chained) end() []float32 { return c.cur.end() }

func (c *chained) retune(rate int) error {
	c.rate = rate
	return c.cur.retune(rate)
}

// openMP3At returns the track of the MP3 stream seg starts, from its first
// frame on, with go-mp3, which reads it without finding where it ends.
func openMP3At(seg io.ReadSeeker) (track, timing, error) {
	off, kind, ok := firstFrame(seg, 0)
	if !ok || kind != mp3File {
		return nil, timing{}, fmt.Errorf("%w: no frame", errMP3)
	}
	if _, err := seg.Seek(off, io.SeekStart); err != nil {
		return nil, timing{}, readError(err)
	}
	var d *mp3.Decoder
	err := guard(func() (err error) {
		d, err = mp3.NewDecoder(readOnly{seg})
		return err
	})
	if err == io.EOF {
		err = fmt.Errorf("%w: no frames", errMP3)
	}
	if err != nil {
		return nil, timing{}, readError(err)
	}
	rate := d.SampleRate()
	if rate <= 0 {
		return nil, timing{}, fmt.Errorf("%w (%v)", errUnsupported, errMP3)
	}
	c := &mp3Codec{d: d, buf: make([]byte, mp3Bytes)}
	return newPCMTrack(liveCodec{c}, rate, 2, timing{live: true})
}

// liveCodec is a pcmCodec of a live stream, which has no place to seek to.
type liveCodec struct{ pcmCodec }

func (liveCodec) seek(int64) (int64, error) { return 0, nil }
