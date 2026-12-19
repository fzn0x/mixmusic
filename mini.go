package main

import (
	"time"

	"github.com/egoist/mygo"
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
func (s *shell) miniView(c *ui.Context) {
	s.st = s.p.State()
	s.seekFrame(c)
	s.applyMiniZoom(c)
	// The mini player runs no shortcuts (#38) but the zoom's, and Escape,
	// which closes its panel: pointerKeys leaves its controls no keys.
	s.plainKeys = s.plainKeys[:0]
	s.runZoomShortcuts(c)
	s.followArtwork()
	c.SetTheme(&s.lk.theme)
	s.toasts(c)
	s.beginMini(c)
	s.followMiniVideo(c)
	s.followMiniOnTop()
	k := &s.lk
	w, h := c.Size()
	part, room := s.miniHeights(h)
	// As the video window (minivideo.go), it has no shape, nor a panel.
	video := s.miniVideoNow()
	shape := ""
	if video {
		s.mini.live, s.mini.height = "", h
		room = 0
	} else {
		shape = s.miniShape(c, w, h, part)
	}
	_, ok := s.st.Current()
	bg := k.bg
	if video {
		bg = ui.RGB(0, 0, 0)
	}
	// A click in it leaves the focus where it was: the mini player runs no
	// shortcuts (#38), and Space would press the button clicked last again.
	root := ui.Column(c).Fill().Background(bg).TextColor(k.text).Font(k.body).DragWindow().KeepFocus().DrawOver(s.notePixels)
	// The panel above the player comes after it, for Tab, as below it.
	if !s.mini.below {
		root.Reverse()
	}
	// Its menu, on a right click, holds the buttons the window has no
	// room for, and sets the speed of what plays.
	root.ContextMenu(s.miniMenu)
	if !video {
		s.groundOf(c, root, true)
	}
	root.Children(func() {
		if video {
			s.miniVideoWindow(c, root, w, h)
			return
		}
		seekLine := func() {
			if ok && !s.st.Live {
				// The progress reads left to right in every language: built in a
				// box over the player that the pointer passes through.
				ui.Box(c.Key("mini-seek-line")).Direction(ui.LeftToRight).Absolute().Fill().PassThrough().Children(func() { s.miniSeek(c, w) })
			}
		}
		switch shape {
		case settings.MiniStrip:
			ui.Row(c.Key("mini-player")).Height(part).Shrink(0).Children(func() {
				s.miniStrip(c, w)
				seekLine()
			})
		case settings.MiniCard:
			ui.Column(c.Key("mini-player")).Height(part).Shrink(0).Children(func() {
				s.miniCard(c, w, part)
				seekLine()
			})
		default:
			ui.Row(c.Key("mini-player")).Height(part).Shrink(0).Children(func() {
				// The artwork is square, but narrower in a narrow window, which it
				// leaves the transport.
				side := min(part, max(w-miniRoom, 0))
				s.miniPicture(c, side, part, miniArt, part, nil)
				s.miniBody(c, w-side)
				seekLine()
			})
		}
		if room > 0 {
			s.miniPanel(c, w, room)
		}
	})
	s.miniEscape(c)
	s.moveMini(c)
	s.miniPages()
	if s.mini.win != nil {
		// What the menus of the queue's entries show and ask, as a
		// track's Track info and a new mix's name, and Save's Choose
		// playlists… (savechoose.go).
		s.questionDialog(c)
		s.trackInfoDialog(c)
		s.choosePlaylistsDialog(c)
		s.promptDialog(c)
	}
	s.overlay(c)
	s.followVideo()
}

// miniPicture is the picture of what plays, w wide and h high, the artwork
// loaded at px, and what over builds above it: the area of a bar and of a
// card that shows it, which shows no other image than the artwork yet,
// unless the music video that plays has its picture here (#685), which
// takes up to pic of the height, letterboxed. An h of 0 leaves it the
// height its box is given.
func (s *shell) miniPicture(c *ui.Context, w, h, px, pic float32, over func()) {
	art := ui.Box(c.Key("mini-art")).Width(w).Clip()
	if h > 0 {
		art.Height(h).Shrink(0)
	} else {
		art.Grow(1).MinHeight(0)
	}
	cur, ok := s.st.Current()
	rec, video := s.videoTrack()
	video = video && ok && w >= 1 && pic >= 1
	var b *ui.Bitmap
	if ok && !video {
		b = s.art.getLarge(c, s.artAt(cur.Track.Artwork, px), s.artPixels(px))
	}
	switch {
	case video:
		art.Background(ui.RGB(0, 0, 0)).AlignItems(ui.Center).Justify(ui.Center)
	case b == nil:
		art.Background(s.lk.surface3)
	}
	art.Children(func() {
		if video {
			s.videoSleeveIn(c, cur.Track, rec, w, pic, false)
		}
		if b != nil {
			img := ui.Image(c, b).Fit(ui.Cover)
			if h > 0 {
				img.Size(w, h)
			} else {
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
func (s *shell) miniBody(c *ui.Context, w float32) {
	ui.Column(c).Grow(1).MinWidth(0).Padding(2, 0, miniSeekRoom-4).PaddingStart(12).PaddingEnd(4).
		Gap(4).Justify(ui.Center).Children(func() {
		ui.Column(c).MinWidth(0).Children(func() {
			s.miniTitleRow(c, true)
			s.miniLineRow(c)
		})
		s.miniControls(c, w-16)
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
func (s *shell) miniTitleRow(c *ui.Context, buttons bool) {
	k := &s.lk
	title, _, _ := s.miniNowPlaying()
	ui.Row(c).Gap(2).AlignItems(ui.Center).MinWidth(0).Children(func() {
		ui.Text(c, title).FontSize(k.size(1.25)).FontWeight(k.titleWeight()).Font(k.display).
			LetterSpacing(k.tracking(-0.02, k.size(1.25))).SingleLine().Grow(1).MinWidth(0).PaddingEnd(6)
		if buttons {
			s.miniWindowButtons(c, 26, 15)
		}
	})
}

// miniWindowButtons are the buttons that open MixMusic, keep the window on
// top and close it, size wide and high, their icons glyph high.
func (s *shell) miniWindowButtons(c *ui.Context, size, glyph float32) {
	// Both close this window once this frame is drawn: on Linux
	// the frame draws in the window's GL area, and GTK crashed
	// finishing it once the window was gone (#37).
	if s.miniButton(c, "mini-open", "mini", locales.MiniRowOpen(), false, size, glyph).Clicked() {
		go s.svc.System.ShowMainWindow()
	}
	// The pin lets the window go behind others (#685).
	s.miniPinButton(c, size, glyph)
	if s.miniButton(c, "mini-close", "close", locales.MiniRowClose(), false, size, glyph).Clicked() {
		go s.win.Close()
	}
}

// miniLineRow is the artists of what plays and the time, with the panels'
// buttons.
func (s *shell) miniLineRow(c *ui.Context) {
	k := &s.lk
	cur, ok := s.st.Current()
	_, line, _ := s.miniNowPlaying()
	ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
		if ok {
			s.sourceMark(c, cur.Track.Source, false)
		}
		ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().Grow(1).MinWidth(0)
		switch {
		case ok && s.st.Live:
			ui.Text(c, k.sentence(locales.PlayerLive())).FontSize(k.captionSize()).TextColor(k.accent).Shrink(0).SingleLine()
		case ok:
			ui.Text(c, clock(s.st.Position)+" / "+clockLength(s.miniDuration())).Direction(ui.LeftToRight).FontSize(k.captionSize()).
				TextColor(k.muted).FontFeatures("tnum").Shrink(0).SingleLine()
		}
		s.miniPanelButtons(c)
	})
}

// miniControls are the mini player's transport, with shuffle and repeat,
// its like and dislike buttons, and its volume, in a row w wide, which
// leaves out the buttons it has no room for (miniRowOf): the mini player's
// menu holds them then.
func (s *shell) miniControls(c *ui.Context, w float32) {
	cur, ok := s.st.Current()
	skips := s.skipsShow()
	r := miniRowWith(w, ok, skips)
	s.mini.hidden = r.hidden
	ui.Row(c).Gap(r.groupGap).AlignItems(ui.Center).Children(func() {
		s.miniTransport(c, r, ok, skips)
		ui.Row(c).Children(func() {
			if r.shows(miniLike) {
				s.likeButton(c, "mini-like", cur.Track, 16)
			}
			if r.shows(miniDislike) {
				s.dislikeButton(c, "mini-dislike", cur.Track, 16)
			}
			s.miniVolume(c)
		})
	})
}

// miniTransport is the transport of the row r: shuffle, previous, the
// skips of an episode, play or pause, next and repeat, the buttons r shows.
// ok is set when something plays, skips when it is an episode.
func (s *shell) miniTransport(c *ui.Context, r miniRow, ok, skips bool) {
	ui.Row(c).Direction(ui.LeftToRight).Gap(r.gap).AlignItems(ui.Center).Children(func() {
		if r.shows(miniShuffle) {
			shuffle := s.miniButton(c, "mini-shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 28, 16)
			if shuffle.Role(ui.RoleToggleButton).Checked(s.st.Shuffle).Size(28, 32).Clicked() {
				s.p.ToggleShuffle()
			}
		}
		if s.miniButton(c, "mini-previous", "previous", locales.PlayerPrevious(), false, 30, 18).Size(30, 32).Clicked() {
			s.p.Previous()
		}
		if skips && r.shows(miniSkips) && s.miniButton(c, "mini-skip-back", s.skipIcon(false), s.skipLabel(false), false, miniSkip, 21).Size(miniSkip, 32).Clicked() {
			s.skip(false)
		}
		name, label := toggleOf(s.st)
		toggle := s.round(c, "mini-toggle", name, label, true, s.st.Loading || !ok && len(s.st.Queue) == 0, 40, 18)
		if pulses(s.st) {
			toggle.Opacity(0.55 + 0.45*toggle.Loop("busy", 900*time.Millisecond, ui.EaseInOut))
		}
		if toggle.Clicked() {
			s.p.Toggle()
		}
		if skips && r.shows(miniSkips) && s.miniButton(c, "mini-skip-forward", s.skipIcon(true), s.skipLabel(true), false, miniSkip, 21).Size(miniSkip, 32).Clicked() {
			s.skip(true)
		}
		if s.miniButton(c, "mini-next", "next", locales.PlayerNext(), false, 30, 18).Size(30, 32).Clicked() {
			s.p.Next()
		}
		if r.shows(miniRepeat) {
			name, label := repeatOf(s.st.Repeat)
			if s.miniButton(c, "mini-repeat", name, label, s.st.Repeat != player.RepeatOff, 28, 16).Size(28, 32).Clicked() {
				s.p.CycleRepeat()
			}
		}
	})
}

// miniButton is an iconButton of the mini player, size wide and high, its
// icon glyph high.
func (s *shell) miniButton(c *ui.Context, key, name, label string, on bool, size, glyph float32) ui.Element {
	return s.iconButton(c, key, name, label, on, glyph).Size(size, size).Radius(s.lk.round(size))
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
func (s *shell) applyMiniZoom(c *ui.Context) {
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
