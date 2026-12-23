package main

// The mini player's video (#685): with Video in the mini player on in
// Settings › On the desktop, and Show the video of music videos with it,
// the cover of the bar and of the card plays the picture of a music video,
// muted and in time with the sound, as the now playing page's does; the
// strip has no cover and shows none. A Video button turns the mini player
// into a video window, a mode of its own beside the shapes (minishape.go):
// the picture fills it at its own shape, it is resized freely, and keeps
// its own size and place (miniplaces.go). Its title, transport, progress
// and buttons show over the picture while the pointer is over the window
// or a control has the focus. A pin beside the close button lets the mini
// player and its video window go behind other windows.
//
// One window plays the picture at a time: the main window shows none
// while the mini player is open, and the stream scheme serves the page of
// the window that shows it (internal/app/video.go).

import (
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

const (
	// The video window at 100%: the size it opens at the first time, and
	// the least it takes. Its height has no largest.
	miniVideoWidth, miniVideoHeight       = 512, 288
	miniVideoMinWidth, miniVideoMinHeight = 256, 144
	// miniVideoBar is the height the controls at the video window's foot
	// take, the transport and the progress: the line sung over the picture
	// rises above it, so that showing them moves nothing.
	miniVideoBar = 58
	// miniVideoFade is how long the controls take to show or to hide.
	miniVideoFade = 150 * time.Millisecond
)

func init() { addSettings(desktopRows, 12, (*shell).miniVideoRow) }

// miniVideoRow is Settings › On the desktop's switch for the mini
// player's video. It needs the picture of music videos, as the row above
// it in Playback › Music videos shows.
func (s *shell) miniVideoRow() {
	if !hasMini() {
		return
	}
	title, about := locales.DesktopSettingsMiniVideoTitle(), locales.DesktopSettingsMiniVideoAbout()
	problem := s.videoProblem()
	if problem != "" {
		about = problem
	}
	s.row(title, about, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.MiniVideo).Label(title).Disabled(problem != "" || !s.set.MusicVideos).Changed() {
			s.save()
		}
	}, "mini player video window music video picture")
}

// isMini reports whether this is the mini player's shell, which has its own
// window.
func (s *shell) isMini() bool { return s.mini.win != nil }

// miniVideoNow reports whether the mini player is a video window: what its
// window is, once it began, and what the settings kept as it opens.
func (s *shell) miniVideoNow() bool {
	if m := &s.mini; m.begun {
		return m.video
	}
	return s.set.MiniVideoWindow
}

// miniVideoOn reports whether the mini player may show the picture of music
// videos: its own setting and the music videos' on, and a web view to show
// it.
func (s *shell) miniVideoOn() bool {
	return s.set.MiniVideo && s.set.MusicVideos && s.videoProblem() == ""
}

// miniVideoWanted reports whether the settings want the mini player to be a
// video window.
func (s *shell) miniVideoWanted() bool { return s.miniVideoOn() && s.set.MiniVideoWindow }

// miniVideoShows reports whether the mini player has a Video button: where
// its picture can show, while a music video plays, or while it is the video
// window, which the button turns back.
func (s *shell) miniVideoShows() bool {
	return s.miniVideoOn() && (s.miniVideoNow() || hasPicture(s.st))
}

// toggleMiniVideo turns the mini player into the video window, or back
// into the shape it had: its window takes it on at its next frame
// (followMiniVideo).
func (s *shell) toggleMiniVideo() {
	s.set.MiniVideoWindow = !s.set.MiniVideoWindow
	s.save()
}

// miniVideoButton is the Video button, size wide and high, its icon glyph
// high, in the mini player's rows and in the video window's.
func (s *shell) miniVideoButton(size, glyph float32) {
	if !s.miniVideoShows() {
		return
	}
	on := s.miniVideoNow()
	b := s.miniButton("mini-video", "video", locales.MiniVideoButton(), on, size, glyph)
	b.Role(ui.RoleToggleButton).Checked(on).OnClick(func() {
		s.toggleMiniVideo()
	})
}

// miniVideoItems are the mini player's menu's Video item, which a strip has
// no button for.
func (s *shell) miniVideoItems(m *ui.Menu) {
	if !s.miniVideoShows() {
		return
	}
	m.Item(locales.MiniVideoButton()).Checked(s.miniVideoNow()).OnClick(func() {
		s.toggleMiniVideo()
	})
}

// miniPinButton is the pin beside the close button: Keep on top, which
// lets the mini player and its video window go behind other windows, and
// is remembered. On an iPad the window is the system's own, which has no
// such thing, and Wayland ignores it for a window like this one, so the pin
// is left out there as Keep on top is.
func (s *shell) miniPinButton(size, glyph float32) {
	if miniScene() || !miniCanStayOnTop() {
		return
	}
	on := s.set.MiniOnTop
	b := s.miniButton("mini-pin", "pin", locales.KeepOnTopTitle(), on, size, glyph)
	// TODO(mygo 1.0): this handler changes s.set.MiniOnTop, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.Role(ui.RoleToggleButton).Checked(on).OnClick(func() {
		s.set.MiniOnTop = !on
		s.save()
	})
}

// miniCanStayOnTop tells whether the desktop lets the mini player stay above
// the other windows: Wayland doesn't for an ordinary window. Tests replace it.
var miniCanStayOnTop = func() bool { return !miniWayland(runtime.GOOS, os.Getenv) }

// miniWayland tells whether goos and the session's environment are a Wayland
// desktop the window is on: a Wayland session, unless GDK_BACKEND puts it on
// XWayland, which honours keep-above. GDK_BACKEND is a list GTK tries in
// order, as x11,wayland: it takes the first that opens, and X11 opens
// only with a DISPLAY to open, else GTK goes on to Wayland.
func miniWayland(goos string, env func(string) string) bool {
	first, rest, list := strings.Cut(env("GDK_BACKEND"), ",")
	onX11 := strings.TrimSpace(first) == "x11" && (env("DISPLAY") != "" || !list || strings.TrimSpace(rest) == "")
	if goos != "linux" || onX11 {
		return false
	}
	return env("XDG_SESSION_TYPE") == "wayland" || env("WAYLAND_DISPLAY") != ""
}

// followMiniOnTop has the window keep above the others, or go behind them,
// as the settings say, wherever they changed. The window does it once the
// frame is drawn, as closing it does (#37).
func (s *shell) followMiniOnTop() {
	m := &s.mini
	if m.win == nil || !m.begun || s.set.MiniOnTop == m.onTop {
		return
	}
	m.onTop = s.set.MiniOnTop
	win, on := s.win, m.onTop
	m.win.later(func() { keepAbove(win, on) })
}

// miniVideoSize is the video window's size at the zoom z, which it opens
// at when it keeps none of its own, and its least.
func miniVideoSize(z float64) (w, h, minW, minH int) {
	if z <= 0 {
		z = 1
	}
	scale := func(n float32) int { return int(float64(n)*z + 0.5) }
	return scale(miniVideoWidth), scale(miniVideoHeight), scale(miniVideoMinWidth), scale(miniVideoMinHeight)
}

// fitMiniVideo sizes the video window for the zoom z, from the zoom was its
// size suits, 0 for one not known: it keeps the size then, but for its
// least.
func fitMiniVideo(win *mygo.Window, was, z float64) {
	_, _, minW, minH := miniVideoSize(z)
	win.SetMinimumSize(minW, minH)
	win.SetMaximumSize(0, 0)
	w, h := win.ContentSize()
	if was > 0 {
		w, h = int(float64(w)*z/was+0.5), int(float64(h)*z/was+0.5)
	}
	w, h = max(w, minW), max(h, minH)
	if cw, ch := win.ContentSize(); cw != w || ch != h {
		win.SetContentSize(w, h)
	}
}

// followMiniVideo has the window become the video window, or the mini
// player again, as the settings say, wherever they changed: the Video
// button, the setting of the mini player's video, or the picture of music
// videos being turned off.
func (s *shell) followMiniVideo() {
	m := &s.mini
	if m.win == nil || !m.begun {
		return
	}
	if m.reopen && !m.video {
		m.reopen = false
		s.openKeptMini()
	}
	if want := s.miniVideoWanted(); want != m.video {
		s.switchMiniVideo(want)
	}
}

// switchMiniVideo turns the window into the video window, when on, or back
// into the mini player, once this frame is drawn. Each keeps its own place:
// the window leaves where it was as it turns, and takes the place and size
// the other kept, or its own default size where it stands. A panel of the
// player closes as the window turns; the settings keep it, and the player
// opens it again.
func (s *shell) switchMiniVideo(on bool) {
	m := &s.mini
	m.video = on
	m.sized = [2]float32{}
	m.win.later(func() {
		z := float64(s.zoomOf())
		r := m.win.content()
		if m.move != nil {
			r = m.move.placed
			m.move = nil
		}
		var g mygo.Rectangle
		if on {
			// The player's place, without its panel.
			if m.shown != "" {
				r = shrunkFrom(r, int(math.Round(float64(m.part)*z)), m.below)
			}
			keepMiniPlace(miniPlaceKey, r, z)
			m.panel, m.shown = "", ""
			w, h, _, _ := miniVideoSize(z)
			g = mygo.Rectangle{X: r.X, Y: r.Y, Width: w, Height: h}
			if kept, ok := keptMiniPlace(miniVideoKey, z); ok {
				g = kept
			}
		} else {
			keepMiniPlace(miniVideoKey, r, z)
			shape := cleanShape(s.set.MiniShape)
			w, h := miniShapeSize(shape)
			if kw, kh, ok := keptMiniSize(shape); ok {
				w, h = miniSnap(shape, kw, kh)
			}
			g = mygo.Rectangle{X: r.X, Y: r.Y, Width: int(math.Round(float64(w) * z)), Height: int(math.Round(float64(h) * z))}
			if kept, ok := keptMiniPlace(miniPlaceKey, z); ok {
				g.X, g.Y = kept.X, kept.Y
			}
			m.shape = shape
		}
		g = intoWork(g, m.win.workArea(g))
		s.limitMini()
		m.win.place(g)
		// The player's next frame opens the panel the settings keep.
		m.reopen = !on
		m.win.invalidate()
	})
}

// miniVideoWindow is the mini player as the video window, w wide and h
// high, in the root that holds it: the picture fills the window at its own
// shape, and the controls show over it while the pointer is over the
// window or a control has the focus, or while nothing plays.
func (s *shell) miniVideoWindow(root ui.Element, w, h float32) {
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	shown := !ok || root.Hovered() || root.FocusWithin()
	s.mini.controls = shown
	s.video.lift = miniVideoBar
	ui.Box().Key("mini-video-stage").Style(style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
		if !ok || w < 1 || h < 1 {
			return
		}
		if rec, video := s.videoTrack(); video {
			s.videoSleeveIn(cur.Track, rec, w, h, false)
			return
		}
		// A song, or a picture that can't play: its cover, whole.
		side, _ := videoFit(1, w, h)
		s.videoCover(cur.Track.Artwork, side, side)
	})
	s.miniVideoControls(w, h, shown)
}

// miniVideoControls are the video window's title and buttons along its top,
// and its transport and progress along its foot, over the picture, on a
// shade of the window's own colour that keeps them in sight, faded in
// while shown.
func (s *shell) miniVideoControls(w, h float32, shown bool) {
	k := &s.lk
	_, ok := s.st.Current()
	title, line, _ := s.miniNowPlaying()
	target := float32(0)
	if shown {
		target = 1
	}
	shade := withAlpha(k.bg, 0.9)
	clear := withAlpha(k.bg, 0)
	over := ui.Box().Key("mini-video-controls").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(w), style.Height(h)).PassThrough(true)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	over.Style(ui.LiveOpacity(over.Animate("shown", target, miniVideoFade)))
	over.Children(func() {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		top := ui.Row().Key("mini-video-top").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(w), style.PaddingStart(12), style.Gap(4), style.Align(style.Center)).Padding(6, 4, 14).
			PassThrough(true)
		top.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: shade, To: clear, Angle: 180}, 0)
		})
		top.Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.size(1.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(k.size(1.1)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true), style.MinWidth(0))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			})
			s.miniVideoButton(26, 15)
			s.miniWindowButtons(26, 15)
		})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		bottom := ui.Column().Key("mini-video-bottom").Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(w), style.Align(style.Center)).Padding(16, 8, miniSeekRoom+2).
			PassThrough(true)
		bottom.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: clear, To: shade, Angle: 180}, 0)
		})
		bottom.Children(func() { s.miniControls(w - 16) })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ok && !s.st.Live {
			ui.Box().Key("mini-seek-line").Direction(ui.LeftToRight).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Children(func() { s.miniSeek(w) })
		}
	})
}
