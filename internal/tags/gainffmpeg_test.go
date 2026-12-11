package tags

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestFFmpegGain reads the tags of loudness ffmpeg writes in a file of
// each kind: ReplayGain's as TXXX frames and Vorbis comments, and R128's
// in an Opus file. ffmpeg writes an M4A file's as QuickTime's keys, not
// the freeform items taggers write, which TestGain reads.
func TestFFmpegGain(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't on the PATH")
	}
	dir := t.TempDir()
	rg := []string{"-metadata", "REPLAYGAIN_TRACK_GAIN=-6.54 dB", "-metadata", "REPLAYGAIN_TRACK_PEAK=0.988553",
		"-metadata", "REPLAYGAIN_ALBUM_GAIN=-7.21 dB", "-metadata", "REPLAYGAIN_ALBUM_PEAK=1.012000"}
	rgWant := Gain{Kind: ReplayGain, Track: -11.46, HasTrack: true, TrackPeak: 0.988553, Album: -10.79, HasAlbum: true, AlbumPeak: 1.012}
	for _, c := range []struct {
		name string
		args []string
		want Gain
	}{
		{"gain.mp3", append([]string{"-c:a", "libmp3lame"}, rg...), rgWant},
		{"gain3.mp3", append([]string{"-c:a", "libmp3lame", "-id3v2_version", "3"}, rg...), rgWant},
		{"gain.flac", append([]string{"-c:a", "flac"}, rg...), rgWant},
		{"gain.ogg", append([]string{"-c:a", "libvorbis"}, rg...), rgWant},
		{"gain.opus", []string{"-c:a", "libopus", "-metadata", "R128_TRACK_GAIN=-2048", "-metadata", "R128_ALBUM_GAIN=512"},
			Gain{Kind: R128, Track: -15, HasTrack: true, Album: -25, HasAlbum: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(dir, c.name)
			args := append([]string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "sine=duration=0.2"}, c.args...)
			if out, err := exec.Command("ffmpeg", append(args, path)...).CombinedOutput(); err != nil {
				t.Fatalf("ffmpeg: %v\n%s", err, out)
			}
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := Read(f)
			if err != nil {
				t.Fatal(err)
			}
			if !gainNear(got.Gain, c.want) {
				t.Errorf("%+v, want %+v", got.Gain, c.want)
			}
		})
	}
}
