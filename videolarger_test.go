package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestVideoFit fits pictures of their own shapes in boxes: the box's
// width, or its height where the picture would be taller.
func TestVideoFit(t *testing.T) {
	for _, c := range []struct{ aspect, boxW, boxH, w, h float32 }{
		{16.0 / 9, 1200, 900, 1200, 675},
		{16.0 / 9, 1200, 500, 889, 500},
		{9.0 / 16, 1200, 900, 506, 900},
		{1, 420, 420, 420, 420},
		{2.4, 420, 420, 420, 175},
	} {
		if w, h := videoFit(c.aspect, c.boxW, c.boxH); w != c.w || h != c.h {
			t.Errorf("%.2f in %v × %v: %v × %v, want %v × %v", c.aspect, c.boxW, c.boxH, w, h, c.w, c.h)
		}
	}
}

// TestVideoPixels picks the stream on Auto for the view's largest frame,
// at the window's pixels and at least 1.5 a point at the zoom (#602): the
// square's 420 points at 100% take 360p's 630 pixels, a Retina display
// more, and the larger view the width of its display. A height chosen
// counts no frame.
func TestVideoPixels(t *testing.T) {
	saved := videoDisplay
	t.Cleanup(func() { videoDisplay = saved })
	videoDisplay = func(*shell) (float32, float32, bool) { return 1920, 1040, true }
	s := newTestShell(t)
	track := musicVideo()
	s.pixelScale = 1
	boxW, boxH := s.largerRoom()
	if boxW != 1920-2*s.lk.gutter || boxH != 1040-s.lk.player {
		t.Errorf("the larger view's room is %v × %v", boxW, boxH)
	}
	w, h := videoFit(16.0/9, boxW, boxH)
	for _, c := range []struct {
		name   string
		scale  float32
		ask    videoAsk
		pw, ph int
	}{
		{"the square", 1, videoAsk{}, 630, 354},
		{"the square on Retina", 2, videoAsk{}, 840, 472},
		{"the larger view", 1, videoAsk{larger: true}, int(w * 1.5), int(h * 1.5)},
		{"a height chosen", 1, videoAsk{lines: 720}, 0, 0},
	} {
		s.pixelScale = c.scale
		if pw, ph := s.videoPixels(track, c.ask); pw != c.pw || ph != c.ph {
			t.Errorf("%s: %d × %d, want %d × %d", c.name, pw, ph, c.pw, c.ph)
		}
	}
	if got := videoKey(track.ID, 720, 0, 0); got != "video:"+track.ID+":720p" {
		t.Errorf("the key of 720p is %q", got)
	}
}

// TestNowPlayingVideoLarger widens the picture to the page's width, at its
// own shape, with the rest under it, from its button, which the settings
// keep, and from its command; the larger view asks for its own stream,
// while the square's goes on playing until it comes.
func TestNowPlayingVideoLarger(t *testing.T) {
	saved := videoDisplay
	t.Cleanup(func() { videoDisplay = saved })
	videoDisplay = func(*shell) (float32, float32, bool) { return 1920, 1040, true }
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	waitScript(t, s, page, "mv.load(")
	if err := tt.Click("Larger view"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	if !s.svc.Preferences.Get().MusicVideoLarger {
		t.Error("the settings don't keep the larger view")
	}
	if !turnedOn(tt, "Larger view") {
		t.Error("its button reads as off")
	}
	r, ok := tt.Find("Music video: " + track.Title)
	if !ok {
		t.Fatalf("no picture: %q", tt.Texts())
	}
	// The page shows its top, under the page's title: the rest scrolls.
	if r.W != 1600-inWindow(s, s.railWidth)-2*s.lk.gutter || r.H <= 236 {
		t.Errorf("the larger frame is %v × %v", r.W, r.H)
	}
	if like, ok := tt.Find("Like"); !ok || like.Y < r.Y+r.H {
		t.Errorf("the controls aren't under the picture: %v, the picture %v", like, r)
	}
	pw, ph := s.videoPixels(track, videoAsk{larger: true})
	if _, asked := s.loads[videoKey(track.ID, 0, pw, ph)]; !asked {
		t.Errorf("the larger view asked for no stream of its own: %v", loadKeys(s.loads))
	}
	if s.video.sent.src != src.Src {
		t.Errorf("while its stream loads, the page plays %q", s.video.sent.src)
	}
	i := slices.IndexFunc(s.commands(), func(c command) bool { return c.id == "view.videoLarger" })
	if i < 0 {
		t.Fatal("no command of the larger view")
	}
	s.commands()[i].run()
	drain(s)
	tt.Frame()
	if r, _ := tt.Find("Music video: " + track.Title); r.W != 420 || r.H != 236 {
		t.Errorf("back in the square, the frame is %v × %v", r.W, r.H)
	}
}

// loadKeys lists the keys of loads.
func loadKeys(loads map[string]any) []string {
	var out []string
	for k := range loads {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// qualityShell is videoShell of a music video whose picture plays at 360p
// and comes in heights.
func qualityShell(t *testing.T, heights []int, saver bool) (*shell, *ui.Tester, *app.VideoSource, media.Track) {
	t.Helper()
	track := musicVideo()
	s, tt, page, src := videoShell(t, track)
	src.Lines, src.Heights, src.Saver = 360, heights, saver
	s.loads[squareVideoKey(s, track)] = &loaded[app.VideoSource]{done: true, value: *src}
	// The page plays this one now.
	s.video.lastSrc = src
	tt.Frame()
	waitScript(t, s, page, "mv.load(")
	drain(s)
	tt.Frame()
	return s, tt, src, track
}

// TestVideoQualityMenu chooses the height of the picture from the menu
// beside the video button, which names the height Auto plays: the choice
// stays in the settings, and asks for the stream of that height.
func TestVideoQualityMenu(t *testing.T) {
	s, tt, _, track := qualityShell(t, []int{720, 360, 144}, false)
	if err := tt.Click("Video quality: 360p"); err != nil {
		t.Fatalf("no quality button: %v", err)
	}
	if got, want := tt.Menu(), []string{"Auto (360p)", "720p", "360p", "144p"}; !slices.Equal(got, want) {
		t.Errorf("the menu is %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("720p"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get().MusicVideoQuality; got != 720 {
		t.Errorf("the settings keep %dp", got)
	}
	if _, asked := s.loads[videoKey(track.ID, 720, 0, 0)]; !asked {
		t.Errorf("720p wasn't asked for: %v", loadKeys(s.loads))
	}
}

// TestVideoQualityMenuOnMetered chooses, over a metered connection with a
// height of its own, that one: the other connections' stays, and Same as Video
// quality takes Auto's place (#1620).
func TestVideoQualityMenuOnMetered(t *testing.T) {
	defer func(was func(*app.System) bool) { onMetered = was }(onMetered)
	metered := true
	onMetered = func(*app.System) bool { return metered }
	s, tt, _, track := qualityShell(t, []int{720, 360, 144}, false)
	s.setMeteredVideoQuality(360)
	drain(s)
	tt.Frame()
	if ask := s.videoAskOf(track, false); ask.lines != 360 {
		t.Errorf("it asks for %dp", ask.lines)
	}
	// The connection may change as the video plays: the menu is of the one
	// there is as it opens.
	metered = false
	if err := tt.Click("Video quality: 360p"); err != nil {
		t.Fatalf("no quality button: %v", err)
	}
	if got, want := tt.Menu(), []string{"Auto (360p)", "720p", "360p", "144p"}; !slices.Equal(got, want) {
		t.Errorf("off the metered connection the menu is %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("144p"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	if set := s.svc.Preferences.Get(); set.MusicVideoQualityOnMetered != 360 || set.MusicVideoQuality != 144 {
		t.Errorf("the settings keep %dp on metered, and %dp on other connections", set.MusicVideoQualityOnMetered, set.MusicVideoQuality)
	}
	s.setVideoQuality(0)
	drain(s)
	metered = true
	tt.Frame()
	if err := tt.Click("Video quality: 360p"); err != nil {
		t.Fatalf("no quality button: %v", err)
	}
	if got, want := tt.Menu(), []string{"Same as Video quality", "720p", "360p", "144p"}; !slices.Equal(got, want) {
		t.Errorf("the menu is %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("720p"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	if set := s.svc.Preferences.Get(); set.MusicVideoQualityOnMetered != 720 || set.MusicVideoQuality != 0 {
		t.Errorf("the settings keep %dp, and %dp on other connections", set.MusicVideoQualityOnMetered, set.MusicVideoQuality)
	}
	metered = false
	if ask := s.videoAskOf(track, false); ask.lines != 0 {
		t.Errorf("off the metered connection, it asks for %dp", ask.lines)
	}
}

// TestVideoQualityHides hides the quality button of a picture that comes
// in one height, and of one data saver chose.
func TestVideoQualityHides(t *testing.T) {
	_, tt, _, _ := qualityShell(t, []int{360}, false)
	if _, ok := tt.Find("Video quality: 360p"); ok {
		t.Error("a picture of one height offers its quality")
	}
	if _, ok := tt.Find("Lyrics on the video"); !ok {
		t.Error("no switch of the lyrics on the video")
	}
	_, tt, _, _ = qualityShell(t, []int{720, 360}, true)
	if _, ok := tt.Find("Video quality: 360p"); ok {
		t.Error("a picture data saver chose offers its quality")
	}
}

// TestVideoStepsDownForItsHeight steps a picture down from the height that
// didn't play alone: over a connection with another height chosen, it plays in
// that one (#1620).
func TestVideoStepsDownForItsHeight(t *testing.T) {
	defer func(was func(*app.System) bool) { onMetered = was }(onMetered)
	metered := false
	onMetered = func(*app.System) bool { return metered }
	s, _, src, track := qualityShell(t, []int{720, 480, 360, 144}, false)
	s.set.MusicVideoQuality, s.set.MusicVideoQualityOnMetered = 720, 360
	asks := func() int { return s.videoAskOf(track, false).lines }
	for _, tt := range []struct {
		metered              bool
		chosen, steps, other int
	}{{false, 720, 480, 360}, {true, 360, 144, 720}} {
		metered, s.video.stepped, src.Lines = tt.metered, nil, tt.chosen
		s.video.lastSrc, s.video.lastTrack, s.video.lastAsk = src, track.ID, s.videoAskOf(track, false)
		s.videoTold(videoStatus{Src: src.Src, Failed: "the picture's data doesn't decode"})
		if got := asks(); got != tt.steps {
			t.Errorf("metered %v: %dp steps down to %dp", metered, tt.chosen, got)
		}
		metered = !metered
		if got := asks(); got != tt.other {
			t.Errorf("then, metered %v: it asks for %dp", metered, got)
		}
	}
}

// TestVideoOfTheSameHeightPastDataSaver fetches the picture again once the
// height it was asked for in, which data saver set aside, is chosen for the
// metered connection too, and back (#1620).
func TestVideoOfTheSameHeightPastDataSaver(t *testing.T) {
	defer func(was func(*app.System) bool, saver func(*app.System, settings.Settings) bool) {
		onMetered, videoSaver = was, saver
	}(onMetered, videoSaver)
	s, tt, _, track := qualityShell(t, []int{720, 480, 144}, false)
	onMetered = func(*app.System) bool { return true }
	videoSaver = func(_ *app.System, set settings.Settings) bool { return set.MusicVideoQualityOnMetered == 0 }
	s.setVideoQuality(480)
	drain(s)
	tt.Frame()
	small, chosen := videoKey(track.ID, 480, 0, 0)+":saver", videoKey(track.ID, 480, 0, 0)
	if _, asked := s.loads[small]; !asked || s.loads[chosen] != nil {
		t.Fatalf("data saver's picture wasn't asked for: %v", loadKeys(s.loads))
	}
	s.setMeteredVideoQuality(480)
	drain(s)
	tt.Frame()
	if _, asked := s.loads[chosen]; !asked {
		t.Errorf("480p wasn't asked for once chosen: %v", loadKeys(s.loads))
	}
}

// TestVideoStepsDown steps a picture that doesn't play down to the next
// lower height the video has, once, with a note; the cover stays after a
// second failure.
func TestVideoStepsDown(t *testing.T) {
	s, _, src, track := qualityShell(t, []int{720, 360, 144}, false)
	s.videoTold(videoStatus{Src: src.Src, Failed: "the picture's data doesn't decode"})
	if got := s.video.stepped[steppedFrom{id: track.ID}]; got != 144 {
		t.Errorf("it stepped down to %dp", got)
	}
	if s.video.broken[track.ID] {
		t.Error("the first failure keeps the cover")
	}
	if !slices.ContainsFunc(s.notes, func(n player.Notice) bool {
		return n.Message == "This video doesn't play at 360p here, so it plays at 144p."
	}) {
		t.Errorf("no note: %+v", s.notes)
	}
	if ask := s.videoAskOf(track, false); ask.lines != 144 {
		t.Errorf("it asks for %dp", ask.lines)
	}
	// The lower one doesn't play either.
	low := app.VideoSource{Src: "stream://localhost/video/x?itag=278", Lines: 144, Heights: src.Heights}
	s.video.lastSrc, s.video.lastTrack = &low, track.ID
	s.videoTold(videoStatus{Src: low.Src, Failed: "the picture's data doesn't decode"})
	if !s.video.broken[track.ID] {
		t.Error("a second failure doesn't keep the cover")
	}
}
