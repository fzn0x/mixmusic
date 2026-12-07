package stream

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

// The music video of testdata/ytdlp-omv.json and visionos-player-video.json.
const musicVideoID = "Kq-7hp9i4lE"

// itags returns the itags of vs, in order.
func itags(vs []Video) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Itag
	}
	return out
}

// TestYTDLPVideos lists the video streams yt-dlp found beside the audio, in
// the run that found the audio: those served whole over HTTPS, without
// sound. Storyboards, HLS and the audio go.
func TestYTDLPVideos(t *testing.T) {
	raw, err := os.ReadFile("testdata/ytdlp-omv.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseInfo(raw)
	if err != nil {
		t.Fatal(err)
	}
	if s.Codec != "opus" || s.Size != 7705312 || !strings.HasPrefix(s.MimeType, "audio/webm") {
		t.Errorf("the audio changed: %+v", s)
	}
	want := []string{"160", "278", "394", "133", "242", "395", "134", "243", "396", "135", "244", "397", "298", "302", "398", "299", "303", "399"}
	if got := itags(s.Videos); !slices.Equal(got, want) {
		t.Fatalf("videos %v, want %v", got, want)
	}
	families := map[string]int{}
	for _, v := range s.Videos {
		families[v.Family]++
		if v.URL == "" || v.Header.Get("User-Agent") == "" || v.Size <= 0 || v.Width <= 0 || v.Height <= 0 {
			t.Errorf("%s: %+v", v.Itag, v)
		}
	}
	if families["vp9"] != 6 || families["avc1"] != 6 || families["av01"] != 6 {
		t.Errorf("families %v", families)
	}
	i := slices.IndexFunc(s.Videos, func(v Video) bool { return v.Itag == "243" })
	if v := s.Videos[i]; v.MimeType != `video/webm; codecs="vp9"` || v.Width != 640 || v.Height != 360 || v.FPS != 30 || v.Size != 21115748 {
		t.Errorf("243: %+v", v)
	}
	i = slices.IndexFunc(s.Videos, func(v Video) bool { return v.Itag == "134" })
	if v := s.Videos[i]; v.MimeType != `video/mp4; codecs="avc1.4D401E"` || v.Family != "avc1" {
		t.Errorf("134: %+v", v)
	}
}

// TestDirectVideos lists the video streams YouTube's player API gave the
// direct route, with the audio it plays.
func TestDirectVideos(t *testing.T) {
	f := newFakeTube(t)
	f.answersWith("-video")
	s, err := f.direct().Stream(context.Background(), musicVideoID, QualityBest)
	if err != nil {
		t.Fatal(err)
	}
	if s.Codec != "opus" {
		t.Errorf("the audio is %s", s.Codec)
	}
	if len(s.Videos) != 18 {
		t.Fatalf("%d videos: %v", len(s.Videos), itags(s.Videos))
	}
	for _, v := range s.Videos {
		if v.Header.Get("User-Agent") != visionAgent || v.Size <= 0 || v.Family == "" {
			t.Errorf("%s: %+v", v.Itag, v)
		}
	}
	i := slices.IndexFunc(s.Videos, func(v Video) bool { return v.Itag == "134" })
	if i < 0 {
		t.Fatal("no 134")
	}
	if v := s.Videos[i]; v.MimeType != `video/mp4; codecs="avc1.4D401E"` || v.Width != 640 || v.Height != 360 || v.FPS != 30 || v.Size != 31051398 {
		t.Errorf("134: %+v", v)
	}
}

func TestPickVideo(t *testing.T) {
	raw, err := os.ReadFile("testdata/ytdlp-omv.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseInfo(raw)
	if err != nil {
		t.Fatal(err)
	}
	portrait := []Video{
		{Itag: "p360", Family: "vp9", Width: 360, Height: 640, FPS: 30},
		{Itag: "p480", Family: "vp9", Width: 480, Height: 854, FPS: 30},
		{Itag: "p720", Family: "vp9", Width: 720, Height: 1280, FPS: 30},
	}
	smooth := []Video{
		{Itag: "60", Family: "vp9", Width: 640, Height: 360, FPS: 60, Bitrate: 400},
		{Itag: "30", Family: "vp9", Width: 640, Height: 360, FPS: 30, Bitrate: 500},
	}
	for _, c := range []struct {
		name     string
		vs       []Video
		families []string
		w, h     int
		saver    bool
		want     string
	}{
		// The largest frame, 420 × 236, at 1.5 pixels a point.
		{"vp9 first", s.Videos, []string{"vp9", "avc1"}, 630, 354, false, "243"},
		{"avc1 first", s.Videos, []string{"avc1", "vp9"}, 630, 354, false, "134"},
		{"av01 only", s.Videos, []string{"av01"}, 630, 354, false, "396"},
		{"a family it lacks", s.Videos, []string{"hev1", "vp9"}, 630, 354, false, "243"},
		// At twice that, 480p; the larger view's frames take up to 1080p,
		// no more (#602).
		{"retina", s.Videos, []string{"vp9"}, 840, 472, false, "244"},
		{"a larger frame", s.Videos, []string{"vp9"}, 1300, 731, false, "303"},
		{"no more than 1080p", s.Videos, []string{"vp9"}, 3840, 2160, false, "303"},
		{"data saver", s.Videos, []string{"vp9", "avc1"}, 630, 354, true, "278"},
		{"a small frame", s.Videos, []string{"avc1"}, 390, 219, false, "133"},
		{"portrait", portrait, []string{"vp9"}, 354, 630, false, "p360"},
		{"portrait, large", portrait, []string{"vp9"}, 700, 1200, false, "p720"},
		{"30 fps first", smooth, []string{"vp9"}, 630, 354, false, "30"},
		{"30 fps first, saver", smooth, []string{"vp9"}, 630, 354, true, "30"},
		{"30 fps first, largest", smooth, []string{"vp9"}, 2000, 2000, false, "30"},
	} {
		v, ok := PickVideo(c.vs, c.families, c.w, c.h, c.saver)
		if !ok || v.Itag != c.want {
			t.Errorf("%s: picked %q, %v; want %s", c.name, v.Itag, ok, c.want)
		}
	}
	if v, ok := PickVideo(s.Videos, nil, 630, 354, false); ok {
		t.Errorf("no codec the page plays: picked %s", v.Itag)
	}
	if v, ok := PickVideo(s.Videos, []string{"hev1"}, 630, 354, false); ok {
		t.Errorf("a codec the video lacks: picked %s", v.Itag)
	}
	if v, ok := PickVideo(nil, []string{"vp9"}, 630, 354, false); ok {
		t.Errorf("no video: picked %s", v.Itag)
	}
}

// TestVideoLines names each stream by the height YouTube names it by, in a
// 16:9 frame, landscape or portrait.
func TestVideoLines(t *testing.T) {
	for _, c := range []struct{ w, h, lines int }{
		{256, 144, 144}, {426, 240, 240}, {640, 360, 360}, {854, 480, 480}, {1280, 720, 720},
		{1920, 1080, 1080}, {2560, 1440, 1440}, {3840, 2160, 2160}, {7680, 4320, 4320},
		// Wider than 16:9, as a film's, narrower, and portrait.
		{1920, 800, 1080}, {1440, 1080, 1080}, {1080, 1920, 1080}, {720, 1280, 720}, {1080, 1350, 1080},
		// Sizes a little off.
		{1916, 1076, 1080}, {636, 360, 360}, {0, 0, 0},
	} {
		if got := (Video{Width: c.w, Height: c.h}).Lines(); got != c.lines {
			t.Errorf("%d × %d: %dp, want %dp", c.w, c.h, got, c.lines)
		}
	}
}

// TestPickVideoLines picks the height the user chose: in the first codec
// that has it, else the nearest lower one the video has, else its
// smallest.
func TestPickVideoLines(t *testing.T) {
	raw, err := os.ReadFile("testdata/ytdlp-omv.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseInfo(raw)
	if err != nil {
		t.Fatal(err)
	}
	// A video in 4K whose VP9 alone comes in 1440p and 2160p, as YouTube's do.
	k4 := []Video{
		{Itag: "137", Family: "avc1", Width: 1920, Height: 1080, FPS: 25},
		{Itag: "248", Family: "vp9", Width: 1920, Height: 1080, FPS: 25},
		{Itag: "271", Family: "vp9", Width: 2560, Height: 1440, FPS: 25},
		{Itag: "313", Family: "vp9", Width: 3840, Height: 2160, FPS: 25},
		{Itag: "571", Family: "vp9", Width: 7680, Height: 4320, FPS: 25},
	}
	for _, c := range []struct {
		name     string
		vs       []Video
		families []string
		lines    int
		want     string
	}{
		{"720p", s.Videos, []string{"vp9", "avc1"}, 720, "302"},
		{"720p, avc1 first", s.Videos, []string{"avc1", "vp9"}, 720, "298"},
		{"144p", s.Videos, []string{"vp9"}, 144, "278"},
		{"a height it lacks", s.Videos, []string{"vp9"}, 2160, "303"},
		{"in the codec that has it", k4, []string{"avc1", "vp9"}, 2160, "313"},
		{"1080p in the first", k4, []string{"avc1", "vp9"}, 1080, "137"},
		{"below its smallest", k4, []string{"vp9"}, 144, "248"},
	} {
		v, ok := PickVideoLines(c.vs, c.families, c.lines)
		if !ok || v.Itag != c.want {
			t.Errorf("%s: picked %q, %v; want %s", c.name, v.Itag, ok, c.want)
		}
	}
	if v, ok := PickVideoLines(s.Videos, []string{"hev1"}, 720); ok {
		t.Errorf("a codec the video lacks: picked %s", v.Itag)
	}
}

// TestVideoHeights lists the heights of a video in the codecs the page
// plays, the largest first, from 144p to 2160p.
func TestVideoHeights(t *testing.T) {
	raw, err := os.ReadFile("testdata/ytdlp-omv.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseInfo(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := VideoHeights(s.Videos, []string{"vp9", "avc1"}), []int{1080, 720, 480, 360, 240, 144}; !slices.Equal(got, want) {
		t.Errorf("heights %v, want %v", got, want)
	}
	k4 := []Video{
		{Family: "avc1", Width: 1920, Height: 1080}, {Family: "vp9", Width: 3840, Height: 2160},
		{Family: "vp9", Width: 7680, Height: 4320}, {Family: "av01", Width: 2560, Height: 1440},
	}
	if got, want := VideoHeights(k4, []string{"avc1", "vp9"}), []int{2160, 1080}; !slices.Equal(got, want) {
		t.Errorf("heights %v, want %v", got, want)
	}
	if got := VideoHeights(k4, nil); len(got) != 0 {
		t.Errorf("no codec the page plays: heights %v", got)
	}
}
