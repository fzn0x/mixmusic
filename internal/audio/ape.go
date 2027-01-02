package audio

import (
	"io"

	"github.com/fzn0x/mixmusic/ape"
)

// apeCodec decodes the Monkey's Audio of a file kept on a computer.
type apeCodec struct {
	r   *ape.Reader
	pcm []float32
}

// openAPE returns the track of a Monkey's Audio file. Its errors are
// worded for the player.
func openAPE(src io.ReadSeeker) (track, timing, error) {
	r, err := ape.NewReader(src)
	if err != nil {
		return nil, timing{}, readError(err)
	}
	i := r.Info()
	return newPCMTrack(&apeCodec{r: r}, i.SampleRate, i.Channels, timing{total: i.Duration()})
}

func (c *apeCodec) seek(f int64) (int64, error) { return c.r.SeekSample(f) }

func (c *apeCodec) read() ([]float32, error) {
	s, err := c.r.Read()
	if err != nil {
		return nil, err
	}
	scale := 1 / float32(int64(1)<<(c.r.Info().BitsPerSample-1))
	c.pcm = grow(c.pcm, len(s)*len(s[0]))
	for k, samples := range s {
		for i, v := range samples {
			c.pcm[i*len(s)+k] = float32(v) * scale
		}
	}
	return c.pcm, nil
}

// monkeys reports whether b, 4 bytes, starts a Monkey's Audio file: of
// whole numbers, or of floats, which ape tells apart.
func monkeys(b []byte) bool { return string(b) == "MAC " || string(b) == "MACF" }
