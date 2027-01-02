package app

// The picture of music videos, which the native interface shows on the
// now playing page: MyGo draws no video, so a page of MixMusic's own,
// public/video.html, plays it in a web view there. The page fetches the
// picture's stream from the proxy at the stream scheme, one part at a
// time, through Media Source Extensions, and follows the engine's clock,
// which the interface sends it.

import (
	"context"
	"errors"
	"log"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/protocol"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// VideoSource is the stream of the picture of a music video, for the page
// that plays it.
type VideoSource struct {
	// Src is the address of the stream, to which the page adds the bytes
	// it asks for: &range=<first>-<last>.
	Src      string `json:"src"`
	MimeType string `json:"mime"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	// Duration is in seconds.
	Duration float64 `json:"duration"`
	// Init is the first byte after the stream's initialization segment.
	Init int64 `json:"init"`
	// Segments are the parts of the stream the page appends whole: their
	// time and duration in seconds, and their first and last bytes.
	Segments [][4]float64 `json:"segments"`
	// Loop is set on the clip of a moving cover, which the page fetches
	// whole and loops, following no clock (movingcovers.go).
	Loop bool `json:"loop,omitempty"`
	// Song is set on the clip of a song, which a plugin gives (#635), in
	// place of its album's.
	Song bool `json:"-"`
	// Lines is the height YouTube names the stream by, as 1080 for 1080p,
	// and Heights those the video comes in, in the codecs the page plays,
	// from the largest down, for the quality menu (#602). Saver is set
	// while data saver chose the smallest, whatever was asked.
	Lines   int   `json:"-"`
	Heights []int `json:"-"`
	Saver   bool  `json:"-"`
}

// VideoAsk is what Video finds the picture of a music video for.
type VideoAsk struct {
	// Width and Height are the frame's, in pixels, for which Auto picks
	// the stream.
	Width, Height int
	// Families are the codecs the page plays, in the order it prefers
	// them.
	Families []string
	// Lines is the height the user chose, as 1080 for 1080p, or 0 for
	// Auto.
	Lines int
}

// errNotMusicVideo is returned for the picture of a track that is no music
// video.
var errNotMusicVideo = errors.New("only music videos show their picture")

// Video finds the stream of the picture of a music video, the recording
// PrepareStream returned, as ask says: of the height asked for, or, on
// Auto, for the frame, in the first of the codecs the page plays that
// YouTube serves it in. With data saver, the stream is the smallest, unless a
// height was chosen for the metered connection there is (#1620).
func (p *Player) Video(ctx context.Context, t media.Track, ask VideoAsk) (VideoSource, error) {
	source, videoID, err := media.ParseID(t.ID)
	switch {
	case err != nil:
		return VideoSource{}, err
	case source != media.SourceYouTube || !t.MusicVideo():
		return VideoSource{}, errNotMusicVideo
	case p.a.online != nil && p.a.online.Offline():
		return VideoSource{}, player.ErrOffline
	}
	saver := p.a.videoSaver(p.a.settings.Get())
	var heights []int
	pic, err := p.a.proxy.Picture(ctx, videoID, func(vs []stream.Video) (stream.Video, bool) {
		heights = stream.VideoHeights(vs, ask.Families)
		if ask.Lines > 0 && !saver {
			return stream.PickVideoLines(vs, ask.Families, ask.Lines)
		}
		return stream.PickVideo(vs, ask.Families, ask.Width, ask.Height, saver)
	})
	if err != nil {
		return VideoSource{}, err
	}
	src := VideoSource{
		Src:      schemeURL(streamScheme) + strings.TrimPrefix(stream.VideoPath(videoID, pic.Itag), "/"),
		MimeType: pic.MimeType,
		Width:    pic.Width,
		Height:   pic.Height,
		Duration: pic.Duration.Seconds(),
		Init:     pic.Index.Init,
		Segments: make([][4]float64, len(pic.Index.Segments)),
		Lines:    pic.Lines(),
		Heights:  heights,
		Saver:    saver,
	}
	for i, s := range pic.Index.Segments {
		src.Segments[i] = [4]float64{s.Time.Seconds(), s.Duration.Seconds(), float64(s.Start), float64(s.End)}
	}
	return src, nil
}

// videoSaver reports whether data saver has music videos play their smallest
// picture under the settings set, over the connection there is, for which no
// height was chosen.
func (a *App) videoSaver(set settings.Settings) bool {
	_, chosen := set.MusicVideoQualityIn(a.metered.Load())
	return !chosen && a.streamQuality(set) == settings.QualitySaver
}

// VideoSaver is videoSaver for the window, which asks for another picture as it
// changes. It takes no lock, so that a frame may read it: false with no app.
func (s *System) VideoSaver(set settings.Settings) bool {
	return s != nil && s.a != nil && s.a.videoSaver(set)
}

// Clock returns the time of the track the engine plays that is heard now,
// which the picture of a music video follows.
func (p *Player) Clock() time.Duration {
	if e := p.a.nativeEngine(); e != nil {
		return e.Position()
	}
	return 0
}

// SetVideoPage tells the app the page that plays the picture of music
// videos, the only one the stream scheme serves: the page of the window
// that shows the picture, the main window's or the mini player's (#685),
// which takes it from the other as it shows it.
func (a *App) SetVideoPage(page *mygo.Page) { a.videoPage.Store(page) }

// ReleaseVideoPage tells the app that page closed: it serves none then,
// unless the other window's page took the place of page, which stays.
func (a *App) ReleaseVideoPage(page *mygo.Page) { a.videoPage.CompareAndSwap(page, nil) }

// callerPage tells the page that made a request of a custom scheme; tests
// replace it.
var callerPage = mygo.CallerPage

// videoPageOrigin is the origin of the page of the picture, a file of the
// app's frontend.
var videoPageOrigin = videoPageOriginOn(runtime.GOOS)

// videoPageOriginOn is videoPageOrigin on goos: MyGo serves the frontend
// by its own scheme, as schemeURLOn has it.
func videoPageOriginOn(goos string) string {
	return strings.TrimSuffix(schemeURLOn(goos, "mygo"), "/")
}

// videoHandler serves the picture of music videos to their page, and to no
// other: Google's sign-in, or the page of MixMusic's own Spotify device,
// could otherwise make MixMusic find streams, and fetch them.
func (a *App) videoHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if page := a.videoPage.Load(); page == nil || callerPage(r.Context()) != page {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// The page is of another origin than this scheme, and a web view
		// keeps the answer from it unless the answer allows that origin.
		// MyGo allows the app's pages, but on Android it doesn't take
		// https://mygo.localhost for one, and no picture played (#1784).
		const allow = "Access-Control-Allow-Origin"
		if h := w.Header(); h.Get(allow) == "" {
			h.Set(allow, videoPageOrigin)
		}
		if strings.HasPrefix(r.URL.Path, clipPath) {
			a.serveClip(w, r)
			return
		}
		a.proxy.ServeVideo(w, r)
	})
}

// handleVideo serves the stream scheme to the page of the picture of music
// videos. Schemes must be handled before the windows that use them open.
func (a *App) handleVideo() {
	if err := protocol.Handle(streamScheme, a.videoHandler()); err != nil {
		log.Printf("mixmusic: the picture of music videos can't load: %v", err)
	}
}

// WebViewProblem tells why music videos can't show their picture here, in
// plain words, or "" when they can: their page needs the system's web view.
func (s *System) WebViewProblem() string {
	if err := needWebView(webViewVideos); err != nil {
		return ErrorWords(err)
	}
	return ""
}

// WebViewMissing is WebViewProblem for what only offers music videos, as the
// rows of the settings: on Linux it finds WebKitGTK's files without loading
// it, which takes memory and holds up the window (#1927). Where it finds none
// it asks as WebViewProblem does, which loads it only if it is kept somewhere
// else.
func (s *System) WebViewMissing() string {
	if webKitInstalled() {
		return ""
	}
	return s.WebViewProblem()
}

// MiniPlayerOpen reports whether the mini player is open: the main window
// shows no music video meanwhile, the mini player may (#685). Frames ask
// it.
func (s *System) MiniPlayerOpen() bool { return s.a.miniOpen.Load() }
