package ape

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The files the tests' encoder writes decode as they were made in ffmpeg
// too, whose decoder is another's work: what the encoder and this
// package's decoder agree on is the format, not a slip of both. So do
// those of testdata.
func TestFFmpegReadsTheTestsFiles(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't on the PATH")
	}
	decodes := func(t *testing.T, name string, b []byte, bits int, want [][]int32) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "a.ape")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		format := fmt.Sprintf("s%dle", bits)
		cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-i", path, "-f", format, "-c:a", "pcm_"+format, "-")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil || stderr.Len() > 0 {
			t.Errorf("%s: ffmpeg: %v\n%s", name, err, stderr.Bytes())
		} else if raw := interleave(want, bits); !bytes.Equal(out, raw) {
			t.Errorf("%s: ffmpeg gave %d bytes, which differ from the %d it was made from", name, len(out), len(raw))
		}
	}
	for _, f := range fixtures {
		b, err := os.ReadFile(filepath.Join("testdata", f.name))
		if err != nil {
			t.Fatal(err)
		}
		decodes(t, f.name, b, f.e.bits, readAll(t, open(t, b)))
	}
	for _, level := range levels {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			t.Parallel()
			kinds := []string{"music", "noise"}
			if level == 2000 {
				kinds = append(kinds, "bursts", "same", "silence")
			}
			for _, kind := range kinds {
				for i := range 8 {
					version, bits, channels := 3980+i&1*10, 16+i>>1&1*8, 1+i>>2
					want := sound(kind, channels, bits, 30000)
					b := encode(encoding{version: version, level: level, rate: 44100, bits: bits, perFrame: 20000}, want)
					decodes(t, fmt.Sprintf("%s, %d, %d bits, %d channels", kind, version, bits, channels), b, bits, want)
				}
			}
		})
	}
}
