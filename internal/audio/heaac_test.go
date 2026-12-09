package audio

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/aac"
	"github.com/fzn0x/mixmusic/resample"
)

// heFiles are the HE-AAC files of the aac package's testdata, from
// FFmpeg's FATE suite, and what Inspect tells of them: HE-AAC v1 in MP4,
// signalled in a sync extension, whose SBR header comes halfway; HE-AAC
// v2 in MP4, whose parametric stereo comes in its 53rd frame, after the
// first Inspect reads; and HE-AAC v2 signalled implicitly, in MP4 and in
// ADTS.
var heFiles = []struct {
	path   string
	format Format
}{
	{"../../aac/testdata/al_sbr_cm_48_2.mp4", Format{Container: "MP4", Codec: "HE-AAC", SampleRate: 48000, Channels: 2}},
	{"../../aac/testdata/al_sbr_ps_04_new.mp4", Format{Container: "MP4", Codec: "HE-AAC", SampleRate: 32000, Channels: 2}},
	{"../../aac/testdata/sbr_i-ps_i.mp4", Format{Container: "MP4", Codec: "HE-AAC v2", SampleRate: 44100, Channels: 2}},
	{"../../aac/testdata/sbr_i-ps_i.aac", Format{Container: "ADTS", Codec: "HE-AAC v2", SampleRate: 44100, Channels: 2}},
}

// TestDeckPlaysHEAACFiles plays HE-AAC files from this computer: Inspect
// and Probe tell their kind, rate and length, and a deck plays them
// whole, as long as they are.
func TestDeckPlaysHEAACFiles(t *testing.T) {
	for _, c := range heFiles {
		t.Run(c.path[strings.LastIndex(c.path, "/")+1:], func(t *testing.T) {
			f, err := os.Open(c.path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := Inspect(f)
			if err != nil {
				t.Fatal(err)
			}
			length := got.Duration
			got.Duration = 0
			if got != c.format {
				t.Errorf("Inspect: %+v, want %+v", got, c.format)
			}
			d, err := Probe(f)
			if err != nil || d != length || d < 5*time.Second {
				t.Errorf("Probe: %v, %v; Inspect told %v", d, err, length)
			}
			pcm := playWith(t, c.path, localOpener)
			if n := len(pcm) / 2; math.Abs(float64(n-int(frames(length)))) > 2048 {
				t.Errorf("played %d frames of %v", n, length)
			}
		})
	}
}

// heReference decodes the frames of an ADTS file of HE-AAC, from its
// first, past what comes before it, converted to stereo at Rate.
func heReference(t testing.TB, path string) []float32 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg aac.Config
	var frames [][]byte
	for i := 0; i+aac.ADTSHeaderSize <= len(b); {
		h, err := aac.ParseADTS(b[i:])
		if err != nil || i+h.Length > len(b) {
			if frames != nil {
				break
			}
			i++ // the tag before the first frame
			continue
		}
		if frames == nil {
			if i+h.Length+2 <= len(b) && (b[i+h.Length] != 0xFF || b[i+h.Length+1]&0xF0 != 0xF0) {
				i++ // a syncword in the tag
				continue
			}
			cfg = h.Config
		}
		frames = append(frames, b[i+h.HeaderLength:i+h.Length])
		i += h.Length
	}
	cfg = aac.ProbeConfig(cfg, frames[0])
	dec, err := aac.NewDecoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]float32, 2*dec.FrameLength())
	var in []float32
	for _, f := range frames {
		n, err := dec.Decode(f, pcm)
		if err != nil {
			t.Fatal(err)
		}
		in = append(in, pcm[:2*n]...)
	}
	c, err := resample.New(dec.SampleRate(), Rate, 2)
	if err != nil {
		t.Fatal(err)
	}
	conv := make([]float32, 2*(c.MaxOutput(len(in)/2)+c.Latency()))
	_, n := c.Process(in, conv)
	n += c.Flush(conv[2*n:])
	return conv[:2*n]
}

// TestDeckPlaysHEAACAsDecoded plays a .aac file of HE-AAC v2 as the
// decoder decodes it, whole and from moments in it.
func TestDeckPlaysHEAACAsDecoded(t *testing.T) {
	path := heFiles[3].path
	want := heReference(t, path)
	got := playWith(t, path, localOpener)
	if len(got) != len(want) {
		t.Fatalf("%d frames, want %d", len(got)/2, len(want)/2)
	}
	if s := snr(got, want); s < 120 {
		t.Errorf("%.1f dB from the decode", s)
	}
	checkSeeks(t, path, localOpener)
}
