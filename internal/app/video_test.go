package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/clips"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// The music video of the stream package's test data, and the size of its
// stream 243, VP9 in WebM, whose first bytes are there.
const (
	musicVideoID = "Kq-7hp9i4lE"
	size243      = 21115748
)

var musicVideo = media.Track{ID: "yt:" + musicVideoID, Source: media.SourceYouTube, Title: "Ajen ajen", Video: true, VideoType: media.VideoOfficial}

// headStream is a stream of size bytes whose first bytes are head.
type headStream struct {
	head []byte
	size int64
	at   int64
}

func (s *headStream) Read(p []byte) (int, error) {
	if s.at >= s.size {
		return 0, io.EOF
	}
	n := min(int64(len(p)), s.size-s.at)
	for i := range n {
		if off := s.at + i; off < int64(len(s.head)) {
			p[i] = s.head[off]
		} else {
			p[i] = 0
		}
	}
	s.at += n
	return int(n), nil
}

func (s *headStream) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		s.at = off
	case io.SeekCurrent:
		s.at += off
	case io.SeekEnd:
		s.at = s.size + off
	}
	return s.at, nil
}

// videoApp is an app whose yt-dlp finds the audio of musicVideoID and two
// streams of its picture in VP9, 243 and a smaller 278, served by a
// server of its own, with settings s.
func videoApp(t *testing.T, s settings.Settings) *App {
	t.Helper()
	head, err := os.ReadFile("../stream/testdata/video-243-head.webm")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, &headStream{head: head, size: size243})
	}))
	t.Cleanup(srv.Close)
	r := stream.NewResolver(nil, "")
	r.Run = func(context.Context, ...string) ([]byte, error) {
		u := func(itag string) string {
			return fmt.Sprintf("%s/v?itag=%s&expire=%d", srv.URL, itag, time.Now().Add(6*time.Hour).Unix())
		}
		video := func(itag string, w, h int) string {
			return fmt.Sprintf(`{"format_id": %q, "url": %q, "ext": "webm", "protocol": "https", "vcodec": "vp9", "acodec": "none",
				"width": %d, "height": %d, "fps": 30, "filesize": %d}`, itag, u(itag), w, h, size243)
		}
		return fmt.Appendf(nil, `{"url": %q, "ext": "webm", "acodec": "opus", "filesize": 5, "formats": [%s, %s]}`,
			u("251"), video("243", 640, 360), video("278", 256, 144)), nil
	}
	f, err := store.Open(filepath.Join(t.TempDir(), "settings.json"), s)
	if err != nil {
		t.Fatal(err)
	}
	return &App{proxy: stream.NewProxy(r), settings: f}
}

func TestPlayerVideo(t *testing.T) {
	p := &Player{videoApp(t, settings.Default())}
	src, err := p.Video(context.Background(), musicVideo, VideoAsk{Width: 630, Height: 354, Families: []string{"avc1", "vp9"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := schemeURL(streamScheme) + "video/" + musicVideoID + "?itag=243"; src.Src != want {
		t.Errorf("src %q, want %q", src.Src, want)
	}
	if src.MimeType != `video/webm; codecs="vp9"` || src.Width != 640 || src.Height != 360 || src.Init != 220 {
		t.Errorf("%+v", src)
	}
	if len(src.Segments) != 97 || src.Segments[0][0] != 0 || src.Segments[0][2] != 1876 || src.Segments[96][3] != size243-1 {
		t.Errorf("%d segments, from %v to %v", len(src.Segments), src.Segments[0], src.Segments[len(src.Segments)-1])
	}
	if src.Duration < 474 || src.Duration > 475 {
		t.Errorf("lasts %.1fs", src.Duration)
	}
	// The heights it comes in, for the quality menu, and one chosen (#602).
	if src.Lines != 360 || !slices.Equal(src.Heights, []int{360, 144}) || src.Saver {
		t.Errorf("%dp of %v, saver %v", src.Lines, src.Heights, src.Saver)
	}
	if src, err := p.Video(context.Background(), musicVideo, VideoAsk{Width: 630, Height: 354, Families: []string{"vp9"}, Lines: 144}); err != nil || src.Width != 256 {
		t.Errorf("144p chosen: %d × %d, %v", src.Width, src.Height, err)
	}
	if src, err := p.Video(context.Background(), musicVideo, VideoAsk{Width: 100, Height: 56, Families: []string{"vp9"}, Lines: 1080}); err != nil || src.Width != 640 {
		t.Errorf("1080p chosen of a video of 360p: %d × %d, %v", src.Width, src.Height, err)
	}

	saver := settings.Default()
	saver.Quality = settings.QualitySaver
	p = &Player{videoApp(t, saver)}
	if src, err := p.Video(context.Background(), musicVideo, VideoAsk{Width: 630, Height: 354, Families: []string{"vp9"}}); err != nil || src.Width != 256 || !src.Saver {
		t.Errorf("data saver: %d × %d, %v", src.Width, src.Height, err)
	}
	// Whatever height was chosen.
	if src, err := p.Video(context.Background(), musicVideo, VideoAsk{Width: 630, Height: 354, Families: []string{"vp9"}, Lines: 360}); err != nil || src.Width != 256 {
		t.Errorf("data saver, 360p chosen: %d × %d, %v", src.Width, src.Height, err)
	}
	// But one chosen for the metered connection there is (#1620).
	saver.MusicVideoQualityOnMetered = 360
	p = &Player{videoApp(t, saver)}
	for metered, want := range map[bool]int{true: 640, false: 256} {
		p.a.metered.Store(metered)
		if src, err := p.Video(context.Background(), musicVideo, VideoAsk{Width: 100, Height: 56, Families: []string{"vp9"}, Lines: 360}); err != nil || src.Width != want || src.Saver == metered {
			t.Errorf("data saver, 360p chosen on metered, metered %v: %d × %d, saver %v, %v", metered, src.Width, src.Height, src.Saver, err)
		}
	}
	for _, other := range []media.Track{
		{ID: "yt:w3XzgjlKFjc", Source: media.SourceYouTube, Title: "a song"},
		{ID: "yt:w3XzgjlKFjc", Source: media.SourceYouTube, Title: "an episode", Video: true, VideoType: "MUSIC_VIDEO_TYPE_PODCAST_EPISODE"},
		{ID: media.ID(media.SourceSpotify, "abc"), Source: media.SourceSpotify, Title: "a Spotify track", Video: true},
	} {
		if _, err := p.Video(context.Background(), other, VideoAsk{Width: 630, Height: 354, Families: []string{"vp9"}}); !errors.Is(err, errNotMusicVideo) {
			t.Errorf("%s: %v", other.Title, err)
		}
	}
}

// TestVideoHandlerServesItsPageOnly serves the picture of music videos to
// their page only, while it is open.
func TestVideoHandlerServesItsPageOnly(t *testing.T) {
	a := videoApp(t, settings.Default())
	var caller *mygo.Page
	saved := callerPage
	callerPage = func(context.Context) *mygo.Page { return caller }
	t.Cleanup(func() { callerPage = saved })
	h := a.videoHandler()
	ask := func(path string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://stream.localhost"+path, nil))
		return rec.Code
	}
	page, other := new(mygo.Page), new(mygo.Page)
	part := "/video/" + musicVideoID + "?itag=243&range=0-99"
	for _, c := range []struct {
		name         string
		open, caller *mygo.Page
		path         string
		want         int
	}{
		{"no page open", nil, nil, part, http.StatusForbidden},
		{"no page asks", page, nil, part, http.StatusForbidden},
		{"another page", page, other, part, http.StatusForbidden},
		{"its page", page, page, part, http.StatusPartialContent},
		{"its page, the audio", page, page, "/yt/" + musicVideoID, http.StatusNotFound},
	} {
		a.SetVideoPage(c.open)
		caller = c.caller
		if got := ask(c.path); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// TestVideoHandlerLetsItsPageRead allows the page of the picture, whose
// origin isn't the stream scheme's, to read what the scheme serves it, a
// refusal's status too: MyGo allows the app's pages itself, but on Android
// it doesn't know theirs, and the web view kept the picture from the page
// (#1784). Another page is allowed nothing.
func TestVideoHandlerLetsItsPageRead(t *testing.T) {
	const allow = "Access-Control-Allow-Origin"
	a := videoApp(t, settings.Default())
	a.clips = clips.NewStore(t.TempDir(), 1<<20)
	page, other := new(mygo.Page), new(mygo.Page)
	caller := page
	saved := callerPage
	callerPage = func(context.Context) *mygo.Page { return caller }
	t.Cleanup(func() { callerPage = saved })
	a.SetVideoPage(page)
	h := a.videoHandler()
	ask := func(path, allowed string) string {
		rec := httptest.NewRecorder()
		if allowed != "" {
			rec.Header().Set(allow, allowed) // as MyGo sets it before the handler
		}
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://stream.localhost"+path, nil))
		return rec.Header().Get(allow)
	}
	part := "/video/" + musicVideoID + "?itag=243&range=0-99"
	for name, path := range map[string]string{
		"a part of the picture": part,
		"a clip":                clipPath + "none.mp4",
		"no such path":          "/yt/" + musicVideoID,
	} {
		if got := ask(path, ""); got != videoPageOrigin {
			t.Errorf("%s: allowed to %q, want %q", name, got, videoPageOrigin)
		}
	}
	if got := ask(part, "http://localhost:5173"); got != "http://localhost:5173" {
		t.Errorf("the origin MyGo allowed became %q", got)
	}
	caller = other
	if got := ask(part, ""); got != "" {
		t.Errorf("another page is allowed to read it, from %q", got)
	}
}

// TestVideoPageOrigin is the origin a web view gives the picture's page.
func TestVideoPageOrigin(t *testing.T) {
	for goos, want := range map[string]string{
		"android": "https://mygo.localhost",
		"windows": "http://mygo.localhost",
		"darwin":  "mygo://localhost",
		"ios":     "mygo://localhost",
		"linux":   "mygo://localhost",
	} {
		if got := videoPageOriginOn(goos); got != want {
			t.Errorf("on %s, the page's origin = %q, want %q", goos, got, want)
		}
	}
}

// TestReleaseVideoPage serves the page of the window that shows the picture
// to it alone: the main window's page, which closes after the mini
// player's took its place, doesn't take the mini player's away (#685).
func TestReleaseVideoPage(t *testing.T) {
	a := &App{}
	main, mini := new(mygo.Page), new(mygo.Page)
	a.SetVideoPage(main)
	a.SetVideoPage(mini)
	a.ReleaseVideoPage(main)
	if got := a.videoPage.Load(); got != mini {
		t.Errorf("the main window's page closing leaves the page %p, not the mini player's %p", got, mini)
	}
	a.ReleaseVideoPage(mini)
	if got := a.videoPage.Load(); got != nil {
		t.Errorf("the mini player's page closing leaves the page %p", got)
	}
}
