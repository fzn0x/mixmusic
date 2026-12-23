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

// The full-screen lyrics, the stage, cover the window: the cover blurred
// and darkened for a ground; at the left, the buttons of the player, the
// track's cover, title and artist; in the middle its lyrics, in one of the
// styles of lyricsstyles.go; and at the right the covers of the tracks next
// in the queue (lyricsstageside.go). The lines are those of the panel's
// lyrics (lyricsWith): the same lyrics, the same translation and
// romanization the user chose there, and a click on a line plays the song
// from there. The stage has no controls for its style, the size of its text
// or its ball: those are Settings', with a preview.
//
// The stage sets its own ink, white over the dark ground, whatever the
// theme: a light theme's black text would not read on the cover.

var (
	// stageInk is the ink of the stage, and stageDim its quieter one, for
	// what is small: both read at 4.5:1 on the lightest the ground gets,
	// that of a white cover under the style's scrim, which a test checks.
	stageInk = mygostyle.RGB(255, 255, 255)
	stageDim = stageInk.Alpha(0.8)
)

var (
	// stageGlide is how the lyrics glide to the line sung, slowly, as the
	// song goes on to the next, instead of jumping there. While the computer
	// asks for less motion they do jump.
	stageGlide = ui.Animation{Duration: 650 * time.Millisecond, Ease: ui.EaseInOut}
)

// stageFade is how long a line takes to fade and blur to where its distance
// from the line sung puts it, as the lyrics glide.
const stageFade = 600 * time.Millisecond

// stageState is the stage's own.
type stageState struct {
	// open is set while the stage shows.
	open bool
	// look is what the stage was last built in. When it changes, the lines
	// change height, and the line sung is centered again at once, not glided
	// to.
	look stageLook
	// glided is set in a frame in which the line sung asked the lyrics to
	// glide to it, so that the list doesn't jump there too.
	glided bool
	// ball is what the line sung tells the ball of itself, which the overlay
	// over the lyrics paints it from (lyricsballrig.go).
	ball ballRig
	// scale is how big the lines are drawn (stageScale): 1, and less in a
	// window narrower than a phone's.
	scale float32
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
// the window, which wraps them.
type stageLook struct {
	style settings.LyricStyle
	size  float64
	ball  bool
	w, h  float32
}

// toggleStage shows the stage, or hides it. Nothing playing, and a podcast's
// episode, have no lyrics to show.
func (s *shell) toggleStage() {
	if s.stage.open {
		s.stage.open = false
		return
	}
	cur, ok := s.st.Current()
	switch {
	case !ok:
		s.notes = append(s.notes, notice(locales.CmdPlayFirst()))
	case cur.Track.IsEpisode():
		s.notes = append(s.notes, notice(locales.LyricsStagePodcast()))
	default:
		s.stage.open = true
	}
}

// stageKeys run the window's shortcuts, which wait behind a dialog, over the
// stage: the arrows seek, Space plays and pauses and the rest do what they
// do elsewhere. The stage has no keys of its own: its style, the size of its
// text and its ball are Settings'.
func (s *shell) stageKeys() { s.runShortcuts() }

// lyricStage shows the stage over the window, while it's open.
func (s *shell) lyricStage() {
	c := ui.Current()
	if !s.stage.open {
		// Shown again, it centers the line sung at once.
		s.stage.look = stageLook{}
		return
	}
	cur, ok := s.st.Current()
	if !ok || cur.Track.IsEpisode() {
		// Nothing to show: an episode has its details, not lyrics.
		s.stage.open = false
		return
	}
	t, k := cur.Track, &s.lk
	style := lyricStyleOf(s.set.LyricsStyle)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	s.stage.scale = stageScale(w)
	// A style, a size, the ball or a window sets the height of the lines, so
	// the line sung is no longer in the middle: center it again, at once, and
	// let the user's scrolling go, which would hold it back.
	if look := (stageLook{style.id, s.set.LyricsSize, s.set.LyricsBall, w, h}); look != s.stage.look {
		s.stage.look = look
		view := &s.lyricsView.stage
		view.scrolled, view.userAt = -1, time.Time{}
	}
	// Its lyrics refresh with the page, as the side panel's do.
	s.collecting = true
	defer func() { s.collecting = false }()
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep s.stage.open in a *ui.Signal and pass it
	ui.DialogBase(&s.stage.open, func(_, panel ui.Element) {
		// The panel fills the window, so that no click falls on the backdrop,
		// which would close the stage.
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
		panel.Size(w, h).Label(locales.LyricsFullScreen()).Clip()
		// The focus starts on a point that is nothing to press, without a
		// ring, so that Enter, pressed by a user who opened the stage with
		// its keys, doesn't press the close button, which would have the
		// focus. Not the panel: DialogBase makes it clickable, and a click
		// takes Space, which plays and pauses.
		ui.Box().Key("stage-focus").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(1), mygostyle.Height(1)).Label(locales.LyricsFullScreen()).Focusable().AutoFocus().FocusRing(false)
		s.stageGround(panel, t, style)
		s.stageKeys()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		top, _, bottom, _ := c.SafeArea()
		if w < phoneWidth {
			s.stageUpright(t, w, h, top, bottom, style)
			s.stageClose(top + 28)
			return
		}
		margin := max(24, 0.03*w)
		left := min(max(0.26*w, 190), 380)
		cover := min(left, 0.42*h)
		// A narrow window has room for the lyrics before the buttons and the
		// covers of the queue.
		controls, queue := w >= 600, w >= 760
		// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(margin) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(max(20, 0.02*w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, margin), mygostyle.Gap(max(20, 0.02*w))).Children(func() {
			ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Start), mygostyle.Gap(16)).Children(func() {
				if controls {
					s.stageControls(cover)
				}
				// TODO(mygo 1.0): .Width(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(mygostyle.Width(left), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(14)).Children(func() {
					s.stageCover(t, cover, style)
					// TODO(mygo 1.0): .FontSize(k.size(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Title).Style(mygostyle.FontSize(k.size(1)), mygostyle.FontWeight(700), mygostyle.TextColor(stageInk), mygostyle.TextAlign(mygostyle.Center), mygostyle.MaxLines(2))
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(names(t.Artists)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(stageDim), mygostyle.TextAlign(mygostyle.Center), mygostyle.MaxLines(1))
				})
			})
			// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(h)).Children(func() {
				s.lyricsWith(lyricsOptions{stage: &style})
				// The ball flies over the lyrics, and past the list's edges.
				ballOverlay(&s.stage.ball)
			})
			if queue {
				s.stageQueue(h)
			}
		})
		s.stageClose(top + 20)
	})
}

// stageUpright lays the stage out in a window narrower than a phone's, as
// a phone held upright: the cover small, beside the title and the artist,
// over the lyrics, which take the whole width. The cover's column of a
// computer's stage would leave the lyrics a third of the width, a word or
// two a line. It keeps clear of the system's bars, top and bottom.
func (s *shell) stageUpright(t media.Track, w, h, top, bottom float32, style lyricStyle) {
	k := &s.lk
	ui.Column().Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Padding(top+20, 0, bottom, 0)).Children(func() {
		// The end leaves room for the close button (stageClose).
		ui.Row().Key("stage-head").Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(12), mygostyle.PaddingStart(20), mygostyle.PaddingEnd(72), mygostyle.Padding(0, 0, 8, 0)).Children(func() {
			s.stageCover(t, 56, style)
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(mygostyle.FontSize(k.bodySize()), mygostyle.FontWeight(700), mygostyle.TextColor(stageInk), mygostyle.MaxLines(1))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(names(t.Artists)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(stageDim), mygostyle.MaxLines(1))
			})
		})
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Children(func() {
			s.lyricsWith(lyricsOptions{stage: &style})
			// The ball flies over the lyrics, and past the list's edges.
			ballOverlay(&s.stage.ball)
		})
	})
}

// stageGround paints the ground of the stage on its panel: the track's cover,
// blurred once as it loads to a wash of its colours, and stretched over it.
func (s *shell) stageGround(panel ui.Element, t media.Track, st lyricStyle) {
	var b *ui.Bitmap
	if len(t.Artwork) > 0 {
		b = s.art.blurred(artworkURL(t.Artwork, 96), 96)
	}
	accent := s.lk.accent
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	panel.Background(mygostyle.RGB(0, 0, 0)).Draw(func(p *ui.Painter, r ui.Rect) { paintStageGround(p, r, b, accent, st.scrim) })
}

// paintStageGround paints the ground of the stage on r: the cover b,
// stretched over it, then a dark layer of the scrim's strength, and a
// gradient that darkens its foot. Without a cover, the accent's light stands
// in for it.
func paintStageGround(p *ui.Painter, r ui.Rect, b *ui.Bitmap, accent mygostyle.Color, scrim float32) {
	if b != nil {
		p.Image(b, r, ui.Cover)
	} else {
		p.Fill(r, accent.Alpha(0.4), 0)
	}
	p.Fill(r, col(color.NRGBA{A: uint8(255 * scrim)}), 0)
	p.FillGradient(r, ui.LinearGradient{From: mygostyle.Transparent, To: mygostyle.RGBA(0, 0, 0, 120.0/255), Angle: 180}, 0)
}

// stageCover shows the track's cover, size across, in the style's corners.
func (s *shell) stageCover(t media.Track, size float32, st lyricStyle) {
	// TODO(mygo 1.0): .Radius(st.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	frame := ui.Box().Key("stage-cover").Style(mygostyle.Width(size), mygostyle.Height(size), mygostyle.NoShrink(true), mygostyle.Radius(st.cover), mygostyle.Overflow(mygostyle.Clip), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 44, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 140.0/255)}))
	var b *ui.Bitmap
	if len(t.Artwork) > 0 {
		b = s.art.getLarge(s.artAt(t.Artwork, size), s.artPixels(size))
	}
	if b == nil {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		frame.Background(stageInk.Alpha(0.12))
	}
	frame.Children(func() {
		if b != nil {
			ui.Image(b).Fit(ui.Cover).Style(mygostyle.Width(size), mygostyle.Height(size))
		}
	})
}

// stageClose is the button that closes the stage, at its top end, top
// down from the window's top.
func (s *shell) stageClose(top float32) {
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(top), mygostyle.InsetEnd(20), mygostyle.Width(40), mygostyle.Height(40), mygostyle.Radius(20), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.LyricsStageClose()).Tooltip(locales.LyricsStageCloseTip())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(stageInk.Alpha(0.16))
	}
	b.Children(func() { ui.Icon(icon("close")).Style(mygostyle.FontSize(18), mygostyle.TextColor(stageInk)) })
	// TODO(mygo 1.0): this handler changes s.stage.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.stage.open = false
	})
}

// stageCredit names where the lyrics come from, as lyricsCredit does, in
// the stage's ink: their licence asks for it wherever they show.
func (s *shell) stageCredit(ly lyrics.Lyrics) {
	if ly.Source == "" {
		return
	}
	// TODO(mygo 1.0): .FontSize(s.lk.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.RichText(func() {
		s.creditParts(ly)
	}).Style(mygostyle.FontSize(s.lk.captionSize()), mygostyle.TextColor(stageDim), mygostyle.Padding(16, 28))
}

// lyricsEmpty says why there are no lyrics to show, in the panel's ink, or
// the stage's when o is for the stage.
func (s *shell) lyricsEmpty(o lyricsOptions, text string) {
	if o.stage == nil {
		s.emptyIn(text)
		return
	}
	// TODO(mygo 1.0): .FontSize(s.lk.size(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(mygostyle.FontSize(s.lk.size(1.25)), mygostyle.TextColor(stageDim), mygostyle.Padding(8, 28))
}

// lyricStyleCommands choose the style of the lyrics from the command
// palette, as the theme's commands choose a theme.
func (s *shell) lyricStyleCommands() []command {
	cmds := make([]command, 0, len(lyricStyles))
	for _, st := range lyricStyles {
		cmds = append(cmds, command{"lyrics.style." + string(st.id), locales.LyricsStageStyle(st.title()), "", locales.CmdGroupLyrics(), func() {
			s.set.LyricsStyle = st.id
			s.save()
		}})
	}
	return cmds
}
