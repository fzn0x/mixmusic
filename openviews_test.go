package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The tests here change what a page that is open shows, and look at the
// page after: a view made once shows what it follows, and nothing else.
// They drain, and never redraw, which makes the views again whether they
// follow the change or not.

// pictureGreen is what the page of pictureWeb shows.
var pictureGreen = color.RGBA{10, 230, 90, 255}

// pictureWeb is a web view whose page shows pictureGreen.
func pictureWeb() *ui.TestWebView {
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for y := range 36 {
		for x := range 64 {
			img.SetRGBA(x, y, pictureGreen)
		}
	}
	return &ui.TestWebView{Page: img}
}

// pictureStream is the stream of the picture of musicVideo.
var pictureStream = app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: "video/webm", Width: 640, Height: 360, Init: 220, Lines: 720, Heights: []int{360, 720}}

// pictureShell is a shell playing a music video, whose lyrics are known,
// before its web view was made and its stream found.
func pictureShell(t *testing.T) (*shell, media.Track) {
	t.Helper()
	saved := startLoad
	t.Cleanup(func() { startLoad = saved })
	startLoad = func(func()) {}
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.MusicVideos = true
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel.Set("")
	track := musicVideo()
	s.loads["related-"+track.ID] = &loaded[[]media.Shelf]{done: true}
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: floatingSong}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	s.p.Time(10*time.Second, 211*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 10*time.Second })
	linkPicture(t, s)
	return s, track
}

// linkPicture has the picture tell a page of its own, and returns it.
func linkPicture(t *testing.T, s *shell) *fakePage {
	page := newFakePage()
	s.video.link = newVideoLink(page.call, func() time.Duration { return 0 }, func(videoStatus) {})
	t.Cleanup(s.video.link.close)
	return page
}

// pictureComes makes the web view of the picture and finds its stream.
func pictureComes(s *shell, tt *ui.Tester) {
	s.videoMade(pictureWeb(), []string{"vp9", "avc1"})
	streamsCome(s, tt)
}

// streamsCome answers what asks for the stream of a picture.
func streamsCome(s *shell, tt *ui.Tester) {
	for range 3 {
		drain(s)
		tt.Frame()
		for key, l := range s.loads {
			if l, ok := l.(*loaded[app.VideoSource]); ok && strings.HasPrefix(key, "video:") && !l.done {
				l.value, l.done = pictureStream, true
				l.value.Src += "&for=" + key
				l.changed()
				s.loadsChanged()
			}
		}
	}
	drain(s)
	tt.Frame()
}

// TestPictureOfAnOpenPage shows the picture of a music video on a page that
// was open before its web view was made, its stream found and its first
// frame drawn, and the cover again once it breaks.
func TestPictureOfAnOpenPage(t *testing.T) {
	s, track := pictureShell(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	label := locales.VideoMusicVideo(track.Title)
	if _, ok := tt.Find(label); ok {
		t.Fatal("a picture without a web view")
	}
	pictureComes(s, tt)
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no picture once its web view was made: %q", tt.Texts())
	}
	at := func() color.RGBA { return tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/4)) }
	if nearRGBA(at(), pictureGreen) {
		t.Error("the page shows before its first frame")
	}
	if _, ok := tt.Find(locales.VideoQualityOf(heightLabel(pictureStream.Lines))); !ok {
		t.Error("no menu of the picture's heights")
	}
	s.videoTold(videoStatus{Src: pictureStream.Src, Shown: true})
	drain(s)
	tt.Advance(time.Second)
	if got := at(); !nearRGBA(got, pictureGreen) {
		t.Errorf("after its first frame, the picture shows %v", got)
	}
	// The line sung is over the page, through which the window is: its
	// letters take no subpixels, which would colour their edges.
	img := tt.Image()
	for y := int(r.Y + r.H*3/4); y < int(r.Y+r.H)-2; y++ {
		for x := int(r.X) + 2; x < int(r.X+r.W)-2; x++ {
			if c := img.RGBAAt(x, y); int(c.R) > int(c.G)+8 {
				t.Fatalf("the line sung has colour %v at %d, %d", c, x, y)
			}
		}
	}
	s.videoFailed(track, "broken")
	drain(s)
	tt.Frame()
	if _, ok := tt.Find(label); ok {
		t.Error("a broken picture still shows")
	}
}

// TestPictureOnceHeard shows the picture of a track on a page that was open
// before the player knew what recording it hears.
func TestPictureOnceHeard(t *testing.T) {
	s, track := pictureShell(t)
	s.editPlay(func(st *player.State) { st.Source, st.Loading = nil, true })
	for _, c := range []struct {
		name string
		w, h int
		open func(tt *ui.Tester)
	}{
		{"now playing", 1600, 1000, func(tt *ui.Tester) { show(s, tt, "/now-playing") }},
		{"the full-screen player", 1280, 820, func(tt *ui.Tester) { openFull(s, tt) }},
	} {
		heard := s.p.State().Source
		s.editPlay(func(st *player.State) { st.Source, st.Loading = nil, true })
		tt := testerOf(t, s, c.w, c.h)
		c.open(tt)
		pictureComes(s, tt)
		if _, ok := tt.Find(locales.VideoMusicVideo(track.Title)); ok {
			t.Fatalf("%s shows a picture of nothing heard", c.name)
		}
		s.editPlay(func(st *player.State) { st.Source, st.Loading = heard, false })
		streamsCome(s, tt)
		if _, ok := tt.Find(locales.VideoMusicVideo(track.Title)); !ok {
			t.Errorf("%s shows no picture once its recording is found: %q", c.name, tt.Texts())
		}
	}
}

// TestPictureRestsUnseen plays no picture while the window is hidden, or
// its page left, however the position moves on.
func TestPictureRestsUnseen(t *testing.T) {
	s, _ := pictureShell(t)
	s.setPref(func(st *settings.Settings) { st.MusicVideoLarger = true })
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	pictureComes(s, tt)
	if !s.video.shown {
		t.Fatal("no picture")
	}
	moveOn := func() {
		s.pos.Set(s.pos.Peek() + time.Second)
		drain(s)
		tt.Frame()
	}
	tt.SetWindowHidden(true)
	moveOn()
	moveOn()
	if s.video.shown {
		t.Error("the picture of a hidden window plays")
	}
	tt.SetWindowHidden(false)
	moveOn()
	if !s.video.shown {
		t.Error("shown again, the window has no picture")
	}
	// Its web view closed while it was hidden: another is made.
	tt.SetWindowHidden(true)
	moveOn()
	s.closeVideo()
	moveOn()
	if s.video.shown {
		t.Error("the picture plays without its web view")
	}
	saved, made := makePicture, 0
	t.Cleanup(func() { makePicture = saved })
	makePicture = func(*shell) { made++ }
	tt.SetWindowHidden(false)
	moveOn()
	if made == 0 {
		t.Error("shown again, the window makes no web view in place of the one that closed")
	}
	linkPicture(t, s)
	pictureComes(s, tt)
	if !s.video.shown {
		t.Error("the picture doesn't come back once its web view closed")
	}
	show(s, tt, "/library/liked")
	moveOn()
	if s.video.shown {
		t.Error("the picture plays with its page left")
	}
}

// TestPictureNotMadeUnseen makes no web view, and asks for no stream, for a
// music video that starts while the window is hidden, or another page shows,
// until its page shows.
func TestPictureNotMadeUnseen(t *testing.T) {
	for _, c := range []struct {
		name         string
		leave, comes func(s *shell, tt *ui.Tester)
	}{
		{"a hidden window", func(_ *shell, tt *ui.Tester) { tt.SetWindowHidden(true) }, func(_ *shell, tt *ui.Tester) { tt.SetWindowHidden(false) }},
		{"a page left", func(s *shell, tt *ui.Tester) { show(s, tt, "/library/liked") }, func(s *shell, tt *ui.Tester) { show(s, tt, "/now-playing") }},
	} {
		s, track := pictureShell(t)
		tt := testerOf(t, s, 1600, 1000)
		show(s, tt, "/now-playing")
		pictureComes(s, tt)
		if !s.video.shown {
			t.Fatal("no picture")
		}
		c.leave(s, tt)
		drain(s)
		tt.Frame()
		made := 0
		saved := makePicture
		makePicture = func(*shell) { made++ }
		next := track
		next.ID, next.Title = "yt:nextVideo01", "Next"
		s.loads["related-"+next.ID] = &loaded[[]media.Shelf]{done: true}
		s.loads["lyrics:"+next.ID] = &loaded[lyrics.Lyrics]{done: true, value: floatingSong}
		streams := func() int {
			n := 0
			for _, key := range loadKeys(s.loads) {
				if strings.HasPrefix(key, "video:") {
					n++
				}
			}
			return n
		}
		asked := streams()
		s.p.PlayTracks([]media.Track{next}, 0)
		s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil && st.Source.Track.ID == next.ID })
		drain(s)
		tt.Frame()
		if n := streams(); n != asked {
			t.Errorf("%s asks for %d streams of the next video", c.name, n-asked)
		}
		s.closeVideo()
		drain(s)
		s.setPref(func(st *settings.Settings) { st.MusicVideoLyrics = !st.MusicVideoLyrics })
		drain(s)
		if made != 0 {
			t.Errorf("%s makes a web view", c.name)
		}
		c.comes(s, tt)
		drain(s)
		tt.Frame()
		if made == 0 {
			t.Errorf("%s makes no web view once it shows", c.name)
		}
		makePicture = saved
	}
}

// TestClipNotMadeUnseen looks for no clip, and makes no web view, for a song
// that starts while the window is hidden, until it shows.
func TestClipNotMadeUnseen(t *testing.T) {
	s, tt, _, _ := clipShell(t)
	until(t, s, tt, "the first song's clip", func() bool { return s.video.shown })
	saved, made := makePicture, 0
	t.Cleanup(func() { makePicture = saved })
	makePicture = func(*shell) { made++ }
	tt.SetWindowHidden(true)
	s.closeVideo()
	drain(s)
	key := clipKey(testTracks[1].ID)
	s.p.PlayTracks([]media.Track{testTracks[1]}, 0)
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source.Track.ID == testTracks[1].ID })
	drain(s)
	if s.loads[key] != nil || made != 0 {
		t.Errorf("hidden, the window looked for a clip %v, and made %d web views", s.loads[key] != nil, made)
	}
	tt.SetWindowHidden(false)
	until(t, s, tt, "the clip and its web view", func() bool { return s.loads[key] != nil && made > 0 })
}

// TestPictureClosesUnseen closes, after a while, a web view the window hid
// from as it was made, and gives each stream that long to come.
func TestPictureClosesUnseen(t *testing.T) {
	s, track := pictureShell(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	tt.SetWindowHidden(true)
	s.videoMade(pictureWeb(), []string{"vp9", "avc1"})
	drain(s)
	hidden := s.video.keep
	if hidden == nil {
		t.Error("nothing closes the web view of a hidden window")
	}
	tt.SetWindowHidden(false)
	drain(s)
	tt.Frame()
	first := s.video.keep
	if first == hidden {
		t.Error("the first stream has the time left of the web view")
	}
	next := track
	next.ID, next.Title = "yt:nextVideo01", "Next"
	s.p.PlayTracks([]media.Track{next}, 0)
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source.Track.ID == next.ID })
	drain(s)
	tt.Frame()
	if s.video.keep == first {
		t.Error("the next stream has the time left of the one before")
	}
}

// TestClosedPictureLeavesTheSong makes nothing of a song's page again as
// the web view of the video before it closes.
func TestClosedPictureLeavesTheSong(t *testing.T) {
	s, _ := pictureShell(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	pictureComes(s, tt)
	s.p.PlayTracks(testTracks[:1], 0)
	s.settle(t, func(st player.State) bool { return st.Source != nil && st.Source.Track.ID == testTracks[0].ID })
	drain(s)
	tt.Advance(time.Second)
	drain(s)
	made := len(tt.Remakes())
	s.closeVideo()
	drain(s)
	tt.Frame()
	if again := tt.Remakes()[made:]; len(again) != 0 {
		t.Errorf("the web view closed, and the song's page was made again: %+v", again)
	}
}

// TestPictureOnTop gives the page to the sheet's picture, and to the newest
// of the window's page.
func TestPictureOnTop(t *testing.T) {
	sheet, old, page := &videoWanter{over: true}, &videoWanter{}, &videoWanter{}
	for _, c := range []struct {
		wanting []*videoWanter
		want    *videoWanter
	}{
		{nil, nil},
		{[]*videoWanter{old, page}, page},
		{[]*videoWanter{old, sheet}, sheet},
		{[]*videoWanter{old, sheet, page}, sheet},
	} {
		if got := (&videoView{wanting: c.wanting}).top(); got != c.want {
			t.Errorf("of %v, the page is %v's, not %v's", c.wanting, got, c.want)
		}
	}
}

// TestPictureOfTheSheet gives the page's picture to a tablet's sheet over
// it, whose sleeve and the page's would take it from each other as the
// position moves on.
func TestPictureOfTheSheet(t *testing.T) {
	asDevice(t, "android", 820, 1180)
	s, _ := pictureShell(t)
	s.setPref(func(st *settings.Settings) { st.MusicVideoLarger = true })
	tt := testerOf(t, s, 820, 1180)
	show(s, tt, "/now-playing")
	pictureComes(s, tt)
	s.openNowSheet()
	drain(s)
	settle(tt)
	streamsCome(s, tt)
	if n := len(s.video.wanting); n != 2 {
		t.Fatalf("%d pictures of the page and the sheet", n)
	}
	s.video.link.close()
	page, made := linkPicture(t, s), len(tt.Remakes())
	for range 4 {
		s.pos.Set(s.pos.Peek() + time.Second)
		drain(s)
		tt.Frame()
		time.Sleep(5 * time.Millisecond) // what the page is told runs beside
	}
	page.mu.Lock()
	streams := map[string]bool{}
	for _, js := range page.scripts {
		if strings.HasPrefix(js, "return mv.load(") {
			streams[js] = true
		}
	}
	page.mu.Unlock()
	if len(streams) > 1 {
		t.Errorf("the page is told %d streams in turn as the position moves on", len(streams))
	}
	for _, r := range tt.Remakes()[made:] {
		t.Errorf("made anew as the position moves on: %+v", r)
	}
}

// TestQualityOfTheVideoThatPlays takes the menu of the picture's heights
// away as another video starts, until the stream of its own is known.
func TestQualityOfTheVideoThatPlays(t *testing.T) {
	s, track := pictureShell(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	pictureComes(s, tt)
	quality := locales.VideoQualityOf(heightLabel(pictureStream.Lines))
	if _, ok := tt.Find(quality); !ok {
		t.Fatal("no menu of the picture's heights")
	}
	next := track
	next.ID, next.Title = "yt:nextVideo01", "Next"
	s.loads["related-"+next.ID] = &loaded[[]media.Shelf]{done: true}
	s.p.PlayTracks([]media.Track{next}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil && st.Source.Track.ID == next.ID })
	drain(s)
	tt.Frame()
	if _, ok := tt.Find(quality); ok {
		t.Error("the menu of the video before stays")
	}
	streamsCome(s, tt)
	if _, ok := tt.Find(quality); !ok {
		t.Error("no menu of the next picture's heights")
	}
}

// TestLyricsPanelRefreshed has Refresh ask for the lyrics of the panel, also
// after the track they were opened beside.
func TestLyricsPanelRefreshed(t *testing.T) {
	s := newTestShell(t)
	for _, tr := range testTracks[:2] {
		s.loads[lyricsKey(tr)] = &loaded[lyrics.Lyrics]{done: true, value: floatingSong}
	}
	s.p.PlayTracks(testTracks[:2], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	show(s, tt, "/stats")
	s.showPanel(panelLyrics)
	for i := range 2 {
		if i == 1 {
			s.p.Next()
			s.settle(t, func(st player.State) bool { cur, _ := st.Current(); return cur.Track.ID == testTracks[1].ID })
		}
		drain(s)
		tt.Advance(time.Second)
		if keys := s.shownKeys(); !keys[lyricsKey(testTracks[i])] {
			t.Errorf("beside track %d, a refresh asks for %v", i, keys)
		}
	}
}

// TestFullPlayerLeavesTheRefresh has the page under the full-screen player
// refresh again once the player closed.
func TestFullPlayerLeavesTheRefresh(t *testing.T) {
	s := newTestShell(t)
	badAlbum(s)
	s.p.PlayTracks(testTracks[:2], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 820)
	for _, path := range []string{"/", "/album/al-x", "/now-playing"} {
		show(s, tt, path)
		if s.nothingToRefresh() {
			t.Fatalf("%s has nothing to refresh", path)
		}
		openFull(s, tt)
		s.closeFullPlayer()
		drain(s)
		tt.Advance(time.Second)
		i := slices.IndexFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Name == locales.RefreshThisPage() })
		if i < 0 {
			t.Errorf("on %s, there is no Refresh", path)
		} else if tt.AccessAll()[i].Disabled {
			t.Errorf("on %s, Refresh stays dimmed", path)
		}
	}
}

// TestHighlightFoundLater shows the button of a highlight SponsorBlock told
// while the page was open.
func TestHighlightFoundLater(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/now-playing")
	s.editPlay(func(st *player.State) { st.Highlight = 150 * time.Second })
	drain(s)
	tt.Frame()
	if _, ok := tt.Find(locales.PlayerJumpToHighlight()); !ok {
		t.Error("no button of the highlight")
	}
}

// TestPageNamedOnceLoaded names a page by what it shows once that came, not
// by the word it had while it loaded.
func TestPageNamedOnceLoaded(t *testing.T) {
	s := newTestShell(t)
	saved := startLoad
	t.Cleanup(func() { startLoad = saved })
	startLoad = func(func()) {}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	named := func(name string) bool {
		return slices.ContainsFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Role == 0 && a.Name == name })
	}
	if named("Mezzanine") {
		t.Fatal("the album is known")
	}
	l, ok := s.loads["album:al-x"].(*loaded[media.Album])
	if !ok {
		t.Fatalf("the page loads %v", loadKeys(s.loads))
	}
	l.value, l.done = media.Album{ID: "al-x", Title: "Mezzanine", Source: media.SourceYouTube, Tracks: keptTracks}, true
	l.changed()
	s.loadsChanged()
	drain(s)
	tt.Frame()
	tt.Frame()
	if !named("Mezzanine") {
		t.Error("the page keeps the name it loaded under")
	}
}

// TestPhoneBarLine tells in the phone's bar the speed of what plays, as it
// changes.
func TestPhoneBarLine(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:2], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/")
	artists := names(testTracks[0].Artists)
	if !tt.HasText(artists) {
		t.Fatalf("the bar shows %q", tt.Texts())
	}
	s.editPlay(func(st *player.State) { st.Speed = 1.25 })
	drain(s)
	tt.Frame()
	if want := locales.PlayerSpeed(artists, s.barSpeed(1.25)); !tt.HasText(want) {
		t.Errorf("the bar doesn't tell %q: %q", want, tt.Texts())
	}
}

// TestDownloadMarksGo takes the mark of a removed download from the queue
// and the player bar as they show.
func TestDownloadMarksGo(t *testing.T) {
	s, _ := newKeptShell(t, keptTracks...)
	s.p.PlayTracks(keptTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	show(s, tt, "/stats")
	s.showPanel(panelQueue)
	drain(s)
	tt.Advance(time.Second)
	marks := func() int {
		n := 0
		for _, a := range tt.AccessAll() {
			// A row's name tells its mark, among all it shows (nameRow).
			if strings.Contains(a.Name, locales.DownloadsMarkDone()) {
				n++
			}
		}
		return n
	}
	was := marks()
	if was < len(keptTracks)+1 {
		t.Fatalf("%d marks of the queue and the bar", was)
	}
	s.svc.Downloads.RemoveAll()
	until(t, s, tt, "the marks to go", func() bool { return marks() == 0 })
}

// TestDownloadsFiltered filters the tracks of the Downloads page as the
// user types.
func TestDownloadsFiltered(t *testing.T) {
	s, _ := newKeptShell(t, keptTracks...)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/downloads")
	if !tt.HasText("Angel") || !tt.HasText("Teardrop") {
		t.Fatalf("the page shows %q", tt.Texts())
	}
	s.tools["downloads"].text.Set("angel")
	drain(s)
	tt.Frame()
	if !tt.HasText("Angel") || tt.HasText("Teardrop") {
		t.Errorf("filtered by angel, the page shows %q", tt.Texts())
	}
}

// TestFolderPageRescanned shows on the page of a folder what a scan found
// while it was open.
func TestFolderPageRescanned(t *testing.T) {
	s, music := computerShell(t, settings.LayoutTiles, "mix")
	shore := filepath.Join(music, "Harbour Lights", "Shore")
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, folderPath(localfiles.FolderID(shore)))
	if !tt.HasText("Low Water") {
		t.Fatalf("the folder shows %q", tt.Texts())
	}
	if err := os.Remove(filepath.Join(shore, "02.wav")); err != nil {
		t.Fatal(err)
	}
	s.svc.LocalFiles.Rescan()
	until(t, s, tt, "the track to go", func() bool { return !tt.HasText("Low Water") })
	if !tt.HasText("Slow Tide") {
		t.Errorf("the folder shows %q", tt.Texts())
	}
}

// TestMiniSkipsFollowTheSetting names the mini player's skips by the
// seconds they are set to while it is open.
func TestMiniSkipsFollowTheSetting(t *testing.T) {
	s := skipShell(t)
	tt := newTester(t, s, s.miniView, 420, 132)
	tt.Frame()
	if _, ok := tt.AccessNamed(locales.CmdPlayerForwardBy(30)); !ok {
		t.Fatalf("the mini player has no skip of 30 seconds: %q", tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.PodcastSkip.Forward = 10 })
	drain(s)
	tt.Frame()
	if _, ok := tt.AccessNamed(locales.CmdPlayerForwardBy(10)); !ok {
		t.Error("the mini player's skip keeps its 30 seconds")
	}
}

// TestSheetFindsLyricsThatCame shows the search of the sheet's lyrics once
// they came.
func TestSheetFindsLyricsThatCame(t *testing.T) {
	saved := startLoad
	t.Cleanup(func() { startLoad = saved })
	startLoad = func(func()) {}
	s, tt := sheetShell(t)
	s.phone.pages.Set(sheetLyrics)
	settle(tt)
	cur, _ := s.st.Current()
	l, ok := s.loads[lyricsKey(cur.Track)].(*loaded[lyrics.Lyrics])
	if !ok {
		t.Fatalf("the sheet loads %v", loadKeys(s.loads))
	}
	l.value, l.err, l.done = lyrics.Lyrics{}, nil, false
	s.touch()
	drain(s)
	tt.Frame()
	if _, ok := tt.Find(locales.LyricsFind()); ok {
		t.Fatal("no lyrics yet are searched")
	}
	l.value, l.done = floatingSong, true
	l.changed()
	s.loadsChanged()
	drain(s)
	tt.Frame()
	if _, ok := tt.Find(locales.LyricsFind()); !ok {
		t.Error("the lyrics that came have no search")
	}
}

// TestRetaggedShows shows the new tags of a file queued on all that shows
// its entry, and the mark of an entry the radio added.
func TestRetaggedShows(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/now-playing")
	s.showPanel(panelQueue)
	drain(s)
	tt.Advance(time.Second)
	shown := func(text string) int {
		n := 0
		for _, got := range tt.Texts() {
			if got == text {
				n++
			}
		}
		return n
	}
	old, next := testTracks[0].Title, testTracks[1].Title
	was, wasNext := shown(old), shown(next)
	if was < 3 || wasNext == 0 {
		t.Fatalf("%q shows %d times and %q %d", old, was, next, wasNext)
	}
	s.editPlay(func(st *player.State) {
		st.Queue = slices.Clone(st.Queue)
		for i, title := range []string{"Renamed", "Renamed too"} {
			st.Queue[i].Track.Title = title
			st.Queue[i].Tags++
		}
		st.Queue[2].Radio = true
	})
	drain(s)
	tt.Advance(time.Second)
	if shown(old) != 0 || shown("Renamed") != was || shown(next) != 0 || shown("Renamed too") != wasNext {
		t.Errorf("after the change of tags, the window shows %q", tt.Texts())
	}
	if want := locales.PanelRadioLine(names(testTracks[2].Artists)); !tt.HasText(want) {
		t.Errorf("the queue doesn't tell %q: %q", want, tt.Texts())
	}
}
