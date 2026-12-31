package main

import (
	"image/color"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The full-screen lyrics, the stage, cover the window: the cover blurred for
// a ground, darkened, or in a clear style only where it is too light for the
// ink; at the left, the track's cover and its player under it
// (stageplayer.go); in the middle its lyrics, in one of the styles of
// lyricsstyles.go; and at the right, but in a clear style, the covers of the
// tracks next in the queue (lyricsstageside.go). In a window taller than it
// is wide, the cover, the title and the buttons are over the lyrics
// (stageUpright). The lines are those of the panel's lyrics (lyricsWith):
// the same lyrics, the same translation and romanization the user chose
// there, and a click on a line plays the song from there. The stage has no
// controls for its style, the size of its text or its ball: those are
// Settings', with a preview.
//
// The stage sets its own ink, white over the dark ground, whatever the app's
// theme: a light theme's black text would not read on the cover. A theme's
// style of the lyrics may set the inks of its words (lyricsthemes.go), each
// of which reads on its ground.

var (
	// stageInk is the ink of the stage, and stageDim its quieter one, for
	// what is small: both read at 4.5:1 on the lightest the ground gets,
	// that of a white cover under the style's scrim, or darkened for them in
	// a clear style (inks), which a test checks.
	stageInk = mygostyle.RGB(255, 255, 255)
	stageDim = stageInk.Alpha(0.8)
)

var (
	// stageGlide is how lyrics glide to the line sung, slowly, as the song goes
	// on to the next, instead of jumping there: the panel's, and the stage's
	// where its lines don't ripple (lyricsripple.go). While the computer asks
	// for less motion they do jump.
	stageGlide = ui.Animation{Duration: 650 * time.Millisecond, Ease: ui.EaseInOut}
)

// stageFade is how long a line takes to fade and blur to where its distance
// from the line sung puts it, as the lyrics glide.
const stageFade = 600 * time.Millisecond

// stageState is the stage's own.
type stageState struct {
	// open is set while the stage shows: made as it is first asked for
	// (stageOpen).
	open *ui.Signal[bool]
	// look is what the stage was last made in. When it changes, the lines
	// change height, and the user's scrolling, which would hold the line sung
	// back from its place, goes.
	look stageLook
	// ball is what the line sung tells the ball of itself, which the overlay
	// over the lyrics paints it from (lyricsballrig.go).
	ball ballRig
	// scale is how big the lines are drawn (stageScale): 1, and less in a
	// window narrower than a phone's.
	scale float32
	// flat is set where no line blurs, but only fades: on phones, and without a
	// GPU, as the first frame that paints the lines tells (seeGPU).
	flat *ui.Signal[bool]
	// height is how high the column of the lines is, 0 until one was painted.
	height *ui.Signal[float32]
	// moved is the song's going on from line to line, which the lines made
	// again for it fade from (stageLine).
	moved stageMoved
	// ground is the cover moving behind the lyrics (movingground.go).
	ground movingGround
}

// stageMoved is the line sung the stage's lines of the lyrics of lyrics
// (lyricsTrackKey) were made for last, now, and the one before it, was;
// fresh is set while the lines made again for the song going on to now are
// made, until the window's next turn.
type stageMoved struct {
	lyrics   string
	was, now int
	fresh    bool
}

// stageOpen is whether the stage shows, which the window's parts follow.
func (s *shell) stageOpen() *ui.Signal[bool] {
	if s.stage.open == nil {
		s.stage.open = ui.NewSignal(false)
	}
	return s.stage.open
}

// flatLines is whether the stage's lines only fade.
func (st *stageState) flatLines() *ui.Signal[bool] {
	if st.flat == nil {
		st.flat = ui.NewSignal(onPhone)
	}
	return st.flat
}

// linesHeight is how high the column of the stage's lines is, and 0 until it
// was painted.
func (st *stageState) linesHeight() *ui.Signal[float32] {
	if st.height == nil {
		st.height = ui.NewSignal(float32(0))
	}
	return st.height
}

// seeGPU notes whether p, which paints the lines of the stage, or of its
// preview in Settings, can blur them.
func (st *stageState) seeGPU(c *ui.Context, p *ui.Painter) {
	if flat := onPhone || !linesOnGPU(p); flat != st.flatLines().Peek() {
		c.Post(func() { st.flat.Set(flat) })
	}
}

// seeLines notes whether p, which paints the stage's lines in a column h high,
// can blur them, and that height.
func (st *stageState) seeLines(c *ui.Context, p *ui.Painter, h float32) {
	st.seeGPU(c, p)
	if h != st.linesHeight().Peek() {
		c.Post(func() { st.height.Set(h) })
	}
}

// lineScale is the scale of the stage's lines, 1 before the stage set one.
func (st *stageState) lineScale() float32 {
	if st.scale <= 0 {
		return 1
	}
	return st.scale
}

// stageScale is how big the stage draws its lines in a window w wide: as
// set on a computer, and smaller in a window narrower than a phone's, as a
// phone held upright, down to half, about 30 DIPs a line in the default
// style, so that a long word fits the width rather than breaking.
func stageScale(w float32) float32 {
	if w >= phoneWidth {
		return 1
	}
	return min(max(w/640, 0.5), 1)
}

// stageLook is what sets the height of the stage's lines: the style, the
// size of the text, the room the ball keeps above each line, and the size of
// the window, which wraps them; whether the look has its high contrast form,
// which sets their inks; and their face.
type stageLook struct {
	style    settings.LyricStyle
	size     float64
	ball     bool
	w, h     float32
	contrast bool
	face     string // the user's for lyrics, "" for the style's
}

// restsUnderStage has e, which the stage covers, not paint while the stage is
// open, nor ask for the frames of what moves in it (#1481). A layer over the
// window's parts, as the now playing sheet, needs it of its own.
func (s *shell) restsUnderStage(e ui.Element) {
	open := s.stageOpen()
	e.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		if open.Get() {
			return mygostyle.Opacity(0)
		}
		return mygostyle.Attr{}
	}))
}

// toggleStage shows the stage, or hides it. Nothing playing, and a podcast's
// episode, have no lyrics to show.
func (s *shell) toggleStage() {
	open := s.stageOpen()
	if open.Peek() {
		open.Set(false)
		return
	}
	cur, ok := s.st.Current()
	switch {
	case !ok:
		s.tell(notice(locales.CmdPlayFirst()))
	case cur.Track.IsEpisode():
		s.tell(notice(locales.LyricsStagePodcast()))
	default:
		if s.phone.on {
			// The page's field has the focus again as the stage closes,
			// though the page is made again by then (mainPane).
			s.keepField()
		}
		open.Set(true)
	}
}

// stageKeys run the window's shortcuts, which wait behind a dialog, over the
// stage: the arrows seek, Space plays and pauses and the rest do what they
// do elsewhere, made again as their keys change, as the window's are
// (shortcuts). The stage has no keys of its own: its style, the size of its
// text and its ball are Settings'.
func (s *shell) stageKeys() {
	ui.DynamicOn(func() string {
		s.prefs.Get()
		s.play.Get()
		return s.shortcutKeys(false)
	}, func(string) {
		// The keys a focused control takes are the window's already.
		keep := len(s.plainKeys)
		s.bindShortcuts(false)
		s.plainKeys = s.plainKeys[:keep]
	})
}

// stageKey is what the stage is made again for: what sets the height of its
// lines, the track, and the room the system's bars take at the window's top
// and foot.
type stageKey struct {
	look        stageLook
	track       entryNow
	top, bottom float32
	// bar is how high the window's own buttons stand in it, as a Mac's do.
	bar float32
}

// lyricStage shows the stage over the window, while it's open. It closes
// for nothing playing, and for an episode, which has its details, not
// lyrics.
func (s *shell) lyricStage() {
	c := ui.Current()
	open := s.stageOpen()
	ui.Watch(func() bool {
		if !open.Get() {
			return false
		}
		cur, ok := s.play.Get().Current()
		return !ok || cur.Track.IsEpisode()
	}, func(none, _ bool) {
		if none {
			open.Set(false)
		}
	})
	ui.DialogBase(open, func(_, panel ui.Element) {
		wordRole(panel, ui.RoleDialog)
		s.underMenu(panel)
		size, safe, bar := c.Size(), c.SafeArea(), c.TitleBar()
		// The panel fills the window, so that no click falls on the backdrop,
		// which would close the stage.
		panel.Style(mygostyle.Width(func() float32 { return size.Get().Width }), mygostyle.Height(func() float32 { return size.Get().Height }),
			mygostyle.Background(mygostyle.RGB(0, 0, 0)), mygostyle.Overflow(mygostyle.Clip)).Label(locales.LyricsFullScreen()).
			// The window's parts don't paint meanwhile (window).
			DrawOver(s.notePixels)
		// The focus starts on a point that is nothing to press, without a
		// ring, so that Enter, pressed by a user who opened the stage with
		// its keys, doesn't press the close button, which would have the
		// focus. Not the panel: DialogBase makes it clickable, and a click
		// takes Space, which plays and pauses.
		s.lyricsView.stage.rest = ui.Box().Key("stage-focus").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(1), mygostyle.Height(1)).Label(locales.LyricsFullScreen()).Focusable().AutoFocus().FocusRing(false)
		s.stageKeys()
		remoteArrows()
		// Its lyrics refresh with the page, as the side panel's do.
		pg := s.newPage(panelPath)
		ui.DynamicOn(func() stageKey {
			set, w, in, k := s.prefs.Get(), size.Get(), safe.Get(), s.look.Get()
			look := stageLook{k.lyricStyleOf(set.LyricsStyle).id, set.LyricsSize, set.LyricsBall, w.Width, w.Height, k.strong, k.lyrics}
			return stageKey{look: look, track: s.curEntry.Get(), top: in.Top, bottom: in.Bottom, bar: bar.Get().Height}
		}, func(key stageKey) { s.inPage(pg, func() { s.stageBody(key) }) })
	})
}

// stageBody is what the stage shows of the track playing, as key says.
func (s *shell) stageBody(key stageKey) {
	cur, ok := s.st.Current()
	if !ok || cur.Track.IsEpisode() {
		return
	}
	t := cur.Track
	style := s.lk.lyricStyle(key.look.style).in(key.look.contrast)
	w, h, top, bottom := key.look.w, key.look.h, key.top, key.bottom
	s.stage.scale = stageScale(w)
	// The lyrics made again center the line sung at once. A style, a size,
	// the ball or a window sets the height of the lines, so the line sung is
	// no longer in its place: the user's scrolling, which would hold it
	// back, goes too. Shown again, the stage starts so.
	view := &s.lyricsView.stage
	view.scrolled = -1
	if key.look != s.stage.look {
		if style.clear && !s.lk.lyricStyleOf(s.stage.look.style).clear {
			// The ground was baked for a style that darkens all of it: this
			// one's ink wouldn't read on it until its own is there.
			s.stage.ground.clear()
		}
		s.stage.look = key.look
		view.userAt = time.Time{}
	}
	ui.OnCleanup(func() {
		if !s.stageOpen().Peek() {
			s.stage.look, s.stage.moved, s.stage.ground = stageLook{}, stageMoved{}, movingGround{}
		}
	})
	s.stageGround(t, style)
	if w < phoneWidth || h > w {
		// The head starts 20 down, which is 8 under the window's own buttons.
		s.stageUpright(t, w, h, max(top, key.bar-12), bottom, style)
		s.stageClose(top + 28)
		return
	}
	ui.Row().Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Align(mygostyle.Center), mygostyle.PaddingEnd(stageMargin(w))).Children(func() {
		s.stageSide(t, w, h, style)
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(h)).Children(func() {
			s.lyricsWith(lyricsOptions{stage: &style})
			// The ball flies over the lyrics, and past the list's edges.
			ballOverlay(&s.stage.ball)
		})
		if w >= stageQueueFrom && !style.clear {
			s.stageQueue(h)
		}
	})
	s.stageClose(top + 20)
}

// stageQueueFrom is the width of a window from which the stage shows the
// covers of the queue: a narrower one keeps its room for the lyrics.
const stageQueueFrom = 760

// stageMargin is the room the stage leaves at the sides of a window w wide.
func stageMargin(w float32) float32 { return max(24, 0.03*w) }

// stageUpright lays the stage out in a window taller than it is wide, or
// narrower than a phone's: the cover, beside the title and the artist, over
// the lyrics, which take the whole width. The cover's column of a wide
// window would leave the lyrics a third of the width, a word or two a line.
// A phone's cover is small, and a larger window has room for a larger one,
// the player's buttons under the title, and the queue beside the lyrics. It
// keeps clear of the system's bars, top and bottom, and of the window's own
// buttons, which stand at the top of a Mac's.
func (s *shell) stageUpright(t media.Track, w, h, top, bottom float32, style lyricStyle) {
	k := &s.lk
	phone := w < phoneWidth
	cover, margin, gap, foot := float32(56), float32(20), float32(12), float32(8)
	title, lines := k.bodySize(), 1
	if !phone {
		// With the bars, about a quarter of the window: the lyrics take
		// three, for the line sung to have its place.
		margin, gap, foot = stageMargin(w), 24, 16
		cover = min(max(0.24*h-20-foot-top-bottom, 96), 240)
		title = k.size(1)
		if cover >= 160 {
			lines = 2
		}
	}
	ui.Column().Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Padding(top+20, 0, bottom, 0)).Children(func() {
		// The end leaves room for the close button (stageClose).
		ui.Row().Key("stage-head").Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(gap), mygostyle.PaddingStart(margin), mygostyle.PaddingEnd(72), mygostyle.PaddingBottom(foot)).Children(func() {
			s.stageCover(t, cover, style)
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
				ui.Text(t.Title).Style(mygostyle.FontSize(title), mygostyle.FontWeight(700), mygostyle.TextColor(stageInk), mygostyle.MaxLines(lines))
				ui.Text(names(t.Artists)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(stageDim), mygostyle.MaxLines(1))
				s.stageQuality(mygostyle.Start)
				if !phone {
					// Left to right in every language, as media controls are (rtl.go).
					s.stageButtons(ui.Row().Direction(ui.LeftToRight).Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.PaddingTop(6)))
				}
			})
		})
		ui.Row().Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MinHeight(0)).Children(func() {
				s.lyricsWith(lyricsOptions{stage: &style})
				// The ball flies over the lyrics, and past the list's edges.
				ballOverlay(&s.stage.ball)
			})
			if w >= stageQueueFrom {
				s.stageQueue(h - top - 20 - cover - foot - bottom)
			}
		})
	})
}

// stageGround paints the ground of the stage, under what it shows: the
// track's cover, moving while music plays (movingground.go).
func (s *shell) stageGround(t media.Track, st lyricStyle) {
	ground := ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Left(0)).PassThrough(true)
	s.coverBehind(ground, &s.stage.ground, st, func() (*bakedCover, bool) { return s.nowBakedCover(t, st.inks()) })
}

// coverBehind paints the stage's ground in the style st on e, from what
// ground keeps: the cover that cover gives, as it loads, or none
// (nowBakedCover), which moves while music plays, unless the style holds it
// still.
func (s *shell) coverBehind(e ui.Element, ground *movingGround, st lyricStyle, cover func() (c *bakedCover, none bool)) {
	var c *bakedCover
	accent := s.lk.accent
	if st.strong {
		e.Style(mygostyle.Background(mygostyle.RGB(0, 0, 0)))
		return
	}
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		still := s.still()
		ground.show(c, p.Now(), still)
		if ground.cur == nil {
			// The accent's light stands in for the cover, until it comes, or
			// where there is none.
			p.Fill(r, accent.Alpha(0.4), 0)
			p.Fill(r, col(color.NRGBA{A: uint8(255 * st.scrim)}), 0)
			p.FillGradient(r, ui.LinearGradient{From: mygostyle.Transparent, To: mygostyle.RGBA(0, 0, 0, stageFoot), Angle: 180}, 0)
			return
		}
		look := st.groundLook()
		look.Edge = black
		ground.clock.SetPace(float64(st.pace))
		// A ground with no warp shows the same picture at every time, but
		// where the beat swells it.
		moves := s.st.Playing && !st.still && (st.calm < 1 || s.set.GroundBeat)
		ground.paint(p, r, look, s.groundBeats(), moves, still)
	})
	ui.Effect(func() {
		var none bool
		if c, none = cover(); none {
			ground.clear()
		}
		s.play.Get()
		s.still()
		e.Repaint()
	})
}

// stageFoot is how much darker the foot of the stage's ground is than its
// top, under the style's scrim.
const stageFoot = 120.0 / 255

// foot is stageFoot, or less in a clear style.
func (st lyricStyle) foot() float32 {
	if st.clear {
		return 0.3
	}
	return stageFoot
}

// inks are what a clear style keeps readable on the cover, whose light parts
// darken as far as that takes; the others darken all of it alike.
func (st lyricStyle) inks() groundInks {
	if !st.clear {
		return groundInks{}
	}
	return groundInks{bg: black, text: nrgba(stageInk), muted: nrgba(stageDim)}
}

// stageCover shows the track's cover, size across, in the style's corners,
// as it loads.
func (s *shell) stageCover(t media.Track, size float32, st lyricStyle) {
	frame := ui.Box().Key("stage-cover").Style(mygostyle.Width(size), mygostyle.Height(size), mygostyle.NoShrink(true), mygostyle.Radius(st.cover), mygostyle.Overflow(mygostyle.Clip), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 44, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 140.0/255)}))
	bitmap := func() *ui.Bitmap {
		if len(t.Artwork) == 0 {
			return nil
		}
		return s.art.getLarge(s.artAt(t.Artwork, size), s.artPixels(size))
	}
	frame.Style(mygostyle.Background(func() mygostyle.Color {
		if bitmap() == nil {
			return stageInk.Alpha(0.12)
		}
		return mygostyle.Transparent
	}))
	frame.Children(func() {
		ui.Image(func() ui.ImageSource {
			if b := bitmap(); b != nil {
				return b
			}
			return nil
		}).Fit(ui.Cover).Style(mygostyle.Width(size), mygostyle.Height(size))
	})
}

// stageClose is the button that closes the stage, at its top end, top
// down from the window's top.
func (s *shell) stageClose(top float32) {
	b := s.buttonBase().Key("stage-close").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(top), mygostyle.InsetEnd(20), mygostyle.Width(40), mygostyle.Height(40), mygostyle.Radius(20),
		mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.TextColor(stageInk), s.hover(mygostyle.Background(stageInk.Alpha(0.16)))).
		Label(locales.LyricsStageClose()).Tooltip(locales.LyricsStageCloseTip())
	s.stageGlass(b)
	s.stageRing(b)
	b.Children(func() { ui.Icon(icon("close")).Style(mygostyle.FontSize(18)) })
	b.OnClick(func() {
		s.stageOpen().Set(false)
	})
}

// stageGlass lays b, a button of the stage, on glass, in a clear style: a
// little of the ink, with a light along its edge that is brighter at the top.
// In the high contrast form every style gives it a border.
func (s *shell) stageGlass(b ui.Element) {
	switch {
	case s.lk.strong:
		b.Style(mygostyle.BorderWidth(s.lk.line), mygostyle.BorderColor(stageDim))
	case s.lk.lyricStyleOf(s.set.LyricsStyle).clear:
		b.Style(mygostyle.Background(stageInk.Alpha(0.12)), s.hover(mygostyle.Background(stageInk.Alpha(0.24))),
			mygostyle.Shadow(mygostyle.BoxShadow{Y: 1, Color: stageInk.Alpha(0.2), Inset: true}, mygostyle.BoxShadow{Spread: 1, Color: stageInk.Alpha(0.07), Inset: true}))
	}
}

// stageCredit names where the lyrics come from, as lyricsCredit does, in
// the stage's ink: their licence asks for it wherever they show.
func (s *shell) stageCredit(ly lyrics.Lyrics) {
	if ly.Source == "" {
		return
	}
	s.stageLinks(func() {
		ui.RichText(func() {
			s.creditParts(ly)
		}).Style(mygostyle.FontSize(s.lk.captionSize()), mygostyle.TextColor(stageDim), mygostyle.Padding(16, 28))
	})
}

// lyricsEmpty says why there are no lyrics to show, in the panel's ink, or
// the stage's when o is for the stage.
func (s *shell) lyricsEmpty(o lyricsOptions, text string) {
	if o.stage == nil {
		s.emptyIn(text)
		return
	}
	ui.Text(text).Style(mygostyle.FontSize(s.lk.size(1.25)), mygostyle.TextColor(stageDim), mygostyle.Padding(8, 28))
}

// lyricStyleCommands choose the style of the lyrics from the command
// palette, as the theme's commands choose a theme: MixMusic's own and the
// themes'.
func (s *shell) lyricStyleCommands() []command {
	styles := s.lk.lyricStyles()
	cmds := make([]command, 0, len(styles))
	for _, st := range styles {
		cmds = append(cmds, command{"lyrics.style." + string(st.id), locales.LyricsStageStyle(st.title()), "", locales.CmdGroupLyrics(), func() {
			s.set.LyricsStyle = st.id
			s.save()
		}})
	}
	return cmds
}
