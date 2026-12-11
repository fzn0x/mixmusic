package loudness

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// noisy is a stereo signal at a rate of white noise whose level moves
// about level, in dBFS, every half second by up to spread dB, from seed.
func noisy(rate int, secs, level, spread float64, seed uint64) []float32 {
	r := rand.New(rand.NewPCG(seed, 1))
	pcm := make([]float32, 2*int(secs*float64(rate)))
	a := 0.0
	for n := range len(pcm) / 2 {
		if n%(rate/2) == 0 {
			a = math.Pow(10, (level+spread*(2*r.Float64()-1))/20)
		}
		pcm[2*n] = float32(a * r.NormFloat64())
		pcm[2*n+1] = float32(a * r.NormFloat64())
	}
	return pcm
}

// TestAlbum measures an album from its tracks' histograms as if they
// played one after the other, within 0.05 LU of measuring them so:
// tracks of levels apart, so that the gates of the album leave out blocks
// that each track's own would keep.
func TestAlbum(t *testing.T) {
	tracks := [][]float32{
		noisy(44100, 40, -14, 6, 1),
		noisy(44100, 25, -30, 10, 2),
		sines(44100, tone{-36, 10}, tone{-23, 30}),
		noisy(44100, 60, -20, 20, 3),
	}
	var hs []Histogram
	var all []float32
	for _, pcm := range tracks {
		hs = append(hs, measure(t, 44100, 2, pcm).Blocks())
		all = append(all, pcm...)
	}
	want, _ := measure(t, 44100, 2, all).Integrated()
	got, ok := Album(hs...)
	if !ok || math.Abs(got-want) > 0.05 {
		t.Errorf("the album: %.3f LUFS, %v; measured whole %.3f", got, ok, want)
	}
	// An album of one track is that track.
	one, _ := measure(t, 44100, 2, tracks[0]).Integrated()
	if got, ok := Album(hs[0]); !ok || math.Abs(got-one) > 0.02 {
		t.Errorf("an album of one track: %.3f, %v; the track %.3f", got, ok, one)
	}
	if _, ok := Album(); ok {
		t.Error("an album of no tracks has a loudness")
	}
	if _, ok := Album(Histogram{}, measure(t, 44100, 2, make([]float32, 44100*4)).Blocks()); ok {
		t.Error("an album of silence has a loudness")
	}
}

// TestHistogramEncode writes a histogram as text and reads it back, and
// refuses text that isn't one.
func TestHistogramEncode(t *testing.T) {
	h := measure(t, 44100, 2, noisy(44100, 30, -18, 12, 4)).Blocks()
	s := h.Encode()
	back, err := DecodeHistogram(s)
	if err != nil || back.from != h.from || !slices.Equal(back.counts, h.counts) {
		t.Fatalf("read back %v %v, %v; want %v %v", back.from, back.counts, err, h.from, h.counts)
	}
	// A few hundred bytes for a track of 30 s whose level moves by 24 dB.
	if len(s) > 600 {
		t.Errorf("%d bytes", len(s))
	}
	empty, err := DecodeHistogram(Histogram{}.Encode())
	if err != nil || !empty.Empty() {
		t.Errorf("an empty histogram read back as %+v, %v", empty, err)
	}
	for _, bad := range []string{"", "!!", Histogram{from: 3, counts: []uint32{1}}.Encode() + "AA", "AgAB", "Ae0HAQ"} {
		if _, err := DecodeHistogram(bad); err == nil {
			t.Errorf("%q read as a histogram", bad)
		}
	}
}
