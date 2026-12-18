package sharevideo

import (
	"bufio"
	"context"
	"errors"
	"fmt"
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
	// crossfade is how long the card of one line fades into the next's,
	// in frames, centred on the time the next line starts.
	crossfade = 6
	// bitrate is the video's bit rate: well above what Stories encode
	// their videos again at, so that theirs is the only loss.
	bitrate = "10M"
)

// Job is a video to make: the card of each line lit, as PNG files of the
// same size, one for each of the timeline's Lit in its order; the audio,
// a WAV of the timeline's stretches (WriteAudio); and the MP4 to write.
type Job struct {
	Timeline Timeline
	Cards    []string
	Audio    string
	Out      string
	// Encoder is the ffmpeg encoder of H.264 to use (Encoder).
	Encoder string
}

// Encoders are the encoders of H.264 a video can be made with, best first:
// x264, then the system's own, which builds of ffmpeg without x264 have.
var Encoders = []string{"libx264", "h264_videotoolbox", "h264_mf", "libopenh264"}

// ErrNoEncoder is returned for an ffmpeg that has no encoder of H.264 or
// of AAC.
var ErrNoEncoder = errors.New("sharevideo: this ffmpeg can't encode H.264 and AAC")

// Encoder returns the best of Encoders the ffmpeg at path has, which must
// encode AAC too.
func Encoder(ctx context.Context, path string) (string, error) {
	out, err := proc.Command(ctx, path, "-hide_banner", "-encoders").Output()
	if err != nil {
		return "", fmt.Errorf("sharevideo: asking ffmpeg its encoders: %w", err)
	}
	return pickEncoder(string(out))
}

// pickEncoder picks the encoder of H.264 of the list ffmpeg -encoders
// prints.
func pickEncoder(list string) (string, error) {
	has := map[string]bool{}
	for _, line := range strings.Split(list, "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			has[f[1]] = true
		}
	}
	if !has["aac"] {
		return "", ErrNoEncoder
	}
	for _, e := range Encoders {
		if has[e] {
			return e, nil
		}
	}
	return "", ErrNoEncoder
}

// frameOf is the frame of the video at d.
func frameOf(d time.Duration) int { return int(math.Round(d.Seconds() * FPS)) }

// Args returns ffmpeg's arguments for j. Each card is read once and shown
// for its frames, the frames of a line's time and half a crossfade on
// each side it meets another; each crossfade starts half of one before the
// next line, so that the lines light as the audio sings them.
func Args(j Job) ([]string, error) {
	lit := j.Timeline.Lit
	if len(lit) == 0 || len(j.Cards) != len(lit) {
		return nil, fmt.Errorf("sharevideo: %d cards for %d lines", len(j.Cards), len(lit))
	}
	total := frameOf(j.Timeline.Length())
	// ends[k] is the frame line k ends at.
	ends := make([]int, len(lit))
	for k, l := range lit {
		ends[k] = frameOf(l.To)
	}
	ends[len(ends)-1] = total
	half := crossfade / 2
	if len(lit) > 1 {
		// No line is shorter than a crossfade.
		prev := 0
		for _, e := range ends {
			if e-prev < crossfade {
				half = 0
				break
			}
			prev = e
		}
	}
	args := []string{"-hide_banner", "-nostdin", "-y", "-loglevel", "error", "-progress", "pipe:1", "-nostats"}
	for _, card := range j.Cards {
		args = append(args, "-framerate", strconv.Itoa(FPS), "-i", card)
	}
	args = append(args, "-i", j.Audio)

	var graph []string
	start := 0
	for k := range lit {
		n := ends[k] - start
		if k > 0 {
			n += half
		}
		if k < len(lit)-1 {
			n += half
		}
		start = ends[k]
		// The loop gives no frame rate, which xfade needs: fps sets
		// it, keeping the frames.
		graph = append(graph, fmt.Sprintf("[%d:v]loop=loop=%d:size=1:start=0,setpts=N/%d/TB,fps=%d[c%d]", k, max(n-1, 0), FPS, FPS, k))
	}
	last := "c0"
	for k := 1; k < len(lit); k++ {
		out := fmt.Sprintf("x%d", k)
		if half == 0 {
			graph = append(graph, fmt.Sprintf("[%s][c%d]concat=n=2:v=1:a=0[%s]", last, k, out))
		} else {
			offset := float64(ends[k-1]-half) / FPS
			graph = append(graph, fmt.Sprintf("[%s][c%d]xfade=transition=fade:duration=%s:offset=%s[%s]",
				last, k, seconds(float64(crossfade)/FPS), seconds(offset), out))
		}
		last = out
	}
	graph = append(graph, fmt.Sprintf("[%s]scale=trunc(iw/2)*2:trunc(ih/2)*2,format=yuv420p[v]", last))

	args = append(args, "-filter_complex", strings.Join(graph, ";"), "-map", "[v]", "-map", fmt.Sprintf("%d:a", len(lit)))
	args = append(args, "-c:v", j.Encoder)
	switch j.Encoder {
	case "libx264":
		args = append(args, "-preset", "veryfast", "-profile:v", "high", "-b:v", bitrate, "-maxrate", "12M", "-bufsize", "20M")
	default:
		args = append(args, "-b:v", bitrate)
	}
	args = append(args, "-r", strconv.Itoa(FPS), "-g", strconv.Itoa(2*FPS), "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "192k", "-ac", "2", "-ar", "48000",
		"-frames:v", strconv.Itoa(total), "-movflags", "+faststart", j.Out)
	return args, nil
}

// seconds prints s seconds as ffmpeg reads them.
func seconds(s float64) string { return strconv.FormatFloat(s, 'f', 6, 64) }

// Encode makes the video of j with the ffmpeg at path, and tells progress
// how much of it is made, from 0 to 1, as it goes.
func Encode(ctx context.Context, path string, j Job, progress func(float64)) error {
	args, err := Args(j)
	if err != nil {
		return err
	}
	cmd := proc.Command(ctx, path, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("sharevideo: starting ffmpeg: %w", err)
	}
	readProgress(out, j.Timeline.Length(), progress)
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if line := lastLine(stderr.String()); line != "" {
			return fmt.Errorf("sharevideo: ffmpeg: %s", line)
		}
		return fmt.Errorf("sharevideo: ffmpeg: %w", err)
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
}

// lastLine is the last line of ffmpeg's errors.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
