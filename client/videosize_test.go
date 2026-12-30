package main

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// forgetsSize has web views forget their size, as on Linux, or not.
func forgetsSize(t *testing.T, forgets bool) {
	t.Helper()
	was := webForgetsSize
	t.Cleanup(func() { webForgetsSize = was })
	webForgetsSize = forgets
}

// webHeight waits for the web view labeled label to show, and returns its
// height as it came and once it took its own.
func webHeight(t *testing.T, s *shell, tt *ui.Tester, where, label string) (came, own float32) {
	t.Helper()
	until(t, s, tt, label+", "+where, func() bool {
		r, ok := tt.Find(label)
		came = r.H
		return ok
	})
	settle(tt)
	r, _ := tt.Find(label)
	return came, r.H
}

// videoSizeShell plays a song with a video on the now playing page of a window
// w × h, with a picture for the page and for the full-screen player.
func videoSizeShell(t *testing.T, w, h int) (*shell, *ui.Tester, media.Track, media.Track) {
	t.Helper()
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	onPhone = false
	song, video := songAndVideo()
	s := pairShell(t, map[string]*media.Track{song.ID: &video})
	s.video.view = (*mygo.WebView)(nil)
	s.video.families = []string{"vp9"}
	s.video.link = newVideoLink(newFakePage().call, func() time.Duration { return 0 }, func(videoStatus) {})
	t.Cleanup(s.video.link.close)
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	tt := testerOf(t, s, w, h)
	// Found before the page asks for them: a test has no network.
	for _, full := range []bool{false, true} {
		pw, ph := s.videoPixels(video, videoAsk{full: full})
		s.loads[videoKey(video.ID, 0, pw, ph)] = &loaded[app.VideoSource]{done: true,
			value: app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: `video/webm; codecs="vp9"`, Width: 640, Height: 360}}
	}
	show(s, tt, "/now-playing")
	return s, tt, song, video
}

// TestVideoSize shows a music video on the page, goes back to its song, and
// shows it again in the full-screen player, which is larger, and on the page
// (#1859). Where a web view that was hidden forgets the size it is given, the
// picture's comes a little shorter each time, and takes its own size as it
// shows. Elsewhere it has it at once.
func TestVideoSize(t *testing.T) {
	for _, forgets := range []bool{true, false} {
		forgetsSize(t, forgets)
		shorter := float32(0)
		if forgets {
			shorter = videoShorter
		}
		s, tt, song, video := videoSizeShell(t, 1600, 1000)
		label := "Music video: " + video.Title
		picture := func(where string) float32 {
			t.Helper()
			click(t, s, tt, "video")
			playsTrack(t, s, video.ID)
			came, own := webHeight(t, s, tt, where, label)
			if came != own-shorter {
				t.Errorf("%s, forgets %v: the picture came %v high, and is %v", where, forgets, came, own)
			}
			click(t, s, tt, "song")
			playsTrack(t, s, song.ID)
			drain(s)
			settle(tt)
			if _, ok := tt.Find(label); ok {
				t.Errorf("%s, forgets %v: the picture shows with the song", where, forgets)
			}
			return own
		}
		small := picture("the page")
		s.openFullPlayer()
		drain(s)
		settle(tt)
		if large := picture("the full-screen player"); large <= small {
			t.Errorf("forgets %v: the full-screen player's picture is %v high, the page's %v", forgets, large, small)
		}
		s.closeFullPlayer()
		drain(s)
		settle(tt)
		if again := picture("the page again"); again != small {
			t.Errorf("forgets %v: the page's picture is %v high again, and was %v", forgets, again, small)
		}
	}
}

// TestVideoSizeScrolled scrolls the picture out of the page, whose web view
// hides, and back after the window's size changed: it comes shorter again,
// and takes its own size.
func TestVideoSizeScrolled(t *testing.T) {
	forgetsSize(t, true)
	s, tt, _, video := videoSizeShell(t, 1000, 480)
	label := "Music video: " + video.Title
	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
	at := pt(700, 250)
	// The click on Video scrolled to it.
	tt.Scroll(at, 0, -1e5)
	_, small := webHeight(t, s, tt, "the page", label)
	height := func() float32 {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal("no picture")
		}
		return r.H
	}
	outOfView := func(when string) {
		t.Helper()
		if r, _ := tt.Find(label); r.Y+r.H > 0 {
			t.Fatalf("%s, the picture is in view still: %v", when, r)
		}
	}
	tt.Scroll(at, 0, 1e5)
	tt.Frame()
	outOfView("scrolled out")
	if h := height(); h != small-videoShorter {
		t.Errorf("scrolled out, the picture is %v high, and was %v", h, small)
	}
	tt.Resize(1200, 480)
	drain(s)
	settle(tt)
	outOfView("in a wider window")
	out := height()
	tt.Scroll(at, 0, -1e5)
	tt.Frame()
	if h := height(); h != out {
		t.Errorf("the picture came back %v high, and was %v out of view", h, out)
	}
	settle(tt)
	if h := height(); h != out+videoShorter || h <= small {
		t.Errorf("back in view, the picture is %v high: %v before, and %v as it came", h, small, out)
	}
}

// TestVideoSizeRemade makes the picture again while it shows, as each change of
// a setting does: its web view never hid, so it keeps its size in every frame,
// and has another at once in a larger window. One made again out of view comes
// back shorter.
func TestVideoSizeRemade(t *testing.T) {
	forgetsSize(t, true)
	s, tt, _, video := videoSizeShell(t, 1000, 480)
	label := "Music video: " + video.Title
	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
	at := pt(700, 250)
	tt.Scroll(at, 0, -1e5)
	_, own := webHeight(t, s, tt, "the page", label)
	height := func() float32 {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal("no picture")
		}
		return r.H
	}
	holds := func(when string) {
		t.Helper()
		first := height()
		for range 15 {
			tt.Frame()
			if h := height(); h != first {
				t.Fatalf("%s, the picture goes from %v high to %v", when, first, h)
			}
		}
	}
	for range 3 {
		s.touch()
		drain(s)
		tt.Frame()
		holds("made again")
	}
	if h := height(); h != own {
		t.Errorf("made again, the picture is %v high, and was %v", h, own)
	}
	tt.Resize(1200, 480)
	drain(s)
	tt.Frame()
	holds("in a wider window")
	wider := height()
	if wider <= own {
		t.Errorf("in a wider window, the picture is %v high, and was %v", wider, own)
	}
	// Made again as it leaves the view, and in each frame out of it, as while
	// a window is resized: the web view hides, for one frame too.
	scroll := s.hereOf("").scroll
	for _, frames := range []int{1, 5} {
		scroll.ScrollTo(0, 1e5)
		for range frames {
			s.touch()
			drain(s)
			tt.Frame()
			if r, _ := tt.Find(label); r.Y+r.H > 0 {
				t.Fatalf("the picture is in view still: %v", r)
			}
		}
		scroll.ScrollTo(0, 0)
		tt.Frame()
		if h := height(); h != wider-videoShorter {
			t.Errorf("back in view after %d frames, the picture came %v high, and is %v", frames, h, wider)
		}
		settle(tt)
		if h := height(); h != wider {
			t.Errorf("back in view after %d frames, the picture is %v high, and was %v", frames, h, wider)
		}
	}
}

// TestClipSize has an album's clip come shorter as the picture does.
func TestClipSize(t *testing.T) {
	forgetsSize(t, true)
	s, tt, _, _ := clipShell(t)
	label := "Album clip: " + testTracks[0].Title
	webHeight(t, s, tt, "the page", label)
	show(s, tt, "/")
	s.navigate("/now-playing")
	if came, own := webHeight(t, s, tt, "the page again", label); came != own-videoShorter {
		t.Errorf("the clip came %v high, and is %v", came, own)
	}
}

// TestVideoShorter checks that a web view's own size is another one than the
// size it comes at in whole points of the window, which GTK takes, at each zoom
// and display scale. The rounding is MyGo's, to the display's pixels and then
// to points.
func TestVideoShorter(t *testing.T) {
	points := func(y, h, zoom, display float64) float64 {
		px := zoom * display
		top, foot := math.Round(y*px)/display, math.Round((y+h)*px)/display
		return math.Round(foot) - math.Round(top)
	}
	var displays []float64
	for percent := 100; percent <= 300; percent += 5 {
		displays = append(displays, float64(percent)/100)
	}
	for _, zoom := range settings.ZoomSteps {
		for _, display := range displays {
			for y := 50.0; y < 60; y += 0.25 {
				for h := 180.0; h < 200; h += 0.25 {
					if own := points(y, h, zoom, display); points(y, h-videoShorter, zoom, display) == own {
						t.Fatalf("at zoom %v on a display of %v, %v high at %v comes at its own size, %v", zoom, display, h, y, own)
					}
				}
			}
		}
	}
}
