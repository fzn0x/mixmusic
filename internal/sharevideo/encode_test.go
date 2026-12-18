package sharevideo

import (
	"context"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestListed(t *testing.T) {
	list := ` V....D libx264rgb           libx264 H.264 RGB
 V....D h264_amf             AMD AMF H.264 Encoder (codec h264)
 V....D h264_mf              H264 via MediaFoundation (codec h264)
 A....D aac                  AAC (Advanced Audio Coding)
`
	if got := listed(list); !slices.Equal(got, []string{"h264_mf", "h264_amf"}) {
		t.Errorf("without x264: %q", got)
	}
	if got := listed(list + " V....D libx264              libx264 H.264\n"); len(got) == 0 || got[0] != "libx264" {
		t.Errorf("with x264: %q", got)
	}
	if got := listed(" V....D libx264  x264\n"); got != nil {
		t.Errorf("without aac: %q", got)
	}
}

// threeLines is a timeline of three lines: 0 to 2 s, 2 to 3.5 s, 3.5 to 6 s.
func threeLines() Timeline {
	return Timeline{
		Stretches: []Stretch{{10 * s, 16 * s}},
		Lit:       []Lit{{0, 0, 2 * s}, {1, 2 * s, 3500 * time.Millisecond}, {2, 3500 * time.Millisecond, 6 * s}},
	}
}

// solid is a card of one colour.
func solid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func TestFrames(t *testing.T) {
	f := Frames(threeLines())
	if len(f) != 180 {
		t.Fatalf("%d frames", len(f))
	}
	// Each change comes lead frames early, so that the fade is centred on
	// it: the second line from frame 60-4, the third from 105-4.
	for n, want := range map[int]int{0: 0, 55: 0, 56: 1, 100: 1, 101: 2, 179: 2} {
		if f[n] != want {
			t.Errorf("frame %d shows card %d, want %d", n, f[n], want)
		}
	}
}

func TestArgs(t *testing.T) {
	cards := []*image.NRGBA{solid(108, 192, color.NRGBA{A: 255}), solid(108, 192, color.NRGBA{A: 255}), solid(108, 192, color.NRGBA{A: 255})}
	j := Job{Timeline: threeLines(), Cards: cards, Audio: "a.wav", Out: "out.mp4", Encoder: "libx264"}
	args, err := Args(j)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-f rawvideo -pix_fmt rgba -video_size 108x192 -framerate 30 -i pipe:0 -i a.wav -map 0:v:0 -map 1:a:0",
		"-vf scale=trunc(iw/2)*2:trunc(ih/2)*2:out_color_matrix=bt709:out_range=tv,format=yuv420p,tmix=frames=9",
		"-c:v libx264 -preset veryfast -profile:v high -crf 18 -maxrate 10M -bufsize 20M",
		"-colorspace bt709", "-c:a aac -b:a 192k -ar 48000 -ac 2", "-t 6.000000",
		"-use_editlist 0 -movflags +faststart+negative_cts_offsets out.mp4",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("the arguments lack %q:\n%s", want, joined)
		}
	}
	j.Encoder = "h264_mf"
	args, _ = Args(j)
	if joined := strings.Join(args, " "); !strings.Contains(joined, "-c:v h264_mf -profile:v 100 -b:v 8M") {
		t.Errorf("Media Foundation: %s", joined)
	}
	if _, err := Args(Job{Timeline: threeLines(), Cards: cards[:1]}); err == nil {
		t.Error("a card for three lines")
	}
	j.Cards = []*image.NRGBA{cards[0], cards[1], solid(10, 10, color.NRGBA{})}
	if _, err := Args(j); err == nil {
		t.Error("cards of different sizes")
	}
}

func TestReadProgress(t *testing.T) {
	var got []float64
	readProgress(strings.NewReader("frame=1\nout_time_us=1000000\nout_time_us=N/A\nout_time_us=3000000\nout_time_us=9000000\nprogress=end\n"),
		4*time.Second, func(f float64) { got = append(got, f) })
	if len(got) != 3 || got[0] != 0.25 || got[1] != 0.75 || got[2] != 1 {
		t.Errorf("progress %v", got)
	}
}

// TestLiveEncode makes a video with the ffmpeg on the PATH and reads it
// back. It runs with MIXMUSIC_LIVE=1:
//
//	MIXMUSIC_LIVE=1 go test ./internal/sharevideo -run Live -v
func TestLiveEncode(t *testing.T) {
	if os.Getenv("MIXMUSIC_LIVE") == "" {
		t.Skip("set MIXMUSIC_LIVE=1 to make a video with ffmpeg")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg on the PATH")
	}
	dir := t.TempDir()
	tl := threeLines()
	cards := []*image.NRGBA{solid(108, 192, color.NRGBA{200, 30, 30, 255}), solid(108, 192, color.NRGBA{30, 200, 30, 255}), solid(108, 192, color.NRGBA{30, 30, 200, 255})}
	wav, err := os.Create(filepath.Join(dir, "audio.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteAudio(wav, &flat{ch: 2, rate: 48000, length: time.Minute}, 48000, tl.Stretches); err != nil {
		t.Fatal(err)
	}
	wav.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	enc, err := Encoder(ctx, ffmpeg)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "lyrics.mp4")
	var last float64
	if err := Encode(ctx, ffmpeg, Job{Timeline: tl, Cards: cards, Audio: wav.Name(), Out: out, Encoder: enc}, func(f float64) { last = f }); err != nil {
		t.Fatal(err)
	}
	if last < 0.9 {
		t.Errorf("progress ended at %v", last)
	}
	// ffmpeg tells what it reads of the file, as an error for want of an
	// output.
	info, _ := exec.Command(ffmpeg, "-hide_banner", "-i", out).CombinedOutput()
	text := string(info)
	m := regexp.MustCompile(`Duration: 00:00:(\d+\.\d+)`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no duration in:\n%s", text)
	}
	if d, _ := strconv.ParseFloat(m[1], 64); d < 5.9 || d > 6.1 {
		t.Errorf("the video lasts %v s, want 6", d)
	}
	for _, want := range []string{"Video: h264", "yuv420p", "bt709", "108x192", "30 fps", "Audio: aac", "48000 Hz", "stereo"} {
		if !strings.Contains(text, want) {
			t.Errorf("the video lacks %q:\n%s", want, text)
		}
	}
	t.Logf("%s made it, %d frames", enc, frameOf(tl.Length()))
}
