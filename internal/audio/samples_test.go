package audio

import (
	"math"
	"os"
	"testing"
)

// samplesOf reads the whole audio of the file at path with Samples, and
// returns what it holds and its frames, of ch channels.
func samplesOf(t *testing.T, path string) (Format, []float32, int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := OpenSamples(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var pcm []float32
	ch := 0
	if err := s.Read(func(p []float32, c int) bool {
		pcm, ch = append(pcm, p...), c
		return true
	}); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return s.Format(), pcm, ch
}

// TestSamplesAtTheirOwnRate reads files at their own rate, converted to
// none, a mono file's in both channels: 0.1 s of a 96 kHz file is 9,600
// frames, and its 24-bit samples are whole multiples of 2^-23, as the file
// holds them.
func TestSamplesAtTheirOwnRate(t *testing.T) {
	for _, tc := range []struct {
		path   string
		rate   int
		frames int
		bits   int
	}{
		{flacMono24, 96000, 9600, 24},
		{"../../alac/testdata/mono-24.m4a", 96000, 9600, 24},
		{flacStereo, 44100, 8820, 16},
		{oggVorbis, 44100, 88200, 0},
		{oggOpus, 48000, 144312, 0},
	} {
		f, pcm, ch := samplesOf(t, tc.path)
		if f.SampleRate != tc.rate || f.BitDepth != tc.bits {
			t.Errorf("%s: %d Hz, %d bits; want %d Hz, %d bits", tc.path, f.SampleRate, f.BitDepth, tc.rate, tc.bits)
		}
		if n := len(pcm) / ch; ch != 2 || math.Abs(float64(n-tc.frames)) > 0.01*float64(tc.frames) {
			t.Errorf("%s: %d frames of %d channels, want about %d of 2", tc.path, n, ch, tc.frames)
		}
		if tc.bits == 0 {
			continue
		}
		scale := math.Ldexp(1, tc.bits-1)
		for i, v := range pcm {
			if x := float64(v) * scale; x != math.Round(x) {
				t.Fatalf("%s: sample %d is %v, not a whole %d-bit value", tc.path, i, v, tc.bits)
			}
		}
	}
}

// TestSamplesOfMono gives a mono file's samples in both channels.
func TestSamplesOfMono(t *testing.T) {
	_, pcm, _ := samplesOf(t, flacMono24)
	for i := 0; i < len(pcm); i += 2 {
		if pcm[i] != pcm[i+1] {
			t.Fatalf("frame %d: %v and %v", i/2, pcm[i], pcm[i+1])
		}
	}
}

// TestSamplesStop stops reading once fn says so.
func TestSamplesStop(t *testing.T) {
	f, err := os.Open(flacStereo)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := OpenSamples(f)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err := s.Read(func([]float32, int) bool { calls++; return false }); err != nil || calls != 1 {
		t.Errorf("Read: %v, after %d calls", err, calls)
	}
}

// TestSamplesOfWhatPlays reads every kind of file a deck plays from a
// computer at its own rate, which ffmpeg makes.
func TestSamplesOfWhatPlays(t *testing.T) {
	files := makeLocal(t)
	for name, path := range files {
		f, pcm, ch := samplesOf(t, path)
		want := f.SampleRate
		if n := len(pcm) / ch; math.Abs(float64(n-want)) > 0.05*float64(want) {
			t.Errorf("%s: %d frames at %d Hz, want about a second's", name, n, f.SampleRate)
		}
	}
}

// TestSamplesOfNoAudio refuses what isn't a file of audio, as Inspect
// does.
func TestSamplesOfNoAudio(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "*.flac")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString("not audio at all, not even close")
	f.Seek(0, 0)
	if _, err := OpenSamples(f); err == nil {
		t.Error("OpenSamples read a file of text")
	}
}
