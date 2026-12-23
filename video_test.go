package main

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestVideoSend(t *testing.T) {
	src := &app.VideoSource{Src: "stream://localhost/video/a?itag=243"}
	other := &app.VideoSource{Src: "stream://localhost/video/b?itag=243"}
	at := time.Unix(1000, 0)
	playing := videoSent{src: src.Src, active: true, playing: true, pos: 10 * time.Second, at: at}
	paused := videoSent{src: src.Src, active: true, pos: 10 * time.Second, at: at}
	idle := videoSent{src: src.Src, at: at}
	for _, c := range []struct {
		name string
		prev videoSent
		want videoWant
		now  time.Time
		send bool
	}{
		{"the first picture", videoSent{}, videoWant{src: src, active: true, playing: true}, at, true},
		{"another picture", playing, videoWant{src: other, active: true, playing: true}, at, true},
		{"playing, soon after", playing, videoWant{src: src, active: true, playing: true, pos: 11 * time.Second}, at.Add(100 * time.Millisecond), false},
		{"playing, a while after", playing, videoWant{src: src, active: true, playing: true}, at.Add(videoEvery), true},
		{"paused", playing, videoWant{src: src, active: true, pos: 10 * time.Second}, at.Add(time.Millisecond), true},
		{"buffering", playing, videoWant{src: src, active: true, pos: 10 * time.Second}, at.Add(time.Millisecond), true},
		{"paused, a while after", paused, videoWant{src: src, active: true, pos: 10 * time.Second}, at.Add(time.Hour), false},
		{"a seek while paused", paused, videoWant{src: src, active: true, pos: 42 * time.Second}, at.Add(time.Millisecond), true},
		{"resumed", paused, videoWant{src: src, active: true, playing: true, pos: 10 * time.Second}, at.Add(time.Millisecond), true},
		{"no longer shown", playing, videoWant{src: src}, at.Add(time.Millisecond), true},
		{"still not shown", idle, videoWant{src: src}, at.Add(time.Hour), false},
		{"shown again", idle, videoWant{src: src, active: true, playing: true}, at.Add(time.Millisecond), true},
		{"a theme's tint", playing, videoWant{src: src, active: true, playing: true, filter: videoFilter}, at.Add(time.Millisecond), true},
		{"another speed", playing, videoWant{src: src, active: true, playing: true, rate: 1.5}, at.Add(time.Millisecond), true},
		{"nothing to play", videoSent{}, videoWant{}, at, false},
	} {
		if got := videoSend(c.prev, c.want, c.now); got != c.send {
			t.Errorf("%s: send %v, want %v", c.name, got, c.send)
		}
	}
}

func TestVideoShape(t *testing.T) {
	wide := []media.Image{{URL: "s", Width: 60, Height: 60}, {URL: "l", Width: 400, Height: 225}}
	for _, c := range []struct {
		name   string
		images []media.Image
		src    *app.VideoSource
		w, h   float32
	}{
		{"a thumbnail of 16:9", wide, nil, 420, 236},
		{"its stream's shape first", wide, &app.VideoSource{Width: 480, Height: 854}, 236, 420},
		{"a square stream", wide, &app.VideoSource{Width: 480, Height: 480}, 420, 420},
		{"no thumbnail", nil, nil, 420, 236},
		{"a strip", []media.Image{{Width: 1000, Height: 10}}, nil, 420, 175},
	} {
		w, h := videoShape(videoAspect(c.images, c.src), 420)
		if w != c.w || h != c.h {
			t.Errorf("%s: %v × %v, want %v × %v", c.name, w, h, c.w, c.h)
		}
	}
}

// fakePage is the page of the picture as a videoLink talks to it: it keeps
// the scripts it runs, and answers with status, which plays the picture
// loaded last, as the page's does.
type fakePage struct {
	mu      sync.Mutex
	scripts []string
	status  videoStatus
	err     error // what the next call fails with
	ran     chan string
}

func newFakePage() *fakePage { return &fakePage{ran: make(chan string, 100)} }

func (f *fakePage) call(_ context.Context, js string) (videoStatus, error) {
	f.mu.Lock()
	f.scripts = append(f.scripts, js)
	if desc, ok := strings.CutPrefix(js, "return mv.load("); ok {
		var src app.VideoSource
		if json.Unmarshal([]byte(strings.TrimSuffix(desc, ")")), &src) == nil {
			f.status = videoStatus{Src: src.Src}
		}
	}
	if js == "return mv.clear()" {
		f.status = videoStatus{}
	}
	st, err := f.status, f.err
	f.err = nil
	f.mu.Unlock()
	f.ran <- js
	return st, err
}

// fails has the next call fail with err.
func (f *fakePage) fails(err error) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
}

// next returns the next script the page runs.
func (f *fakePage) next(t *testing.T) string {
	t.Helper()
	select {
	case js := <-f.ran:
		return js
	case <-time.After(5 * time.Second):
		t.Fatal("the page heard nothing")
		return ""
	}
}

// none checks that the page runs nothing more for a while.
func (f *fakePage) none(t *testing.T) {
	t.Helper()
	select {
	case js := <-f.ran:
		t.Errorf("the page ran %s", js)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestVideoLink(t *testing.T) {
	page := newFakePage()
	reports := make(chan videoStatus, 10)
	l := newVideoLink(page.call, func() time.Duration { return 61500 * time.Millisecond }, func(st videoStatus) { reports <- st })
	t.Cleanup(l.close)
	src := &app.VideoSource{Src: "stream://localhost/video/a?itag=243", MimeType: `video/webm; codecs="vp9"`, Init: 220}

	page.status = videoStatus{Src: src.Src}
	l.post(videoCmd{src: src, active: true, playing: true})
	if js := page.next(t); !strings.HasPrefix(js, "return mv.load(") || !strings.Contains(js, `"init":220`) {
		t.Errorf("loads with %s", js)
	}
	if js := page.next(t); !strings.Contains(js, "mv.sync({at: 61.5000, sentAt: ") || !strings.Contains(js, "playing: true, active: true") {
		t.Errorf("syncs with %s", js)
	}
	if st := <-reports; st.Src != src.Src || st.Shown {
		t.Errorf("reported %+v", st)
	}
	// The same picture loads once, and the same status isn't told again.
	l.post(videoCmd{src: src, active: true})
	if js := page.next(t); !strings.Contains(js, "playing: false, active: true") {
		t.Errorf("pauses with %s", js)
	}
	page.mu.Lock()
	page.status.Shown = true
	page.mu.Unlock()
	l.post(videoCmd{src: src, active: false})
	if js := page.next(t); !strings.Contains(js, "active: false") {
		t.Errorf("stops with %s", js)
	}
	if st := <-reports; !st.Shown {
		t.Errorf("reported %+v", st)
	}
	select {
	case st := <-reports:
		t.Errorf("reported %+v more", st)
	default:
	}
	// A page that doesn't answer in time is told the picture again.
	page.fails(context.DeadlineExceeded)
	l.post(videoCmd{src: src, active: true, playing: true})
	page.next(t)
	l.post(videoCmd{src: src, active: true, playing: true})
	if js := page.next(t); !strings.HasPrefix(js, "return mv.load(") {
		t.Errorf("after no answer, %s", js)
	}
	page.next(t)
	if st := <-reports; st.Src != src.Src || st.Shown {
		t.Errorf("reported %+v after loading it again", st)
	}
	// So is one that lost it, as when it loaded again.
	page.mu.Lock()
	page.status = videoStatus{}
	page.mu.Unlock()
	l.post(videoCmd{src: src, active: true, playing: true})
	page.next(t)
	if st := <-reports; st.Src != "" {
		t.Errorf("reported %+v", st)
	}
	l.post(videoCmd{src: src, active: true, playing: true})
	if js := page.next(t); !strings.HasPrefix(js, "return mv.load(") {
		t.Errorf("after a page that lost the picture, %s", js)
	}
	page.next(t)
	<-reports
	// What the page throws is why the picture failed.
	page.fails(pageError{"mv is not defined"})
	l.post(videoCmd{src: src, active: true, playing: true})
	page.next(t)
	if st := <-reports; st.Src != src.Src || st.Failed != "mv is not defined" {
		t.Errorf("reported %+v", st)
	}

	l.post(videoCmd{})
	if js := page.next(t); js != "return mv.clear()" {
		t.Errorf("clears with %s", js)
	}
	l.post(videoCmd{})
	page.none(t)
}

// videoShell is a test shell playing a music video, whose picture shows:
// its web view is a nil one, which places nowhere, and its page fake.
func videoShell(t *testing.T, track media.Track) (*shell, *ui.Tester, *fakePage, *app.VideoSource) {
	t.Helper()
	return videoShellOf(t, track, track, nil)
}

// videoShellOf is videoShell for the track that plays whose picture is
// rec's: a song's music video (#686). before runs once the shell is made.
func videoShellOf(t *testing.T, track, rec media.Track, before func(s *shell)) (*shell, *ui.Tester, *fakePage, *app.VideoSource) {
	t.Helper()
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.MusicVideos = true
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel.Set("")
	page := newFakePage()
	s.video.view = (*mygo.WebView)(nil)
	s.video.families = []string{"vp9", "avc1"}
	s.video.link = newVideoLink(page.call, func() time.Duration { return 0 }, func(st videoStatus) {
		s.update(func() { s.videoTold(st) })
	})
	t.Cleanup(s.video.link.close)
	src := &app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: `video/webm; codecs="vp9"`, Width: 640, Height: 360, Init: 220}
	s.loads["related-"+track.ID] = &loaded[[]media.Shelf]{done: true}
	if before != nil {
		before(s)
	}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	tt := testerOf(t, s, 1600, 1000)
	drain(s) // the frame's pixels, which the video's size counts in
	s.loads[squareVideoKey(s, rec)] = &loaded[app.VideoSource]{done: true, value: *src}
	show(s, tt, "/now-playing")
	return s, tt, page, src
}

// squareVideoKey is the key of the stream of track's picture in the
// square of the now playing page, on Auto.
func squareVideoKey(s *shell, track media.Track) string {
	pw, ph := s.videoPixels(track, videoAsk{})
	return videoKey(track.ID, 0, pw, ph)
}

// musicVideo is a music video whose thumbnail is 16:9, as theirs are.
func musicVideo() media.Track {
	t := testTrack("yt:Kq-7hp9i4lE", "Ajen ajen", "Laila Ayu", "", media.SourceYouTube)
	t.Album = nil
	t.Video, t.VideoType = true, media.VideoOfficial
	t.Artwork = []media.Image{{URL: "https://i.ytimg.com/vi/Kq-7hp9i4lE/sddefault.jpg", Width: 640, Height: 360}}
	return t
}

// waitScript returns the first script the page runs that contains part.
func waitScript(t *testing.T, s *shell, page *fakePage, part string) string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		select {
		case js := <-page.ran:
			if strings.Contains(js, part) {
				return js
			}
		case <-time.After(10 * time.Millisecond):
			drain(s)
		}
	}
	t.Fatalf("the page ran nothing with %q", part)
	return ""
}

// TestNowPlayingVideo plays the picture of a music video in place of its
// cover, in a frame of its shape, without the visualizer; a box over it
// opens the track's menu, and keeps the pointer from the page.
func TestNowPlayingVideo(t *testing.T) {
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	r, ok := tt.Find("Music video: " + track.Title)
	if !ok {
		t.Fatalf("no picture: %q", tt.Texts())
	}
	if r.W != 420 || r.H != 236 {
		t.Errorf("the frame is %v × %v", r.W, r.H)
	}
	if _, ok := tt.Find("Visualizer"); ok {
		t.Error("the visualizer draws over the picture")
	}
	if js := waitScript(t, s, page, "mv.load("); !strings.Contains(js, src.Src) {
		t.Errorf("loads %s", js)
	}
	waitScript(t, s, page, "playing: true, active: true")
	x, y := r.X+r.W/2, r.Y+r.H/2
	if v := tt.WebViewAt(pt(x, y)); v != nil {
		t.Error("the page takes the pointer")
	}
	tt.RightClickAt(pt(x, y))
	if !slices.Contains(tt.Menu(), "Add to queue") {
		t.Errorf("right-clicking the picture opens %q", tt.Menu())
	}
	tt.CloseMenu()
	if _, ok := tt.Find("Show the cover"); !ok {
		t.Error("no button shows the cover")
	}

	// Another page stops it: nothing more is fetched while it doesn't show.
	show(s, tt, "/")
	waitScript(t, s, page, "active: false")
	show(s, tt, "/now-playing")
	waitScript(t, s, page, "playing: true, active: true")

	// So does the window hiding, as in the tray: no frame comes then.
	s.idleVideo()
	waitScript(t, s, page, "active: false")
	tt.Frame()
	tt.Advance(time.Second)
	waitScript(t, s, page, "active: true")

	// And pausing.
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	waitScript(t, s, page, "playing: false, active: true")

	// A song after it drops the picture.
	s.p.PlayTracks([]media.Track{testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool {
		return st.Playing && st.Source != nil && st.Source.Track.ID == testTracks[0].ID
	})
	tt.Frame()
	waitScript(t, s, page, "mv.clear()")
	if _, ok := tt.Find("Visualizer"); !ok {
		t.Error("the song has no visualizer")
	}
}

// TestNowPlayingVideoRefresh refreshes the now playing page of a music
// video: the page's shelves are asked for again, the picture's stream, which
// follows the player as the sound does, isn't.
func TestNowPlayingVideoRefresh(t *testing.T) {
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	waitScript(t, s, page, "mv.load(")
	tt.Frame()
	var picture string
	for key := range s.loads {
		if strings.HasPrefix(key, "video:") {
			picture = key
		}
	}
	if picture == "" {
		t.Fatal("no picture was fetched")
	}
	s.refreshPage()
	if s.refreshingKey(picture) {
		t.Error("a refresh asks for the picture's stream again")
	}
	if !s.refreshingKey("related-" + track.ID) {
		t.Errorf("a refresh doesn't ask for the page's shelves again: %v", s.shownKeys())
	}
	if l := s.loads[picture].(*loaded[app.VideoSource]); l.value.Src != src.Src || l.asks > 1 {
		t.Errorf("the picture's stream is %+v", l)
	}
}

// TestNowPlayingVideoOtherDisplay moves the window to a display of another
// scale: the picture goes on playing while the stream for the new size is
// asked for, rather than giving way to the cover until it comes, and then
// plays that stream, which it keeps back on the first (#764).
func TestNowPlayingVideoOtherDisplay(t *testing.T) {
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	waitScript(t, s, page, "playing: true, active: true")
	tt.SetScale(2)
	for range 3 {
		tt.Frame()
		drain(s)
	}
	if _, ok := tt.Find("Music video: " + track.Title); !ok {
		t.Fatal("the picture gave way to the cover")
	}
	if s.video.sent.src != src.Src || !s.video.sent.active {
		t.Errorf("the page was told %+v", s.video.sent)
	}
	// Once the stream for the new size comes, the page plays it, keeping
	// the last frame of the other until its first (public/video.js).
	sharp := app.VideoSource{Src: "stream://localhost/video/x?itag=244", MimeType: src.MimeType, Width: 854, Height: 480, Init: 220}
	s.loads[squareVideoKey(s, track)] = &loaded[app.VideoSource]{done: true, value: sharp}
	s.refresh()
	tt.Frame()
	waitScript(t, s, page, "itag=244")
	if videoOf(sharp.Src) != videoOf(src.Src) {
		t.Errorf("%s and %s are of other videos", sharp.Src, src.Src)
	}
	// Back on the first display, the larger stream goes on.
	tt.SetScale(1)
	for range 3 {
		tt.Frame()
		drain(s)
	}
	if s.video.sent.src != sharp.Src {
		t.Errorf("back on the first display, the page was told %+v", s.video.sent)
	}
}

// TestNowPlayingVideoSettingsFile turns the picture off and on again from
// settings.json, as an edit of it applies while MixMusic runs.
func TestNowPlayingVideoSettingsFile(t *testing.T) {
	track := musicVideo()
	s, tt, page, _ := videoShell(t, track)
	waitScript(t, s, page, "playing: true, active: true")
	for _, on := range []bool{false, true} {
		editSettings(t, s, `{"musicVideos": `+strconv.FormatBool(on)+`, "panel": "none"}`)
		drain(s)
		s.refresh()
		tt.Frame()
		tt.Advance(time.Second)
		if _, ok := tt.Find("Music video: " + track.Title); ok != on {
			t.Errorf("with musicVideos %v in settings.json, the picture shows: %v", on, ok)
		}
		if on {
			waitScript(t, s, page, "active: true")
		} else {
			waitScript(t, s, page, "active: false")
		}
	}
}

// TestNowPlayingVideoOff keeps the cover and the visualizer of songs, of
// music videos with the setting off, and of a picture that failed.
func TestNowPlayingVideoOff(t *testing.T) {
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	click(t, s, tt, "Show the cover")
	if s.svc.Preferences.Get().MusicVideos {
		t.Error("the button left the setting on")
	}
	tt.Advance(time.Second)
	if _, ok := tt.Find("Music video: " + track.Title); ok {
		t.Error("the picture shows with the setting off")
	}
	if _, ok := tt.Find("Visualizer"); !ok {
		t.Error("no visualizer over the cover")
	}
	if _, ok := tt.Find("Show the video"); !ok {
		t.Error("no button shows the video")
	}
	click(t, s, tt, "Show the video")
	tt.Advance(time.Second)
	if _, ok := tt.Find("Music video: " + track.Title); !ok {
		t.Fatal("the picture doesn't show again")
	}
	// The page tells the picture failed: the cover comes back.
	page.mu.Lock()
	page.status = videoStatus{Src: src.Src, Failed: "the picture's data doesn't decode"}
	page.mu.Unlock()
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	for deadline := time.Now().Add(5 * time.Second); !s.video.broken[track.ID]; time.Sleep(10 * time.Millisecond) {
		drain(s)
		tt.Frame()
		if time.Now().After(deadline) {
			t.Fatal("the failure didn't come back")
		}
	}
	tt.Frame()
	if _, ok := tt.Find("Music video: " + track.Title); ok {
		t.Error("a picture that failed still shows")
	}
	if _, ok := tt.Find("Show the video"); ok {
		t.Error("a picture that failed still offers to show")
	}
}

func TestNowPlayingSongKeepsItsCover(t *testing.T) {
	for _, track := range []media.Track{
		testTracks[0],
		func() media.Track {
			t := musicVideo()
			t.VideoType = "MUSIC_VIDEO_TYPE_PODCAST_EPISODE"
			return t
		}(),
	} {
		s, tt, _, _ := videoShell(t, track)
		if _, ok := tt.Find("Music video: " + track.Title); ok {
			t.Errorf("%s shows a picture", track.Title)
		}
		if _, ok := tt.Find("Show the cover"); ok {
			t.Errorf("%s offers its video", track.Title)
		}
		if s.video.shown || s.video.lastSrc != nil {
			t.Errorf("%s: the page was told to play", track.Title)
		}
	}
}

// TestNowPlayingLiveVideoKeepsItsCover keeps the cover of a music video
// that plays live, as a song's, with no button to show its picture: the
// page plays a stream of a length at the engine's time in it, and a live
// stream has neither. Its picture isn't looked for, nor taken for broken,
// so that its recording shows one once the broadcast ended.
func TestNowPlayingLiveVideoKeepsItsCover(t *testing.T) {
	track := musicVideo()
	track.ID = "yt:liveVideo01"
	s, tt, page, _ := videoShell(t, track)
	if !s.p.State().Live {
		t.Fatal("the music video doesn't play live")
	}
	// Its picture's stream is held already: it still doesn't show.
	tt.Advance(time.Second)
	if _, ok := tt.Find("Music video: " + track.Title); ok {
		t.Error("a live stream shows a picture")
	}
	if _, ok := tt.Find("Visualizer"); !ok {
		t.Error("no visualizer over the live stream's cover")
	}
	for _, label := range []string{"Show the cover", "Show the video"} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("a live stream offers %q", label)
		}
	}
	// Nor is it looked for.
	for key := range s.loads {
		if strings.HasPrefix(key, "video:") {
			delete(s.loads, key)
		}
	}
	tt.Advance(time.Second)
	for key := range s.loads {
		if strings.HasPrefix(key, "video:") {
			t.Errorf("a live stream's picture is looked for: %s", key)
		}
	}
	page.none(t)
	if s.video.shown || s.video.lastSrc != nil || s.video.broken[track.ID] {
		t.Errorf("a live stream's picture: shown %v, sent %v, broken %v", s.video.shown, s.video.lastSrc != nil, s.video.broken[track.ID])
	}
}

// TestNowPlayingVideoReducedMotion keeps the cover while the system asks
// for less motion, with a button that plays the picture.
func TestNowPlayingVideoReducedMotion(t *testing.T) {
	track := musicVideo()
	s, tt, _, _ := videoShell(t, track)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("Music video: " + track.Title); ok {
		t.Error("the picture plays by itself")
	}
	click(t, s, tt, "Play the video")
	tt.Advance(time.Second)
	if _, ok := tt.Find("Music video: " + track.Title); !ok {
		t.Errorf("the button didn't play it: %q", tt.Texts())
	}
}

// TestNowPlayingVideoNoWebView keeps the cover where the system has no
// web view, and says so in the settings.
func TestNowPlayingVideoNoWebView(t *testing.T) {
	saved := webViewProblem
	webViewProblem = func(*shell) string { return "Showing music videos needs WebKitGTK" }
	t.Cleanup(func() { webViewProblem = saved })
	track := musicVideo()
	_, tt, _, _ := videoShell(t, track)
	if _, ok := tt.Find("Music video: " + track.Title); ok {
		t.Error("a picture without a web view")
	}
	if _, ok := tt.Find("Show the video"); ok {
		t.Error("the button shows without a web view")
	}
}

// TestPhoneSheetVideo plays the picture of a music video in a phone's now
// playing sheet, in place of its cover (#904), in a frame of its shape: a
// box over it keeps the fingers from the page, and opens the track's menu.
func TestPhoneSheetVideo(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	tt.Resize(390, 844)
	show(s, tt, "/")
	click(t, s, tt, "Open now playing")
	if !s.phone.sheet.Peek() {
		t.Fatal("the sheet didn't open")
	}
	tt.Advance(time.Second)
	r, ok := tt.Find("Music video: " + track.Title)
	if !ok {
		t.Fatalf("the sheet shows no picture: %q", tt.Texts())
	}
	if r.W > 390 || r.H >= r.W {
		t.Errorf("the sheet's frame is %v × %v", r.W, r.H)
	}
	if js := waitScript(t, s, page, "mv.load("); !strings.Contains(js, src.Src) {
		t.Errorf("loads %s", js)
	}
	waitScript(t, s, page, "playing: true, active: true")
	x, y := r.X+r.W/2, r.Y+r.H/2
	if v := tt.WebViewAt(pt(x, y)); v != nil {
		t.Error("the page takes the finger")
	}
	tt.RightClickAt(pt(x, y))
	if !slices.Contains(tt.Menu(), "Add to queue") {
		t.Errorf("the picture's menu holds %q", tt.Menu())
	}
	tt.CloseMenu()
}

// TestVideoLinkPlacesSongVideo tells the page the time of the song's music
// video, which the song's clock is placed in: the shift plus the clock at
// the scale.
func TestVideoLinkPlacesSongVideo(t *testing.T) {
	cmd := videoCmd{shift: 12500 * time.Millisecond, scale: 1.01}
	if got := cmd.placed(10 * time.Second); got != 22600*time.Millisecond {
		t.Errorf("placed = %v", got)
	}
	if got := (videoCmd{}).placed(10 * time.Second); got != 10*time.Second {
		t.Errorf("a video's own clock = %v", got)
	}
	page := newFakePage()
	l := newVideoLink(page.call, func() time.Duration { return 10 * time.Second }, func(videoStatus) {})
	t.Cleanup(l.close)
	src := &app.VideoSource{Src: "stream://localhost/video/a?itag=243"}
	page.status = videoStatus{Src: src.Src}
	l.post(videoCmd{src: src, active: true, playing: true, rate: 1.01, shift: 12500 * time.Millisecond, scale: 1.01})
	page.next(t)
	if js := page.next(t); !strings.Contains(js, "at: 22.6000") || !strings.Contains(js, "rate: 1.0100") {
		t.Errorf("syncs with %s", js)
	}
}

// songVideoShell plays a song of YouTube Music whose music video the app
// found, timed 12.5 s in, with Show the music video of songs on.
func songVideoShell(t *testing.T, hidden bool) (*shell, *ui.Tester, *fakePage, media.Track, media.Track) {
	t.Helper()
	song := testTracks[0]
	video := musicVideo()
	s, tt, page, _ := videoShellOf(t, song, video, func(s *shell) {
		set := s.svc.Preferences.Get()
		set.MusicVideos, set.SongVideos = false, true
		if _, err := s.svc.Preferences.Set(set); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		s.loads[songVideoKey(song.ID)] = &loaded[app.SongVideo]{done: true,
			value: app.SongVideo{Video: video, Shift: 12500 * time.Millisecond, Speed: 1, Hidden: hidden}}
	})
	return s, tt, page, song, video
}

// TestNowPlayingSongVideo shows the picture of a song's music video over
// the song's own sound: the page is told the song's clock, moved by the
// shift, and the song's own sound is what the player plays.
func TestNowPlayingSongVideo(t *testing.T) {
	s, tt, page, song, video := songVideoShell(t, false)
	if _, ok := tt.Find("Music video: " + song.Title); !ok {
		t.Fatalf("no picture: %q", tt.Texts())
	}
	if js := waitScript(t, s, page, "mv.sync("); !strings.Contains(js, "playing: true, active: true") {
		t.Errorf("syncs with %s", js)
	}
	if cur := s.st.Source; cur == nil || cur.Track.ID != song.ID || s.st.Source.Track.ID == video.ID {
		t.Errorf("plays %+v, not the song", cur)
	}
	if s.video.lastTrack != video.ID {
		t.Errorf("the picture is of %s", s.video.lastTrack)
	}
	if want := 12500*time.Millisecond + s.st.Position; s.video.want.pos != 0 && s.video.want.pos < want-time.Second {
		t.Errorf("the picture is at %v", s.video.want.pos)
	}
	// The song's own switch gives the cover back, and keeps the choice.
	click(t, s, tt, "Show the cover")
	tt.Frame()
	if _, ok := tt.Find("Music video: " + song.Title); ok {
		t.Error("the picture stays after the cover was chosen")
	}
	if _, ok := tt.Find("Show the video"); !ok {
		t.Error("no button gives the picture back")
	}
}

// TestNowPlayingSongVideoChosenCover keeps the cover of a song whose user
// chose it, with the button to show its picture.
func TestNowPlayingSongVideoChosenCover(t *testing.T) {
	_, tt, _, song, _ := songVideoShell(t, true)
	if _, ok := tt.Find("Music video: " + song.Title); ok {
		t.Error("the picture shows")
	}
	if _, ok := tt.Find("Show the video"); !ok {
		t.Errorf("no button shows the picture: %q", tt.Texts())
	}
}

// TestNowPlayingSongVideoOff keeps the cover while Show the music video of
// songs is off, and asks nothing.
func TestNowPlayingSongVideoOff(t *testing.T) {
	song := testTracks[0]
	s, tt, _, _ := videoShellOf(t, song, musicVideo(), nil)
	if _, ok := tt.Find("Music video: " + song.Title); ok {
		t.Error("the picture shows")
	}
	if _, ok := s.loads[songVideoKey(song.ID)]; ok {
		t.Error("the song's video was looked for")
	}
}

// TestNowPlayingSongVideoReducedMotion holds the picture of a song's music
// video still while the system asks for less motion, until it is asked for.
func TestNowPlayingSongVideoReducedMotion(t *testing.T) {
	s, tt, _, song, _ := songVideoShell(t, false)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("Music video: " + song.Title); ok {
		t.Error("the picture plays by itself")
	}
	click(t, s, tt, "Play the video")
	tt.Advance(time.Second)
	if _, ok := tt.Find("Music video: " + song.Title); !ok {
		t.Errorf("the button didn't play it: %q", tt.Texts())
	}
}
