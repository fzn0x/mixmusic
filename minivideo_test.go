package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// miniVideoShell is a test shell playing a music video, whose mini player
// is a shape of w by h at 100%, at 100, 100, with the picture's web view
// a nil one, which places nowhere, and its page fake. on is the mini
// player's own setting of its video; the picture of music videos is on.
// What the windows ask of the services is held, as the app's own ask for
// the picture fails at once without yt-dlp, and for good.
func miniVideoShell(t *testing.T, shape string, on bool, w, h int) (*shell, *ui.Tester, *fakeMini, *fakePage, media.Track) {
	t.Helper()
	track := musicVideo()
	forgetMiniPlaces(t)
	holdLoads(t)
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.MusicVideos, set.MiniVideo, set.MiniShape = true, on, shape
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
	s.loads["related-"+track.ID] = &loaded[[]media.Shelf]{done: true}
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: floatingSong}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	tt, f := miniAt(t, s, 100, 100, w, h)
	showPicture(s, tt, track)
	return s, tt, f, page, track
}

// forgetMiniPlaces has the places the mini player and its video window were
// left at, which the process keeps, be none until the test ends.
func forgetMiniPlaces(t *testing.T) {
	t.Helper()
	clear := func() {
		miniPlaces.Lock()
		miniPlaces.by = nil
		miniPlaces.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

// showPicture gives the mini player the stream of track's picture, which
// the window's pixels were needed to ask for, and draws it.
func showPicture(s *shell, tt *ui.Tester, track media.Track) {
	src := &app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: `video/webm; codecs="vp9"`, Width: 640, Height: 360, Init: 220}
	ask := s.videoAskOf(track, false)
	pw, ph := s.videoPixels(track, ask)
	s.loads[videoKey(track.ID, ask.lines, pw, ph)] = &loaded[app.VideoSource]{done: true, value: *src}
	drain(s)
	tt.Frame()
	drain(s)
	tt.Frame()
}

// pictureOf is the box of the music video's picture in the last frame.
func pictureOf(tt *ui.Tester, track media.Track) (ui.Rect, bool) {
	return tt.Find("Music video: " + track.Title)
}

// TestMiniCardVideo plays the picture of a music video in the card's
// cover, in the shape it has, muted, in time with the sound, and under the
// card's own buttons; the line sung stays under it (#685).
func TestMiniCardVideo(t *testing.T) {
	s, tt, _, page, track := miniVideoShell(t, settings.MiniCard, true, 280, 436)
	waitScript(t, s, page, "mv.load(")
	sync := waitScript(t, s, page, "mv.sync(")
	if !strings.Contains(sync, "active: true") || !strings.Contains(sync, "playing: true") {
		t.Errorf("the page isn't told to play: %s", sync)
	}
	drain(s)
	tt.Frame()
	pic, ok := pictureOf(tt, track)
	if !ok {
		t.Fatalf("the card shows no picture: %q", tt.Texts())
	}
	if pic.X < 0 || pic.W > 280.01 || pic.Y < 0 || pic.Y+pic.H > 436-miniCardInfo+0.5 {
		t.Errorf("the picture at %+v isn't in the cover, above the card's %d high foot", pic, miniCardInfo)
	}
	if want := float32(280*9) / 16; pic.W < 279.5 || pic.H < want-1 || pic.H > want+1 {
		t.Errorf("the picture is %v by %v, not 280 by %v: 16:9, the cover's width", pic.W, pic.H, want)
	}
	title, _ := tt.Find(track.Title)
	if pic.Y+pic.H > title.Y {
		t.Errorf("the picture at %+v reaches the title at %+v", pic, title)
	}
	for _, label := range []string{"Open MixMusic", "Close the mini player"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the card has lost its %s button: %q", label, tt.Texts())
		}
	}
	// Lyrics on the video show over the video window's picture, not over the
	// card's cover, which has the line sung under it.
	s.p.Seek(31 * time.Second)
	s.settle(t, func(st player.State) bool { return st.Position >= 31*time.Second })
	tt.Frame()
	if within(tt, "Carry what the morning said", pic) {
		t.Errorf("the line sung is over the card's picture: %q", tt.Texts())
	}
	if !tt.HasText("Carry what the morning said") {
		t.Errorf("the card has lost the line sung: %q", tt.Texts())
	}
}

// TestMiniBarVideo plays the picture in the bar's cover too, whole in the
// square, and the strip, which has no cover, shows none (#685).
func TestMiniBarVideo(t *testing.T) {
	_, tt, _, _, track := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	pic, ok := pictureOf(tt, track)
	if !ok {
		t.Fatalf("the bar shows no picture: %q", tt.Texts())
	}
	if pic.X < 0 || pic.W > 132.5 || pic.H > 132.5 || pic.W <= pic.H {
		t.Errorf("the picture at %+v isn't a wide one in the bar's square cover", pic)
	}
	_, tt, _, page, track := miniVideoShell(t, settings.MiniStrip, true, 360, 64)
	if _, ok := pictureOf(tt, track); ok {
		t.Error("the strip shows a picture")
	}
	page.none(t)
}

// TestMiniVideoOff shows no picture, and no Video button, while the mini
// player's video is off, as it is at first, and with no web view to play
// the picture in (#685).
func TestMiniVideoOff(t *testing.T) {
	_, tt, _, page, track := miniVideoShell(t, settings.MiniCard, false, 280, 436)
	if _, ok := pictureOf(tt, track); ok {
		t.Error("the card shows a picture with the setting off")
	}
	if _, ok := tt.Find("Video"); ok {
		t.Error("the card has a Video button with the setting off")
	}
	page.none(t)
	if settings.Default().MiniVideo {
		t.Error("the mini player's video is on at first")
	}

	saved := webViewProblem
	t.Cleanup(func() { webViewProblem = saved })
	webViewProblem = func(*shell) string { return "Showing music videos needs WebKitGTK" }
	s, tt, _, _, track := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	if _, ok := pictureOf(tt, track); ok {
		t.Error("the bar shows a picture with no web view")
	}
	if _, ok := tt.Find("Video"); ok {
		t.Error("the bar has a Video button with no web view")
	}
	if err := tt.RightClick(track.Title); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); slices.Contains(menu, "Video") {
		t.Errorf("the menu has Video with no web view: %q", menu)
	}
	if s.miniVideoShows() {
		t.Error("the mini player shows the Video button with no web view")
	}
}

// TestMiniVideoSetOnlyWithMusicVideos plays nothing in the mini player
// while the picture of music videos is off, whatever the mini player's own
// setting says (#685).
func TestMiniVideoSetOnlyWithMusicVideos(t *testing.T) {
	s, tt, _, _, track := miniVideoShell(t, settings.MiniCard, true, 280, 436)
	s.setPref(func(st *settings.Settings) { st.MusicVideos = false })
	s.update(func() {})
	drain(s)
	tt.Frame()
	if _, ok := pictureOf(tt, track); ok {
		t.Error("the card shows the picture while music videos show none")
	}
	if _, ok := tt.Find("Video"); ok {
		t.Error("the card has a Video button while music videos show none")
	}
}

// TestMiniVideoWindow turns the bar into the video window with the Video
// button: the window is 512 by 288 where it stands, at least 256 by 144 and
// as tall as it likes, the picture fills it at its own shape, and the
// controls show only while the pointer is over it or a control has the
// focus (#685).
func TestMiniVideoWindow(t *testing.T) {
	s, tt, f, _, track := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	click(t, s, tt, "Video")
	if !s.set.MiniVideoWindow || !s.svc.Preferences.Get().MiniVideoWindow {
		t.Fatal("the Video button doesn't keep the video window")
	}
	f.settle(t, s)
	showPicture(s, tt, track)
	f.settle(t, s)
	if want := (mygo.Rectangle{X: 100, Y: 100, Width: 512, Height: 288}); f.rect != want {
		t.Errorf("the video window is at %+v, not %+v", f.rect, want)
	}
	if f.minW != 256 || f.minH != 144 || f.maxH != 0 {
		t.Errorf("the video window's limits are %d by %d to %d high, not 256 by 144, with no largest height", f.minW, f.minH, f.maxH)
	}
	pic, ok := pictureOf(tt, track)
	if !ok || pic.W < 511.5 || pic.H < 287.5 || pic.H > 288.5 {
		t.Errorf("the picture %+v (%v) doesn't fill the window at its own shape", pic, ok)
	}
	tt.MoveTo(pt(-10, -10))
	tt.Frame()
	if s.mini.controls {
		t.Error("the controls show with the pointer elsewhere")
	}
	tt.MoveTo(pt(256, 144))
	tt.Frame()
	if !s.mini.controls {
		t.Error("the controls stay out of sight with the pointer over the window")
	}
	showsAll(t, tt, "the video window", track.Title, "Previous", "Pause", "Next", "Seek", "Open MixMusic", "Keep on top", "Close the mini player", "Video")
	// The controls stay in the window.
	for _, label := range []string{"Previous", "Pause", "Next", "Seek", "Open MixMusic", "Close the mini player", "Video"} {
		r, _ := tt.Find(label)
		if r.X < 0 || r.Y < 0 || r.X+r.W > 512.01 || r.Y+r.H > 288.01 {
			t.Errorf("the video window shows %s at %+v, out of it", label, r)
		}
	}
	// The video window is resized freely, past the mini player's 180.
	f.rect = mygo.Rectangle{X: 100, Y: 100, Width: 800, Height: 450}
	f.settle(t, s)
	if r, _ := pictureOf(tt, track); r.W < 799.5 || r.H < 449 || r.H > 451 {
		t.Errorf("a window 800 by 450 has the picture %+v", r)
	}
	if s.mini.video != true {
		t.Error("resizing the video window turned it into a shape")
	}
}

// TestMiniVideoControlsFocus shows the video window's controls to a
// keyboard that reaches one of them, though the pointer is elsewhere
// (#685).
func TestMiniVideoControlsFocus(t *testing.T) {
	s, tt, f, _, _ := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	click(t, s, tt, "Video")
	f.settle(t, s)
	tt.MoveTo(pt(-10, -10))
	tt.Frame()
	if s.mini.controls {
		t.Fatal("the controls show with the pointer away and no focus")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !s.mini.controls {
		t.Error("the controls stay out of sight as a key gives one the focus")
	}
}

// TestMiniVideoWindowLyrics lays the line sung over the foot of the video
// window's picture, with the lyrics' credit for the first seconds, and the
// switch of Lyrics on the video takes it off, as on the now playing page
// (#602).
func TestMiniVideoWindowLyrics(t *testing.T) {
	s, tt, f, _, track := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	click(t, s, tt, "Video")
	f.settle(t, s)
	showPicture(s, tt, track)
	f.settle(t, s)
	pic, _ := pictureOf(tt, track)
	for _, text := range []string{"Paper boats on the river", "lyrics from LRCLIB"} {
		if !within(tt, text, pic) {
			t.Errorf("%q isn't over the picture: %q", text, tt.Texts())
		}
	}
	// They rise above the controls' foot, so that showing them moves nothing.
	line, _ := tt.Find("Paper boats on the river")
	if line.Y+line.H > pic.Y+pic.H-miniVideoBar+1 {
		t.Errorf("the line at %+v is in the controls' foot of the picture %+v", line, pic)
	}
	set := s.svc.Preferences.Get()
	set.MusicVideoLyrics = false
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt.Frame()
	if within(tt, "Paper boats on the river", pic) {
		t.Error("Lyrics on the video off, the line is over the picture")
	}
}

// TestMiniVideoKeepsPlaces keeps the video window's size and place apart
// from the mini player's: each takes the other's back as the Video button
// turns it, and the window is where it was left (#685).
func TestMiniVideoKeepsPlaces(t *testing.T) {
	s, tt, f, _, track := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	z := s.zoomOf()
	if z != 1 {
		t.Fatalf("the test's zoom is %v", z)
	}
	click(t, s, tt, "Video")
	f.settle(t, s)
	showPicture(s, tt, track)
	// The user drags the video window elsewhere and resizes it.
	f.rect = mygo.Rectangle{X: 700, Y: 300, Width: 640, Height: 360}
	f.settle(t, s)
	tt.MoveTo(pt(300, 200))
	tt.Frame()
	click(t, s, tt, "Video")
	f.settle(t, s)
	if want := (mygo.Rectangle{X: 100, Y: 100, Width: 420, Height: 132}); f.rect != want {
		t.Errorf("the mini player is at %+v, not where it was, %+v", f.rect, want)
	}
	if s.set.MiniVideoWindow || s.mini.video {
		t.Error("the Video button doesn't turn the video window back")
	}
	if f.minH != miniStripMinHeight || f.maxH != 0 {
		t.Errorf("the mini player's limits are %d to %d high", f.minH, f.maxH)
	}
	click(t, s, tt, "Video")
	f.settle(t, s)
	if want := (mygo.Rectangle{X: 700, Y: 300, Width: 640, Height: 360}); f.rect != want {
		t.Errorf("the video window is at %+v, not where it was, %+v", f.rect, want)
	}
}

// TestMiniVideoWindowZoom sizes the video window by the zoom, from its
// default, and keeps its least at 256 by 144 DIPs at 100% (#685).
func TestMiniVideoWindowZoom(t *testing.T) {
	for _, c := range []struct {
		z                float64
		w, h, minW, minH int
	}{
		{1, 512, 288, 256, 144},
		{1.25, 640, 360, 320, 180},
		{0.5, 256, 144, 128, 72},
	} {
		w, h, minW, minH := miniVideoSize(c.z)
		if w != c.w || h != c.h || minW != c.minW || minH != c.minH {
			t.Errorf("at %v, the video window is %d by %d, at least %d by %d; want %d by %d, at least %d by %d",
				c.z, w, h, minW, minH, c.w, c.h, c.minW, c.minH)
		}
	}
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.MiniVideoWindow = true })
	opts := s.miniWindow()
	if opts.Width != 512 || opts.Height != 288 || opts.MinWidth != 256 || opts.MinHeight != 144 || opts.MaxHeight != 0 {
		t.Errorf("the mini player's window opened as the video window is %d by %d, at least %d by %d, to %d high",
			opts.Width, opts.Height, opts.MinWidth, opts.MinHeight, opts.MaxHeight)
	}
	s.setPref(func(st *settings.Settings) { st.MiniVideoWindow = false })
	if opts := s.miniWindow(); opts.Width != miniWidth || opts.Height != miniHeight {
		t.Errorf("the mini player's window opened as the bar is %d by %d", opts.Width, opts.Height)
	}
}

// TestMiniVideoStripMenu turns a strip into the video window from its
// menu, which has no room for the button, and the shape picked there turns
// the window back (#685).
func TestMiniVideoStripMenu(t *testing.T) {
	s, tt, f, _, track := miniVideoShell(t, settings.MiniStrip, true, 360, 64)
	if err := tt.RightClick(track.Title); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Video") {
		t.Fatalf("the strip's menu holds %q, not Video", menu)
	}
	if err := tt.ChooseMenuItem("Video"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	f.settle(t, s)
	if !s.mini.video || f.rect.Width != 512 || f.rect.Height != 288 {
		t.Fatalf("the menu's Video leaves the window at %+v, as the video window: %v", f.rect, s.mini.video)
	}
	if err := tt.RightClick(track.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Shape", "Card"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	f.settle(t, s)
	if s.mini.video || s.set.MiniVideoWindow || s.set.MiniShape != settings.MiniCard {
		t.Errorf("picking the card leaves the video window: %v, %v, shape %q", s.mini.video, s.set.MiniVideoWindow, s.set.MiniShape)
	}
}

// TestMiniVideoFollowsSettings turns the video window back into the mini
// player once the mini player's video, or the picture of music videos, is
// turned off anywhere, and into the video window again as it is turned on,
// the Video button's choice being kept (#685).
func TestMiniVideoFollowsSettings(t *testing.T) {
	s, tt, f, _, _ := miniVideoShell(t, settings.MiniBar, true, 420, 132)
	click(t, s, tt, "Video")
	f.settle(t, s)
	if !s.mini.video {
		t.Fatal("not the video window")
	}
	s.setPref(func(st *settings.Settings) { st.MiniVideo = false })
	s.update(func() {})
	drain(s)
	f.settle(t, s)
	if s.mini.video || f.rect.Width != 420 || f.rect.Height != 132 {
		t.Errorf("with the mini player's video off, the window is %+v, the video window: %v", f.rect, s.mini.video)
	}
	if !s.set.MiniVideoWindow {
		t.Error("the setting's turning off forgets the Video button's choice")
	}
	s.setPref(func(st *settings.Settings) { st.MiniVideo = true })
	s.update(func() {})
	drain(s)
	f.settle(t, s)
	if !s.mini.video || f.rect.Width != 512 {
		t.Errorf("with the mini player's video on again, the window is %+v, the video window: %v", f.rect, s.mini.video)
	}
}

// TestMiniVideoReducedMotion asks first under reduced motion: the card's
// cover shows its thumbnail and a play button, and loads no picture until
// it is pressed (#685).
func TestMiniVideoReducedMotion(t *testing.T) {
	track := musicVideo()
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.MusicVideos, set.MiniVideo, set.MiniShape = true, true, settings.MiniCard
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	page := newFakePage()
	s.video.view = (*mygo.WebView)(nil)
	s.video.families = []string{"vp9", "avc1"}
	s.video.link = newVideoLink(page.call, func() time.Duration { return 0 }, func(videoStatus) {})
	t.Cleanup(s.video.link.close)
	s.loads["related-"+track.ID] = &loaded[[]media.Shelf]{done: true}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	s.mini.win = &fakeMini{rect: mygo.Rectangle{X: 100, Y: 100, Width: 280, Height: 436}, work: workArea, size: [2]int{280, 436}}
	tt := newTester(t, s, s.miniView, 280, 436)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	s.mini.win.(*fakeMini).tt = tt
	tt.Frame()
	s.settle(t, func(player.State) bool { return true })
	showPicture(s, tt, track)
	if _, ok := tt.Find("Play the video"); !ok {
		t.Fatalf("no play button under reduced motion: %q", tt.Texts())
	}
	page.none(t)
	click(t, s, tt, "Play the video")
	showPicture(s, tt, track)
	waitScript(t, s, page, "mv.load(")
}

// TestMiniVideoPin keeps the mini player on top, as it always was, until
// the pin beside its close button lets it go; the window follows, and the
// settings keep it, apart from the main window's Keep on top (#685).
func TestMiniVideoPin(t *testing.T) {
	told := keptAbove(t)
	s := newTestShell(t)
	if !s.miniWindow().AlwaysOnTop {
		t.Error("the mini player opens behind other windows at first")
	}
	s.setPref(func(st *settings.Settings) { st.MiniOnTop = false })
	if s.miniWindow().AlwaysOnTop {
		t.Error("the mini player opens on top after the pin let it go")
	}
	s.setPref(func(st *settings.Settings) { st.MiniOnTop = true })
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	if a, ok := tt.AccessByRole(ui.RoleToggleButton, "Keep on top"); !ok || !a.Checked {
		t.Fatalf("the pin isn't on at first: %+v (%v)", a, ok)
	}
	open, _ := tt.Find("Open MixMusic")
	pin, _ := tt.Find("Keep on top")
	closeBtn, _ := tt.Find("Close the mini player")
	if pin.X < open.X+open.W-0.5 || closeBtn.X < pin.X+pin.W-0.5 {
		t.Errorf("the pin %+v isn't between the open button %+v and the close button %+v", pin, open, closeBtn)
	}
	click(t, s, tt, "Keep on top")
	f.settle(t, s)
	if s.set.MiniOnTop || s.svc.Preferences.Get().MiniOnTop {
		t.Error("the pin doesn't keep letting go")
	}
	if s.set.KeepOnTop {
		t.Error("the mini player's pin moves the main window's")
	}
	if got := told(); !slices.Equal(got, []bool{false}) {
		t.Errorf("the window was told %v, not to go behind the others", got)
	}
	if a, _ := tt.AccessByRole(ui.RoleToggleButton, "Keep on top"); a.Checked {
		t.Error("the pin shows on after it let go")
	}
	click(t, s, tt, "Keep on top")
	f.settle(t, s)
	if got := told(); !slices.Equal(got, []bool{false, true}) {
		t.Errorf("the window was told %v, not to go behind the others, then on top", got)
	}
}

// TestMiniVideoRow turns the mini player's video on in Settings › On the
// desktop, under the mini player's shape: off at first, and off the
// switch while music videos show no picture; a phone has none of it, as it
// has no mini player (#685).
func TestMiniVideoRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/desktop")
	showsAll(t, tt, "Settings › Desktop", "Video in the mini player")
	shape, _ := tt.Find("Mini player shape")
	row, _ := tt.Find("Video in the mini player")
	floating, _ := tt.Find("Floating lyrics")
	if row.Y <= shape.Y || row.Y >= floating.Y {
		t.Errorf("the row at %+v isn't between the shape's at %+v and the floating lyrics' at %+v", row, shape, floating)
	}
	if a, ok := tt.AccessByRole(ui.RoleSwitch, "Video in the mini player"); !ok || !a.Disabled || a.Checked {
		t.Errorf("the switch is off and disabled while music videos show no picture: %+v (%v)", a, ok)
	}
	set := s.svc.Preferences.Get()
	set.MusicVideos = true
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt.Frame()
	focused := func() bool {
		a, _ := tt.AccessByRole(ui.RoleSwitch, "Video in the mini player")
		return a.Focused
	}
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	tt.Key(0, ui.KeySpace)
	drain(s)
	tt.Frame()
	if !s.svc.Preferences.Get().MiniVideo {
		t.Error("the switch doesn't keep the mini player's video")
	}

	asDevice(t, "android", 430, 932)
	p := newTestShell(t)
	pt := testerOf(t, p, 1280, 4000)
	show(p, pt, "/settings/desktop")
	if _, ok := pt.Find("Video in the mini player"); ok {
		t.Error("a phone shows the mini player's video, which has no mini player")
	}
	if p.miniVideoShows() {
		t.Error("a phone has a Video button")
	}
}

// TestMiniVideoTrack leaves the main window's cover
// where it was while the mini player is open, and has the mini player's
// shell show the picture only when its own setting is on (#685).
func TestMiniVideoTrack(t *testing.T) {
	track := musicVideo()
	s := newTestShell(t)
	set := s.svc.Preferences.Get()
	set.MusicVideos = true
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	s.setPlay(s.p.State())
	if _, ok := s.videoTrack(); !ok {
		t.Fatal("the main window shows no picture with the mini player closed")
	}
	s.mini.win = &fakeMini{}
	if _, ok := s.videoTrack(); ok {
		t.Error("the mini player shows a picture with its setting off")
	}
	s.setPref(func(st *settings.Settings) { st.MiniVideo = true })
	if _, ok := s.videoTrack(); !ok {
		t.Error("the mini player shows no picture with its setting on")
	}
}

// TestWindowStatesMiniPlaces keeps the place the mini player and its video
// window were left at in the windows' states, the sizes at 100%, which a
// change of the zoom leaves right; "Reset settings", which saves none,
// forgets them (#685).
func TestWindowStatesMiniPlaces(t *testing.T) {
	forgetMiniPlaces(t)
	keepMiniPlace(miniVideoKey, mygo.Rectangle{X: 40, Y: 60, Width: 640, Height: 360}, 1.25)
	keepMiniPlace(miniPlaceKey, mygo.Rectangle{X: -1900, Y: 20, Width: 420, Height: 132}, 1)
	got := withMiniSizes(map[string]mygo.WindowState{"mini": {X: 1, Y: 2, Width: 3, Height: 4}})
	if st := got[miniVideoKey]; st.X != 40 || st.Y != 60 || st.Width != 512 || st.Height != 288 {
		t.Errorf("the video window's state is %+v, not 512 by 288 at 40, 60", st)
	}
	if st := got["mini"]; st.Width != 3 {
		t.Errorf("the window's own state is %+v", st)
	}
	miniPlaces.Lock()
	miniPlaces.by = nil
	miniPlaces.Unlock()
	loadMiniSizes(got)
	if r, ok := keptMiniPlace(miniVideoKey, 2); !ok || r != (mygo.Rectangle{X: 40, Y: 60, Width: 1024, Height: 576}) {
		t.Errorf("the video window's place read back is %+v (%v), at zoom 2", r, ok)
	}
	if r, ok := keptMiniPlace(miniPlaceKey, 1); !ok || r.X != -1900 || r.Width != 420 {
		t.Errorf("the player's place read back is %+v (%v)", r, ok)
	}
	if empty := withMiniSizes(map[string]mygo.WindowState{}); len(empty) != 0 {
		t.Errorf("reset settings keeps %v", empty)
	}
	if _, ok := keptMiniPlace(miniVideoKey, 1); ok {
		t.Error("reset settings leaves the video window's place")
	}
}
