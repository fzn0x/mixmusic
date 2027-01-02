package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"
)

// partSource is a part of a file kept on a computer, as a track of a cue
// sheet plays.
type partSource struct {
	memSource
	from, to time.Duration
}

func (s partSource) Part() (from, to time.Duration) { return s.from, s.to }
func (partSource) Local() bool                      { return true }

// discFrames is a time of a cue sheet, of 75 frames a second.
func discFrames(n int) time.Duration { return time.Duration(n) * time.Second / 75 }

// noiseWAV is a WAV file of frames of noise in 16-bit stereo at rate.
func noiseWAV(rate, frames int) []byte {
	r := rand.New(rand.NewPCG(1, 2))
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+4*frames))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, []uint32{16, 2<<16 | 1, uint32(rate), uint32(4 * rate), 16<<16 | 4})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(4*frames))
	for range 2 * frames {
		binary.Write(&b, binary.LittleEndian, int16(r.IntN(20000)-10000))
	}
	return b.Bytes()
}

// ownSamples reads the whole of what src plays, at its own rate.
func ownSamples(t *testing.T, src io.ReadSeeker) (Format, []float32) {
	t.Helper()
	s, err := OpenSamples(src)
	if err != nil {
		t.Fatal(err)
	}
	var pcm []float32
	if err := s.Read(func(p []float32, _ int) bool {
		pcm = append(pcm, p...)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	return s.Format(), pcm
}

// TestPartsMakeTheFile plays the parts a cue sheet makes of a file: one
// after the other, they are the file, sample by sample, with none between
// them lost or played twice, and each tells its own length.
func TestPartsMakeTheFile(t *testing.T) {
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, file := range map[string][]byte{
		"WAV, 44.1 kHz": noiseWAV(44100, 30000), "WAV, 96 kHz": noiseWAV(96000, 30000), "WAV, 22.05 kHz": noiseWAV(22050, 20001),
		"FLAC, 16-bit stereo": read(flacStereo), "FLAC, 24-bit mono": read(flacMono24), "FLAC, surround": read(flacSurround),
	} {
		t.Run(name, func(t *testing.T) {
			whole, want := ownSamples(t, bytes.NewReader(file))
			var got []float32
			at := []time.Duration{0, discFrames(1), discFrames(4), 0}
			for i := range len(at) - 1 {
				f, pcm := ownSamples(t, partSource{memSource{bytes.NewReader(file)}, at[i], at[i+1]})
				end := at[i+1]
				if end == 0 {
					end = whole.Duration
				}
				if d := f.Duration - (end - at[i]); d.Abs() > time.Microsecond {
					t.Errorf("part %d lasts %v, want %v", i+1, f.Duration, end-at[i])
				}
				if f.Codec != whole.Codec || f.BitDepth != whole.BitDepth || f.SampleRate != whole.SampleRate || f.Container != whole.Container {
					t.Errorf("part %d is %+v, of %+v", i+1, f, whole)
				}
				if n := int(framesAt(end-at[i], int64(f.SampleRate))); len(pcm) != 2*n {
					t.Errorf("part %d has %d frames, want %d", i+1, len(pcm)/2, n)
				}
				got = append(got, pcm...)
			}
			if !slices.Equal(got, want) {
				t.Errorf("the parts aren't the file: %d frames of %d", len(got)/2, len(want)/2)
			}
		})
	}
}

// TestDeckSeeksAPart plays a part from a time within it: what the file
// plays from there on, to the part's end.
func TestDeckSeeksAPart(t *testing.T) {
	file := noiseWAV(48000, 96000) // at Rate, so that samples compare as they are
	from, to := discFrames(30), discFrames(110)
	open := func(context.Context, string, func() bool) (Source, error) {
		return partSource{memSource{bytes.NewReader(file)}, from, to}, nil
	}
	_, whole := ownSamples(t, bytes.NewReader(file))
	for _, at := range []time.Duration{0, 10 * time.Millisecond, 400 * time.Millisecond, time.Second} {
		d := newDeck("part", at, open, func() {})
		got := drain(t, d)
		length, _ := d.info()
		d.close()
		if err := d.failure(); err != nil {
			t.Fatal(err)
		}
		if length != to-from {
			t.Errorf("the deck tells a length of %v, want %v", length, to-from)
		}
		want := whole[2*framesAt(from+at, Rate) : 2*framesAt(to, Rate)]
		if !slices.Equal(got, want) {
			t.Errorf("from %v, %d frames play, want %d, as the file has them", at, len(got)/2, len(want)/2)
		}
	}
}

// TestPartBeyondTheFile fails a part that starts past the end of its file,
// as one put in its place since, and ends one at the file's end.
func TestPartBeyondTheFile(t *testing.T) {
	file := noiseWAV(44100, 44100)
	if _, err := OpenStretches(partSource{memSource{bytes.NewReader(file)}, 2 * time.Second, 3 * time.Second}); err == nil {
		t.Error("a part past the end opens")
	} else if r, _ := Reason(err); r != ReasonFile {
		t.Errorf("a part past the end fails as %q: %v", r, err)
	}
	if f, pcm := ownSamples(t, partSource{memSource{bytes.NewReader(file)}, time.Second / 2, 3 * time.Second}); len(pcm) != 44100 || math.Abs(f.Duration.Seconds()-0.5) > 1e-6 {
		t.Errorf("a part that ends past the end plays %d frames, %v", len(pcm)/2, f.Duration)
	}
}
