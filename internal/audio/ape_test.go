package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Monkey's Audio files of ape's testdata, 1.2 seconds each.
const (
	apeStereo = "../../ape/testdata/stereo-16.ape"
	apeInsane = "../../ape/testdata/insane-24.ape"
	apeOlder  = "../../ape/testdata/version-398.ape"
)

// TestDeckPlaysMonkeysAudio plays Monkey's Audio files whole and from
// moments in them, and tells what they hold and how long they play. Where
// ffmpeg is there, they sound as in its decode.
func TestDeckPlaysMonkeysAudio(t *testing.T) {
	_, ffmpeg := exec.LookPath("ffmpeg")
	for _, c := range []struct {
		path string
		want Format
	}{
		{apeStereo, Format{Container: "APE", Codec: "APE", SampleRate: 11025, BitDepth: 16, Channels: 2, Duration: 1200 * time.Millisecond}},
		{apeInsane, Format{Container: "APE", Codec: "APE", SampleRate: 8000, BitDepth: 24, Channels: 1, Duration: 1200 * time.Millisecond}},
		{apeOlder, Format{Container: "APE", Codec: "APE", SampleRate: 8000, BitDepth: 16, Channels: 2, Duration: 1200 * time.Millisecond}},
	} {
		t.Run(filepath.Base(c.path), func(t *testing.T) {
			got := playAll(t, c.path)
			if n, want := len(got)/2, int(frames(c.want.Duration)); n < want-48 || n > want+48 {
				t.Errorf("%d frames, want %d", n, want)
			}
			var peak float64
			for _, v := range got {
				peak = max(peak, math.Abs(float64(v)))
			}
			if peak < 0.1 || peak > 1.01 {
				t.Errorf("a peak of %.3f", peak)
			}
			checkSeeks(t, c.path, fileOpener)
			b, err := os.ReadFile(c.path)
			if err != nil {
				t.Fatal(err)
			}
			tagged := append(id3Of(300), b...)
			for name, b := range map[string][]byte{"alone": b, "after an ID3 tag": tagged} {
				if f, err := Inspect(bytes.NewReader(b)); err != nil || f != c.want {
					t.Errorf("%s: Inspect: %+v, %v; want %+v", name, f, err, c.want)
				}
				if d, err := Probe(bytes.NewReader(b)); err != nil || d != c.want.Duration {
					t.Errorf("%s: Probe: %v, %v", name, d, err)
				}
			}
			if ffmpeg != nil {
				return
			}
			want := ffmpegDecodeWith(t, c.path, "", c.want.Channels == 1)
			n, edge := min(len(got), len(want)), 2*2048
			// At rates this low, the two converters differ by 58 dB; ape's own
			// tests compare the samples before them, which are the same.
			if s := snr(got[edge:n-edge], want[edge:n-edge]); s < 50 {
				t.Errorf("%.1f dB from ffmpeg's decode", s)
			}
		})
	}
}

// TestMonkeysAudioThatCantPlay refuses, as files that can't play, which the
// scan of the music folders counts as skipped, files older than version
// 3.98, files of floats, and files cut in their headers or damaged at their
// start.
func TestMonkeysAudioThatCantPlay(t *testing.T) {
	b, err := os.ReadFile(apeStereo)
	if err != nil {
		t.Fatal(err)
	}
	with := func(change func(b []byte)) []byte {
		b := bytes.Clone(b)
		change(b)
		return b
	}
	for name, b := range map[string][]byte{
		"version 3.97":           with(func(b []byte) { binary.LittleEndian.PutUint16(b[4:], 3970) }),
		"floats":                 with(func(b []byte) { copy(b, "MACF") }),
		"cut in its header":      b[:60],
		"cut in its first frame": b[:600],
		"noise in its start": with(func(b []byte) {
			for i := 200; i < 2000; i++ {
				b[i] ^= byte(i * 31)
			}
		}),
	} {
		if _, err := Probe(bytes.NewReader(b)); !errors.Is(err, ErrCantPlay) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
