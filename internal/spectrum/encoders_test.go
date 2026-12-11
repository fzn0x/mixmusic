package spectrum

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// ffmpeg runs ffmpeg with args, which t skips without.
func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't on the PATH")
	}
	cmd := exec.Command("ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, args...)...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, b)
	}
}

// TestFindsWhatEncodersLeave finds what files encoded on purpose hold,
// from 12 seconds of pink noise at 44.1 kHz in 16 bits: lossless files made
// from MP3 files whose encoder cut at the low-passes of known bitrates,
// and the bitrate of each, and from an AAC file cut at 17 kHz; one upsampled to 96 kHz; one of
// 24 bits made of 16; and the source itself, in all of its band.
func TestFindsWhatEncodersLeave(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.wav")
	ffmpeg(t, "-f", "lavfi", "-i", "anoisesrc=color=pink:amplitude=0.4:sample_rate=96000:duration=12:seed=7",
		"-ar", "44100", "-c:a", "pcm_s16le", src)
	type want struct {
		kind    Kind
		edge    float64 // within 500 Hz, when not 0
		bitrate int
		bits    int
	}
	cases := map[string]want{
		"source.flac":  {FullBand, 0, 0, 0},
		"up96.flac":    {Upsampled, 0, 0, 0},
		"fake24.flac":  {FullBand, 0, 0, 16},
		"lame96.mp3":   {Lossy, 15100, 96, 0},
		"lame96.flac":  {Lossy, 15100, 96, 0},
		"lame128.flac": {Lossy, 17000, 128, 0},
		"lame256.flac": {Lossy, 19700, 256, 0},
		"lame320.flac": {Lossy, 20500, 320, 0},
		// AAC cuts at the top of a band of its own, as an MP3 encoder
		// does at 160 kbit/s.
		"aac17000.flac": {Lossy, 17300, 160, 0},
	}
	ffmpeg(t, "-i", src, "-c:a", "flac", filepath.Join(dir, "source.flac"))
	ffmpeg(t, "-i", src, "-ar", "96000", "-c:a", "flac", "-sample_fmt", "s32", filepath.Join(dir, "up96.flac"))
	ffmpeg(t, "-i", src, "-c:a", "flac", "-sample_fmt", "s32", filepath.Join(dir, "fake24.flac"))
	for name, cutoff := range map[string]string{"lame96": "15100", "lame128": "17000", "lame256": "19700", "lame320": "20500"} {
		mp3 := filepath.Join(dir, name+".mp3")
		ffmpeg(t, "-i", src, "-c:a", "libmp3lame", "-b:a", "320k", "-cutoff", cutoff, mp3)
		ffmpeg(t, "-i", mp3, "-c:a", "flac", "-sample_fmt", "s16", filepath.Join(dir, name+".flac"))
	}
	m4a := filepath.Join(dir, "aac17000.m4a")
	ffmpeg(t, "-i", src, "-c:a", "aac", "-b:a", "256k", "-cutoff", "17000", m4a)
	ffmpeg(t, "-i", m4a, "-c:a", "flac", "-sample_fmt", "s16", filepath.Join(dir, "aac17000.flac"))
	for name, w := range cases {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		r, err := Analyse(context.Background(), f, Options{Width: 64, Height: 32})
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		got := r.Finding
		if got.Kind != w.kind || w.edge > 0 && math.Abs(got.Edge-w.edge) > 500 || got.Bitrate != w.bitrate || w.bits > 0 && r.Bits != w.bits {
			t.Errorf("%s: %+v, %d bits; want %+v", name, got, r.Bits, w)
		}
	}
}
