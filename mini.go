package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// miniArt is the size the mini player's artwork loads at: the tallest
	// the window grows, so that resizing it loads no other image.
	miniArt = 180
	// miniRoom is the width the mini player keeps beside its artwork: the
	// title with the window's buttons, the artists with the panels'
	// buttons, and the transport with the like, dislike and volume
	// buttons, which miniRowOf fits in it. At the size it opens at, the
	// artwork still takes the window's height, on Windows too, where the
	// frameless window's borders take 8 DIPs of it at the sides and the
	// foot.
	miniRoom = 280
	// The mini player's window at 100%: the size it opens at, scaled by
	// the zoom (miniSize), and the least it takes.
	miniWidth, miniHeight       = 420, 132
	miniMinWidth, miniMinHeight = 340, 112
)

// OpenMini opens the native interface's mini player: a small window over
// the others that shows what plays and controls it, as the web
// interface's does.
func OpenMini(a *app.App) *mygo.Window {
	registerFonts()
	s := newShell(a, a.GoPlayer())
	s.attach(mygo.NewWindow(s.miniWindow()))
	s.mini.win = nativeMini{s.win}
	// Closed with its panel open, the window keeps the player's size for
	// the next time, which opens the panel again.
	s.follow(append(s.followMiniPanel(), s.win.OnClose(func(*mygo.CloseEvent) { s.compactMini() }),
		// No frame comes while the window is minimized, to stop the picture
		// of a music video, and its web view closes with it (#685).
		s.win.OnMinimize(func() { s.update(s.idleVideo) }), s.closeVideo)...)
	s.captureMiniFromEnv()
	return s.win
}

// miniWindow is the mini player's window: a small one over the others, or
// on an iPad a window of the system's own, beside them (#913).
func (s *shell) miniWindow() mygo.WindowOptions {
	w, h, minW, minH, maxH := miniSize(s.set.MiniShape, s.set.Zoom)
	if s.set.MiniVideoWindow {
		// As the video window it was closed in (#685).
		w, h, minW, minH = miniVideoSize(s.set.Zoom)
		maxH = 0
	}
	return mygo.WindowOptions{
		// An iPad's is a window of the system's own, beside MixMusic's
		// and other apps' (#913); a computer's floats over them.
		OwnScene:    miniScene(),
		Title:       locales.MiniWindowTitle(),
		Width:       w,
		Height:      h,
		MinWidth:    minW,
		MinHeight:   minH,
		MaxHeight:   maxH,
		Frameless:   true,
		AlwaysOnTop: s.set.MiniOnTop,
		// The whole window drags it: a double click on it doesn't spread
		// it across the screen.
		DisableMaximize: true,
		BackgroundColor: hexColor(s.lk.bg),
		StateKey:        "mini",
		Content:         ui.View(s.miniView),
	}
}

// miniView builds the mini player in its shape (minishape.go). A bar is the
// artwork the height of the player, what plays with the buttons of the
// panels and the transport beside it; a strip (ministrip.go) has no
// artwork, and a card (minicard.go) leads with it. All have buttons that
// open MixMusic or close the window, and the progress along their foot,
// which seeks. The panel shows above or below the player, where the
// window grows for it (minipanel.go). Dragging it anywhere but its
// controls moves the window.
func (s *shell) miniView() {
	c := ui.Current()
	s.st = s.p.State()
	s.applyMiniZoom()
	// The mini player runs no shortcuts (#38) but the zoom's, and Escape,
	// which closes its panel: pointerKeys leaves its controls no keys.
	s.plainKeys = s.plainKeys[:0]
	s.runZoomShortcuts()
	s.followArtwork()
	c.SetTheme(&s.lk.theme)
	s.toasts()
	s.beginMini()
	s.followMiniVideo()
	s.followMiniOnTop()
	k := &s.lk
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	part, room := s.miniHeights(h)
	// As the video window (minivideo.go), it has no shape, nor a panel.
	video := s.miniVideoNow()
	shape := ""
	if video {
		s.mini.live, s.mini.height = "", h
		room = 0
	} else {
		shape = s.miniShape(w, h, part)
	}
	_, ok := s.st.Current()
	bg := k.bg
	if video {
		bg = style.RGB(0, 0, 0)
	}
	// A click in it leaves the focus where it was: the mini player runs no
	// shortcuts (#38), and Space would press the button clicked last again.
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(bg), style.TextColor(k.text), style.Font(k.body)).DragWindow().KeepFocus().DrawOver(s.notePixels)
	// The panel above the player comes after it, for Tab, as below it.
	if !s.mini.below {
		// TODO(mygo 1.0): .Reverse is an attribute now: put s.Reverse(true) in the element's Style, given a signal or a function of the state
		root.Reverse()
	}
	// Its menu, on a right click, holds the buttons the window has no
	// room for, and sets the speed of what plays.
	root.ContextMenu(s.miniMenu)
	if !video {
		s.groundOf(root, true)
	}
	root.Children(func() {
		if video {
			s.miniVideoWindow(root, w, h)
			return
		}
		seekLine := func() {
			if ok && !s.st.Live {
				// The progress reads left to right in every language: built in a
				// box over the player that the pointer passes through.
				ui.Box().Key("mini-seek-line").Direction(ui.LeftToRight).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Children(func() { s.miniSeek(w) })
			}
		}
		switch shape {
		case settings.MiniStrip:
			// TODO(mygo 1.0): .Height(part) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("mini-player").Style(style.Height(part), style.NoShrink(true)).Children(func() {
				s.miniStrip(w)
				seekLine()
			})
		case settings.MiniCard:
			// TODO(mygo 1.0): .Height(part) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("mini-player").Style(style.Height(part), style.NoShrink(true)).Children(func() {
				s.miniCard(w, part)
				seekLine()
			})
		default:
			// TODO(mygo 1.0): .Height(part) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("mini-player").Style(style.Height(part), style.NoShrink(true)).Children(func() {
				// The artwork is square, but narrower in a narrow window, which it
				// leaves the transport.
				side := min(part, max(w-miniRoom, 0))
				s.miniPicture(side, part, miniArt, part, nil)
				s.miniBody(w - side)
				seekLine()
			})
		}
		if room > 0 {
			s.miniPanel(w, room)
		}
	})
	s.miniEscape()
	s.moveMini()
	s.miniPages()
	if s.mini.win != nil {
		// What the menus of the queue's entries show and ask, as a
		// track's Track info and a new mix's name, and Save's Choose
		// playlists… (savechoose.go).
		s.questionDialog()
		s.trackInfoDialog()
		s.choosePlaylistsDialog()
		s.promptDialog()
	}
	s.overlay()
	s.followVideo()
}

// miniPicture is the picture of what plays, w wide and h high, the artwork
// loaded at px, and what over builds above it: the area of a bar and of a
// card that shows it, which shows no other image than the artwork yet,
// unless the music video that plays has its picture here (#685), which
// takes up to pic of the height, letterboxed. An h of 0 leaves it the
// height its box is given.
func (s *shell) miniPicture(w, h, px, pic float32, over func()) {
	art := ui.Box().Key("mini-art").Style(style.Width(w), style.Overflow(style.Clip))
	if h > 0 {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		art.Height(h).Shrink(0)
	} else {
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		art.Grow(1).MinHeight(0)
	}
	cur, ok := s.st.Current()
	rec, video := s.videoTrack()
	video = video && ok && w >= 1 && pic >= 1
	var b *ui.Bitmap
	if ok && !video {
		b = s.art.getLarge(s.artAt(cur.Track.Artwork, px), s.artPixels(px))
	}
	switch {
	case video:
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		art.Background(style.RGB(0, 0, 0)).AlignItems(style.Center).Justify(style.Center)
	case b == nil:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		art.Background(s.lk.surface3)
	}
	art.Children(func() {
		if video {
			s.videoSleeveIn(cur.Track, rec, w, pic, false)
		}
		if b != nil {
			img := ui.Image(b).Fit(ui.Cover)
			if h > 0 {
				// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
				img.Size(w, h)
			} else {
				// TODO(mygo 1.0): .Fill is an attribute now: put s.Width(s.Fill), s.Height(s.Fill) in the element's Style, given a signal or a function of the state
				img.Fill()
			}
		}
		if over != nil {
			over()
		}
	})
}

// miniBody is what the mini player shows beside its artwork, w wide: the
// title with the window's buttons, the artists and the time with the
// panels' buttons, and the transport.
func (s *shell) miniBody(w float32) {
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.PaddingStart(12), style.PaddingEnd(4), style.Gap(4), style.Justify(style.Center)).Padding(2, 0, miniSeekRoom-4).
		Children(func() {
			ui.Column().Style(style.MinWidth(0)).Children(func() {
				s.miniTitleRow(true)
				s.miniLineRow()
			})
			s.miniControls(w - 16)
		})
}

// miniNowPlaying is the title and the artists of what plays, or the words
// of a mini player with nothing to play, and whether something plays.
func (s *shell) miniNowPlaying() (title, line string, ok bool) {
	k := &s.lk
	cur, ok := s.st.Current()
	title, line = k.words(locales.MiniRowNothingPlaying()), locales.MiniRowPlaySomething()
	if ok {
		title, line = cur.Track.Title, names(cur.Track.Artists)
	}
	if ok && s.st.Waiting {
		line = locales.PlayerWaiting(line)
	}
	return title, line, ok
}

// miniTitleRow is the title of what plays, with the window's buttons after
// it when buttons is set.
func (s *shell) miniTitleRow(buttons bool) {
	k := &s.lk
	title, _, _ := s.miniNowPlaying()
	ui.Row().Style(style.Gap(2), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.size(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, k.size(1.25))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(k.size(1.25)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, k.size(1.25))), style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.PaddingEnd(6))
		if buttons {
			s.miniWindowButtons(26, 15)
		}
	})
}

// miniWindowButtons are the buttons that open MixMusic, keep the window on
// top and close it, size wide and high, their icons glyph high.
func (s *shell) miniWindowButtons(size, glyph float32) {
	// Both close this window once this frame is drawn: on Linux
	// the frame draws in the window's GL area, and GTK crashed
	// finishing it once the window was gone (#37).
	s.miniButton("mini-open", "mini", locales.MiniRowOpen(), false, size, glyph).OnClick(func() {
		go s.svc.System.ShowMainWindow()
	})
	// The pin lets the window go behind others (#685).
	s.miniPinButton(size, glyph)
	s.miniButton("mini-close", "close", locales.MiniRowClose(), false, size, glyph).OnClick(func() {
		go s.win.Close()
	})
}

// miniLineRow is the artists of what plays and the time, with the panels'
// buttons.
func (s *shell) miniLineRow() {
	k := &s.lk
	cur, ok := s.st.Current()
	_, line, _ := s.miniNowPlaying()
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		if ok {
			s.sourceMark(cur.Track.Source, false)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case ok && s.st.Live:
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.NoShrink(true), style.SingleLine(true))
		case ok:
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clock(s.st.Position)+" / "+clockLength(s.miniDuration())).Direction(ui.LeftToRight).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
		}
		s.miniPanelButtons()
	})
}

// miniControls are the mini player's transport, with shuffle and repeat,
// its like and dislike buttons, and its volume, in a row w wide, which
// leaves out the buttons it has no room for (miniRowOf): the mini player's
// menu holds them then.
func (s *shell) miniControls(w float32) {
	cur, ok := s.st.Current()
	skips := s.skipsShow()
	r := miniRowWith(w, ok, skips)
	s.mini.hidden = r.hidden
	// TODO(mygo 1.0): .Gap(r.groupGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(r.groupGap), style.Align(style.Center)).Children(func() {
		s.miniTransport(r, ok, skips)
		ui.Row().Children(func() {
			if r.shows(miniLike) {
				s.likeButton("mini-like", cur.Track, 16)
			}
			if r.shows(miniDislike) {
				s.dislikeButton("mini-dislike", cur.Track, 16)
			}
			s.miniVolume()
		})
	})
}

// miniTransport is the transport of the row r: shuffle, previous, the
// skips of an episode, play or pause, next and repeat, the buttons r shows.
// ok is set when something plays, skips when it is an episode.
func (s *shell) miniTransport(r miniRow, ok, skips bool) {
	// TODO(mygo 1.0): .Gap(r.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(r.gap), style.Align(style.Center)).Children(func() {
		if r.shows(miniShuffle) {
			shuffle := s.miniButton("mini-shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 28, 16)
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			shuffle.Role(ui.RoleToggleButton).Checked(s.st.Shuffle).Size(28, 32).OnClick(func() {
				s.p.ToggleShuffle()
			})
		}
		s.miniButton("mini-previous", "previous", locales.PlayerPrevious(), false, 30, 18).Style(style.Width(30), style.Height(32)).OnClick(func() {
			s.p.Previous()
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if skips && r.shows(miniSkips) && s.miniButton("mini-skip-back", s.skipIcon(false), s.skipLabel(false), false, miniSkip, 21).Style(style.Width(miniSkip), style.Height(32)).Clicked() {
			s.skip(false)
		}
		name, label := toggleOf(s.st)
		toggle := s.round("mini-toggle", name, label, true, s.st.Loading || !ok && len(s.st.Queue) == 0, 40, 18)
		if pulses(s.st) {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
			toggle.Style(ui.LiveOpacity(0.55 + 0.45*toggle.Loop("busy", 900*time.Millisecond, ui.EaseInOut)))
		}
		toggle.OnClick(func() {
			s.p.Toggle()
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if skips && r.shows(miniSkips) && s.miniButton("mini-skip-forward", s.skipIcon(true), s.skipLabel(true), false, miniSkip, 21).Style(style.Width(miniSkip), style.Height(32)).Clicked() {
			s.skip(true)
		}
		s.miniButton("mini-next", "next", locales.PlayerNext(), false, 30, 18).Style(style.Width(30), style.Height(32)).OnClick(func() {
			s.p.Next()
		})
		if r.shows(miniRepeat) {
			name, label := repeatOf(s.st.Repeat)
			s.miniButton("mini-repeat", name, label, s.st.Repeat != player.RepeatOff, 28, 16).Style(style.Width(28), style.Height(32)).OnClick(func() {
				s.p.CycleRepeat()
			})
		}
	})
}

// miniButton is an iconButton of the mini player, size wide and high, its
// icon glyph high.
func (s *shell) miniButton(key, name, label string, on bool, size, glyph float32) ui.Element {
	// TODO(mygo 1.0): .Radius(s.lk.round(size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return s.iconButton(key, name, label, on, glyph).Style(style.Width(size), style.Height(size), style.Radius(s.lk.round(size)))
}

// repeatOf is the icon and the label of the repeat button, which tell
// what it repeats.
func repeatOf(r player.Repeat) (name, label string) {
	switch r {
	case player.RepeatAll:
		return "repeat", locales.PlayerRepeatAll()
	case player.RepeatOne:
		return "repeatOne", locales.PlayerRepeatOne()
	}
	return "repeat", locales.PlayerRepeatOff()
}

// miniDuration is the length of the track playing: the engine's, or the
// catalog's until the engine knows.
func (s *shell) miniDuration() time.Duration {
	if s.st.Duration > 0 {
		return s.st.Duration
	}
	if cur, ok := s.st.Current(); ok {
		return ms(cur.Track.DurationMs)
	}
	return 0
}

// applyMiniZoom zooms the mini player by the zoom chosen, and its window
// with it, so that it looks as at 100%, only larger or smaller. A change
// made in the mini player is read out rather than told in a toast, which
// would cover its controls: the window growing or shrinking shows it. The
// main window, which hears of it, doesn't toast it either (miniChose).
func (s *shell) applyMiniZoom() {
	c := ui.Current()
	z, was := s.set.Zoom, s.zoom
	s.zoom = z
	c.SetZoom(float32(z))
	if s.zoomToast {
		s.zoomToast = false
		c.Announce(locales.MenuZoomTitle(percent(z)))
	}
	if z == was || s.win == nil {
		return
	}
	// As it opens, the window has the size its last run left, which suits
	// the zoom that run ended at, or its size at this zoom when it keeps
	// none (OpenMini): scaled from that zoom, it suits this one (#717).
	from := was
	if from == 0 {
		from = s.set.MiniZoom
	}
	// After the frame, as closing it is (#37), and in turn with the moves
	// of the panel's window, which read its size.
	win := s.win
	mygo.App.WhenReady(func() {
		if s.miniVideoNow() {
			fitMiniVideo(win, from, z)
			return
		}
		// A window with a panel is sized for the panel's limits; its player's
		// size is what fits a shape.
		shape := ""
		if s.mini.shown == "" {
			shape = s.miniShapeNow()
		}
		fitMini(win, from, z, s.miniLimits(), shape)
	})
	s.keepMiniZoom(z)
}

// keepMiniZoom keeps the zoom z the mini player's window is now sized
// for, which the size the window keeps for its next run suits (#717).
func (s *shell) keepMiniZoom(z float64) {
	if s.set.MiniZoom != z {
		s.set.MiniZoom = z
		s.save()
	}
}

// miniSize is the size of the mini player's window at the zoom z, in the
// shape, which it opens at when it keeps no size of its own, as the first
// time it opens (#717), and its least and largest, which hold for every
// shape: a drag of its edge may reach another (#608), and the largest height
// is none.
func miniSize(shape string, z float64) (w, h, minW, minH, maxH int) {
	if z <= 0 {
		z = 1
	}
	scale := func(n float32) int { return int(float64(n)*z + 0.5) }
	sw, sh := miniShapeSize(shape)
	return scale(sw), scale(sh), scale(miniStripMinWidth), scale(miniStripMinHeight), 0
}

// fitMini sizes the mini player's window for the zoom z, from the zoom
// was its size suits, 0 for one not known: it keeps the size then, but
// for its least and largest. Those heights are lim's, at 100%. A size that
// doesn't fit the shape, "" for any, as one the window kept in another
// shape, becomes the size that shape kept, or opens at (#608).
func fitMini(win *mygo.Window, was, z float64, lim miniLimit, shape string) {
	scale := func(n float32) int { return int(float64(n)*z + 0.5) }
	win.SetMinimumSize(scale(miniStripMinWidth), scale(lim.min))
	win.SetMaximumSize(0, scale(lim.max))
	w, h := win.ContentSize()
	if was > 0 {
		w, h = int(float64(w)*z/was+0.5), int(float64(h)*z/was+0.5)
	}
	w = max(w, scale(miniStripMinWidth))
	h = max(h, scale(lim.min))
	if lim.max > 0 {
		h = min(h, scale(lim.max))
	}
	if shape != "" {
		w, h = fitShape(shape, w, h, z)
	}
	if cw, ch := win.ContentSize(); cw != w || ch != h {
		win.SetContentSize(w, h)
	}
}

// fitShape is the size w by h DIPs of a player at the zoom z in the shape:
// itself where it fits, else the size the shape kept, or opens at, snapped
// to it.
func fitShape(shape string, w, h int, z float64) (int, int) {
	w100, h100 := float32(float64(w)/z), float32(float64(h)/z)
	if miniFits(shape, w100, h100) {
		return w, h
	}
	if kw, kh, ok := keptMiniSize(shape); ok {
		w100, h100 = kw, kh
	} else {
		w100, h100 = miniShapeSize(shape)
	}
	w100, h100 = miniSnap(shape, w100, h100)
	return int(float64(w100)*z + 0.5), int(float64(h100)*z + 0.5)
}
