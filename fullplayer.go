package main

// The full-screen player (#605): the song that plays fills the screen,
// without the rail, the top bar, the side panel or the player bar, which
// aren't built while it shows; the toasts, the palette and the dialogs
// still show over it. It shows the cover, its moving cover or its album's
// clip while Show moving covers is on, or the picture of its music video,
// sized from the screen; the title, the artists and the album, which link
// to their pages; the progress bar; and the player's buttons, with the
// video's beside them (#602). A column at the end shows the lyrics, or
// what plays next, or none, the cover then in the middle; a music video
// with none fills the screen, the names and the controls over its foot.
// The ground is the now playing page's (nowground.go), which moves only
// while music plays.
//
// Opening it puts the window in full screen on its display, where it
// wasn't, and leaving full screen in any way closes it (fullscreen.go);
// where the system refuses, as a Linux window manager may, it fills the
// window. Escape, its key and its close button close it. After fullIdle
// with neither the pointer moving nor a key while music plays, the
// controls fade to fullDim and the pointer hides, unless a control has the
// keyboard's focus. The display stays awake while it shows and music plays.
// A phone's now playing sheet fills its screen already: phones have none.

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// fullIdle is how long the controls wait, while music plays, for the
	// pointer to move or a key before they fade.
	fullIdle = 3 * time.Second
	// fullDim is how opaque the controls are once faded.
	fullDim = 0.15
	// fullFade is how long they take to fade, or to come back: no time
	// while the computer asks for less motion.
	fullFade = 400 * time.Millisecond
)

// fullColumn is what the full-screen player's column shows.
type fullColumn int

const (
	// fullLyrics shows the lyrics, or an episode's details: the column a
	// player opens with.
	fullLyrics fullColumn = iota
	// fullQueue shows what plays next.
	fullQueue
	// fullNone shows no column: the cover in the middle, or the music
	// video over the screen.
	fullNone
)

// fullPlayer is the full-screen player's own.
type fullPlayer struct {
	// open is set while it shows, and asked while the window is in full
	// screen because it asked: closing it takes the window out then.
	open, asked bool
	// path is the page it opened over: another closes it, as a link of it
	// opens one.
	path string
	// column is what its column shows.
	column fullColumn
	// moved is when the pointer last moved over it or a key was pressed,
	// woke set once one of them came since the frame before, keys while
	// the last was a key, at the pointer's px, py; held is set while a
	// control has the keyboard's focus, as the frame before told.
	moved      time.Time
	woke, keys bool
	px, py     float32
	held       bool
	// awake lets the display sleep again, while it's kept awake.
	awake func()
	// foot is the height of the names and the controls over a music video
	// that fills the screen, as the frame before laid them out, and lift
	// how far the lyrics on the video rise above the picture's foot, over
	// them, while it builds.
	foot, lift float32
}

// keepDisplayAwake keeps the display awake, for reason, until release:
// nothing before MyGo's app is ready, as in tests, which replace it.
var keepDisplayAwake = func(reason string) (release func()) {
	if !mygo.App.IsReady() {
		return func() {}
	}
	return mygo.Power.KeepAwake(reason, true)
}

// openFullPlayer opens the full-screen player over what plays, and puts the
// window in full screen. With nothing to play it says so. It takes the
// place of the full-screen lyrics, and shows the lyrics in its column then.
func (s *shell) openFullPlayer() {
	f := &s.full
	if onPhone || f.open {
		return
	}
	if _, ok := s.st.Current(); !ok {
		s.notes = append(s.notes, notice(locales.CmdPlayFirst()))
		return
	}
	if s.stage.open {
		s.stage.open, f.column = false, fullLyrics
	}
	f.open, f.path, f.moved, f.woke = true, s.router.Location(), time.Time{}, false
	if s.main {
		fullPlayerShows.Store(true)
	}
	if !s.screen.on {
		f.asked = true
		s.setFullScreen(true)
	}
}

// closeFullPlayer closes the full-screen player, and takes the window out
// of the full screen it put it in.
func (s *shell) closeFullPlayer() {
	f := &s.full
	if !f.open {
		return
	}
	f.open = false
	if s.main {
		fullPlayerShows.Store(false)
	}
	s.letSleep()
	if f.asked {
		// Out of full screen from now on, as the shell sees it: a player
		// opened again before the window tells it left asks for full
		// screen again, and isn't closed by that leave (fullScreenChanged).
		f.asked, s.screen.on = false, false
		s.setFullScreen(false)
	}
}

// toggleFullPlayer opens the full-screen player, or closes it.
func (s *shell) toggleFullPlayer() {
	if s.full.open {
		s.closeFullPlayer()
	} else {
		s.openFullPlayer()
	}
}

// fullPlayerLeft closes the full-screen player as the window left full
// screen, which it stays out of.
func (s *shell) fullPlayerLeft() {
	s.full.asked = false
	s.closeFullPlayer()
}

// fullPlayerShown tells whether the full-screen player shows in this
// frame: while it's open, something plays, and the page it opened over
// shows under it. It closes otherwise. The display stays awake while it
// shows and music plays, and the window shows.
func (s *shell) fullPlayerShown() bool {
	c := ui.Current()
	f := &s.full
	if f.open {
		if _, ok := s.st.Current(); !ok || s.router.Location() != f.path {
			s.closeFullPlayer()
		}
	}
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if f.open && s.st.Playing && !c.WindowHidden() {
		if f.awake == nil {
			f.awake = keepDisplayAwake(locales.FullPlayerAwake())
		}
	} else {
		s.letSleep()
	}
	return f.open
}

// letSleep lets the display sleep again, if the full-screen player kept it
// awake.
func (s *shell) letSleep() {
	if release := s.full.awake; release != nil {
		s.full.awake = nil
		release()
	}
}

// groundMoves tells whether the ground may move: always, but under the
// full-screen player only while music plays.
func (s *shell) groundMoves() bool { return !s.full.open || s.st.Playing }

// fullLyricsBase is the size, in points, of the full-screen player's
// lyrics in a window w points wide before Smaller and Larger move it: 36,
// 40 from 1440 points wide, and 48 from 1920.
func fullLyricsBase(w float32) int {
	switch {
	case w >= 1920:
		return 48
	case w >= 1440:
		return 40
	}
	return 36
}

// fullLyricsSize is the size, in points, of the full-screen player's lyrics
// in a window w points wide, moved by move points, within their bounds.
func fullLyricsSize(w float32, move int) int {
	return min(max(fullLyricsBase(w)+move, settings.MinFullPlayerLyrics), settings.MaxFullPlayerLyrics)
}

// moveFullLyrics makes the full-screen player's lyrics by points larger, or
// smaller, in a window w points wide, within their bounds, and keeps the
// move in the settings.
func (s *shell) moveFullLyrics(w float32, by int) {
	size := min(max(fullLyricsSize(w, s.set.FullPlayerLyricsMove)+by, settings.MinFullPlayerLyrics), settings.MaxFullPlayerLyrics)
	s.set.FullPlayerLyricsMove = settings.CleanFullPlayerLyricsMove(size - fullLyricsBase(w))
	s.save()
}

// fullPad is the room the full-screen player keeps at the edges of a
// window w wide, and between its parts.
func fullPad(w float32) float32 { return min(max(0.03*w, 24), 64) }

// fullControlsRoom is the height the names and the controls take under the
// cover, a title of two lines among them.
func (s *shell) fullControlsRoom() float32 { return 2.6*s.lk.size(1.75) + 150 }

// fullPlayer builds the full-screen player over the window's whole box.
// The box takes the keyboard's focus as it opens, and as the user clicks
// what is nothing to press, so that it sees the keys pressed; a focused
// box does nothing with Space, which plays and pauses.
func (s *shell) fullPlayer() {
	c := ui.Current()
	f := &s.full
	cur, _ := s.st.Current()
	t := cur.Track
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	now := c.Now()
	// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Box().Key("full-player").Style(style.Width(w), style.Height(h), style.NoShrink(true)).Label(locales.FullPlayerTitle()).Focusable().FocusRing(false).AutoFocus()
	// The pointer moving over it, a press or a key wake the controls.
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	if x, y, in := root.PointerPosition(); in && (x != f.px || y != f.py) {
		f.px, f.py, f.woke, f.keys = x, y, true, false
	}
	root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown:
			f.woke, f.keys = true, true
		case ui.InputPointerDown:
			f.woke, f.keys = true, false
		}
	})
	if f.woke || f.moved.IsZero() {
		f.moved, f.woke = now, false
	}
	quiet := now.Sub(f.moved)
	idle := s.st.Playing && quiet >= fullIdle && !(f.keys && f.held)
	if s.st.Playing && quiet < fullIdle {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(fullIdle - quiet)
	}
	fade := float32(1)
	if idle {
		fade = fullDim
	}
	if !c.Preferences().ReduceMotion {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		fade = root.Animate("fade", fade, fullFade)
	}
	// The controls tell again whether they have the focus.
	f.held = false
	root.Children(func() {
		rec, video := s.videoTrack()
		switch {
		case f.column == fullNone && video:
			s.fullOverVideo(t, rec, w, h, fade)
		case f.column == fullNone:
			s.fullAlone(t, w, h, fade)
		default:
			s.fullBeside(t, w, h, fade)
		}
		s.fullClose(w, fade)
		if idle {
			s.fullHidePointer(w, h)
		}
	})
}

// fullHidePointer hides the pointer over the whole of the full-screen
// player, the lyrics, the buttons and the picture of a music video
// included, which set a pointer of their own. The first turn of the wheel
// or press wakes the controls, as a move does, and goes no further.
func (s *shell) fullHidePointer(w, h float32) {
	f := &s.full
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	ui.Box().Key("full-idle").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(w), style.Height(h), style.Cursor(style.CursorNone)).HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		if ev.Kind == ui.InputScroll {
			f.woke = true
			return true
		}
		return false
	})
}

// fullArt is what the full-screen player shows of t: the picture of its
// music video, as large as fits a box of boxW × boxH, its stream picked for
// the screen (videoPixels), or its cover, its moving cover or its album's
// clip, in the largest square that fits, as the now playing page's sleeve.
func (s *shell) fullArt(t media.Track, boxW, boxH float32) {
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeveIn(t, rec, boxW, boxH, true)
		return
	}
	s.sleeve(t, min(boxW, boxH))
}

// fullAlone lays the full-screen player out with no column: the cover in
// the middle, the names and the controls under it.
func (s *shell) fullAlone(t media.Track, w, h, fade float32) {
	pad := fullPad(w)
	art := max(min(h-3*pad-s.fullControlsRoom(), w-2*pad), 120)
	// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(pad / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(w), style.Height(h), style.Padding(pad), style.Gap(pad/2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		s.fullArt(t, w-2*pad, art)
		s.fullControls(t, min(w-2*pad, 760), fade)
	})
}

// fullBeside lays the full-screen player out with its column at the end:
// the cover, the names and the controls in the room left beside it.
func (s *shell) fullBeside(t media.Track, w, h, fade float32) {
	pad := fullPad(w)
	column := min(max(0.4*w, 340), 820)
	left := max(w-column-3*pad, 240)
	art := max(min(h-3*pad-s.fullControlsRoom(), left), 120)
	// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(w), style.Height(h), style.Padding(0, pad), style.Gap(pad)).Children(func() {
		// TODO(mygo 1.0): .Width(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(pad / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(left), style.Height(h), style.NoShrink(true), style.Padding(pad, 0), style.Gap(pad/2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			s.fullArt(t, left, art)
			s.fullControls(t, left, fade)
		})
		s.fullColumn(t, w, column, h, fade)
	})
}

// fullOverVideo lays the full-screen player out over the picture of a
// music video, which fills the screen on black: the names and the controls
// over its foot, on a band of the ground that fades in under them, and the
// lyrics on the video above them.
func (s *shell) fullOverVideo(t, rec media.Track, w, h, fade float32) {
	k := &s.lk
	f := &s.full
	pad := fullPad(w)
	f.lift = f.foot
	ui.Box().Key("full-video").Style(style.Width(w), style.Height(h), style.Background(style.RGB(0, 0, 0)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		s.videoSleeveIn(t, rec, w, h, true)
	})
	f.lift = 0
	bg := k.bg
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	foot := ui.Column().Key("full-foot").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center)).Padding(3*pad, pad, pad)
	foot.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: withAlpha(bg, 0), To: withAlpha(bg, 0.92*float64(fade)), Angle: 180}, 0)
	})
	f.foot = foot.Bounds().H
	foot.Children(func() { s.fullControls(t, min(w-2*pad, 900), fade) })
}

// fullControls are the names and the controls of the full-screen player,
// width wide, at the opacity fade: the title, the artists and the album,
// which link to their pages; the progress bar; and the buttons: like and
// dislike, the transport with shuffle and repeat, the video's switch with
// its quality and Lyrics on the video (#602), the column's, and the
// volume.
func (s *shell) fullControls(t media.Track, width, fade float32) {
	k := &s.lk
	ctl := ui.Column().Key("full-controls").Style(style.Width(width), style.Gap(12), style.Align(style.Center), style.Opacity(fade))
	s.full.held = s.full.held || ctl.FocusWithin()
	ctl.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.size(1.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(t.Title).Style(style.FontSize(k.size(1.75)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextAlign(style.Center), style.MaxLines(2))
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			s.sourceMark(t.Source, false)
			s.artistLinks("full-artists", t.Artists, k.text)
			if t.Album != nil && t.Album.Name != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				if t.Album.ID == "" {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				} else {
					// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
					link := s.buttonBase().Label(t.Album.Name).Style(style.Cursor(style.CursorPointer))
					link.OnClick(func() {
						s.navigate(albumPath(t.Album.ID))
					})
					link.Children(func() {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					})
				}
			}
		})
		s.progress()
		ui.Row().Style(style.GapX(16), style.GapY(8), style.Wrap(true), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Row().Children(func() {
				s.likeButton("full-like", t, 18)
				s.dislikeButton("full-dislike", t, 18)
			})
			s.transport(true)
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				s.videoToggle()
				s.videoViewButtons(false)
				s.fullColumnButtons()
			})
			s.volumeControl()
		})
	})
}

// fullColumnButtons choose what the column shows: the lyrics, or an
// episode's details, and what plays next; the one it shows closes it.
func (s *shell) fullColumnButtons() {
	f := &s.full
	choose := func(col fullColumn) {
		if f.column == col {
			col = fullNone
		}
		f.column = col
	}
	s.iconButton("full-lyrics", s.lyricsIcon(), s.lyricsTitle(), f.column == fullLyrics, 18).OnClick(func() {
		choose(fullLyrics)
	})
	s.iconButton("full-queue", "queue", locales.PanelUpNext(), f.column == fullQueue, 18).OnClick(func() {
		choose(fullQueue)
	})
}

// fullColumn is the full-screen player's column, width wide in a window w
// wide and h high: its head, whose buttons make the lyrics smaller and
// larger, then the lyrics, an episode's details, or what plays next. Its
// head leaves room at the end for the close button.
func (s *shell) fullColumn(t media.Track, w, width, h, fade float32) {
	k := &s.lk
	f := &s.full
	pad := fullPad(w)
	ui.Column().Key("full-column").Style(style.Width(width), style.Height(h), style.NoShrink(true)).Children(func() {
		title := s.lyricsTitle()
		if f.column == fullQueue {
			title = locales.PanelUpNext()
		}
		// TODO(mygo 1.0): .PaddingTop(pad / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingEnd(pad/2 + 44) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		head := ui.Row().Key("full-column-head").Style(style.NoShrink(true), style.Padding(pad/2, 0, 8, 0), style.PaddingStart(24), style.PaddingEnd(pad/2+44), style.Gap(4), style.Align(style.Center), style.Opacity(fade))
		f.held = f.held || head.FocusWithin()
		head.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(title)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if f.column != fullLyrics || t.IsEpisode() {
				return
			}
			size := fullLyricsSize(w, s.set.FullPlayerLyricsMove)
			s.iconButton("full-smaller", "textSmaller", locales.FloatingLyricsSmaller(), false, 18).
				Disabled(size <= settings.MinFullPlayerLyrics).OnClick(func() {
				s.moveFullLyrics(w, -settings.FullPlayerLyricsStep)
			})
			s.iconButton("full-larger", "textLarger", locales.FloatingLyricsLarger(), false, 18).
				Disabled(size >= settings.MaxFullPlayerLyrics).OnClick(func() {
				s.moveFullLyrics(w, settings.FullPlayerLyricsStep)
			})
		})
		if f.column == fullQueue {
			s.queueEntries()
			return
		}
		s.lyricsWith(lyricsOptions{full: true, large: true})
	})
}

// fullClose is the button that closes the full-screen player, at its top
// end corner.
func (s *shell) fullClose(w, fade float32) {
	pad := fullPad(w)
	// TODO(mygo 1.0): .Top(pad / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .End(pad / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key("full-close").Style(style.Position(style.Absolute), style.Top(pad/2), style.InsetEnd(pad/2), style.Opacity(fade))
	s.full.held = s.full.held || box.FocusWithin()
	box.Children(func() {
		s.iconButton("full-close-button", "close", locales.FullPlayerClose(), false, 20).OnClick(func() {
			s.closeFullPlayer()
		})
	})
}

// fullPlayerButton opens the full-screen player, on the now playing page:
// a computer's, as a phone's now playing sheet fills its screen already.
func (s *shell) fullPlayerButton(key string, size float32) {
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !onPhone && s.iconButton(key, "fullPlayer", locales.FullPlayerTitle(), false, size).Clicked() {
		s.openFullPlayer()
	}
}

// coverWithFullPlayer is the player bar's cover, size across, which cover
// builds, with the Full-screen player button over its top end corner: it
// shows while the pointer is over the cover, or it has the keyboard's
// focus, as Tab reaches it. A phone's bar has none.
func (s *shell) coverWithFullPlayer(size float32, cover func()) {
	k := &s.lk
	box := ui.Box().Key("player-art-box").Style(style.Width(size), style.Height(size), style.NoShrink(true))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := box.Hovered()
	box.Children(func() {
		cover()
		if onPhone {
			return
		}
		label := locales.FullPlayerTitle()
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Background(k.scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := s.buttonBase().Style(style.Position(style.Absolute), style.Top(4), style.InsetEnd(4), style.Width(26), style.Height(26), style.Radius(13), style.Background(k.scrim), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
		if !hovered && !b.FocusVisible() {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(0))
		}
		b.OnClick(func() {
			s.openFullPlayer()
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("fullPlayer")).Style(style.FontSize(14), style.TextColor(k.text))
		})
	})
}
