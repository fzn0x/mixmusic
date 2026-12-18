package sharevideo

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPickEncoder(t *testing.T) {
	list := ` V....D libx264rgb           libx264 H.264 RGB
 V....D h264_mf              H264 via MediaFoundation (codec h264)
 A....D aac                  AAC (Advanced Audio Coding)
`
	if got, err := pickEncoder(list); err != nil || got != "h264_mf" {
		t.Errorf("without x264: %q, %v", got, err)
	}
	if got, err := pickEncoder(list + " V....D libx264              libx264 H.264\n"); err != nil || got != "libx264" {
		t.Errorf("with x264: %q, %v", got, err)
	}
	if _, err := pickEncoder(" V....D libx264  x264\n"); err != ErrNoEncoder {
		t.Errorf("without aac: %v", err)
	}
}

// threeLines is a timeline of three lines: 0 to 2 s, 2 to 3.5 s, 3.5 to 6 s.
func threeLines() Timeline {
	return Timeline{
		Stretches: []Stretch{{10 * s, 16 * s}},
		Lit:       []Lit{{0, 0, 2 * s}, {1, 2 * s, 3500 * time.Millisecond}, {2, 3500 * time.Millisecond, 6 * s}},
	}
}

func TestArgs(t *testing.T) {
	j := Job{Timeline: threeLines(), Cards: []string{"a.png", "b.png", "c.png"}, Audio: "a.wav", Out: "out.mp4", Encoder: "libx264"}
	args, err := Args(j)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	graph := args[indexOf(args, "-filter_complex")+1]
	// Each card shows for its frames and half a crossfade where it meets
	// another: 60+3, 45+6, 75+3; the crossfades start 3 frames before each
	// line.
	for _, want := range []string{
		"[0:v]loop=loop=62:size=1:start=0,setpts=N/30/TB,fps=30[c0]",
		"[1:v]loop=loop=50:size=1:start=0,setpts=N/30/TB,fps=30[c1]",
		"[2:v]loop=loop=77:size=1:start=0,setpts=N/30/TB,fps=30[c2]",
		"[c0][c1]xfade=transition=fade:duration=0.200000:offset=1.900000[x1]",
		"[x1][c2]xfade=transition=fade:duration=0.200000:offset=3.400000[x2]",
		"[x2]scale=trunc(iw/2)*2:trunc(ih/2)*2,format=yuv420p[v]",
	} {
		if !strings.Contains(graph, want) {
			t.Errorf("the graph lacks %s:\n%s", want, graph)
		}
	}
	for _, want := range []string{
		"-framerate 30 -i a.png -framerate 30 -i b.png -framerate 30 -i c.png -i a.wav",
		"-map [v] -map 3:a", "-c:v libx264 -preset veryfast -profile:v high -b:v 10M",
		"-c:a aac -b:a 192k -ac 2 -ar 48000", "-frames:v 180", "-movflags +faststart out.mp4",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("the arguments lack %q:\n%s", want, joined)
		}
	}

	one := Job{Timeline: Timeline{Stretches: []Stretch{{0, 2 * s}}, Lit: []Lit{{4, 0, 2 * s}}}, Cards: []string{"a.png"}, Audio: "a.wav", Out: "o.mp4", Encoder: "h264_mf"}
	args, err = Args(one)
	if err != nil {
		t.Fatal(err)
	}
	if graph := args[indexOf(args, "-filter_complex")+1]; graph != "[0:v]loop=loop=59:size=1:start=0,setpts=N/30/TB,fps=30[c0];[c0]scale=trunc(iw/2)*2:trunc(ih/2)*2,format=yuv420p[v]" {
		t.Errorf("one line's graph: %s", graph)
	}
	if joined := strings.Join(args, " "); !strings.Contains(joined, "-c:v h264_mf -b:v 10M -r 30") {
		t.Errorf("another encoder: %s", joined)
	}

	if _, err := Args(Job{Timeline: threeLines(), Cards: []string{"a.png"}}); err == nil {
		t.Error("a card for three lines")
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

func indexOf(args []string, v string) int {
	for i, a := range args {
		if a == v {
			return i
		}
	}
	return -1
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
	var cards []string
	for k, c := range []color.NRGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}} {
		img := image.NewNRGBA(image.Rect(0, 0, 108, 192))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		path := filepath.Join(dir, "card"+strconv.Itoa(k)+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		cards = append(cards, path)
	}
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
	for _, want := range []string{"Video: h264", "yuv420p", "108x192", "30 fps", "Audio: aac", "48000 Hz", "stereo"} {
		if !strings.Contains(text, want) {
			t.Errorf("the video lacks %q:\n%s", want, text)
		}
	}
	t.Logf("%s made it, %d frames", enc, frameOf(tl.Length()))
}
