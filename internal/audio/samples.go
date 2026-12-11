package audio

import (
	"io"
	"math"
)

// Samples reads the whole audio of a file kept on a computer, to analyse
// it rather than play it: what Track info's spectrogram draws, and what it
// finds the audio really holds (#1199). It decodes with a deck's decoders,
// but converts nothing: its frames come at the file's own rate, so that a
// 96 kHz file shows what it holds up to 48 kHz, and those of a mono or
// stereo file as the file holds them, so that the lowest bits of a 24-bit
// file's samples can be told. Its methods are not safe for concurrent use.
type Samples struct {
	tr     track
	tm     timing
	format Format
	rate   int64
}

// OpenSamples reads the headers of a file kept on a computer, as Inspect
// does: any file a deck plays, but a live stream. Its errors wrap
// ErrCantPlay, in the words of the player.
func OpenSamples(src io.ReadSeeker) (*Samples, error) {
	tr, tm, err := openTrack(onDisk{src})
	if err != nil {
		return nil, cantPlay(err)
	}
	if tm.live {
		return nil, cantPlay(errUnsupported)
	}
	f := describe(tr)
	f.Duration = max(0, tm.total-tm.delay)
	// Opus decodes at Rate, which describe tells; the others at their
	// own rate once the track converts to it, which passes their frames
	// as they are.
	rate := Rate
	if f.SampleRate > 0 && f.SampleRate != Rate {
		if err := tr.retune(f.SampleRate); err != nil {
			return nil, cantPlay(err)
		}
		rate = f.SampleRate
	}
	if err := tr.seek(0); err != nil {
		return nil, cantPlay(fileError(err))
	}
	return &Samples{tr: tr, tm: tm, format: f, rate: int64(rate)}, nil
}

// Format is what the file holds, as Inspect tells it. Its frames come at
// its SampleRate, or at Rate where it tells none.
func (s *Samples) Format() Format { return s.format }

// Read decodes the audio from its start to its end, as a deck plays it,
// without the codec's delay and the padding after, and gives fn its
// frames as they come, a packet's worth at a time, of ch channels
// interleaved, until fn returns false: fn must not keep the slice. A mono
// file's frames come in both of two channels, and those of more than two
// mixed down to stereo, but for 5.1 surround of AC-3 or E-AC-3, which
// comes in its 6. Its errors are worded for the player.
func (s *Samples) Read(fn func(pcm []float32, ch int) bool) error {
	ch := s.tr.channels()
	// next is the frame of the stream, codec delay included, of the next
	// frame decoded, once known, as Stretches counts them; the frames
	// from skip to end play.
	next, skip, end := int64(-1), framesAt(s.tm.delay, s.rate), int64(math.MaxInt64)
	if s.tm.total > s.tm.delay {
		end = framesAt(s.tm.total, s.rate)
	}
	give := func(pcm []float32, a, b int64) bool {
		if next < skip {
			a = max(a, min(skip-next, b))
		}
		b = min(b, max(a, end-next))
		next += int64(len(pcm) / ch)
		if a < b && !fn(pcm[int64(ch)*a:int64(ch)*b], ch) {
			return false
		}
		return next < end
	}
	for {
		err := s.tr.read()
		if err == io.EOF {
			if pcm := s.tr.end(); len(pcm) > 0 && next >= 0 {
				give(pcm, 0, int64(len(pcm)/ch))
			}
			return nil
		}
		if err != nil {
			return fileError(err)
		}
		p, err := s.tr.decode()
		if err != nil {
			return err
		}
		if next < 0 {
			next = p.at
		}
		if !give(p.pcm, int64(p.from), int64(p.to)) {
			return nil
		}
	}
}

// fileError is readError of a file on this computer, which tells it can't
// be read where a stream's tells the network failed.
func fileError(err error) error {
	if err = readError(err); err == errNetwork {
		return errFile
	}
	return err
}
