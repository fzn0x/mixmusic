// Package automix measures the ends of songs and plans how one blends into
// the next (#551): where a song's sound starts and ends, past the silence
// at either end, its tempo, its beats and downbeats, and its key, and from
// those, where a crossfade starts and ends, where the next song comes in,
// and whether it comes in on the beat, at the tempo of the one ending.
//
// It all runs on the computer, in Go, with no model and nothing native:
// the audio given, mixed down to mono, is taken down to an envelope as it
// comes, a few hundred kilobytes for a minute of audio, never kept whole.
// The levels of the envelope tell the silence; its onsets, the rises of
// three bands' energies, tell the beats, by the tempo whose multiples they
// repeat at most, and a beat tracker that follows them (D. P. W. Ellis,
// "Beat tracking by dynamic programming", Journal of New Music Research,
// 2007); its pitch classes tell the key, by the profiles of C. L.
// Krumhansl and E. J. Kessler (1982).
package automix

import (
	"math"
	"time"

	"github.com/fzn0x/mixmusic/internal/fft"
)

const (
	// lowRate is about the rate the onsets and the pitch classes are
	// measured at: the audio is taken down to it, past a low-pass.
	lowRate = 12000
	// hop is the time between two frames of the onsets.
	hop = 4 * time.Millisecond
	// levelHop is the time between two levels.
	levelHop = 10 * time.Millisecond
	// chromaSize is the length of the transform the pitch classes are
	// measured with, at lowRate: about 0.34 s, fine enough to tell the
	// semitones apart from 55 Hz up.
	chromaSize = 4096
	// onsetGain sets how the energies of the bands are compressed before
	// their rises are taken: a quiet passage's rises count, near silence's
	// noise doesn't.
	onsetGain = 1e4
)

// Meter takes in a stretch of a song's audio, mixed down to mono, and
// keeps its envelope: its levels, its onsets and its pitch classes. Its
// methods are not safe for concurrent use.
type Meter struct {
	rate   int
	from   time.Duration
	factor int     // the audio's samples a sample at the low rate takes
	low    float64 // the low rate

	// written is how many samples of the audio it took in.
	written int64
	// The level of the levelHop under way: its samples' sum of squares.
	levelSum  float64
	levelN    int
	levelSize int
	levels    []float32 // in dBFS, a levelHop each

	// alias is the low-pass before the audio is taken down, and decimated
	// the sum of the samples of the low-rate sample under way.
	alias     biquad
	decimated float64
	decN      int

	// The bands, their energies smoothed and the compressed energies of
	// the last two frames, which an onset compares.
	bands   [3]biquad
	energy  [3]float64
	decay   [3]float64
	last    [2][3]float64
	hopN    int
	hopSize int
	onsets  []float32 // the rise of the bands' energies, a frame a hop
	lows    []float32 // the rise of the lowest band's alone, as kicks make

	// The pitch classes: the samples of the transform under way, and the
	// sum of the frames' pitch classes, each frame's of a total of 1.
	chromaBuf  []float64
	chroma     [12]float64
	pitchClass []int8 // of each bin of the transform: -1 out of range
	fft        *fft.FFT
}

// NewMeter returns a meter of audio at rate, mixed down to mono, whose
// first sample is at time from of the song.
func NewMeter(rate int, from time.Duration) *Meter {
	factor := max(1, int(math.Round(float64(rate)/lowRate)))
	low := float64(rate) / float64(factor)
	m := &Meter{
		rate:      rate,
		from:      from,
		factor:    factor,
		low:       low,
		levelSize: max(1, int(float64(rate)*levelHop.Seconds())),
		hopSize:   max(1, int(math.Round(low*hop.Seconds()))),
		fft:       fft.New(chromaSize),
	}
	m.alias.lowPass(0.4*low, float64(rate))
	m.bands[0].lowPass(150, low)
	m.bands[1].bandPass(600, 0.7, low)
	m.bands[2].highPass(2500, low)
	// The low band's energy rings longer, so it is smoothed longer.
	for i, tau := range [3]float64{0.010, 0.005, 0.005} {
		m.decay[i] = 1 - math.Exp(-1/(tau*low))
	}
	m.pitchClass = make([]int8, chromaSize/2)
	for i := range m.pitchClass {
		m.pitchClass[i] = -1
		hz := float64(i) * low / chromaSize
		if hz < 55 || hz > 1760 {
			continue
		}
		semitones := int(math.Round(12 * math.Log2(hz/440)))
		m.pitchClass[i] = int8(((semitones+9)%12 + 12) % 12) // A is 9, C 0
	}
	return m
}

// Write takes in the next samples of the audio.
func (m *Meter) Write(mono []float32) {
	for _, v := range mono {
		x := float64(v)
		m.levelSum += x * x
		m.levelN++
		if m.levelN == m.levelSize {
			m.levels = append(m.levels, float32(decibels(m.levelSum/float64(m.levelN))))
			m.levelSum, m.levelN = 0, 0
		}
		m.decimated += m.alias.next(x)
		m.decN++
		if m.decN == m.factor {
			m.lowSample(m.decimated / float64(m.factor))
			m.decimated, m.decN = 0, 0
		}
	}
	m.written += int64(len(mono))
}

// lowSample takes in a sample at the low rate.
func (m *Meter) lowSample(x float64) {
	for i := range m.bands {
		y := m.bands[i].next(x)
		m.energy[i] += m.decay[i] * (y*y - m.energy[i])
	}
	m.hopN++
	if m.hopN == m.hopSize {
		m.hopN = 0
		var rise float64
		var now [3]float64
		for i, e := range m.energy {
			now[i] = math.Log1p(onsetGain * e)
			// Against the frame before the last: a rise spread over two
			// frames counts whole.
			rise += max(0, now[i]-m.last[0][i])
		}
		m.onsets = append(m.onsets, float32(rise))
		m.lows = append(m.lows, float32(max(0, now[0]-m.last[0][0])))
		m.last[0], m.last[1] = m.last[1], now
	}
	m.chromaBuf = append(m.chromaBuf, x)
	if len(m.chromaBuf) == chromaSize {
		m.addChroma()
		m.chromaBuf = m.chromaBuf[:0]
	}
}

// addChroma adds the pitch classes of the samples of chromaBuf, of a
// total of 1, unless they're near silence.
func (m *Meter) addChroma() {
	re, im := m.fft.Re, m.fft.Im
	for i, x := range m.chromaBuf {
		re[i] = x * m.fft.Window[i]
		im[i] = 0
	}
	m.fft.Transform()
	var frame [12]float64
	var total float64
	for i, pc := range m.pitchClass {
		if pc < 0 {
			continue
		}
		mag := math.Hypot(re[i], im[i])
		frame[pc] += mag
		total += mag
	}
	if total < 1e-3 {
		return
	}
	for i := range frame {
		m.chroma[i] += frame[i] / total
	}
}

// Length returns the time of audio the meter took in.
func (m *Meter) Length() time.Duration {
	return time.Duration(float64(m.written) / float64(m.rate) * float64(time.Second))
}

// decibels returns the level of a mean square, in dBFS: -120 for silence.
func decibels(meanSquare float64) float64 {
	return 10 * math.Log10(meanSquare+1e-12)
}

// biquad is a second-order filter of one channel, as Robert
// Bristow-Johnson's Audio EQ Cookbook makes them.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

func (f *biquad) set(b0, b1, b2, a0, a1, a2 float64) {
	f.b0, f.b1, f.b2, f.a1, f.a2 = b0/a0, b1/a0, b2/a0, a1/a0, a2/a0
}

func (f *biquad) lowPass(hz, rate float64) {
	w := 2 * math.Pi * hz / rate
	alpha := math.Sin(w) / math.Sqrt2 // a Q of 1/√2
	k := math.Cos(w)
	f.set((1-k)/2, 1-k, (1-k)/2, 1+alpha, -2*k, 1-alpha)
}

func (f *biquad) highPass(hz, rate float64) {
	w := 2 * math.Pi * hz / rate
	alpha := math.Sin(w) / math.Sqrt2
	k := math.Cos(w)
	f.set((1+k)/2, -(1 + k), (1+k)/2, 1+alpha, -2*k, 1-alpha)
}

func (f *biquad) bandPass(hz, q, rate float64) {
	w := 2 * math.Pi * hz / rate
	alpha := math.Sin(w) / (2 * q)
	k := math.Cos(w)
	f.set(alpha, 0, -alpha, 1+alpha, -2*k, 1-alpha)
}

// next filters the next sample.
func (f *biquad) next(x float64) float64 {
	y := f.b0*x + f.b1*f.x1 + f.b2*f.x2 - f.a1*f.y1 - f.a2*f.y2
	f.x2, f.x1 = f.x1, x
	f.y2, f.y1 = f.y1, y
	return y
}
