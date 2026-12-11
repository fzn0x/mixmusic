package loudness

import (
	"bufio"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestFFmpeg measures signals ffmpeg makes, as ffmpeg's ebur128 filter
// measures them, within 0.1 LU: pink noise, in two channels apart and in
// one, noise whose level jumps, so that the gates count, sines low and
// high, where K-weighting turns them down and up, and noise in 5.1, at 48
// kHz and 44.1 kHz. True peaks are measured against Tech 3341's
// (TestTruePeak3341): ffmpeg's, of its own resampler, read a 15 kHz sine
// 0.3 dB above its amplitude.
func TestFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't on the PATH")
	}
	dir := t.TempDir()
	for _, rate := range []string{"48000", "44100"} {
		for _, c := range []struct {
			name, graph string
			channels    int
		}{
			{"pink noise", "anoisesrc=c=pink:a=0.4:d=20:seed=1[a];anoisesrc=c=pink:a=0.4:d=20:seed=2[b];[a][b]amerge=inputs=2", 2},
			{"pink noise in one channel", "anoisesrc=c=pink:a=0.4:d=20:seed=3", 1},
			{"jumps", "anoisesrc=c=white:a=0.5:d=30:seed=4,volume='if(lt(mod(t,5),2),1,if(lt(mod(t,5),4),0.08,0.002))':eval=frame,aformat=channel_layouts=stereo", 2},
			{"brown noise", "anoisesrc=c=brown:a=0.9:d=15:seed=5,aformat=channel_layouts=stereo", 2},
			{"60 Hz", "sine=f=60:d=10,volume=0.7,aformat=channel_layouts=stereo", 2},
			{"5 kHz", "sine=f=5000:d=10,volume=0.3,aformat=channel_layouts=stereo", 2},
			{"15 kHz", "sine=f=15000:d=10,volume=0.3,aformat=channel_layouts=stereo", 2},
			{"5.1", "anoisesrc=c=pink:a=0.3:d=15:seed=6,pan=5.1|FL=c0|FR=0.8*c0|FC=0.5*c0|LFE=c0|BL=0.4*c0|BR=0.6*c0", 6},
		} {
			name := c.name + " at " + rate
			raw := filepath.Join(dir, "signal.raw")
			gen := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-y", "-filter_complex", c.graph+",aresample="+rate,
				"-f", "f32le", "-c:a", "pcm_f32le", raw)
			if out, err := gen.CombinedOutput(); err != nil {
				t.Fatalf("%s: ffmpeg: %v\n%s", name, err, out)
			}
			b, err := os.ReadFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			pcm := make([]float32, len(b)/4)
			for i := range pcm {
				pcm[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
			}
			r, _ := strconv.Atoi(rate)
			m := measure(t, r, c.channels, pcm)
			got, ok := m.Integrated()
			want := ebur128(t, raw, rate, c.channels, dir)
			if !ok || math.Abs(got-want) > 0.1 {
				t.Errorf("%s: %.3f LUFS, %v; ffmpeg %.3f", name, got, ok, want)
			}
			t.Logf("%s: %.3f LUFS, ffmpeg %.3f", name, got, want)
		}
	}
}

// ebur128 measures raw audio of 32-bit floats, of channels at a rate,
// with ffmpeg's ebur128 filter: its integrated loudness, in LUFS.
func ebur128(t *testing.T, raw, rate string, channels int, dir string) (lufs float64) {
	t.Helper()
	layout := map[int]string{1: "mono", 2: "stereo", 6: "5.1"}[channels]
	meta := filepath.Join(dir, "meta.txt")
	cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", "f32le", "-ar", rate, "-ch_layout", layout, "-i", raw,
		"-af", "ebur128=metadata=1,ametadata=mode=print:file=meta.txt", "-f", "null", "-")
	cmd.Dir = dir // a path of the folder would need its colon escaped
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg's ebur128: %v\n%s", err, out)
	}
	f, err := os.Open(meta)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "lavfi.r128.I="); ok {
			lufs, _ = strconv.ParseFloat(v, 64)
		}
	}
	return lufs
}
