package main

// The picture of music videos on the now playing page. MyGo draws no
// video, so a web view of the main window shows a page of MixMusic's own,
// public/video.html, in place of the cover: it plays the picture, muted,
// through Media Source Extensions, from the proxy (internal/app/video.go),
// and follows the engine's clock, which the window sends it a few times a
// second. The web view is made the first time a picture shows, and closed a
// minute after the last one did.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// videoKeep is how long the web view of the picture stays once no
	// picture shows: it takes memory, and making it again a moment.
	videoKeep = time.Minute
	// videoEvery is how often, at most, the page hears the engine's time
	// while the picture plays.
	videoEvery = 250 * time.Millisecond
	// videoLoad bounds how long the page of the picture takes to load.
	videoLoad = 15 * time.Second
	// videoSettle is how long a web view shows before it takes its own size,
	// where it forgets one, and videoShorter how much shorter it is until then
	// (sizeWeb): enough to be another size at each zoom and display scale.
	videoSettle  = 100 * time.Millisecond
	videoShorter = 3
	// videoFade is how long the picture takes to show over the cover.
	videoFade = 400 * time.Millisecond
	// videoFrame is the largest side of the square's frame, at which the
	// stream is chosen, whatever the frame's size now: one stream from a
	// narrow window to a wide one.
	videoFrame = 420
	// videoWindowFrame is the same for the mini player's video window
	// (#685), which is resized freely: one stream from its least size to
	// well above its default.
	videoWindowFrame = 640
	// videoAtLeast is the fewest pixels a point of the frame takes at
	// 100%, as Auto picks the stream (#602): at most displays' scale, the
	// square's frame takes 360p.
	videoAtLeast = 1.5
)

// videoFilter is Terminal's tint of artwork, for the page: what
// phosphorize does to covers.
const videoFilter = "grayscale(1) sepia(1) hue-rotate(60deg) saturate(3) brightness(0.85)"

// webViewProblem tells why the picture of music videos can't show, or ""
// when it can: it asks MyGo's main loop, which tests don't run.
var webViewProblem = func(s *shell) string { return s.svc.System.WebViewProblem() }

// webViewMissing is webViewProblem without loading WebKitGTK on Linux.
var webViewMissing = func(s *shell) string { return s.svc.System.WebViewMissing() }

// videoStatus is what the page tells of the picture it plays.
type videoStatus struct {
	// Src is the stream it plays, Shown set once its first frame showed,
	// and Failed why it couldn't play.
	Src    string `json:"src"`
	Shown  bool   `json:"shown"`
	Failed string `json:"failed"`
}

// videoWant is what a frame wants the page to do: play the picture of
// src, of the recording track, while active and playing, at pos, the
// player's position, and at rate, the speed the sound plays at.
type videoWant struct {
	src     *app.VideoSource
	track   string
	active  bool
	playing bool
	pos     time.Duration
	rate    float64
	filter  string
	// ask is what the stream src was picked for.
	ask videoAsk
	// shift and scale place the picture in the clock: a song's music
	// video plays at the shift plus the song's time times the scale
	// (#686). A scale of 0 is the clock's own time.
	shift time.Duration
	scale float64
}

// videoSent is what the page was told last, and when.
type videoSent struct {
	src     string
	active  bool
	playing bool
	pos     time.Duration
	rate    float64
	filter  string
	at      time.Time
}

// videoSend tells whether the page is to be told want, when it was told
// prev last: of another picture, as it shows or hides, plays or pauses,
// or the sound's speed changes, of a move while paused, as a seek, or of
// the engine's time, every videoEvery while it plays.
func videoSend(prev videoSent, want videoWant, now time.Time) bool {
	src := ""
	if want.src != nil {
		src = want.src.Src
	}
	switch {
	case src != prev.src, want.active != prev.active, want.playing != prev.playing, want.rate != prev.rate, want.filter != prev.filter:
		return true
	case !want.active || src == "", want.src.Loop:
		// A clip that loops follows no clock.
		return false
	case want.playing:
		return now.Sub(prev.at) >= videoEvery
	}
	return want.pos != prev.pos
}

// videoCmd is what the link tells the page.
type videoCmd struct {
	src     *app.VideoSource
	active  bool
	playing bool
	// rate is the speed the sound plays at, which the picture plays at
	// too: 0 is its own.
	rate   float64
	filter string
	// shift and scale are videoWant's.
	shift time.Duration
	scale float64
}

// videoLink talks to the page of the picture from a goroutine of its own,
// one command at a time, the newest: the page gets a call at a time, and
// none waits behind a slow one.
type videoLink struct {
	// call runs js in the page and reads the status it returns; clock is
	// the engine's time, and report takes what the page tells when it
	// changed.
	call   func(ctx context.Context, js string) (videoStatus, error)
	clock  func() time.Duration
	report func(videoStatus)

	mu   sync.Mutex
	next *videoCmd
	wake chan struct{}
	stop chan struct{}
	once sync.Once
	// loaded is the stream the page plays, and last what it told last; the
	// goroutine's own.
	loaded string
	last   videoStatus
}

func newVideoLink(call func(context.Context, string) (videoStatus, error), clock func() time.Duration, report func(videoStatus)) *videoLink {
	l := &videoLink{call: call, clock: clock, report: report, wake: make(chan struct{}, 1), stop: make(chan struct{})}
	go l.run()
	return l
}

// post has the page do cmd, in place of a command not sent yet.
func (l *videoLink) post(cmd videoCmd) {
	l.mu.Lock()
	l.next = &cmd
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// close stops the goroutine.
func (l *videoLink) close() { l.once.Do(func() { close(l.stop) }) }

func (l *videoLink) run() {
	for {
		select {
		case <-l.stop:
			return
		case <-l.wake:
		}
		l.mu.Lock()
		cmd := l.next
		l.next = nil
		l.mu.Unlock()
		if cmd != nil {
			l.send(*cmd)
		}
	}
}

// send tells the page cmd: the picture to load, when it changed, then the
// engine's time and whether the picture plays, which the time is read
// just before, and stamped with.
func (l *videoLink) send(cmd videoCmd) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var st videoStatus
	var err error
	switch {
	case cmd.src == nil && l.loaded == "":
		return
	case cmd.src == nil:
		l.loaded = ""
		st, err = l.call(ctx, "return mv.clear()")
	default:
		if cmd.src.Src != l.loaded {
			desc, _ := json.Marshal(cmd.src)
			if _, err = l.call(ctx, "return mv.load("+string(desc)+")"); err != nil {
				break
			}
			l.loaded = cmd.src.Src
		}
		filter, _ := json.Marshal(cmd.filter)
		at := cmd.placed(l.clock())
		sentAt := float64(time.Now().UnixMicro()) / 1000
		rate := cmd.rate
		if rate <= 0 {
			rate = 1
		}
		st, err = l.call(ctx, fmt.Sprintf("return mv.sync({at: %s, sentAt: %s, playing: %t, active: %t, filter: %s, rate: %s})",
			strconv.FormatFloat(at.Seconds(), 'f', 4, 64), strconv.FormatFloat(sentAt, 'f', 3, 64), cmd.playing, cmd.active, filter,
			strconv.FormatFloat(rate, 'f', 4, 64)))
	}
	var thrown pageError
	switch {
	case err == nil:
		if cmd.src != nil && st.Src != cmd.src.Src {
			// The page lost the picture, as when it loaded again: the next
			// command loads it.
			l.loaded = ""
		}
	case cmd.src != nil && errors.As(err, &thrown):
		st = videoStatus{Src: cmd.src.Src, Failed: thrown.msg}
	default:
		// No answer in time, or no page: what the page holds isn't known,
		// so the next command loads the picture anew, or clears it.
		l.loaded = unknownPicture
		return
	}
	if st != l.last {
		l.last = st
		l.report(st)
	}
}

// placed returns the time of the picture that plays as the engine's clock
// reads at: the clock's own, or, for a song's music video, moved by where
// the song starts in it and at the speed it plays there.
func (c videoCmd) placed(at time.Duration) time.Duration {
	if c.scale <= 0 {
		return at
	}
	return c.shift + time.Duration(float64(at)*c.scale)
}

// unknownPicture is what a videoLink takes the page to play when it
// didn't answer: no picture's stream.
const unknownPicture = "?"

// pageError is what the page threw, as it words it.
type pageError struct{ msg string }

func (e pageError) Error() string { return e.msg }

// pageCall returns the call of a videoLink to page: it runs js there and
// reads what it returns as a videoStatus. What the page throws is a
// pageError.
func pageCall(page *mygo.Page) func(context.Context, string) (videoStatus, error) {
	return func(ctx context.Context, js string) (videoStatus, error) {
		var st videoStatus
		v, err := page.EvalContext(ctx, js)
		if err != nil {
			var evalErr *mygo.EvalError
			if errors.As(err, &evalErr) {
				return st, pageError{strings.TrimPrefix(evalErr.Message, "Error: ")}
			}
			return st, err
		}
		data, err := json.Marshal(v)
		if err == nil {
			err = json.Unmarshal(data, &st)
		}
		return st, err
	}
}

// videoView is the picture of music videos in the main window, whose
// state belongs to the main thread.
type videoView struct {
	// off counts the pictures that broke, and the web view that couldn't
	// be made: the covers show from then on. ver counts the changes of the
	// rest of what the sleeve is built of: the web view, made or closed,
	// and the pictures that stepped down, or that the user asked for.
	off, ver *ui.Signal[int]
	// problem is why no picture shows here, once checked: no web view,
	// or a page that didn't load.
	problem string
	checked bool
	// missing is what videoMissing found, once it looked.
	missing string
	looked  bool
	// web is the web view, once made, and view what ui.WebView shows of
	// it, link what talks to its page and families the codecs it plays,
	// in the order it prefers them; making is set while it is made.
	web      *mygo.WebView
	view     ui.NativeWebView
	link     *videoLink
	families []string
	making   bool
	// status is what the page told last.
	status *ui.Signal[videoStatus]
	// broken holds the tracks whose picture couldn't play, which keep
	// their cover, and played those whose picture the user asked for while
	// the system asks for less motion.
	broken, played map[string]bool
	// unloaded holds those of broken whose stream didn't load, which are
	// asked for again once the network is back.
	unloaded map[string]bool
	// want is what the frame built wants the page to do, built whether it
	// built the picture, and shown whether the frame before did; sent is
	// what the page was told last, and lastSrc the picture it plays, of
	// lastTrack, which it keeps while none shows, to go on with when it
	// shows again.
	want  videoWant
	built bool
	shown bool
	// wanting are the pictures in sight, the newest last, which built tells
	// there are (wantVideo): on a tablet, the page's and the sheet's over it.
	wanting   []*videoWanter
	sent      videoSent
	lastSrc   *app.VideoSource
	lastTrack string
	// lastAsk is what lastSrc was picked for.
	lastAsk videoAsk
	// pictured is the stream of the picture the frame built shows, for
	// the quality menu beside the video button.
	pictured *ui.Signal[*app.VideoSource]
	// lift is how far the line sung rises over the picture's foot, where
	// the mini player's video window keeps its controls (#685).
	lift float32
	// webs counts the elements of the web view, and settled is set while they
	// show it at its own size (sizeWeb).
	webs    int
	settled bool
	// keep closes the web view once no picture showed for videoKeep.
	keep *time.Timer
	// stepped holds the heights pictures that didn't play stepped down to,
	// once each (#602).
	stepped map[steppedFrom]int
	// display is the work area of the main window's display, in DIPs, as
	// read at the scale of displayAt, which the larger view's largest
	// frame is of.
	display   [2]float32
	displayAt float32
	// screen is the size of the main window's display, in DIPs, as read
	// at the scale of screenAt, which the full-screen player's largest
	// frame is of (#605).
	screen   [2]float32
	screenAt float32
}

// newSignals makes the signals of the picture, before the first view.
func (v *videoView) newSignals() {
	v.off, v.ver = ui.NewSignal(0), ui.NewSignal(0)
	v.status = ui.NewSignal(videoStatus{})
	v.pictured = ui.NewSignalFunc(nil, samePicture)
}

// samePicture reports whether the quality menu of two streams is the same.
func samePicture(a, b *app.VideoSource) bool {
	return a == b || a != nil && b != nil && a.Src == b.Src && a.Lines == b.Lines && a.Saver == b.Saver && slices.Equal(a.Heights, b.Heights)
}

// videoWanter is a picture in sight (wantVideo): its stream, what it wants
// of the page, and whether it is over the window's page, as on the sheet,
// which is of no page.
type videoWanter struct {
	src  *app.VideoSource
	want func() videoWant
	over bool
}

// top is the picture the page plays, of those in sight: a sheet's before
// one of the page under it, and the newest of each, or nil.
func (v *videoView) top() *videoWanter {
	var top *videoWanter
	for _, w := range v.wanting {
		if top == nil || w.over || !top.over {
			top = w
		}
	}
	return top
}

// inSight returns what tells whether the view being made is in sight: the
// page it is on shows, and its window. What calls it follows it.
func (s *shell) inSight() func() bool {
	pg, hidden := s.cur, ui.Current().WindowHidden()
	return func() bool { return (pg == nil || s.showsPage(pg)) && !hidden.Get() }
}

// changed has the sleeve that shows the picture made again, and gone what
// could show it, as none does from now on, or one may again.
func (v *videoView) changed() { v.ver.Set(v.ver.Peek() + 1) }
func (v *videoView) gone()    { v.off.Set(v.off.Peek() + 1) }

// heardAs is how what plays is heard, as far as its picture goes: the
// recording, whether MixMusic's own engine plays it, and whether it is a
// music video, or live. It is known a while after the queue moves on, once
// the recording is found and its stream opened.
type heardAs struct {
	id          string
	engine      bool
	music, live bool
}

func heardOf(st player.State) heardAs {
	src := st.Source
	if src == nil {
		return heardAs{}
	}
	return heardAs{id: src.Track.ID, engine: src.Mode == player.ModeStream, music: src.Track.MusicVideo(), live: st.Live}
}

// followHeard has the view being made follow how what plays is heard. Until
// the window has a view, nothing follows it.
func (s *shell) followHeard() {
	if s.heard != nil {
		s.heard.Get()
	}
}

// followPicture has the view being made follow what decides whether a
// picture shows, and which: how what plays is heard, the settings, and the
// pictures that broke.
func (s *shell) followPicture() {
	s.followHeard()
	s.prefs.Get()
	s.video.off.Get()
}

// videoAsk is what the stream of a picture is picked for: the view, the
// larger or the full-screen player's (#605) or the mini player's video
// window's (#685), and the height, or 0 for Auto.
type videoAsk struct {
	larger bool
	full   bool
	window bool
	lines  int
	// chosen is the height the user chose, or 0 for Auto, which lines is but
	// for a picture that stepped down from it.
	chosen int
	// saver has data saver play the smallest, whatever was chosen.
	saver bool
}

// steppedFrom is the picture of a recording at the height the user chose, or 0
// for Auto, which didn't play.
type steppedFrom struct {
	id     string
	chosen int
}

// videoDisplay gives the size of the work area of the display the main
// window is on, in DIPs, once MyGo can tell it; tests set it.
var videoDisplay = func(s *shell) (w, h float32, ok bool) {
	if !mygo.App.IsReady() {
		return 0, 0, false
	}
	d := mygo.Screen.PrimaryDisplay()
	if main, ok := s.svc.System.MainWindowBounds(); ok {
		d = mygo.Screen.DisplayMatching(main)
	}
	a := d.WorkArea
	return float32(a.Width), float32(a.Height), a.Width > 0 && a.Height > 0
}

// videoProblem tells why no picture of music videos can show, or "".
func (s *shell) videoProblem() string {
	v := &s.video
	if !v.checked {
		v.checked = true
		v.problem = webViewProblem(s)
	}
	return v.problem
}

// videoMissing is videoProblem for what only offers the picture: until
// something needs the web view, it looks whether the system has one, without
// loading WebKitGTK on Linux (#1927).
func (s *shell) videoMissing() string {
	v := &s.video
	if v.checked {
		return v.problem
	}
	if !v.looked {
		v.looked = true
		v.missing = webViewMissing(s)
	}
	return v.missing
}

// hasPicture reports whether what st plays is a music video whose picture
// the now playing page can show: one the engine plays, unless live. A live
// stream keeps its cover, as a song does: the page plays the parts of a
// stream of a length, which its index tells, at the engine's time in it,
// while a live stream's picture comes in the segments of a playlist that
// grows as it goes on, and the engine's time is how long it played.
func hasPicture(st player.State) bool {
	src := st.Source
	return src != nil && src.Mode == player.ModeStream && src.Track.MusicVideo() && !st.Live
}

// videoTrack returns the recording that plays, when the now playing page
// shows its picture: a music video playing in the engine, with the setting
// on, and a web view to show it. The main window shows no picture while
// the mini player is open; the mini player shows it, in its cover or as a
// video window, when its own setting is on (#685).
func (s *shell) videoTrack() (media.Track, bool) {
	if song, ok := s.songPicture(); ok {
		return song.Video, true
	}
	if !s.set.MusicVideos || !hasPicture(s.st) || s.video.broken[s.st.Source.Track.ID] || s.videoProblem() != "" {
		return media.Track{}, false
	}
	if s.isMini() {
		if !s.set.MiniVideo {
			return media.Track{}, false
		}
	} else if s.svc.System.MiniPlayerOpen() {
		return media.Track{}, false
	}
	return s.st.Source.Track, true
}

// songVideo returns the official music video of the song that plays, timed
// to it, once found, while Show the music video of songs is on and a web
// view can show it: the song's own sound plays on, the picture follows its
// clock (#686). Nothing is asked while the setting is off, or for what
// isn't a song of YouTube Music the engine plays.
func (s *shell) songVideo() (*loaded[app.SongVideo], bool) {
	s.followPicture()
	cur := s.st.Source
	if !s.set.SongVideos || cur == nil || cur.Mode != player.ModeStream || s.st.Live || cur.Track.Source != media.SourceYouTube ||
		cur.Track.MusicVideo() || cur.Track.IsEpisode() || s.videoProblem() != "" || s.svc.System.MiniPlayerOpen() {
		return nil, false
	}
	t := cur.Track
	l := fetch(s, songVideoKey(t.ID), func(ctx context.Context) (app.SongVideo, error) {
		return s.svc.Player.SongVideo(ctx, t)
	})
	return l, l.done && l.err == nil && !s.video.broken[l.value.Video.ID]
}

// songVideoKey is the key of the music video of the song id.
func songVideoKey(id string) string { return "songvideo:" + id }

// songPicture returns the music video of the song that plays, when its
// picture shows: the user didn't choose its cover.
func (s *shell) songPicture() (app.SongVideo, bool) {
	l, ok := s.songVideo()
	if !ok || l.value.Hidden {
		return app.SongVideo{}, false
	}
	return l.value, true
}

// recordingOf returns the recording whose picture shows for t, the track
// that plays: t, or, for a song whose music video shows, that video.
func (s *shell) recordingOf(t media.Track) media.Track {
	if song, ok := s.songPicture(); ok {
		return song.Video
	}
	return t
}

// videoHeld reports whether the picture of rec holds still, showing no
// motion the user didn't ask for: while the system asks for less motion,
// or the battery saving is on (#675), until the user asks for it. It is
// the one check that stills pictures, and where the mini player's picture
// will ask too (#685).
func (s *shell) videoHeld(rec media.Track) bool {
	return s.still() && !s.video.played[rec.ID]
}

// sleeve is the now playing page's sleeve, size wide: the cover, which
// moves while it plays when it's a GIF that moves (movingcover.go), with
// the visualizer over its foot (not while the system asks for less
// motion), the clip of its album that loops
// (movingclip.go), or the picture of the music video that plays.
func (s *shell) sleeve(t media.Track, size float32) {
	c := ui.Current()
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(t, rec, size)
		return
	}
	if s.clipSleeve(t, size) {
		return
	}
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Children(func() {
		s.movingCoverLarge("sleeve", t.Artwork, size, s.sounding, locales.CollectionMovingCover(t.Title))
		// The visualizer moves while music plays, unless the computer asks
		// for less motion.
		ui.Show(func() bool { return s.play.Get().Playing && !c.Preferences().ReduceMotion }, func() { s.visualizer(size) })
	})
}

// sounding reports whether what plays is heard now: not while it is
// paused, or waits for its stream.
func (s *shell) sounding() bool {
	st := s.play.Get()
	return st.Playing && !st.Buffering
}

// videoSleeve is the sleeve of the music video rec, the recording of t
// that plays, in the square of side size: videoSleeveIn's.
func (s *shell) videoSleeve(t, rec media.Track, size float32) {
	s.videoSleeveIn(t, rec, size, size, false)
}

// videoSleeveIn is the sleeve of the music video rec, the recording of t
// that plays: a frame of the picture's shape inside a box of boxW × boxH,
// the square's or, larger, the larger view's (#602), which shows the
// video's thumbnail until the picture's first frame, and the picture then,
// with the line sung over its foot while Lyrics on the video is on. A box
// over it keeps the pointer and the keyboard from the page, and opens the
// track's menu. It is made again on its own as the web view, the stream or
// the setting it is made of comes or changes.
func (s *shell) videoSleeveIn(t, rec media.Track, boxW, boxH float32, larger bool) {
	// As the view is made, which is while the full-screen player sets its.
	lift := max(s.full.lift, s.video.lift)
	s.island(func() {
		s.prefs.Get()
		s.scale.Get()
		s.video.ver.Get()
		s.videoSleeveOf(t, rec, boxW, boxH, larger, lift)
	})
}

func (s *shell) videoSleeveOf(t, rec media.Track, boxW, boxH float32, larger bool, lift float32) {
	k := &s.lk
	v := &s.video
	art := rec.Artwork
	if len(art) == 0 {
		art = t.Artwork
	}
	// While the system asks for less motion, nothing loads until the user
	// asks for the picture.
	asked := !s.videoHeld(rec)
	var res *loaded[app.VideoSource]
	var src *app.VideoSource
	ask := s.videoAskOf(rec, larger)
	// Out of sight, no stream is asked for, nor a web view made: the sleeve
	// is made again once it shows.
	seen := s.inSight()
	if asked {
		res, ask = s.videoSource(rec, ask, seen)
	}
	if res != nil && res.done && res.err == nil {
		src = &res.value
	}
	w, h := videoFit(videoAspect(art, src), boxW, boxH)
	frame := ui.Box().Key("sleeve-video").Style(style.Width(w), style.Height(h), style.NoShrink(true), style.Radius(k.radiusSm), style.Overflow(style.Clip))
	if larger {
		frame.Style(style.AlignSelf(style.Center))
	}
	frame.Children(func() {
		s.videoCover(art, w, h)
		switch {
		case !asked:
			// No motion the user didn't ask for: a play button asks.
			b := s.buttonBase().Key("sleeve-video-play").Style(style.Width(42), style.Height(42), style.Radius(21), style.Background(k.accent), style.Position(style.Absolute), style.InsetEnd(8), style.Bottom(8), style.Cursor(style.CursorPointer)).Label(locales.VideoPlay()).Tooltip(locales.VideoPlay())
			b.OnClick(func() {
				if v.played == nil {
					v.played = map[string]bool{}
				}
				v.played[rec.ID] = true
				v.changed()
			})
			b.Children(func() {
				ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
			})
			return
		case v.view == nil:
			if seen() {
				makePicture(s)
			}
			return
		case src == nil:
			if res != nil && res.done {
				s.videoFailed(rec, errorText(res.err))
				if v.unloaded == nil {
					v.unloaded = map[string]bool{}
				}
				v.unloaded[rec.ID] = true
			}
			return
		}
		// A stream of the same video at another size, as on a display of
		// another scale, takes over from the one that showed with no fade.
		shown := func() bool {
			st := v.status.Get()
			return videoOf(st.Src) == videoOf(src.Src) && st.Shown
		}
		web := ui.WebView(v.view).Key("video "+videoOf(src.Src)).Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Label(locales.VideoMusicVideo(t.Title))
		v.sizeWeb(web, w, h)
		// Until its first frame, the page shows nothing over the cover.
		fade := ui.AnimateTo(func() float32 { return b2f(shown()) }, ui.Animation{Duration: videoFade, Ease: ui.EaseOut})
		web.Style(style.Opacity(fade.Get))
		over := ui.Box().Key("sleeve-video-over").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(w), style.Height(h))
		if s.isMini() {
			// The mini player's menu, which its own picture has, as its
			// cover has.
			over.ContextMenu(s.miniMenu)
		} else {
			s.contextMenu(over, func(m *ui.Menu) { s.trackMenu(m, t) })
			// A double click opens the full-screen player, or closes it (#605).
			if !onPhone {
				over.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
						s.toggleFullPlayer()
					}
				})
			}
		}
		// The card's cover has the line sung under it, and only the video
		// window shows it over the picture (#685).
		if s.set.MusicVideoLyrics && (!s.isMini() || s.mini.video) {
			// In a box of their own, which MyGo asks what lies under it: it
			// asks no island, and would keep the lines it painted over the
			// cover, whose letters take subpixels, over the page, where they
			// may take none.
			ui.Box().Key("sleeve-video-lines").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(w), style.Height(h)).PassThrough(true).Children(func() {
				s.videoLyrics(t, w, h, lift)
			})
		}
		filter := ""
		if k.fx.phosphor {
			filter = videoFilter
		}
		s.wantVideo(src, func() videoWant {
			want := videoWant{src: src, track: rec.ID, active: true, playing: s.st.Playing && !s.st.Buffering, pos: s.st.Position,
				rate: s.st.Speed, filter: filter, ask: ask}
			if song, ok := s.songPicture(); ok && song.Video.ID == rec.ID {
				// The song's sound is what plays: the picture follows its
				// clock, placed in the video, at the speed the video has it.
				want.shift, want.scale = song.Shift, song.Speed
				want.pos = song.At(s.st.Position)
				want.rate = s.st.Speed * song.Speed
			}
			return want
		})
	})
}

// videoSaver tells whether data saver has the picture play its smallest. Tests
// replace it.
var videoSaver = (*app.System).VideoSaver

// videoAskOf is what the stream of rec's picture is picked for in the
// view larger tells, or the full-screen player's while it shows: the
// height the user chose for the connection there is, or, for a picture that
// didn't play at that, the one it stepped down to. What shows it is made again
// as the connection changes.
func (s *shell) videoAskOf(rec media.Track, larger bool) videoAsk {
	chosen, _ := s.set.MusicVideoQualityIn(s.metered.Get())
	ask := videoAsk{larger: larger, full: s.full.open, window: s.isMini() && s.mini.video, lines: chosen, chosen: chosen,
		saver: videoSaver(s.svc.System, s.set)}
	if n := s.video.stepped[steppedFrom{rec.ID, chosen}]; n > 0 {
		ask.lines = n
	}
	return ask
}

// videoSource returns the stream of the picture of rec for the page, as
// ask says, and what it was picked for: ask, or, for the picture that plays on
// while that loads, what that one was. It comes once the page told the codecs it plays and a frame the
// window's pixels: nil until then. On Auto, it is chosen for the view's
// largest frame, so that a window resized keeps it; another view, or
// another height, fetches it again.
func (s *shell) videoSource(rec media.Track, ask videoAsk, seen func() bool) (*loaded[app.VideoSource], videoAsk) {
	v := &s.video
	if v.view == nil || len(v.families) == 0 || s.pixelScale <= 0 {
		return nil, ask
	}
	pw, ph := s.videoPixels(rec, ask)
	// A stream of the size wanted, or larger, goes on, as on a display of
	// fewer pixels than the one it was asked for: another would stop the
	// picture while it loads.
	if l := v.lastSrc; l != nil && v.lastTrack == rec.ID && v.lastAsk == ask && !l.Loop && l.Width >= pw && l.Height >= ph {
		return &loaded[app.VideoSource]{done: true, value: *l}, ask
	}
	families := v.families
	key := videoKey(rec.ID, ask.lines, pw, ph)
	if ask.saver {
		key += ":saver"
	}
	if s.loads[key] == nil {
		if !seen() {
			return nil, ask
		}
		if !v.shown {
			// The web view waits for this stream as long as for any.
			s.closeVideoLater()
		}
	}
	l := fetch(s, key, func(ctx context.Context) (app.VideoSource, error) {
		return s.svc.Player.Video(ctx, rec, app.VideoAsk{Width: pw, Height: ph, Families: families, Lines: ask.lines})
	})
	// The picture follows the player, as the sound does: a refresh of the
	// page doesn't ask for its stream again, nor waits for it, nor tells
	// that it failed.
	s.notRefreshed(key)
	// On a display of another scale, the picture that plays goes on while
	// the stream for the new size loads, and if it can't (#764).
	if (!l.done || l.err != nil) && v.lastSrc != nil && v.lastTrack == rec.ID {
		return &loaded[app.VideoSource]{done: true, value: *v.lastSrc}, v.lastAsk
	}
	return l, ask
}

// askVideosAgain has the pictures that didn't load, as the connection changed or
// went, load again, once the network answers.
func (s *shell) askVideosAgain() {
	for key, l := range s.loads {
		if l, ok := l.(*loaded[app.VideoSource]); ok && (!l.done || l.err != nil) {
			s.forget(key)
		}
	}
	v := &s.video
	if len(v.unloaded) == 0 {
		return
	}
	for id := range v.unloaded {
		delete(v.broken, id)
	}
	clear(v.unloaded)
	v.gone()
}

// videoKey is the key of the stream of the picture of the recording id,
// of lines lines, or, at 0, for a frame of pw × ph pixels.
func videoKey(id string, lines, pw, ph int) string {
	if lines > 0 {
		return "video:" + id + ":" + strconv.Itoa(lines) + "p"
	}
	return "video:" + id + ":" + strconv.Itoa(pw) + "x" + strconv.Itoa(ph)
}

// videoPixels is the frame, in pixels, Auto picks the stream of rec's
// picture for, in the view ask tells: the view's largest, at the
// window's pixels, and at least videoAtLeast a point at the zoom. With a
// height chosen, the frame counts for nothing: 0 × 0.
func (s *shell) videoPixels(rec media.Track, ask videoAsk) (int, int) {
	if ask.lines > 0 {
		return 0, 0
	}
	aspect := videoAspect(rec.Artwork, nil)
	w, h := videoShape(aspect, videoFrame)
	switch {
	case ask.full:
		boxW, boxH := s.fullRoom()
		w, h = videoFit(aspect, boxW, boxH)
	case ask.larger:
		boxW, boxH := s.largerRoom()
		w, h = videoFit(aspect, boxW, boxH)
	case ask.window:
		w, h = videoShape(aspect, videoWindowFrame)
	}
	scale := max(s.pixelScale, videoAtLeast*s.zoomOf())
	return int(w * scale), int(h * scale)
}

// largerRoom is the box of the larger view's largest frame, in points:
// the width of the now playing page's content in a window as large as its
// display, and the height of the display above the player bar. Before
// MyGo can tell the display, it's a large window's.
func (s *shell) largerRoom() (float32, float32) {
	k := &s.lk
	v := &s.video
	if v.displayAt != s.pixelScale {
		if w, h, ok := videoDisplay(s); ok {
			v.display, v.displayAt = [2]float32{w, h}, s.pixelScale
		}
	}
	w, h := v.display[0], v.display[1]
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	z := s.zoomOf()
	return max(w/z-2*k.gutter, videoFrame), max(h/z-k.player, videoFrame)
}

// fullScreenDisplay gives the size of the display the main window is on, in
// DIPs, once MyGo can tell it; tests set it.
var fullScreenDisplay = func(s *shell) (w, h float32, ok bool) {
	if !mygo.App.IsReady() {
		return 0, 0, false
	}
	d := mygo.Screen.PrimaryDisplay()
	if main, ok := s.svc.System.MainWindowBounds(); ok {
		d = mygo.Screen.DisplayMatching(main)
	}
	b := d.Bounds
	return float32(b.Width), float32(b.Height), b.Width > 0 && b.Height > 0
}

// fullRoom is the box of the full-screen player's largest frame, in
// points: the whole display the window fills, at its zoom (#605), read
// again as the window's pixels change. Before MyGo can tell the display,
// it's a large one's.
func (s *shell) fullRoom() (float32, float32) {
	v := &s.video
	if v.screenAt != s.pixelScale {
		if w, h, ok := fullScreenDisplay(s); ok {
			v.screen, v.screenAt = [2]float32{w, h}, s.pixelScale
		}
	}
	w, h := v.screen[0], v.screen[1]
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	z := s.zoomOf()
	return max(w/z, videoFrame), max(h/z, videoFrame)
}

// videoOf is the video the stream at src is of, whatever its size:
// VideoPath tells the size in its query alone.
func videoOf(src string) string {
	video, _, _ := strings.Cut(src, "?")
	return video
}

// videoCover is the thumbnail of a music video, filling a frame of w × h.
func (s *shell) videoCover(images []media.Image, w, h float32) {
	frame := ui.Box().Key("sleeve").Style(style.Width(w), style.Height(h), style.NoShrink(true), style.Background(s.lk.surface3))
	c := ui.Current()
	view := frame.InView(ui.InViewOptions{})
	bmp := ui.NewSignal[*ui.Bitmap](nil)
	var cancel func()
	var try func()
	try = func() {
		if bmp.Peek() != nil || !view.Get() {
			return
		}
		if b := s.art.getLarge(s.artAt(images, w), s.artPixels(w)); b != nil {
			bmp.Set(b)
			return
		}
		cancel = c.After(200*time.Millisecond, try)
	}
	ui.Watch(view.Get, func(in, _ bool) {
		if in {
			try()
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
		// Kept for the way back, as other covers are: a timer asked for it.
		s.art.held(s.artAt(images, w), s.artPixels(w), true)
	})
	frame.Children(func() {
		ui.Show(func() bool { return bmp.Get() != nil }, func() {
			ui.Image(bmp.Peek()).Fit(ui.Cover).Style(style.Width(w), style.Height(h))
		})
	})
}

// videoAspect is the shape of the picture of a music video, its width over
// its height: the stream's, once known, else its thumbnail's, which music
// videos' are, else 16:9. A shape out of reason is kept within it.
func videoAspect(images []media.Image, src *app.VideoSource) float32 {
	aspect := float32(16) / 9
	switch {
	case src != nil && src.Width > 0 && src.Height > 0:
		aspect = float32(src.Width) / float32(src.Height)
	default:
		largest := 0
		for _, img := range images {
			if img.Width > largest && img.Height > 0 {
				largest, aspect = img.Width, float32(img.Width)/float32(img.Height)
			}
		}
	}
	return min(max(aspect, 0.5), 2.4)
}

// videoShape returns the frame of a picture of aspect inside a square of
// side size: a landscape picture keeps the square's width, a portrait
// one its height, in whole points.
func videoShape(aspect, size float32) (w, h float32) { return videoFit(aspect, size, size) }

// videoFit returns the largest frame of a picture of aspect inside a box
// of boxW × boxH, in whole points: the box's width, or, where the picture
// would be taller than the box, its height.
func videoFit(aspect, boxW, boxH float32) (w, h float32) {
	if boxW/boxH > aspect {
		return float32(int(boxH*aspect + 0.5)), boxH
	}
	return boxW, float32(int(boxW/aspect + 0.5))
}

// videoFailed keeps the cover of a recording whose picture couldn't play,
// and logs why, once.
func (s *shell) videoFailed(rec media.Track, why string) {
	v := &s.video
	if v.broken[rec.ID] {
		return
	}
	if v.broken == nil {
		v.broken = map[string]bool{}
	}
	v.broken[rec.ID] = true
	// The view that finds it out may be being made, which writes no signal.
	s.update(v.gone)
	log.Printf("mixmusic: the picture of %s doesn't play: %s", rec.ID, why)
}

// makePicture makes the web view of the picture, as a sleeve in sight has
// none; tests, which have no window, count it.
var makePicture = (*shell).makeVideoView

// makeVideoView makes the web view of the picture, beside the main thread,
// and loads its page. Where it can't, the covers stay, and the log tells
// why, once.
func (s *shell) makeVideoView() {
	v := &s.video
	if v.making || v.view != nil || s.win == nil || v.problem != "" {
		return
	}
	v.making = true
	win := s.win
	go func() {
		web, families, err := openVideoPage(win)
		s.update(func() {
			v.making = false
			if err != nil {
				v.problem = locales.VideoLoadFailed()
				v.gone()
				log.Printf("mixmusic: the picture of music videos can't show: %v", err)
				if web != nil {
					go web.Destroy()
				}
				return
			}
			s.a.SetVideoPage(web.Page())
			v.link = newVideoLink(pageCall(web.Page()), s.svc.Player.Clock, func(st videoStatus) {
				s.update(func() { s.videoTold(st) })
			})
			v.web = web
			s.videoMade(web, families)
		})
	}()
}

// videoMade has the sleeve show its picture in view, the web view made,
// whose page plays the codecs families.
func (s *shell) videoMade(view ui.NativeWebView, families []string) {
	v := &s.video
	v.view, v.families = view, families
	v.status.Set(videoStatus{})
	v.changed()
	if !v.shown {
		// The window may have hidden while it was made.
		s.closeVideoLater()
	}
}

// openVideoPage makes the web view of the picture in win, and waits for its
// page, which tells the codecs it plays. The page plays muted, as the code
// asks it, not the user: phones' web views play nothing a page starts by
// itself unless it may (#904).
func openVideoPage(win *mygo.Window) (*mygo.WebView, []string, error) {
	web, err := win.NewWebView(mygo.WebViewOptions{URL: "/video.html", BackgroundColor: "#000000",
		Page: mygo.PageOptions{Autoplay: mygo.AutoplayAllow}})
	if err != nil {
		return nil, nil, err
	}
	page := web.Page()
	for deadline := time.Now().Add(videoLoad); ; time.Sleep(100 * time.Millisecond) {
		if ok, _ := mygo.EvalAs[bool](page, "return typeof mv === 'object'"); ok {
			break
		}
		if time.Now().After(deadline) || web.IsDestroyed() {
			return web, nil, errors.New("its page didn't load")
		}
	}
	families, err := mygo.EvalAs[[]string](page, "return await mv.codecs()")
	switch {
	case err != nil:
		return web, nil, err
	case len(families) == 0:
		return web, nil, errors.New("the web view plays neither VP9 nor H.264 through Media Source Extensions")
	}
	return web, families, nil
}

// videoTold takes in what the page told: the first frame shown, or why
// the picture couldn't play.
func (s *shell) videoTold(st videoStatus) {
	v := &s.video
	v.status.Set(st)
	if st.Failed == "" || s.clipTold(st) {
		return
	}
	if src := s.st.Source; src != nil && v.lastSrc != nil && v.lastSrc.Src == st.Src {
		if rec := s.recordingOf(src.Track); rec.ID == v.lastTrack {
			s.videoBroke(rec, *v.lastSrc, st.Failed)
		}
	}
}

// videoBroke takes in that the picture src of rec didn't play, for why:
// it steps down to the next lower height the video has, once, with a note
// (#602), and keeps the cover after that, or of a picture data saver chose.
func (s *shell) videoBroke(rec media.Track, src app.VideoSource, why string) {
	v := &s.video
	lower := 0
	for _, n := range src.Heights {
		if n < src.Lines && n > lower {
			lower = n
		}
	}
	from := steppedFrom{rec.ID, v.lastAsk.chosen}
	if lower == 0 || src.Saver || v.stepped[from] > 0 {
		s.videoFailed(rec, why)
		return
	}
	if v.stepped == nil {
		v.stepped = map[steppedFrom]int{}
	}
	v.stepped[from] = lower
	v.changed()
	// The picture that broke doesn't stand in while the lower one loads.
	v.lastSrc = nil
	log.Printf("mixmusic: the picture of %s at %dp doesn't play: %s; it steps down to %dp", rec.ID, src.Lines, why, lower)
	// Unless another height, chosen for the connection there is now, takes over.
	if chosen, _ := s.set.MusicVideoQualityIn(s.metered.Peek()); chosen == from.chosen {
		s.tell(notice(locales.VideoQualityStepped(heightLabel(src.Lines), heightLabel(lower))))
	}
}

// heightLabel names a height of the pictures of music videos, as 1080p.
func heightLabel(lines int) string { return strconv.Itoa(lines) + "p" }

// followVideo tells the page what the frame just built wants: to play the
// picture it built, or, when it built none, to stop. Once no picture
// shows, the web view closes after videoKeep.
func (s *shell) followVideo() {
	v := &s.video
	built, want := v.built, videoWant{}
	if top := v.top(); built && top != nil {
		want = top.want()
		v.pictured.Set(top.src)
	} else {
		v.pictured.Set(nil)
	}
	v.want = want
	if v.link == nil {
		return
	}
	if built != v.shown {
		v.shown = built
		if built {
			if v.keep != nil {
				v.keep.Stop()
			}
			// The stream scheme serves the page of the window that shows the
			// picture: the other window's took it while this one showed none
			// (#685).
			if v.web != nil {
				s.a.SetVideoPage(v.web.Page())
			}
		} else {
			s.closeVideoLater()
		}
	}
	if !built {
		// The picture of what still plays waits to show again, where it
		// was; another track's goes.
		if cur := s.st.Source; cur != nil && s.recordingOf(cur.Track).ID == v.lastTrack {
			want = videoWant{src: v.lastSrc, track: v.lastTrack, filter: v.sent.filter, ask: v.lastAsk}
		}
	}
	now := time.Now()
	if !videoSend(v.sent, want, now) {
		return
	}
	src := ""
	if want.src != nil {
		src = want.src.Src
	}
	v.sent = videoSent{src: src, active: want.active, playing: want.playing, pos: want.pos, rate: want.rate, filter: want.filter, at: now}
	v.lastSrc, v.lastTrack, v.lastAsk = want.src, want.track, want.ask
	v.link.post(videoCmd{src: want.src, active: want.active, playing: want.playing, rate: want.rate, filter: want.filter,
		shift: want.shift, scale: want.scale})
}

// webForgetsSize reports whether a web view that was hidden shows again at the
// size it had, not the one it is given: MyGo on Linux gives it the size while
// it is hidden still, which GTK doesn't measure again (#1859,
// egoist/mygo#4992). A size that changes while it shows is taken. Tests
// replace it.
var webForgetsSize = runtime.GOOS == "linux"

// sizeWeb makes web, the element of the web view of a picture or a clip, w × h.
// Where a web view forgets its size, it is videoShorter shorter each time it
// comes into view, on a page, in a window or as the page scrolls, until it has
// shown for videoSettle: its own size is then a change it takes. An element
// made again while the web view shows, as each change of a setting does, has
// its own size at once.
func (v *videoView) sizeWeb(web ui.Element, w, h float32) {
	if !webForgetsSize {
		web.Style(style.Width(w), style.Height(h))
		return
	}
	// It is made before the one it replaces goes.
	shows := v.webs > 0 && v.settled
	v.webs++
	ui.OnCleanup(func() { v.webs-- })
	c, settled := ui.Current(), ui.NewSignal(shows)
	settle := func(on bool) {
		v.settled = on
		settled.Set(on)
	}
	// Its first frame tells both at once.
	in, framed := web.InView(ui.InViewOptions{}), ui.NewSignal(false)
	ui.AfterFrame(func() { framed.Set(true) })
	ui.Watch(func() [2]bool { return [2]bool{in.Get(), framed.Get()} }, func(v, _ [2]bool) {
		switch in, framed := v[0], v[1]; {
		case shows && !framed:
		case shows && in:
			// In view in its first frame, the web view never hid.
			shows = false
		default:
			shows = false
			settle(false)
			if in {
				ui.OnCleanup(c.After(videoSettle, func() { settle(true) }))
			}
		}
	})
	web.Style(style.Width(w), style.Dynamic(func() style.Attr {
		if settled.Get() {
			return style.Height(h)
		}
		return style.Height(h - videoShorter)
	}))
}

// idleVideo tells the page to stop, as the window hides or minimizes: no
// frame comes then to tell it.
func (s *shell) idleVideo() {
	v := &s.video
	v.built = false
	if v.shown {
		v.shown = false
		s.closeVideoLater()
	}
	if v.link != nil && v.sent.active {
		v.sent.active, v.sent.at = false, time.Now()
		v.link.post(videoCmd{src: v.lastSrc, active: false, filter: v.sent.filter})
	}
}

// wakeVideo has the page show the picture again as the window shows again,
// or is restored, as idleVideo stopped it: frames come again, which build
// nothing, so nothing else tells the page while what plays doesn't change.
func (s *shell) wakeVideo() {
	v := &s.video
	v.built = len(v.wanting) > 0
	s.followVideo()
}

// closeVideoLater closes the web view once no picture showed for
// videoKeep.
func (s *shell) closeVideoLater() {
	v := &s.video
	if v.keep != nil {
		v.keep.Stop()
	}
	v.keep = time.AfterFunc(videoKeep, func() {
		s.update(func() {
			if !v.shown {
				s.closeVideo()
			}
		})
	})
}

// closeVideo closes the web view and its page, from a goroutine: closed
// from the view, a web view crashes GTK, as a window does (#37). The next
// picture makes another, as does the one of a page kept out of sight, once
// it shows again.
func (s *shell) closeVideo() {
	v := &s.video
	if v.keep != nil {
		v.keep.Stop()
	}
	if v.link != nil {
		v.link.close()
	}
	if web := v.web; web != nil {
		// Unless the other window's page took the place of this one's.
		s.a.ReleaseVideoPage(web.Page())
		go web.Destroy()
	}
	v.web, v.view, v.link, v.families = nil, nil, nil, nil
	v.sent, v.lastSrc, v.lastTrack, v.lastAsk, v.shown = videoSent{}, nil, "", videoAsk{}, false
	s.update(v.changed)
}

// videoToggle shows or hides the picture of music videos, beside the
// transport, while a music video plays where its picture can show. That of an
// official one is the switch's between it and its song (songorvideo.go).
func (s *shell) videoToggle() {
	if l, ok := s.songVideo(); ok {
		// A song's music video: the switch between its cover and its
		// picture is the song's own, and kept (#686).
		label := locales.VideoShowVideo()
		if !l.value.Hidden {
			label = locales.VideoShowCover()
		}
		s.iconButton("now-video", "video", label, !l.value.Hidden, 18).OnClick(func() {
			s.hideSongVideo(l, !l.value.Hidden)
		})
		return
	}
	if !hasPicture(s.st) || s.hasOther() {
		return
	}
	// Off, the button only offers the picture.
	problem := s.videoMissing
	if s.set.MusicVideos {
		problem = s.videoProblem
	}
	if problem() != "" {
		return
	}
	label := locales.VideoShowVideo()
	if s.set.MusicVideos {
		label = locales.VideoShowCover()
	}
	s.iconButton("now-video", "video", label, s.set.MusicVideos, 18).OnClick(func() {
		if problem := s.videoProblem(); problem != "" && !s.set.MusicVideos {
			// The button goes, as no picture can show.
			s.tell(player.Notice{Message: problem, Error: true})
			s.touch()
			return
		}
		s.toggleVideos()
	})
}

// hideSongVideo shows the cover of the song that plays, or its picture,
// and keeps the choice for it.
func (s *shell) hideSongVideo(l *loaded[app.SongVideo], hidden bool) {
	id := s.st.Source.Track.ID
	l.value.Hidden = hidden
	l.changed()
	go s.svc.Player.SetSongVideoHidden(id, hidden)
}

// chooseSongCover has song play with its cover as it takes the place of video,
// nil for one not found yet, and keeps the choice for it, as hideSongVideo
// does: with Show the music video of songs on, it would show the same picture.
func (s *shell) chooseSongCover(song media.Track, video *media.Track) {
	if !s.set.SongVideos {
		return
	}
	if l, ok := s.loads[songVideoKey(song.ID)].(*loaded[app.SongVideo]); ok {
		l.value.Hidden = true
		l.changed()
	}
	go s.svc.Player.ChooseSongCover(song.ID, video)
}

// toggleVideos turns the picture of music videos on or off.
func (s *shell) toggleVideos() {
	s.set.MusicVideos = !s.set.MusicVideos
	s.save()
}

// showOrHideVideos is toggleVideos as the command does it. An official video
// goes on as its song once they are off, which would show the same picture
// with Show the music video of songs on: it shows its cover, as Song on the
// switch has it (#1856). Without an answer from YouTube Music, the video plays
// on with its cover. While the switch looks for the other recording, it calls
// that off. Run again on that entry, it brings the video back (#1868), unless
// the user showed the videos or the song's own picture meanwhile.
func (s *shell) showOrHideVideos() {
	look := s.otherLook.Peek()
	cur, _ := s.st.Current()
	other, hide := s.svc.Player.HasOther(cur.Track), s.onVideo(look)
	back := s.hidVideo != "" && s.hidVideo == cur.UID
	if back {
		_, pictured := s.songPicture()
		back = !pictured
	}
	s.hidVideo = ""
	if hide {
		s.hidVideo = cur.UID
	}
	if !other || !s.stands(look) && !back && !(hide && s.set.SongVideos) {
		s.toggleVideos()
		return
	}
	s.playVideo(!hide, func() {
		if s.set.MusicVideos {
			s.toggleVideos()
		}
	})
}

// videoViewButtons are the picture's own, beside the video button while
// it shows (#602): Larger view, on the now playing page alone, where
// larger tells; the quality menu, while the video comes in more than one
// height; and Lyrics on the video.
func (s *shell) videoViewButtons(larger bool) {
	if _, ok := s.videoTrack(); !ok {
		return
	}
	if larger {
		wide := func() bool { return s.prefs.Get().MusicVideoLarger }
		s.asToggle(s.iconButtonLive("now-video-larger", is("widen"), is(locales.VideoLargerView()), wide, 18), wide, func() {
			s.toggleLargerVideo()
		})
	}
	s.videoQualityButton()
	lyrics := func() bool { return s.prefs.Get().MusicVideoLyrics }
	s.asToggle(s.iconButtonLive("now-video-lyrics", is("captions"), is(locales.VideoLyricsOnVideo()), lyrics, 18), lyrics, func() {
		s.set.MusicVideoLyrics = !s.set.MusicVideoLyrics
		s.save()
	})
}

// toggleLargerVideo widens the picture of music videos to the now playing
// page's width, or brings it back to the square.
func (s *shell) toggleLargerVideo() {
	s.set.MusicVideoLarger = !s.set.MusicVideoLarger
	s.save()
}

// videoQualityButton opens the menu of the heights of the picture that
// shows: Auto, which names the height it plays, and each height the video
// comes in, in a codec the page plays. It hides while the video comes in
// one height, or data saver plays its smallest. Over a metered connection with
// a height of its own (#1620), the menu chooses that one, and Same as Video
// quality takes Auto's place.
func (s *shell) videoQualityButton() {
	type shown struct {
		src     *app.VideoSource
		metered bool
	}
	ui.DynamicOn(func() shown { return shown{s.video.pictured.Get(), s.metered.Get()} }, func(n shown) {
		if src := n.src; src != nil && !src.Saver && len(src.Heights) > 1 {
			s.videoQualityMenu(src, n.metered)
		}
	})
}

// videoQualityMenu is videoQualityButton for the stream src, over a connection
// that is metered or not.
func (s *shell) videoQualityMenu(src *app.VideoSource, metered bool) {
	lines, _ := s.set.MusicVideoQualityIn(metered)
	b := s.iconButton("now-video-quality", "quality", locales.VideoQualityOf(heightLabel(src.Lines)), lines > 0, 18)
	s.menuOn(b, func(m *ui.Menu) {
		chosen, metered := s.set.MusicVideoQualityIn(metered)
		first, set := locales.VideoQualityAutoAt(heightLabel(src.Lines)), s.setVideoQuality
		if metered {
			first, set = locales.VideosQualitySame(), s.setMeteredVideoQuality
		}
		m.Item(first).Radio(chosen == 0).OnClick(func() { set(0) })
		for _, n := range src.Heights {
			m.Item(heightLabel(n)).Radio(chosen == n).OnClick(func() { set(n) })
		}
	})
}

// setVideoQuality keeps the height of the pictures of music videos, lines,
// or 0 for Auto: the picture that shows fetches its stream again, and the
// heights pictures stepped down to are forgotten.
func (s *shell) setVideoQuality(lines int) {
	s.set.MusicVideoQuality = lines
	s.video.stepped = nil
	s.save()
}

// setMeteredVideoQuality is setVideoQuality of the height over a metered
// connection, or 0 for Video quality's.
func (s *shell) setMeteredVideoQuality(lines int) {
	s.set.MusicVideoQualityOnMetered = lines
	s.video.stepped = nil
	s.save()
}

// wantVideo has the page show the picture of src, as want tells, while the
// page the component that makes it is on shows, and its window, and for as
// long as the component lasts: it tells the page again as the player, or
// the position, change, and tells it that no picture shows once none does
// (followVideo). Of several in sight, one has the page (top). A picture
// made again, or another page's, is made before the one it takes the place
// of goes.
func (s *shell) wantVideo(src *app.VideoSource, want func() videoWant) {
	v := &s.video
	me := &videoWanter{src: src, want: want, over: s.cur == nil}
	seen := s.inSight()
	shows := func(now bool) {
		i := slices.Index(v.wanting, me)
		if now && i < 0 {
			v.wanting = append(v.wanting, me)
		} else if !now && i >= 0 {
			v.wanting = slices.Delete(v.wanting, i, i+1)
		}
		v.built = len(v.wanting) > 0
	}
	ui.WatchFunc(func() bool {
		s.play.Get()
		s.pos.Get()
		s.prefs.Get()
		return seen()
	}, func(now, _ bool) {
		shows(now)
		s.followVideo()
	}, nil)
	c := ui.Current()
	ui.OnCleanup(func() {
		shows(false)
		// A picture made again follows at once; the next one asks the page
		// before it stops.
		c.Post(s.followVideo)
	})
}
