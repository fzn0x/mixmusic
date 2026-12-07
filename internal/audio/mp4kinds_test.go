package audio

import (
	"bytes"
	"os"
	"testing"
	"time"
)

// TestMP4KindsAgainstFFmpeg plays the AAC-LC of the MP4 files of other
// names than .m4a the library takes, as ffmpeg writes them: an audiobook's
// .m4b, and 3GPP's .3gp and .3ga, as phones record.
func TestMP4KindsAgainstFFmpeg(t *testing.T) {
	files := ffmpegFiles(t, map[string][]string{
		"book.m4b":  {"-c:a", "aac", "-b:a", "64k", "-f", "ipod"},
		"voice.3gp": {"-c:a", "aac", "-b:a", "64k", "-ac", "1", "-f", "3gp"},
		"memo.3ga":  {"-c:a", "aac", "-b:a", "64k", "-f", "3gp"},
	})
	for name, path := range files {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			f, err := Inspect(bytes.NewReader(b))
			if err != nil || f.Container != "MP4" || f.Codec != "AAC" || f.Duration < 990*time.Millisecond || f.Duration > 1010*time.Millisecond {
				t.Errorf("Inspect: %+v, %v", f, err)
			}
			got := playAll(t, path)
			want := ffmpegDecode(t, path, name == "voice.3gp")
			n := min(len(got), len(want))
			if s := snr(got[2*2048:n-2*2048], want[2*2048:n-2*2048]); s < 90 {
				t.Errorf("%.1f dB from ffmpeg's decode", s)
			}
		})
	}
}
