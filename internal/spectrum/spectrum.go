// Package spectrum tells what the audio of a file really holds (#1199): a
// FLAC, ALAC, Monkey's Audio, WAV or AIFF file isn't always lossless, as
// one made from an MP3 or an AAC file, or upsampled to look like hi-res,
// isn't, and its format, sample rate and bit depth tell nothing of it.
//
// It reads the whole audio of a file, at its own rate, mixed down to mono,
// and draws its spectrogram: time across, frequency up from 0 to half the
// sample rate, and loudness as colour, from -120 to 0 dB, each column the
// mean power of the 2048-point transforms of its stretch of time. From the
// spectrum averaged over the whole file, of 8192-point transforms half
// overlapping, the near-silent ones skipped, it finds where the audio
// stops: near half the sample rate, as a lossless recording's does, or at
// a sharp edge well below it with near silence above, as a lossy
// encoder's low-pass leaves, or at a gentle roll-off with hiss above, as
// an old analogue recording's. Of a 24-bit file, it finds whether the
// lowest bits of its samples are ever used.
package spectrum

import (
	"context"
	"image"
	"io"
	"math"
	"math/bits"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
)

const (
	// welchSize is the length of the transforms of the averaged spectrum:
	// at 44.1 kHz, bins 5.4 Hz apart.
	welchSize = 8192
	// drawSize is the length of the spectrogram's transforms.
	drawSize = 2048
	// quiet is the level, in dBFS, of a frame of the averaged spectrum too
	// quiet to count: a silence, or the tail of a fade.
	quiet = -60
	// Floor and Ceiling are the levels, in dB, of the spectrogram's
	// darkest colour and its brightest: 0 dB is a full-scale sine wave's.
	Floor, Ceiling = -120.0, 0.0
)

// Options are what Analyse draws, and how it tells how far it got.
type Options struct {
	// Width and Height are the spectrogram's size in pixels, at most:
	// its columns, which a shorter file has fewer of, and its rows.
	Width, Height int
	// Progress, when set, is told the share of the file read so far,
	// from 0 to 1, as it goes, when the file tells its length.
	Progress func(done float64)
}

// Result is what Analyse found of a file's audio.
type Result struct {
	// Format is what the file holds, as its headers tell.
	Format audio.Format
	// Rate is the rate its audio was read at: its own, which the
	// spectrogram reaches half of.
	Rate int
	// Length is how long the audio read lasts.
	Length time.Duration
	// Image is the spectrogram, the highest frequency at its top.
	Image *image.RGBA
	// Finding is what its averaged spectrum tells.
	Finding Finding
	// Bits tells, of a file of 17 to 24 bits a sample, held as integers
	// in one or two channels, how many of them its audio uses: fewer than
	// Format.BitDepth when its lowest bits are always zero. 0 when it
	// wasn't told, as of a lossy file, or a silent one.
	Bits int
}

// Lossless reports whether the file's codec keeps its audio whole: FLAC,
// ALAC, Monkey's Audio, or the PCM of a WAV or AIFF file. Only such a file
// is told of when its audio looks lossy: a lossy file's own cut-off is
// expected.
func (r Result) Lossless() bool {
	switch r.Format.Codec {
	case "FLAC", "ALAC", "APE", "PCM":
		return true
	}
	return false
}

// Analyse reads the whole audio of src, a file kept on a computer, as a
// deck plays it, and tells what it holds. It stops with ctx's error when
// ctx is done. Its errors are worded for the player.
func Analyse(ctx context.Context, src io.ReadSeeker, o Options) (Result, error) {
	s, err := audio.OpenSamples(src)
	if err != nil {
		return Result{}, err
	}
	f := s.Format()
	rate := f.SampleRate
	if rate <= 0 {
		rate = audio.Rate
	}
	a := NewAnalyser(rate, o.Width, o.Height)
	if !f.Float && f.BitDepth > 16 && f.BitDepth <= 24 && f.Channels <= 2 {
		a.CheckBits(f.BitDepth)
	}
	total := f.Duration.Seconds() * float64(rate)
	step := max(total/100, 1)
	next := step
	err = s.Read(func(pcm []float32, ch int) bool {
		if ctx.Err() != nil {
			return false
		}
		a.Write(pcm, ch)
		if o.Progress != nil && total > 0 && float64(a.written) >= next {
			o.Progress(min(float64(a.written)/total, 1))
			next = float64(a.written) + step
		}
		return true
	})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return Result{}, err
	}
	r := a.Result()
	r.Format = f
	return r, nil
}

// Analyser takes in the audio of a file and tells what it holds. Its
// methods are not safe for concurrent use.
type Analyser struct {
	rate    int
	written int64

	// welch transforms the frames of the averaged spectrum, of which
	// frame holds the samples so far, filled; power sums the power of
	// each bin over the loud frames, which loud counts.
	welch  *realFFT
	frame  []float64
	filled int
	power  []float64
	loud   int

	draw *drawing

	// bits is the bit depth whose samples' lowest bits are checked, 0 for
	// none, and used the bits set in any of them.
	bits int
	used uint64
}

// NewAnalyser returns an analyser of audio at rate, whose spectrogram is
// at most width columns of height rows.
func NewAnalyser(rate, width, height int) *Analyser {
	a := &Analyser{
		rate:  rate,
		frame: make([]float64, welchSize),
		power: make([]float64, welchSize/2+1),
		draw:  newDrawing(width, height),
	}
	a.welch = newRealFFT(welchSize, func(power []float64) {
		for k, p := range power {
			a.power[k] += p
		}
	})
	return a
}

// CheckBits has the analyser tell which of the bits of its samples, as
// integers of bits bits, are used, as Result.Bits tells.
func (a *Analyser) CheckBits(bits int) { a.bits = bits }

// Write takes in the next frames of the audio, of ch channels
// interleaved, which it mixes down to mono.
func (a *Analyser) Write(pcm []float32, ch int) {
	if ch < 1 {
		return
	}
	if a.bits > 0 {
		scale := math.Ldexp(1, a.bits-1)
		for _, v := range pcm {
			a.used |= uint64(int64(math.Round(float64(v) * scale)))
		}
	}
	scale := 1 / float64(ch)
	for i := 0; i+ch <= len(pcm); i += ch {
		var x float64
		for _, v := range pcm[i : i+ch] {
			x += float64(v)
		}
		x *= scale
		a.frame[a.filled] = x
		a.filled++
		if a.filled == welchSize {
			a.addFrame()
		}
		a.draw.add(x)
	}
	a.written += int64(len(pcm) / ch)
}

// addFrame adds the frame to the averaged spectrum, unless it's too quiet,
// and keeps its second half as the first of the next.
func (a *Analyser) addFrame() {
	var sum float64
	for _, x := range a.frame {
		sum += x * x
	}
	if decibels(sum/welchSize) >= quiet {
		a.loud++
		a.welch.add(a.frame)
	}
	copy(a.frame, a.frame[welchSize/2:])
	a.filled = welchSize / 2
}

// Result tells what the audio taken in so far holds.
func (a *Analyser) Result() Result {
	r := Result{Rate: a.rate, Length: time.Duration(float64(a.written) / float64(a.rate) * float64(time.Second))}
	r.Image = a.draw.image()
	a.welch.flush()
	// The loud frames, half overlapping, last half as long as they hold.
	loud := time.Duration(float64(a.loud*welchSize/2) / float64(a.rate) * float64(time.Second))
	r.Finding = find(a.levels(), a.rate, loud)
	if a.bits > 0 && a.used != 0 {
		r.Bits = a.bits - min(bits.TrailingZeros64(a.used), a.bits)
	}
	return r
}

// levels are the averaged spectrum's levels, in dB, a full-scale sine
// wave's at 0, each bin's smoothed over about 200 Hz: nil without a loud
// frame.
func (a *Analyser) levels() []float64 {
	if a.loud == 0 {
		return nil
	}
	n := len(a.power)
	half := max(1, int(100/(float64(a.rate)/welchSize)+0.5))
	// Running sums, for the mean power of each bin's neighbours.
	sums := make([]float64, n+1)
	for k, p := range a.power {
		sums[k+1] = sums[k] + p
	}
	ref := float64(a.loud) * fullScale(welchSize)
	out := make([]float64, n)
	for k := range out {
		lo, hi := max(0, k-half), min(n, k+half+1)
		out[k] = decibels((sums[hi] - sums[lo]) / float64(hi-lo) / ref)
	}
	return out
}

// fullScale is the power of the bin of a full-scale sine wave of a
// transform of n points under its Hann window, whose gain is a half.
func fullScale(n int) float64 {
	a := float64(n) / 4
	return a * a
}

// decibels is a power's level in dB: -200 for none.
func decibels(p float64) float64 {
	if p <= 1e-20 {
		return -200
	}
	return 10 * math.Log10(p)
}
