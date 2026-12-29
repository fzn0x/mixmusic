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
	"slices"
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
	// control has the keyboard's focus.
	moved      time.Time
	woke, keys bool
	px, py     float32
	held       bool
	// holders are the controls that keep it shown while the keyboard's focus
	// is in them (fullHold).
	holders []ui.Element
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
		s.tell(notice(locales.CmdPlayFirst()))
		return
	}
	if s.stageOpen().Peek() {
		s.stageOpen().Set(false)
		s.setFullColumn(fullLyrics)
	}
	f.open, f.path = true, s.router.Location()
	s.fullSig().Set(true)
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
	s.fullSig().Set(false)
	if s.main {
		fullPlayerShows.Store(false)
	}
	s.letSleep()
	if f.asked {
		// Out of full screen from now on, as the shell sees it: a player
		// opened again before the window tells it left asks for full
		// screen again, and isn't closed by that leave (fullScreenChanged).
		f.asked, s.screen.on = false, false
		s.screenSig().Set(false)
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

// fullOpen reports whether the full-screen player is open: read in a
// binding, it follows it.
func (s *shell) fullOpen() bool { return s.fullSig().Get() }

// fullPlayerShown tells whether the full-screen player shows: while it's
// open. It closes, and lets the display sleep, as nothing plays or the page
// it opened over goes (keepFullPlayer).
func (s *shell) fullPlayerShown() bool { return s.fullSig().Get() }

// keepFullPlayer closes the full-screen player once nothing plays, or the
// page it opened over is not the one shown, and keeps the display awake
// while it shows and music plays, and the window shows.
func (s *shell) keepFullPlayer() {
	c := ui.Current()
	f := &s.full
	hidden := c.WindowHidden()
	ui.Watch(func() bool {
		if !s.fullSig().Get() {
			return false
		}
		_, ok := s.play.Get().Current()
		return !ok || s.router.Location() != f.path
	}, func(gone, _ bool) {
		if gone {
			s.closeFullPlayer()
		}
	})
	ui.Watch(func() bool { return s.fullSig().Get() && s.play.Get().Playing && !hidden.Get() }, func(awake, _ bool) {
		if !awake {
			s.letSleep()
		} else if f.awake == nil {
			f.awake = keepDisplayAwake(locales.FullPlayerAwake())
		}
	})
}

// setFullColumn sets what the full-screen player's column shows.
func (s *shell) setFullColumn(col fullColumn) {
	s.full.column = col
	s.fullColumnSig().Set(int(col))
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
// cover, a title of two lines and the badges of the quality among them.
func (s *shell) fullControlsRoom() float32 { return 2.6*s.lk.headSize(1.75) + 184 }

// fullKey is what the full-screen player's parts are made of, and made
// again as it changes: the window's size, what its column shows, the song
// and whether it has a picture, and the height of the names and controls
// over a music video, which the lyrics on it rise above.
type fullKey struct {
	w, h, foot float32
	column     fullColumn
	video      bool
	// rec is the recording whose picture shows, if one does.
	rec   string
	entry entryNow
}

// fullHold has the full-screen player's controls el keep them shown while
// the keyboard's focus is in it.
func (s *shell) fullHold(el ui.Element) {
	f := &s.full
	f.holders = append(slices.DeleteFunc(f.holders, func(x ui.Element) bool { return !x.Valid() }), el)
	ui.Current().Post(func() { s.fullHoldSig().Set(s.fullHoldSig().Peek() + 1) })
}

// fullPlayer builds the full-screen player over the window's whole box.
// The box takes the keyboard's focus as it opens, and as the user clicks
// what is nothing to press, so that it sees the keys pressed; a focused
// box does nothing with Space, which plays and pauses.
func (s *shell) fullPlayer() {
	c := ui.Current()
	f := &s.full
	size := c.Size()
	root := ui.Box().Key("full-player").Style(style.Width(func() float32 { return size.Get().Width }), style.Height(func() float32 { return size.Get().Height }), style.NoShrink(true)).
		Label(locales.FullPlayerTitle()).Focusable().FocusRing(false).AutoFocus()
	s.lyricsView.full.rest = root
	// The pointer moving over it, a press or a key wake the controls, which
	// fade once nothing woke them for fullIdle while music plays, unless a
	// control the keys moved to has the keyboard's focus.
	quiet, keys := ui.NewSignal(false), ui.NewSignal(false)
	held := ui.NewMemo(func() bool {
		s.fullHoldSig().Get()
		any := false
		for _, e := range f.holders {
			if e.Valid() && e.FocusWithin() {
				any = true
			}
		}
		return any
	})
	ui.Watch(held.Get, func(v, _ bool) { f.held = v })
	idle := ui.NewMemo(func() bool { return s.play.Get().Playing && quiet.Get() && !(keys.Get() && held.Get()) })
	var cancel func()
	wake := func(byKey bool) {
		if cancel != nil {
			cancel()
		}
		quiet.Set(false)
		keys.Set(byKey)
		cancel = c.After(fullIdle, func() { quiet.Set(true) })
	}
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
		f.holders = nil
	})
	c.Post(func() { wake(false) })
	root.OnPointerMove(func(x, y float32) {
		if x != f.px || y != f.py {
			f.px, f.py = x, y
			wake(false)
		}
	})
	root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown:
			wake(true)
		case ui.InputPointerDown:
			wake(false)
		}
	})
	fade := ui.AnimateTo(func() float32 { return pick(idle.Get(), float32(fullDim), 1) }, ui.Animation{Duration: pick(ui.Untrack(c.Preferences).ReduceMotion, time.Millisecond, fullFade)})
	foot := ui.NewSignal(float32(0))
	key := func() fullKey {
		s.play.Get()
		s.prefs.Get()
		sz := size.Get()
		rec, video := s.videoTrack()
		return fullKey{rec: rec.ID, w: sz.Width, h: sz.Height, foot: foot.Get(), column: fullColumn(s.fullColumnSig().Get()), video: video, entry: s.curEntry.Get()}
	}
	root.Children(func() {
		ui.DynamicOn(key, func(k fullKey) {
			cur, ok := s.st.Current()
			if !ok {
				return
			}
			t := cur.Track
			rec := ui.Untrack(func() media.Track { rec, _ := s.videoTrack(); return rec })
			switch {
			case k.column == fullNone && k.video:
				s.fullOverVideo(t, rec, k.w, k.h, k.foot, foot, fade)
			case k.column == fullNone:
				s.fullAlone(t, k.w, k.h, fade.Get)
			default:
				s.fullBeside(t, k.w, k.h, fade.Get)
			}
			s.fullClose(k.w, fade.Get)
			ui.Show(idle.Get, func() { s.fullHidePointer(k.w, k.h, wake) })
		})
	})
}

// fullHidePointer hides the pointer over the whole of the full-screen
// player, the lyrics, the buttons and the picture of a music video
// included, which set a pointer of their own. The first turn of the wheel
// or press wakes the controls, as a move does, and goes no further.
func (s *shell) fullHidePointer(w, h float32, wake func(byKey bool)) {
	ui.Box().Key("full-idle").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(w), style.Height(h), style.Cursor(style.CursorNone)).OnScroll(func(ui.ScrollEvent) bool {
		wake(false)
		return true
	})
}

// fullArt is what the full-screen player shows of t: the picture of its
// music video, as large as fits a box of boxW × boxH, its stream picked for
// the screen (videoPixels), or its cover, its moving cover or its album's
// clip, in the largest square that fits, as the now playing page's sleeve.
func (s *shell) fullArt(t media.Track, boxW, boxH float32) {
	s.island(func() {
		if rec, ok := s.videoTrack(); ok {
			s.videoSleeveIn(t, rec, boxW, boxH, true)
			return
		}
		s.sleeve(t, min(boxW, boxH))
	})
}

// fullAlone lays the full-screen player out with no column: the cover in
// the middle, the names and the controls under it.
func (s *shell) fullAlone(t media.Track, w, h float32, fade func() float32) {
	pad := fullPad(w)
	art := max(min(h-3*pad-s.fullControlsRoom(), w-2*pad), 120)
	ui.Column().Style(style.Width(w), style.Height(h), style.Padding(pad), style.Gap(pad/2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		s.fullArt(t, w-2*pad, art)
		s.fullControls(t, min(w-2*pad, 760), fade)
	})
}

// fullBeside lays the full-screen player out with its column at the end:
// the cover, the names and the controls in the room left beside it.
func (s *shell) fullBeside(t media.Track, w, h float32, fade func() float32) {
	pad := fullPad(w)
	column := min(max(0.4*w, 340), 820)
	left := max(w-column-3*pad, 240)
	art := max(min(h-3*pad-s.fullControlsRoom(), left), 120)
	ui.Row().Style(style.Width(w), style.Height(h), style.Padding(0, pad), style.Gap(pad)).Children(func() {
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
func (s *shell) fullOverVideo(t, rec media.Track, w, h, footH float32, foot *ui.Signal[float32], fade *ui.Animated) {
	k := &s.lk
	f := &s.full
	pad := fullPad(w)
	f.lift = footH
	ui.Box().Key("full-video").Style(style.Width(w), style.Height(h), style.Background(style.RGB(0, 0, 0)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		s.videoSleeveIn(t, rec, w, h, true)
	})
	f.lift = 0
	bg := k.bg
	band := ui.Column().Key("full-foot").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Padding(3*pad, pad, pad))
	ui.Effect(func() {
		fade.Get()
		band.Repaint()
	})
	band.Draw(func(p *ui.Painter, r ui.Rect) {
		if k.strong {
			// Solid, from a little above the names, with a line at its top.
			r.Y, r.H = r.Y+2*pad, r.H-2*pad
			p.Fill(r, withAlpha(bg, float64(fade.Peek())), 0)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: k.line}, k.border.Alpha(fade.Peek()), 0)
			return
		}
		p.FillGradient(r, ui.LinearGradient{From: withAlpha(bg, 0), To: withAlpha(bg, 0.92*float64(fade.Peek())), Angle: 180}, 0)
	})
	// The lyrics on the video rise above the band: once it is laid out, the
	// player is made again with its height.
	ui.Watch(band.Size().Get, func(sz ui.Size, _ ui.Size) {
		if sz.Height > 0 && sz.Height != foot.Peek() {
			foot.Set(sz.Height)
		}
	})
	band.Children(func() { s.fullControls(t, min(w-2*pad, 900), fade.Get) })
}

// fullControls are the names and the controls of the full-screen player,
// width wide, at the opacity fade: the title, the artists and the album,
// which link to their pages; the progress bar; and the buttons: like and
// dislike, the transport with shuffle and repeat, the video's switch with
// its quality and Lyrics on the video (#602), the column's, and the
// volume.
func (s *shell) fullControls(t media.Track, width float32, fade func() float32) {
	k := &s.lk
	ctl := ui.Column().Key("full-controls").Style(style.Width(width), style.Gap(12), style.Align(style.Center), style.Opacity(fade))
	s.fullHold(ctl)
	ctl.Children(func() {
		heading(ui.Text(t.Title).Style(style.FontSize(k.headSize(1.75)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextAlign(style.Center), style.MaxLines(2)), headSong)
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			s.sourceMark(t.Source, false)
			s.artistLinks("full-artists", t.Artists, k.text)
			if t.Album != nil && t.Album.Name != "" {
				ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				if t.Album.ID == "" {
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				} else {
					link := s.buttonBase().Key("full-album").Label(t.Album.Name).Style(style.Cursor(style.CursorPointer))
					link.OnClick(func() {
						s.navigate(albumPath(t.Album.ID))
					})
					link.Children(func() {
						ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					})
				}
			}
		})
		s.island(func() {
			if !s.hasOther() {
				s.qualitySlot("full-quality", k.muted)
				return
			}
			// The switch keeps the middle as the quality comes beside it.
			side := func(fn func()) {
				ui.Row().Style(style.Grow(1), style.Basis(style.Px(0)), style.MinWidth(0)).Children(fn)
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				side(func() {})
				s.songOrVideo("full-song-or-video")
				side(func() { s.qualitySlot("full-quality", k.muted) })
			})
		})
		s.progress()
		ui.Row().Style(style.GapX(16), style.GapY(8), style.Wrap(true), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Row().Children(func() {
				s.likeButton("full-like", t, 18)
				s.dislikeButton("full-dislike", t, 18)
			})
			s.transport(true)
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				s.island(func() {
					s.videoToggle()
					s.videoViewButtons(false)
				})
				s.fullColumnButtons()
			})
			s.volumeControl()
		})
	})
}

// fullColumnButtons choose what the column shows: the lyrics, or an
// episode's details, and what plays next; the one it shows closes it.
func (s *shell) fullColumnButtons() {
	choose := func(col fullColumn) {
		if fullColumn(s.fullColumnSig().Peek()) == col {
			col = fullNone
		}
		s.setFullColumn(col)
	}
	showing := func(col fullColumn) func() bool {
		return func() bool { return fullColumn(s.fullColumnSig().Get()) == col }
	}
	s.asToggle(s.iconButtonLive("full-lyrics", s.lyricsIcon, s.lyricsTitle, showing(fullLyrics), 18), showing(fullLyrics), func() {
		choose(fullLyrics)
	})
	s.asToggle(s.iconButtonLive("full-queue", is("queue"), is(locales.PanelUpNext()), showing(fullQueue), 18), showing(fullQueue), func() {
		choose(fullQueue)
	})
}

// fullColumn is the full-screen player's column, width wide in a window w
// wide and h high: its head, whose buttons make the lyrics smaller and
// larger, then the lyrics, an episode's details, or what plays next. Its
// head leaves room at the end for the close button.
func (s *shell) fullColumn(t media.Track, w, width, h float32, fade func() float32) {
	k := &s.lk
	f := &s.full
	pad := fullPad(w)
	ui.Column().Key("full-column").Style(style.Width(width), style.Height(h), style.NoShrink(true)).Children(func() {
		title := ui.Untrack(s.lyricsTitle) // the column is made for each track
		if f.column == fullQueue {
			title = locales.PanelUpNext()
		}
		head := ui.Row().Key("full-column-head").Style(style.NoShrink(true), style.Padding(pad/2, 0, 8, 0), style.PaddingStart(24), style.PaddingEnd(pad/2+44), style.Gap(4), style.Align(style.Center), style.Opacity(fade))
		s.fullHold(head)
		head.Children(func() {
			heading(ui.Text(k.words(title)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true), style.Grow(1), style.MinWidth(0)), headTitle)
			if f.column != fullLyrics || t.IsEpisode() {
				return
			}
			size := func() int { return fullLyricsSize(w, s.prefs.Get().FullPlayerLyricsMove) }
			s.iconButton("full-smaller", "textSmaller", locales.FloatingLyricsSmaller(), false, 18).
				Disabled(func() bool { return size() <= settings.MinFullPlayerLyrics }).OnClick(func() {
				s.moveFullLyrics(w, -settings.FullPlayerLyricsStep)
			})
			s.iconButton("full-larger", "textLarger", locales.FloatingLyricsLarger(), false, 18).
				Disabled(func() bool { return size() >= settings.MaxFullPlayerLyrics }).OnClick(func() {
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
func (s *shell) fullClose(w float32, fade func() float32) {
	pad := fullPad(w)
	box := ui.Box().Key("full-close").Style(style.Position(style.Absolute), style.Top(pad/2), style.InsetEnd(pad/2), style.Opacity(fade))
	s.fullHold(box)
	box.Children(func() {
		b := s.iconButton("full-close-button", "close", locales.FullPlayerClose(), false, 20).OnClick(func() {
			s.closeFullPlayer()
		})
		if k := &s.lk; k.strong {
			// On a ground of its own, as a video may be behind it.
			k.outlined(b)
			b.Style(style.Background(k.bg), s.hover(style.Background(k.surface3))).FocusRingOffset(-k.theme.FocusRingWidth)
		}
	})
}

// fullPlayerButton opens the full-screen player, on the now playing page:
// a computer's, as a phone's now playing sheet fills its screen already.
func (s *shell) fullPlayerButton(key string, size float32) {
	if !onPhone {
		s.iconButton(key, "fullPlayer", locales.FullPlayerTitle(), false, size).OnClick(s.openFullPlayer)
	}
}

// coverWithFullPlayer is the player bar's cover, size across, which cover
// builds, with the Full-screen player button over its top end corner: it
// shows while the pointer is over the cover, or it has the keyboard's
// focus, as Tab reaches it. A phone's bar has none.
func (s *shell) coverWithFullPlayer(size float32, cover func()) {
	k := &s.lk
	box := ui.Box().Key("player-art-box").Style(style.Width(size), style.Height(size), style.NoShrink(true))
	hovered, focused := ui.NewSignal(false), ui.NewSignal(false)
	box.OnHover(hovered.Set)
	box.Children(func() {
		cover()
		if onPhone {
			return
		}
		label := locales.FullPlayerTitle()
		b := s.buttonBase().Key("player-full").Style(style.Position(style.Absolute), style.Top(4), style.InsetEnd(4), style.Width(26), style.Height(26), style.Radius(13), style.Background(k.scrim), style.Cursor(style.CursorPointer),
			style.Opacity(func() float32 { return b2f(hovered.Get() || focused.Get()) })).Label(label).Tooltip(label)
		b.OnFocus(func(bool) { focused.Set(b.FocusVisible()) })
		b.OnClick(func() {
			s.openFullPlayer()
		})
		b.Children(func() {
			ui.Icon(icon("fullPlayer")).Style(style.FontSize(14), style.TextColor(k.text))
		})
	})
}
