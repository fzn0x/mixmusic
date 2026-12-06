package audio

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Apple Lossless in M4A files, from alac's testdata, where the commands
// that made them are: a fraction of a second of sine waves each, in
// stereo at 44.1 kHz, of 24 bits in mono at 96 kHz, and in 5.1 and
// 7.1(wide) at 8 kHz.
var (
	alacStereo   = "../../alac/testdata/stereo-16.m4a"
	alacMono24   = "../../alac/testdata/mono-24.m4a"
	alacSurround = "../../alac/testdata/surround.m4a"
	alacWide     = "../../alac/testdata/wide.m4a"
)

// ffmpegFiles makes files with ffmpeg, of a second of sine waves in
// stereo at 44.1 kHz, as makeLocal does, each of the arguments it names,
// and returns their paths, by name. It skips t without ffmpeg.
func ffmpegFiles(t *testing.T, files map[string][]string) map[string]string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not on the PATH")
	}
	dir := t.TempDir()
	src := "aevalsrc=0.4*sin(2*PI*440*t)|0.3*sin(2*PI*660*t):s=44100:d=1"
	out := map[string]string{}
	for name, args := range files {
		path := filepath.Join(dir, name)
		cmd := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", src}, args...), path)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %s: %v\n%s", name, err, b)
		}
		out[name] = path
	}
	return out
}

// playWith plays a file whole on a deck, which open opens.
func playWith(t *testing.T, path string, open Opener) []float32 {
	t.Helper()
	d := newDeck(path, 0, open, func() {})
	defer d.close()
	got := drain(t, d)
	if err := d.failure(); err != nil {
		t.Fatal(err)
	}
	return got
}

// checkSeeks starts a file, which open opens, at moments in it, which
// play as the file does decoded from its start.
func checkSeeks(t *testing.T, path string, open Opener) {
	t.Helper()
	whole := playWith(t, path, open)
	for _, at := range []time.Duration{50 * time.Millisecond, 150 * time.Millisecond, 600 * time.Millisecond} {
		d := newDeck(path, at, open, func() {})
		got := drain(t, d)
		d.close()
		if err := d.failure(); err != nil {
			t.Fatal(err)
		}
		from := 2 * int(frames(at))
		if from >= len(whole) {
			continue
		}
		want := whole[from:]
		// The first frames settle as the decoder and converter do.
		settle := 2 * 4800
		if len(got) < settle+2 || len(want) < settle+2 {
			continue
		}
		n := min(len(got), len(want))
		if s := snr(got[settle:n], want[settle:n]); s < 60 {
			t.Errorf("from %v: %.1f dB from the whole decode, %d frames of %d", at, s, len(got)/2, len(want)/2)
		}
	}
}

// TestDeckPlaysALAC plays Apple Lossless as ffmpeg decodes it, of 16 and
// 24 bits, in mono and in stereo, within what the two converters differ
// by, and starts it at moments in it.
func TestDeckPlaysALAC(t *testing.T) {
	files := ffmpegFiles(t, map[string][]string{
		"alac-16.m4a":   {"-c:a", "alac", "-sample_fmt", "s16p"},
		"alac-24.m4a":   {"-c:a", "alac", "-sample_fmt", "s32p", "-ar", "96000"},
		"alac-mono.m4a": {"-c:a", "alac", "-ac", "1", "-ar", "48000"},
	})
	for name, path := range files {
		t.Run(name, func(t *testing.T) {
			got := playAll(t, path)
			want := ffmpegDecodeWith(t, path, "", name == "alac-mono.m4a")
			if d := len(got)/2 - len(want)/2; d < -160 || d > 160 {
				t.Errorf("%d frames, ffmpeg's %d", len(got)/2, len(want)/2)
			}
			n := min(len(got), len(want))
			edge := 2 * 2048
			s := snr(got[edge:n-edge], want[edge:n-edge])
			t.Logf("%.1f dB from ffmpeg's decode", s)
			if s < 100 {
				t.Errorf("%.1f dB from ffmpeg's decode", s)
			}
			checkSeeks(t, path, fileOpener)
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if d, err := Probe(bytes.NewReader(b)); err != nil || d < 990*time.Millisecond || d > 1010*time.Millisecond {
				t.Errorf("Probe: %v, %v", d, err)
			}
		})
	}
}

// TestALACPlaysWithoutFFmpeg plays alac's testdata whole, the surround
// mixed down: as many frames as they hold, at Rate, of their tones, and
// tells what they hold and how long they play.
func TestALACPlaysWithoutFFmpeg(t *testing.T) {
	for _, c := range []struct {
		path string
		want Format
	}{
		{alacStereo, Format{Container: "MP4", Codec: "ALAC", SampleRate: 44100, BitDepth: 16, Channels: 2, Duration: 200 * time.Millisecond}},
		{alacMono24, Format{Container: "MP4", Codec: "ALAC", SampleRate: 96000, BitDepth: 24, Channels: 1, Duration: 100 * time.Millisecond}},
		{alacSurround, Format{Container: "MP4", Codec: "ALAC", SampleRate: 8000, BitDepth: 16, Channels: 6, Duration: 200 * time.Millisecond}},
		{alacWide, Format{Container: "MP4", Codec: "ALAC", SampleRate: 8000, BitDepth: 16, Channels: 8, Duration: 100 * time.Millisecond}},
	} {
		t.Run(filepath.Base(c.path), func(t *testing.T) {
			got := playAll(t, c.path)
			want := int(frames(c.want.Duration))
			if n := len(got) / 2; n < want-48 || n > want+48 {
				t.Errorf("%d frames, want %d", n, want)
			}
			var peak float64
			for _, v := range got {
				peak = max(peak, math.Abs(float64(v)))
			}
			if peak < 0.1 || peak > 1 {
				t.Errorf("a peak of %.3f", peak)
			}
			b, err := os.ReadFile(c.path)
			if err != nil {
				t.Fatal(err)
			}
			f, err := Inspect(bytes.NewReader(b))
			if err != nil || f != c.want {
				t.Errorf("Inspect: %+v, %v; want %+v", f, err, c.want)
			}
			if d, err := Probe(bytes.NewReader(b)); err != nil || d != c.want.Duration {
				t.Errorf("Probe: %v, %v", d, err)
			}
		})
	}
}

// TestALACDownmix mixes each layout of ALAC into stereo: its left
// channels into the left, its right ones into the right, its centers
// into both alike, the LFE into neither, without clipping.
func TestALACDownmix(t *testing.T) {
	const L, R, C, LFE = 'L', 'R', 'C', 'F'
	for n, layout := range map[int]string{3: "LRC", 4: "LRCC", 5: "LRCLR", 6: "LRCFLR", 7: "LRCFLRC", 8: "LRCFLRLR"} {
		m := alacDownmix(n)
		var sums [2]float32
		for c, kind := range layout {
			l, r := m[0][c], m[1][c]
			sums[0] += l
			sums[1] += r
			ok := false
			switch kind {
			case L:
				ok = l > 0 && r == 0
			case R:
				ok = r > 0 && l == 0
			case C:
				ok = l > 0 && l == r
			case LFE:
				ok = l == 0 && r == 0
			}
			if !ok {
				t.Errorf("%d channels: channel %d (%c) mixes as %v, %v", n, c, kind, l, r)
			}
		}
		if math.Abs(float64(sums[0]-1)) > 1e-6 || math.Abs(float64(sums[1]-1)) > 1e-6 {
			t.Errorf("%d channels: sums of %v", n, sums)
		}
	}
}
