package sharevideo

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
)

const (
	// FPS is the video's frame rate.
	FPS = 30
	// blend is how many frames ffmpeg's tmix averages, which fades the
	// card of one line into the next's over as many frames; each change is
	// sent lead frames early, so that the fade is centred on the time the
	// next line starts.
	blend = 9
	lead  = blend / 2
)

// Job is a video to make: the card of each line lit, one for each of the
// timeline's Lit in its order, all the same size; the audio, a WAV of the
// timeline's stretches (WriteAudio); and the MP4 to write.
type Job struct {
	Timeline Timeline
	Cards    []*image.NRGBA
	Audio    string
	Out      string
	// Encoder is the ffmpeg encoder of H.264 to use (Encoder).
	Encoder string
}

// Encoders are the encoders of H.264 a video can be made with, best first:
// x264, then the system's own, then the graphics cards', then OpenH264.
var Encoders = []string{"libx264", "h264_videotoolbox", "h264_mf", "h264_nvenc", "h264_qsv", "h264_amf", "libopenh264"}

// ErrNoEncoder is returned for an ffmpeg that has no encoder of H.264 that
// works, or none of AAC.
var ErrNoEncoder = errors.New("sharevideo: this ffmpeg can't encode H.264 and AAC")

// Encoder returns the first of Encoders the ffmpeg at path has that
// encodes a frame here: ffmpeg lists the encoders of graphics cards this
// computer may not have. It must encode AAC too.
func Encoder(ctx context.Context, path string) (string, error) {
	out, err := proc.Command(ctx, path, "-hide_banner", "-encoders").Output()
	if err != nil {
		return "", fmt.Errorf("sharevideo: asking ffmpeg its encoders: %w", err)
	}
	for _, e := range listed(string(out)) {
		test := proc.Command(ctx, path, "-hide_banner", "-nostdin", "-loglevel", "error",
			"-f", "lavfi", "-i", "color=c=black:s=128x128:r=30:d=0.2", "-c:v", e, "-f", "null", "-")
		if test.Run() == nil {
			return e, nil
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	return "", ErrNoEncoder
}

// listed returns the encoders of Encoders, in their order, that the list
// ffmpeg -encoders prints has, none when it has no encoder of AAC.
func listed(list string) []string {
	has := map[string]bool{}
	for _, line := range strings.Split(list, "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			has[f[1]] = true
		}
	}
	if !has["aac"] {
		return nil
	}
	var out []string
	for _, e := range Encoders {
		if has[e] {
			out = append(out, e)
		}
	}
	return out
}

// frameOf is the frame of the video at d.
func frameOf(d time.Duration) int { return int(math.Round(d.Seconds() * FPS)) }

// Frames returns the card shown in each frame of the video of t: the index
// in Lit of the line lit lead frames later, so that tmix's fade is centred
// on each change.
func Frames(t Timeline) []int {
	total := frameOf(t.Length())
	out := make([]int, total)
	for n := range out {
		out[n] = t.LitAt(time.Duration(n+lead) * time.Second / FPS)
	}
	return out
}

// Args returns ffmpeg's arguments for j, whose frames come raw on its
// input.
func Args(j Job) ([]string, error) {
	if len(j.Timeline.Lit) == 0 || len(j.Cards) != len(j.Timeline.Lit) {
		return nil, fmt.Errorf("sharevideo: %d cards for %d lines", len(j.Cards), len(j.Timeline.Lit))
	}
	size := j.Cards[0].Bounds().Size()
	for _, c := range j.Cards {
		if c.Bounds().Size() != size {
			return nil, errors.New("sharevideo: cards of different sizes")
		}
	}
	length := float64(frameOf(j.Timeline.Length())) / FPS
	args := []string{"-hide_banner", "-nostdin", "-nostats", "-y", "-loglevel", "error", "-progress", "pipe:1",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-video_size", fmt.Sprintf("%dx%d", size.X, size.Y), "-framerate", strconv.Itoa(FPS), "-i", "pipe:0",
		"-i", j.Audio, "-map", "0:v:0", "-map", "1:a:0",
		// The colours as HD video has them, BT.709, which swscale's default
		// shifts a little; then the fades.
		"-vf", fmt.Sprintf("scale=trunc(iw/2)*2:trunc(ih/2)*2:out_color_matrix=bt709:out_range=tv,format=yuv420p,tmix=frames=%d", blend),
		"-c:v", j.Encoder}
	switch j.Encoder {
	case "libx264":
		// The cards hold still: they take much less than the cap.
		args = append(args, "-preset", "veryfast", "-profile:v", "high", "-crf", "18", "-maxrate", "10M", "-bufsize", "20M")
	case "h264_mf":
		// High, not its default Constrained Baseline: it takes the number.
		args = append(args, "-profile:v", "100", "-b:v", "8M")
	default:
		args = append(args, "-b:v", "8M")
	}
	args = append(args, "-g", strconv.Itoa(2*FPS),
		"-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-color_range", "tv",
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
		"-t", seconds(length),
		// Stories ask for MP4s without edit lists.
		"-use_editlist", "0", "-movflags", "+faststart+negative_cts_offsets", j.Out)
	return args, nil
}

// seconds prints s seconds as ffmpeg reads them.
func seconds(s float64) string { return strconv.FormatFloat(s, 'f', 6, 64) }

// Encode makes the video of j with the ffmpeg at path, giving it each
// frame, and tells progress how much of it is made, from 0 to 1.
func Encode(ctx context.Context, path string, j Job, progress func(float64)) error {
	args, err := Args(j)
	if err != nil {
		return err
	}
	cmd := proc.Command(ctx, path, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("sharevideo: starting ffmpeg: %w", err)
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		readProgress(out, j.Timeline.Length(), progress)
	}()
	werr := writeFrames(in, j)
	in.Close()
	<-read
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if line := lastLine(stderr.String()); line != "" {
			return fmt.Errorf("sharevideo: ffmpeg: %s", line)
		}
		return fmt.Errorf("sharevideo: ffmpeg: %w", err)
	}
	return werr
}

// writeFrames writes the frames of j to w, raw: each the pixels of its
// card.
func writeFrames(w io.Writer, j Job) error {
	for _, k := range Frames(j.Timeline) {
		c := j.Cards[k]
		row := 4 * c.Bounds().Dx()
		if c.Stride == row {
			if _, err := w.Write(c.Pix[:row*c.Bounds().Dy()]); err != nil {
				return err
			}
			continue
		}
		for y := range c.Bounds().Dy() {
			if _, err := w.Write(c.Pix[y*c.Stride : y*c.Stride+row]); err != nil {
				return err
			}
		}
	}
	return nil
}

// readProgress reads what ffmpeg's -progress prints and tells progress the
// part of length made.
func readProgress(r io.Reader, length time.Duration, progress func(float64)) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "out_time_us=")
		if !ok || progress == nil || length <= 0 {
			continue
		}
		us, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil || us < 0 {
			continue
		}
		progress(min(float64(us)/float64(length.Microseconds()), 1))
	}
	io.Copy(io.Discard, r)
}

// lastLine is the last line of ffmpeg's errors.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
