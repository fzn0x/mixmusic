package audio

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// TestProbeWebM tells how long the WebM files of webm's testdata play, as
// files on this computer: as long as their Info says, and 0 for one
// written to a pipe, which says nothing, but plays.
func TestProbeWebM(t *testing.T) {
	for path, want := range map[string]time.Duration{
		cuesFront:  3 * time.Second,
		monoStream: 0,
		"../../webm/testdata/stereo-cues-end.webm": 3 * time.Second,
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Probe(bytes.NewReader(b))
		if err != nil || got < want-30*time.Millisecond || got > want+30*time.Millisecond {
			t.Errorf("%s: %v, %v; want %v", path, got, err, want)
		}
	}
}

// TestWebMFilesAgainstFFmpeg plays the Opus of the WebM and Matroska files
// ffmpeg writes, .webm, .weba and .mka, as ffmpeg decodes it with
// libopus, as long as the files say, from moments in them, and tells
// their kind; and counts one of another codec as one that doesn't play.
func TestWebMFilesAgainstFFmpeg(t *testing.T) {
	files := ffmpegFiles(t, map[string][]string{
		"opus.webm":   {"-c:a", "libopus", "-b:a", "96k", "-ar", "48000"},
		"opus.weba":   {"-c:a", "libopus", "-b:a", "96k", "-ar", "48000", "-f", "webm"},
		"opus.mka":    {"-c:a", "libopus", "-b:a", "96k", "-ar", "48000"},
		"vorbis.mka":  {"-c:a", "libvorbis"},
		"flac.mka":    {"-c:a", "flac"},
		"vorbis.webm": {"-c:a", "libvorbis"},
	})
	for name, path := range files {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			container := "WebM"
			if strings.HasSuffix(name, ".mka") {
				container = "Matroska"
			}
			if !strings.HasPrefix(name, "opus.") {
				_, err := Probe(bytes.NewReader(b))
				if !errors.Is(err, ErrCantPlay) || !strings.Contains(err.Error(), " in "+container+")") {
					t.Errorf("Probe: %v", err)
				}
				return
			}
			got := playAll(t, path)
			want := ffmpegDecodeWith(t, path, "libopus", false)
			if d := len(got)/2 - len(want)/2; d < -160 || d > 160 {
				t.Errorf("%d frames, ffmpeg's %d", len(got)/2, len(want)/2)
			}
			n := min(len(got), len(want))
			edge := 2 * 2048
			s := snr(got[edge:n-edge], want[edge:n-edge])
			t.Logf("%.1f dB from ffmpeg's decode", s)
			if s < 80 {
				t.Errorf("%.1f dB from ffmpeg's decode", s)
			}
			if d, err := Probe(bytes.NewReader(b)); err != nil || d < 990*time.Millisecond || d > 1010*time.Millisecond {
				t.Errorf("Probe: %v, %v", d, err)
			}
			f, err := Inspect(bytes.NewReader(b))
			f.Duration = 0
			if want := (Format{Container: container, Codec: "Opus", SampleRate: 48000, Channels: 2}); err != nil || f != want {
				t.Errorf("Inspect: %+v, %v; want %+v", f, err, want)
			}
			checkSeeks(t, path, fileOpener)
		})
	}
}
