package audio

import (
	"fmt"
	"math"

	"github.com/fzn0x/mixmusic/alac"
	"github.com/fzn0x/mixmusic/mp4"
)

// alacFrames decodes the Apple Lossless of an MP4 track, as an M4A file
// kept on a computer holds it, for mp4Track: in stereo, a mono stream's
// in both channels, and one of more channels mixed down as FLAC's are.
type alacFrames struct {
	dec *alac.Decoder
	// bits is the bits of a sample, and mix the mix into stereo of more
	// than two channels.
	bits int
	mix  *[2][8]float32
}

// openALAC returns the ALAC track of r.
func openALAC(r *mp4.Reader, t mp4.Track) (track, timing, error) {
	cfg, err := alac.ParseConfig(t.Config)
	if err != nil {
		return nil, timing{}, fmt.Errorf("%w (%v)", errUnsupported, err)
	}
	dec, err := alac.NewDecoder(cfg)
	if err != nil {
		return nil, timing{}, fmt.Errorf("%w (%v)", errUnsupported, err)
	}
	f := &alacFrames{dec: dec, bits: cfg.BitDepth}
	if cfg.Channels > 2 {
		f.mix = alacDownmix(cfg.Channels)
	}
	// A packet decodes on its own: the decoding after a seek starts 50 ms
	// before its target only for the converter to settle, as a FLAC
	// file's does.
	return newMP4Track(r, t, f, nil, cfg.SampleRate, 2, cfg.FrameLength, cfg.SampleRate/20)
}

func (f *alacFrames) Decode(frame []byte, pcm []float32) (int, error) {
	s, err := f.dec.Decode(frame)
	if err != nil {
		return 0, err
	}
	n := len(s[0])
	scale := float32(math.Ldexp(1, 1-f.bits))
	switch len(s) {
	case 1:
		for i, v := range s[0] {
			x := float32(v) * scale
			pcm[2*i], pcm[2*i+1] = x, x
		}
	case 2:
		for i := range n {
			pcm[2*i], pcm[2*i+1] = float32(s[0][i])*scale, float32(s[1][i])*scale
		}
	default:
		m := f.mix
		for i := range n {
			var l, r float32
			for c := range s {
				v := float32(s[c][i]) * scale
				l += m[0][c] * v
				r += m[1][c] * v
			}
			pcm[2*i], pcm[2*i+1] = l, r
		}
	}
	return n, nil
}

// Reset does nothing: no state carries from a packet to the next.
func (f *alacFrames) Reset() {}

// alacDownmix returns the mix into stereo of n channels, from 3 to 8, in
// the order alac gives them: FLAC's, as downmixOf mixes them, but for
// 4.0, L R C Cs, and 6.1, L R C LFE Ls Rs Cs, whose back center mixes into
// both sides, as downmixOf's 6.1 does.
func alacDownmix(n int) *[2][8]float32 {
	const h = math.Sqrt2 / 2
	var m [2][8]float32
	set := func(c int, l, r float32) { m[0][c], m[1][c] = l, r }
	switch n {
	case 4:
		set(0, 1, 0)
		set(1, 0, 1)
		set(2, h, h)
		set(3, h/2, h/2)
	case 7:
		set(0, 1, 0)
		set(1, 0, 1)
		set(2, h, h)
		set(4, h, 0)
		set(5, 0, h)
		set(6, h/2, h/2)
	default:
		return downmixOf(n)
	}
	return scaled(m)
}
