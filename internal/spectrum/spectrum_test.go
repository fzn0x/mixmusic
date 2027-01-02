package spectrum

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"testing"
	"time"
)

// cutoffMP3 is four seconds of pink noise, mono at 44.1 kHz, in an MP3 file
// whose encoder cut it at 15.1 kHz, as one of 96 kbit/s does, made with
//
//	ffmpeg -fflags +bitexact -f lavfi -i anoisesrc=color=pink:amplitude=0.3:sample_rate=44100:duration=4:seed=1 -ac 1 -ar 44100 -c:a libmp3lame -b:a 48k -cutoff 15100 -flags:a +bitexact testdata/cutoff.mp3
const cutoffMP3 = "testdata/cutoff.mp3"

// partials returns seconds of mono audio at rate: the sum of many sine
// waves from 60 Hz to top, each at a random frequency within its share of
// the band, as loud at each frequency as pink noise, at level dBFS in all,
// rounded to integers of bits bits, as a file holds them. Above top, the
// audio is near silence.
func partials(rate int, seconds, top, level float64, bits int) []float32 {
	return tilted(rate, seconds, top, level, bits, 3)
}

// tilted is partials whose level falls by tilt dB an octave, 3 as pink
// noise's does, more as music's does in its highs.
func tilted(rate int, seconds, top, level float64, bits int, tilt float64) []float32 {
	rng := rand.New(rand.NewPCG(uint64(top), 7))
	const n = 600
	type osc struct{ x, y, c, s float64 }
	oscs := make([]osc, n)
	var power float64
	for i := range oscs {
		hz := 60 + (float64(i)+rng.Float64())*(top-60)/n
		w := 2 * math.Pi * hz / float64(rate)
		a := math.Pow(hz, -tilt/6.02)
		phase := rng.Float64() * 2 * math.Pi
		oscs[i] = osc{a * math.Cos(phase), a * math.Sin(phase), math.Cos(w), math.Sin(w)}
		power += a * a / 2
	}
	gain := math.Pow(10, level/20) / math.Sqrt(power)
	out := make([]float32, int(seconds*float64(rate)))
	for i := range out {
		var v float64
		for k := range oscs {
			o := &oscs[k]
			v += o.x
			o.x, o.y = o.x*o.c-o.y*o.s, o.x*o.s+o.y*o.c
		}
		out[i] = float32(v * gain)
	}
	return quantize(out, bits)
}

// rolledOff returns seconds of mono audio at 44.1 kHz: white noise rolled
// off gently above 2 kHz, by 24 dB an octave, with hiss at -90 dBFS,
// rounded to 16 bits, as an old analogue recording is.
func rolledOff(seconds float64) []float32 {
	const rate = 44100
	rng := rand.New(rand.NewPCG(3, 4))
	a := 1 - math.Exp(-2*math.Pi*2000/rate)
	var poles [4]float64
	out := make([]float32, int(seconds*rate))
	for i := range out {
		x := rng.NormFloat64()
		for p := range poles {
			poles[p] += a * (x - poles[p])
			x = poles[p]
		}
		out[i] = float32(0.5*x + math.Pow(10, -90.0/20)*rng.NormFloat64())
	}
	return quantize(out, 16)
}

// white returns seconds of white noise at rate, at -20 dBFS, rounded to
// bits bits.
func white(rate int, seconds float64, bits int) []float32 {
	rng := rand.New(rand.NewPCG(5, 6))
	out := make([]float32, int(seconds*float64(rate)))
	for i := range out {
		out[i] = float32(0.1 * rng.NormFloat64())
	}
	return quantize(out, bits)
}

// quantize rounds samples to integers of bits bits.
func quantize(pcm []float32, bits int) []float32 {
	scale := math.Ldexp(1, bits-1)
	for i, v := range pcm {
		pcm[i] = float32(math.Round(float64(v)*scale) / scale)
	}
	return pcm
}

// analyse analyses mono audio at rate, as Analyse does a file's, in
// packets of 4096 frames, checking the bits of samples of bits bits, but
// for 0.
func analyse(pcm []float32, rate, bits int) Result {
	a := NewAnalyser(rate, 64, 32)
	if bits > 0 {
		a.CheckBits(bits)
	}
	for i := 0; i < len(pcm); i += 4096 {
		a.Write(pcm[i:min(i+4096, len(pcm))], 1)
	}
	return a.Result()
}

// TestFinds finds what synthetic audio holds: all of its band, the sharp
// edge of a lossy encoder's low-pass, the edge of a file upsampled, and the
// gentle roll-off of an analogue recording, with hiss above.
func TestFinds(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pcm     []float32
		rate    int
		kind    Kind
		edge    float64 // within 400 Hz, when not 0
		bitrate int
	}{
		{"white noise", white(44100, 5, 16), 44100, FullBand, 0, 0},
		{"near the top", partials(44100, 5, 21500, -20, 16), 44100, FullBand, 0, 0},
		{"dark", tilted(44100, 5, 21500, -20, 16, 9), 44100, FullBand, 0, 0},
		{"cut at 17 kHz", partials(44100, 5, 17000, -20, 16), 44100, Lossy, 17000, 128},
		{"cut at 19.7 kHz", partials(48000, 5, 19700, -20, 16), 48000, Lossy, 19700, 256},
		{"cut at 13 kHz", partials(44100, 5, 13000, -20, 16), 44100, Lossy, 13000, 0},
		{"upsampled", partials(96000, 5, 21000, -20, 24), 96000, Upsampled, 21000, 0},
		{"lossy, upsampled", partials(96000, 5, 16000, -20, 24), 96000, Lossy, 16000, 0},
		{"hi-res", white(96000, 5, 24), 96000, FullBand, 0, 0},
		{"rolled off", rolledOff(5), 44100, BandLimited, 0, 0},
		{"too short", partials(44100, 2, 17000, -20, 16), 44100, Unsure, 0, 0},
		{"too quiet", partials(44100, 5, 17000, -70, 16), 44100, Unsure, 0, 0},
	} {
		f := analyse(tc.pcm, tc.rate, 0).Finding
		if f.Kind != tc.kind || tc.edge > 0 && math.Abs(f.Edge-tc.edge) > 400 || f.Bitrate != tc.bitrate {
			t.Errorf("%s: %+v, want kind %d, edge %.0f Hz, %d kbit/s", tc.name, f, tc.kind, tc.edge, tc.bitrate)
		}
	}
}

// TestFindsRollOffAboveHiss tells where a gentle roll-off stands out of
// the hiss above no more: well below half the rate, well above where it
// starts.
func TestFindsRollOffAboveHiss(t *testing.T) {
	f := analyse(rolledOff(5), 44100, 0).Finding
	if f.Edge < 6000 || f.Edge > 16000 {
		t.Errorf("rolls off to the hiss at %.0f Hz", f.Edge)
	}
}

// TestBits tells how many bits of a 24-bit file's samples are used: 16
// of one made of 16-bit audio, whose lowest 8 are always zero.
func TestBits(t *testing.T) {
	for _, tc := range []struct {
		name string
		bits int
		want int
	}{{"16-bit audio", 16, 16}, {"20-bit audio", 20, 20}, {"24-bit audio", 24, 24}} {
		if r := analyse(white(44100, 4, tc.bits), 44100, 24); r.Bits != tc.want {
			t.Errorf("%s in 24 bits: %d bits", tc.name, r.Bits)
		}
	}
	if r := analyse(make([]float32, 44100), 44100, 24); r.Bits != 0 {
		t.Errorf("silence: %d bits", r.Bits)
	}
	if r := analyse(white(44100, 4, 24), 44100, 0); r.Bits != 0 {
		t.Errorf("unchecked: %d bits", r.Bits)
	}
}

// TestSpectrogram draws a sine wave of a quarter of the rate as a bright
// line across the middle, over black, at most as wide as asked.
func TestSpectrogram(t *testing.T) {
	const rate = 44100
	pcm := make([]float32, 5*rate)
	for i := range pcm {
		pcm[i] = float32(0.5 * math.Sin(2*math.Pi*rate/4*float64(i)/rate))
	}
	img := analyse(pcm, rate, 0).Image
	if img == nil || img.Rect.Dx() > 64 || img.Rect.Dx() < 32 || img.Rect.Dy() != 32 {
		t.Fatalf("image %v", img.Rect)
	}
	brightest, at := 0, -1
	for y := range 32 {
		c := img.RGBAAt(img.Rect.Dx()/2, y)
		if v := int(c.R) + int(c.G) + int(c.B); v > brightest {
			brightest, at = v, y
		}
	}
	if at < 15 || at > 16 {
		t.Errorf("the sine is brightest at row %d of 32", at)
	}
	if c := img.RGBAAt(0, 0); c != Colour(Floor) {
		t.Errorf("above the sine: %v", c)
	}
}

// TestSpectrogramOfAShortFile draws a column a transform, of a file of
// fewer transforms than the columns asked.
func TestSpectrogramOfAShortFile(t *testing.T) {
	img := analyse(white(44100, 0.5, 16), 44100, 0).Image
	if img == nil || img.Rect.Dx() != 44100/2/drawSize {
		t.Errorf("image %v", img.Rect)
	}
	if img := NewAnalyser(44100, 64, 32).Result().Image; img != nil {
		t.Errorf("image of nothing: %v", img.Rect)
	}
}

// TestColours brightens from black at the floor to near white at the
// ceiling, the scale's top.
func TestColours(t *testing.T) {
	last := -1
	for db := Floor; db <= Ceiling; db += 5 {
		c := Colour(db)
		v := int(c.R) + int(c.G) + int(c.B)
		if v <= last {
			t.Errorf("%v dB: %v, no brighter than %v dB's", db, c, db-5)
		}
		last = v
	}
	if c := Colour(math.NaN()); c != Colour(Floor) {
		t.Errorf("NaN: %v", c)
	}
	s := Scale(64)
	if s.RGBAAt(0, 0) != Colour(Ceiling) || s.RGBAAt(0, 63) != Colour(Floor) {
		t.Errorf("scale from %v to %v", s.RGBAAt(0, 0), s.RGBAAt(0, 63))
	}
}

// TestPairsAreSingles transforms two frames at once as each alone.
func TestPairsAreSingles(t *testing.T) {
	const n = 256
	rng := rand.New(rand.NewPCG(8, 9))
	frames := [3][]float64{}
	for i := range frames {
		frames[i] = make([]float64, n)
		for k := range frames[i] {
			frames[i][k] = rng.Float64()*2 - 1
		}
	}
	var paired, single [][]float64
	p := newRealFFT(n, func(power []float64) { paired = append(paired, append([]float64{}, power...)) })
	for _, f := range frames {
		p.add(f)
	}
	p.flush()
	for _, f := range frames {
		s := newRealFFT(n, func(power []float64) { single = append(single, append([]float64{}, power...)) })
		s.add(f)
		s.flush()
	}
	if len(paired) != 3 || len(single) != 3 {
		t.Fatalf("%d and %d spectra", len(paired), len(single))
	}
	for i := range paired {
		for k := range paired[i] {
			if math.Abs(paired[i][k]-single[i][k]) > 1e-9*max(1, single[i][k]) {
				t.Fatalf("frame %d, bin %d: %v, alone %v", i, k, paired[i][k], single[i][k])
			}
		}
	}
}

// TestAnalyseAFile analyses a file: an MP3 of 96 kbit/s's low-pass,
// which isn't lossless.
func TestAnalyseAFile(t *testing.T) {
	f, err := os.Open(cutoffMP3)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var done []float64
	r, err := Analyse(context.Background(), f, Options{Width: 64, Height: 32, Progress: func(d float64) { done = append(done, d) }})
	if err != nil {
		t.Fatal(err)
	}
	if r.Format.Codec != "MP3" || r.Rate != 44100 || r.Lossless() || r.Length < 3900*time.Millisecond {
		t.Errorf("%+v, %d Hz, %v", r.Format, r.Rate, r.Length)
	}
	if f := r.Finding; f.Kind != Lossy || math.Abs(f.Edge-15100) > 500 || f.Bitrate != 96 {
		t.Errorf("%+v", f)
	}
	if len(done) < 10 || done[len(done)-1] < 0.95 || done[len(done)-1] > 1 {
		t.Errorf("told of progress %v", done)
	}
}

// TestAnalyseStops stops with the context.
func TestAnalyseStops(t *testing.T) {
	f, err := os.Open(cutoffMP3)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Analyse(ctx, f, Options{Width: 64, Height: 32}); !errors.Is(err, context.Canceled) {
		t.Errorf("Analyse: %v", err)
	}
}

// TestLossless tells the codecs that keep audio whole.
func TestLossless(t *testing.T) {
	for codec, want := range map[string]bool{"FLAC": true, "ALAC": true, "APE": true, "PCM": true, "MP3": false, "AAC": false,
		"Opus": false, "Vorbis": false} {
		var r Result
		r.Format.Codec = codec
		if r.Lossless() != want {
			t.Errorf("%s: %v", codec, !want)
		}
	}
}
