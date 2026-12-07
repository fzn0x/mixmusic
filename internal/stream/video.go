package stream

import (
	"cmp"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Video is a stream of the picture of a video, without its sound, as
// YouTube serves it beside the audio: a DASH stream, whose index is at its
// start, for a page to play through Media Source Extensions.
type Video struct {
	Itag   string
	URL    string
	Header http.Header
	// MimeType names its container and codec, as Media Source Extensions
	// take them: video/webm; codecs="vp9".
	MimeType string
	// Family is the family of its codec: "vp9", "avc1" or "av01".
	Family        string
	Width, Height int
	FPS           float64
	// Size is the length of the stream in bytes, 0 when unknown.
	Size int64
	// Bitrate is in kbit/s.
	Bitrate float64
}

// videoFamily returns the family of a video codec, as YouTube and yt-dlp
// name it, or "" for one MixMusic doesn't play.
func videoFamily(codec string) string {
	switch {
	case codec == "vp9" || strings.HasPrefix(codec, "vp09."):
		return "vp9"
	case strings.HasPrefix(codec, "avc1."):
		return "avc1"
	case strings.HasPrefix(codec, "av01."):
		return "av01"
	}
	return ""
}

// ytdlpVideos returns the video streams of the formats yt-dlp lists: those
// served whole over HTTPS, without sound. YouTube's storyboards, its HLS
// streams and its streams with sound go.
func ytdlpVideos(formats []ytFormat) []Video {
	var out []Video
	for _, f := range formats {
		family := videoFamily(f.VCodec)
		if f.Protocol != "https" || f.URL == "" || family == "" || f.ACodec != "none" && f.ACodec != "" ||
			f.Ext != "webm" && f.Ext != "mp4" || f.Width <= 0 || f.Height <= 0 {
			continue
		}
		v := Video{
			Itag:     f.FormatID,
			URL:      f.URL,
			Header:   http.Header{},
			MimeType: "video/" + f.Ext + `; codecs="` + f.VCodec + `"`,
			Family:   family,
			Width:    f.Width,
			Height:   f.Height,
			FPS:      f.FPS,
			Size:     f.Filesize,
			Bitrate:  f.TBR,
		}
		for k, val := range f.Headers {
			v.Header.Set(k, val)
		}
		out = append(out, v)
	}
	return out
}

// directVideos returns the video streams of the formats YouTube's player
// API gave the direct route: those that play as given, unencrypted, and
// whole. length is the video's, 0 when unknown.
func directVideos(formats []playerFormat, length time.Duration) []Video {
	var out []Video
	for _, f := range formats {
		if !strings.HasPrefix(f.MimeType, "video/") || !f.direct() || len(f.DrmFamilies) > 0 ||
			f.Type == "FORMAT_STREAM_TYPE_OTF" || f.TargetDurationSec != 0 || f.Width <= 0 || f.Height <= 0 {
			continue
		}
		family := videoFamily(f.codec())
		if family == "" {
			continue
		}
		bitrate := f.AverageBitrate
		if bitrate == 0 {
			bitrate = f.Bitrate
		}
		v := Video{
			Itag:     strconv.Itoa(f.Itag),
			URL:      f.URL,
			Header:   http.Header{},
			MimeType: f.MimeType,
			Family:   family,
			Width:    int(f.Width),
			Height:   int(f.Height),
			FPS:      float64(f.FPS),
			Size:     int64(f.ContentLength),
			Bitrate:  float64(bitrate) / 1000,
		}
		v.Header.Set("User-Agent", visionAgent)
		out = append(out, v)
	}
	return out
}

// maxVideoLines bounds the streams PickVideo takes, by Lines: 1080 lines
// fill the larger view of the now playing page on most displays (#602),
// and a stream of more costs several times the data and the decoding for
// little more to see. A height the user chooses goes past it.
const maxVideoLines = 1080

// videoClasses are the heights YouTube names its pictures by, as 1080p.
var videoClasses = []int{144, 240, 360, 480, 720, 1080, 1440, 2160, 4320}

// The heights VideoHeights offers, from the smallest to the largest.
const (
	minVideoHeight = 144
	maxVideoHeight = 2160
)

// Lines is the height YouTube names the stream by, as 1080 for 1080p: the
// height of the 16:9 frame the picture fits, landscape or portrait, at the
// nearest of videoClasses. A picture of 1920 × 800 is 1080p, as one of
// 1080 × 1920 is.
func (v Video) Lines() int {
	short, long := min(v.Width, v.Height), max(v.Width, v.Height)
	if short <= 0 {
		return 0
	}
	n := float64(max(short, (long*9+15)/16))
	near := videoClasses[0]
	for _, c := range videoClasses {
		if math.Abs(math.Log(float64(c)/n)) < math.Abs(math.Log(float64(near)/n)) {
			near = c
		}
	}
	return near
}

// PickVideo picks the stream of a video to show in a frame of w × h
// pixels: of the first of families, the codecs the page plays in the order
// it prefers them, that the video has a stream of, the smallest at least
// that large, else the largest, of at most maxVideoLines lines; with
// saver, the smallest. Of two of a size, it takes the one of at most 30
// frames a second, which the page decodes more easily, else the smaller.
func PickVideo(vs []Video, families []string, w, h int, saver bool) (Video, bool) {
	for _, family := range families {
		of := videosOf(vs, family, func(v Video) bool { return v.Lines() <= maxVideoLines })
		if len(of) == 0 {
			continue
		}
		if saver {
			return of[0], true
		}
		for _, v := range of {
			if v.Width >= w && v.Height >= h {
				return v, true
			}
		}
		largest := of[len(of)-1].Width * of[len(of)-1].Height
		for _, v := range of {
			if v.Width*v.Height == largest {
				return v, true
			}
		}
	}
	return Video{}, false
}

// PickVideoLines picks the stream of a video of lines lines, as 1080 for
// 1080p, the height the user chose (#602): of the first of families that
// the video has it in, or, for a video without it, the nearest lower
// height it has, else its smallest. Of two of a height, it takes the one
// of at most 30 frames a second, else the smaller.
func PickVideoLines(vs []Video, families []string, lines int) (Video, bool) {
	best, least := 0, 0
	for _, v := range vs {
		n := v.Lines()
		if n == 0 || v.Height <= 0 || !slices.Contains(families, v.Family) {
			continue
		}
		if n <= lines {
			best = max(best, n)
		}
		if least == 0 || n < least {
			least = n
		}
	}
	if best == 0 {
		best = least
	}
	for _, family := range families {
		if of := videosOf(vs, family, func(v Video) bool { return v.Lines() == best }); len(of) > 0 {
			return of[0], true
		}
	}
	return Video{}, false
}

// VideoHeights returns the heights a video's picture comes in, as 1080
// for 1080p, in the codecs of families, from the largest down: those from
// 144p to 2160p, which the quality menu offers (#602).
func VideoHeights(vs []Video, families []string) []int {
	var out []int
	for _, v := range vs {
		n := v.Lines()
		if n >= minVideoHeight && n <= maxVideoHeight && v.Height > 0 && slices.Contains(families, v.Family) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

// videosOf returns the streams of vs of family that keep holds for, the
// smallest first; of two of a size, the one of at most 30 frames a second
// first, then the one of fewer bits.
func videosOf(vs []Video, family string, keep func(Video) bool) []Video {
	var of []Video
	for _, v := range vs {
		if v.Family == family && v.Width > 0 && v.Height > 0 && keep(v) {
			of = append(of, v)
		}
	}
	slices.SortStableFunc(of, func(a, b Video) int {
		return cmp.Or(cmp.Compare(a.Width*a.Height, b.Width*b.Height), compareBool(a.FPS > 30, b.FPS > 30), cmp.Compare(a.Bitrate, b.Bitrate))
	})
	return of
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}
