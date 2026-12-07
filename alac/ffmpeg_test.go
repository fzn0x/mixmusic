package alac

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// haveFFmpeg skips t without ffmpeg on the PATH.
func haveFFmpeg(t testing.TB) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't on the PATH")
	}
}

// ffmpeg runs ffmpeg with args, and returns what it writes.
func ffmpeg(t testing.TB, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg %s: %v\n%s", strings.Join(args, " "), err, stderr.Bytes())
	}
	return out
}

// music makes seconds of sound the encoder must work at: tones that come
// and go, a random walk, and moments of silence and of noise at full
// scale, of bps bits.
func music(channels, rate, bps int, seconds float64) []int32 {
	n := int(seconds * float64(rate))
	rng := rand.New(rand.NewPCG(1, 2))
	peak := float64(int64(1)<<(bps-1) - 1)
	out := make([]int32, 0, n*channels)
	walk := make([]float64, channels)
	for i := range n {
		t := float64(i) / float64(rate)
		for c := range channels {
			var v float64
			switch phase := int(t * 4); phase % 4 {
			case 0:
				v = 0.6*math.Sin(2*math.Pi*float64(220*(c+1))*t) + 0.2*math.Sin(2*math.Pi*3000*t)
			case 1:
				walk[c] = max(-0.9, min(0.9, walk[c]+0.01*(rng.Float64()-0.5)))
				v = walk[c]
			case 2:
				if i%5000 < 2500 {
					v = 0
				} else {
					v = rng.Float64()*2 - 1
				}
			case 3:
				v = 0.3 * math.Sin(2*math.Pi*440*t) * math.Sin(2*math.Pi*3*t)
			}
			out = append(out, int32(math.Round(v*peak)))
		}
	}
	return out
}

// encode encodes samples, interleaved, of a layout ffmpeg names, with
// ffmpeg's ALAC encoder into an M4A file in dir.
func encode(t testing.TB, dir, name string, samples []int32, layout string, rate, bps int, args ...string) []byte {
	t.Helper()
	var raw bytes.Buffer
	format := "s16le"
	for _, s := range samples {
		if bps == 16 {
			binary.Write(&raw, binary.LittleEndian, int16(s))
		} else {
			binary.Write(&raw, binary.LittleEndian, s<<(32-bps))
		}
	}
	sampleFmt := "s16p"
	if bps != 16 {
		format, sampleFmt = "s32le", "s32p"
	}
	in, out := filepath.Join(dir, name+".raw"), filepath.Join(dir, name+".m4a")
	if err := os.WriteFile(in, raw.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ffmpeg(t, append([]string{"-f", format, "-ar", strconv.Itoa(rate), "-ch_layout", layout, "-i", in,
		"-c:a", "alac", "-sample_fmt", sampleFmt}, append(args, out)...)...)
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ffmpegDecode decodes an M4A file with ffmpeg's decoder, into samples
// interleaved in its order of the channels.
func ffmpegDecode(t testing.TB, path string, bps int) []int32 {
	t.Helper()
	codec, size := "pcm_s16le", 2
	if bps != 16 {
		codec, size = "pcm_s32le", 4
	}
	b := ffmpeg(t, "-i", path, "-c:a", codec, "-f", codec[4:], "-")
	out := make([]int32, len(b)/size)
	for i := range out {
		if size == 2 {
			out[i] = int32(int16(binary.LittleEndian.Uint16(b[2*i:])))
		} else {
			out[i] = int32(binary.LittleEndian.Uint32(b[4*i:])) >> (32 - bps)
		}
	}
	return out
}

// TestFFmpegLossless encodes sound with ffmpeg's ALAC encoder, of each
// layout it encodes, of 16 and 24 bits, and of the orders of prediction
// it can choose, and decodes it back as it was, sample for sample, as
// ffmpeg's decoder decodes it.
func TestFFmpegLossless(t *testing.T) {
	haveFFmpeg(t)
	dir := t.TempDir()
	for _, c := range []struct {
		name           string
		layout         string
		channels, rate int
		bps            int
		args           []string
	}{
		{"stereo", "stereo", 2, 44100, 16, nil},
		{"stereo-24", "stereo", 2, 96000, 24, nil},
		{"mono", "mono", 1, 22050, 16, nil},
		{"mono-24", "mono", 1, 48000, 24, nil},
		{"3.0", "3.0", 3, 44100, 16, nil},
		{"4.0", "4.0", 4, 44100, 16, nil},
		{"5.0", "5.0", 5, 48000, 16, nil},
		{"5.1", "5.1", 6, 48000, 24, nil},
		{"6.1", "6.1(back)", 7, 48000, 16, nil},
		{"7.1", "7.1(wide)", 8, 44100, 16, nil},
		{"order 1", "stereo", 2, 44100, 16, []string{"-min_prediction_order", "1", "-max_prediction_order", "1"}},
		{"order 30", "stereo", 2, 44100, 16, []string{"-min_prediction_order", "30", "-max_prediction_order", "30"}},
		{"orders 4 to 8", "stereo", 2, 32000, 24, []string{"-min_prediction_order", "4", "-max_prediction_order", "8"}},
		{"small frames", "stereo", 2, 44100, 16, []string{"-frame_size", "1000"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := music(c.channels, c.rate, c.bps, 1.2)
			data := encode(t, dir, c.name, in, c.layout, c.rate, c.bps, c.args...)
			cfg, ps := packets(t, data)
			if cfg.Channels != c.channels || cfg.SampleRate != c.rate || cfg.BitDepth != c.bps {
				t.Fatalf("config %+v", cfg)
			}
			got := decodeAll(t, cfg, ps)
			want := ffmpegDecode(t, filepath.Join(dir, c.name+".m4a"), c.bps)
			if len(got) != len(in) || len(want) != len(in) {
				t.Fatalf("%d samples, ffmpeg's %d, want %d", len(got), len(want), len(in))
			}
			for i := range in {
				if got[i] != in[i] || want[i] != in[i] {
					t.Fatalf("sample %d of channel %d is %d, ffmpeg's %d, want %d", i/c.channels, i%c.channels, got[i], want[i], in[i])
				}
			}
		})
	}
}
