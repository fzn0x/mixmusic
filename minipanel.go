package main

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The mini player's panel (#371): buttons beside the artists open a panel
// with the queue, the lyrics, the output device or, after a track failed,
// why, one at a time, which the window grows for (miniwindow.go). The
// settings keep the panel open, but the error's, for the next time the
// mini player opens. Escape closes it.

// miniError is the panel of a track that couldn't play, which the settings
// don't keep.
const miniError = "error"

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// miniState is what the mini player keeps from frame to frame.
type miniState struct {
	// panel is the panel chosen, "" for none; shown is the one the window
	// shows, which stays as it closes, until the window shrank back.
	panel, shown string
	// win is the window the panel grows, nil in tests that give none.
	win miniWindow
	// begun is set once the mini player's first frame took in the panel
	// the settings keep, and the tracks that failed before it opened.
	begun bool
	// below is set while the panel shows below the player, else above.
	below bool
	// part is the player's height beside the panel, at 100%: its height as
	// the panel opened.
	part float32
	// move is the window's move as the panel opens or closes, nil once
	// it's done.
	move *miniMove
	// failed is the failure, of the player's, the Error button tells of
	// since: one that came before the mini player opened, or that the
	// user saw and closed.
	failed int
	// hidden are the buttons the transport row had no room for in the
	// frame before, which the menu holds.
	hidden miniOptional
	// refocus is the button of the panel Escape closed, which takes the
	// focus back.
	refocus string
	// queue is where the queue's list scrolled.
	queue ui.ListState
	// shape is the shape the window is sized for (minishape.go), "" before
	// its first frame, which takes the settings'.
	shape string
	// live is the shape the last frame laid out, which follows the window's
	// size while it is dragged, and height the window's height in it, at
	// 100%: the menu and the panels' buttons it holds read them.
	live   string
	height float32
	// sized is the size of the player the frame before had, at 100%, and
	// since when: one that stays the same ends a drag of the window's edge.
	sized   [2]float32
	sizedAt time.Time
	// video is set while the window is the video window (minivideo.go), as
	// of its first frame, which takes the settings'.
	video bool
	// onTop is what the window was last told of staying on top.
	onTop bool
	// controls is whether the video window showed its controls in the last
	// frame: while the pointer is over it or a control has the focus.
	controls bool
	// reopen is set once the video window turned back into the player,
	// whose next frame opens the panel the settings keep.
	reopen bool
}

// beginMini takes in, in the mini player's first frame with its window,
// the tracks that failed before it opened, which its Error button doesn't
// tell of, and opens the panel the settings keep.
func (s *shell) beginMini() {
	m := &s.mini
	if m.begun || m.win == nil {
		return
	}
	m.begun = true
	m.shape = cleanShape(s.set.MiniShape)
	m.video = s.set.MiniVideoWindow
	m.onTop = s.set.MiniOnTop
	s.sawFailure()
	if !m.video {
		s.openKeptMini()
	}
}

// openKeptMini opens the panel the settings keep, from the player the
// window is now, as the mini player opens, or turns back from the video
// window (#685).
func (s *shell) openKeptMini() {
	c := ui.Current()
	m := &s.mini
	if p := s.set.MiniPanel; p != "" {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		w, h := c.Size()
		_, part := miniSnap(m.shape, w, h)
		s.openMini(p, part)
	}
}

// openMini shows the panel p, from the player part high, at 100%,
// growing the window for it unless another shows, whose place it takes.
func (s *shell) openMini(p string, part float32) {
	m := &s.mini
	switch p {
	case settings.MiniOutput:
		// The devices are asked for again as the panel opens, as the
		// player bar's buttons do as they're clicked.
		s.refetch(outputDevicesKey)
		s.svc.Player.FindCastDevices()
		s.forget("devices")
	}
	was := m.panel
	if was == miniError {
		s.sawFailure()
	}
	m.panel, m.shown = p, p
	if was == "" {
		s.growMini(part)
	}
}

// sawFailure has the Error button tell only of the tracks that fail after
// the latest, which the user saw, or which failed before the mini player
// opened.
func (s *shell) sawFailure() {
	if f := s.p.Failures(); len(f) > 0 {
		s.mini.failed = f[0].ID
	}
}

// closeMini closes the panel, and the window shrinks back to the player.
// The panel of a failure, closed, leaves the Error button until another
// track fails.
func (s *shell) closeMini() {
	m := &s.mini
	if m.panel == "" {
		return
	}
	if m.panel == miniError {
		s.sawFailure()
	}
	m.panel = ""
	s.shrinkMini()
}

// toggleMini opens the panel p, or closes it while it shows, and keeps the
// choice for the next time the mini player opens, the error's but.
func (s *shell) toggleMini(p string) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	s.toggleMiniAt(h, p)
}

// toggleMiniAt is toggleMini for a window h high, at 100%, as the frame
// before had it: the strip's menu has the panels' buttons it has none of.
func (s *shell) toggleMiniAt(h float32, p string) {
	if s.mini.panel == p {
		s.closeMini()
	} else {
		part, _ := s.miniHeights(h)
		s.openMini(p, part)
	}
	if p != miniError || s.mini.panel == "" {
		s.keepMini()
	}
}

// keepMini keeps the panel shown in the settings, for the next time the
// mini player opens: none for the error's.
func (s *shell) keepMini() {
	keep := s.mini.panel
	if keep == miniError {
		keep = ""
	}
	if s.set.MiniPanel != keep {
		s.set.MiniPanel = keep
		s.save()
	}
}

// miniFailure is the latest track that couldn't play, while the Error
// button tells of it: since the mini player opened, and until the user
// closed its panel.
func (s *shell) miniFailure() (player.Failure, bool) {
	f := s.p.Failures()
	if len(f) == 0 || (s.mini.panel != miniError && f[0].ID <= s.mini.failed) {
		return player.Failure{}, false
	}
	return f[0], true
}

// miniPanelButtons are the buttons of the panels, beside the artists: the
// queue, the lyrics, the output device and, after a track failed, the
// error, in the accent while their panel shows. The button whose panel
// Escape closed takes the focus back.
func (s *shell) miniPanelButtons() {
	m := &s.mini
	button := func(key, name, label string) {
		var b ui.Element
		if key == miniError {
			b = s.miniAlert(label)
		} else {
			b = s.miniButton("mini-"+key, name, label, m.panel == key, 24, 15)
		}
		b.Expanded(m.panel == key)
		if m.refocus == key {
			m.refocus = ""
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			b.Focus()
		}
		b.OnClick(func() {
			s.toggleMini(key)
		})
	}
	// Keyed: the track's source and time come before the buttons once a
	// track shows, and a press as it shows stays on its button.
	ui.Row().Key("mini-panel-buttons").Style(style.NoShrink(true)).Children(func() {
		s.miniVideoButton(24, 15)
		button(settings.MiniQueue, "queue", locales.PlayerQueue())
		button(settings.MiniLyrics, s.lyricsIcon(), s.lyricsTitle())
		button(settings.MiniOutput, "speaker", locales.OutputDevice())
		if _, failed := s.miniFailure(); failed {
			button(miniError, "alert", locales.MiniPanelWhy())
		}
	})
}

// miniAlert is the button of the panel of a track that couldn't play: its
// icon in the colour of errors.
func (s *shell) miniAlert(label string) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Width(24), style.Height(24), style.Radius(k.round(24)), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)

	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() || s.mini.panel == miniError {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("alert")).Style(style.FontSize(15), style.TextColor(k.danger))
	})
	return b
}

// miniEscape closes the panel on Escape, and gives the focus to its
// button.
func (s *shell) miniEscape() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if s.mini.panel != "" && c.Shortcut(0, ui.KeyEscape) {
		s.mini.refocus = s.mini.panel
		s.closeMini()
		s.keepMini()
	}
}

// miniPages opens, in the main window, the page a menu of the mini player
// went to, as Go to album: the mini player shows no pages.
func (s *shell) miniPages() {
	if s.mini.win == nil {
		// A test's shell, which the main window shares.
		return
	}
	if at := s.router.Location(); at != "/" {
		s.router.Replace("/")
		s.svc.System.OpenMainWindow(at)
	}
}

// followMiniPanel redraws the mini player as the cast devices found
// change, and has it list the output devices again as one comes or goes.
// Neither tells of it in a toast, which would cover the player.
func (s *shell) followMiniPanel() []func() {
	return []func(){
		s.a.OnCast(func(string) { s.update(func() {}) }),
		s.a.OnOutputDevice(func(string) { s.update(func() { s.refetch(outputDevicesKey) }) }),
	}
}

// miniPanel is the panel shown, room high in a window w wide, against the
// player: the panel's head, with its title and a button that closes it,
// and its body. While the window grows, the panel slides out from the
// player.
func (s *shell) miniPanel(w, room float32) {
	k := &s.lk
	m := &s.mini
	high := max(room, miniPanelHeight)
	top := float32(0)
	if !m.below {
		top = room - high
	}
	ui.Box().Key("mini-panel").Style(style.Width(w), style.Height(room), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
		// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Key("mini-panel-"+m.shown).Style(style.Position(style.Absolute), style.Left(0), style.Top(top), style.Width(w), style.Height(high), style.Background(k.surface), style.BorderColor(k.border)).Role(ui.RoleRegion).Label(s.miniTitle(m.shown))
		if m.below {
			// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
			panel.BorderWidth(1, 0, 0, 0)
		} else {
			// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
			panel.BorderWidth(0, 0, 1, 0)
		}
		panel.Children(func() {
			s.miniHead()
			switch m.shown {
			case settings.MiniQueue:
				s.miniQueue()
			case settings.MiniLyrics:
				s.miniLyrics()
			case settings.MiniOutput:
				s.miniOutput()
			case miniError:
				s.miniErrorPanel()
			}
		})
	})
}

// miniTitle is the title of the panel p.
func (s *shell) miniTitle(p string) string {
	switch p {
	case settings.MiniQueue:
		return locales.RailUpNext()
	case settings.MiniLyrics:
		return s.lyricsTitle()
	case settings.MiniOutput:
		return locales.OutputDevice()
	}
	return locales.MiniPanelWhy()
}

// miniHead is the head of the panel: its title, the queue's place in it,
// and a button that closes it.
func (s *shell) miniHead() {
	k := &s.lk
	m := &s.mini
	title := s.miniTitle(m.shown)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.NoShrink(true), style.PaddingStart(12), style.Gap(8), style.Align(style.Center)).Padding(6, 6, 2).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(title)).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.titleWeight())), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
		// The queue's name, once the player keeps more than one.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.shown == settings.MiniQueue && len(s.st.Queues) > 1 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.activeQueueTitle()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0), style.Shrink(2))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.shown == settings.MiniQueue && s.st.Index >= 0 && len(s.st.Queue) > 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(queuePlace(s.st.Index, len(s.st.Queue))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
		}
		ui.Box().Style(style.Grow(1))
		// Queues switches between the queues (queues.go), and Save saves the
		// queue (savequeue.go).
		if m.shown == settings.MiniQueue {
			s.queuesButton("mini-queues")
			s.saveQueueButton("mini-save-queue")
		}
		s.miniButton("mini-panel-close", "close", miniCloseLabel(m.shown), false, 24, 14).OnClick(func() {
			s.closeMini()
			s.keepMini()
		})
	})
}

// miniCloseLabel is the label of the button that closes the panel p.
func miniCloseLabel(p string) string {
	switch p {
	case settings.MiniQueue:
		return locales.MiniPanelCloseQueue()
	case settings.MiniLyrics:
		return locales.MiniPanelCloseLyrics()
	case settings.MiniOutput:
		return locales.MiniPanelCloseOutput()
	}
	return locales.MiniPanelCloseError()
}

// queuePlace is the place of the entry at, of n, as the queue's panel
// tells it: "3 of 24".
func queuePlace(at, n int) string { return locales.MiniPanelPlace(at+1, n) }

// miniQueueRow is the height of an entry of the mini player's queue.
const miniQueueRow = 44

// miniQueue lists the track playing and what plays next, from it: a click
// on an entry plays it, the current one plays or pauses, and each has its
// menu, as in the main window's queue.
func (s *shell) miniQueue() {
	k := &s.lk
	q, at := s.st.Queue, s.st.Index
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if at < 0 || at >= len(q) {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.MiniPanelEmptyQueue()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(8, 12))
		return
	}
	s.mini.queue.Key = func(row int) any {
		if at+row < len(q) {
			return q[at+row].UID
		}
		return row
	}
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.List(&s.mini.queue, len(q)-at, func(row int) {
		s.miniQueueEntry(at+row, q[at+row], row == 0)
	}).Key("mini-queue").
		Style(style.Grow(1), style.MinHeight(0)).Padding(0, 4, 6).Label(locales.RailUpNext())
}

// miniQueueEntry is the entry i of the queue, it, the current one flooded
// with the accent: its cover, title and artists, and its length.
func (s *shell) miniQueueEntry(i int, it player.Item, current bool) {
	k := &s.lk
	t := it.Track
	label := locales.MiniPanelPlay(t.Title)
	if current {
		label = locales.MiniPanelPlaying(t.Title)
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := s.buttonBase().Style(style.Height(miniQueueRow), style.Padding(0, 8), style.Gap(10), style.Justify(style.Start), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(label)
	ink, sub := k.text, k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case current:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case row.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	if it.Skip != "" && !current {
		ink = k.muted
	}
	row.ContextMenu(func(m *ui.Menu) { s.trackMenuAt(m, t, i) })
	row.OnClick(func() {
		if current {
			s.p.Toggle()
		} else {
			s.p.PlayAt(i)
		}
	})
	row.Children(func() {
		s.cover("mq-cover-"+it.UID, t.Artwork, 32, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(names(t.Artists)).Style(style.FontSize(k.captionSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
		})
		if t.DurationMs > 0 {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clockLength(ms(t.DurationMs))).Style(style.FontSize(k.captionSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.NoShrink(true))
		}
	})
}

// miniNote is a line of the panel that tells why it shows nothing more.
func (s *shell) miniNote(text string) {
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(8, 12))
}

// miniLyrics shows the line of the lyrics sung now, word by word where
// the lyrics have the words' times, and the line after it, following the
// music, in Latin letters as the lyrics panel shows them; plain lyrics
// show whole, and lyrics that aren't there say why. An episode shows its
// chapter in their place.
func (s *shell) miniLyrics() {
	c := ui.Current()
	k := &s.lk
	cur, ok := s.st.Current()
	if !ok {
		s.miniNote(locales.MiniPanelLyricsEmpty())
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		s.miniChapters(t)
		return
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !l.done:
		s.miniNote(locales.MiniPanelLyricsLooking())
		return
	case l.err != nil:
		s.miniNote(errorText(l.err))
		// A track without lyrics stays so; a failure may pass.
		if !errors.Is(l.err, lyrics.ErrNotFound) {
			ui.Row().Style(style.Padding(0, 12)).Children(func() {
				if s.link("mini-lyrics-retry", locales.WidgetsTryAgain()) {
					s.forget(lyricsKey(t))
				}
			})
		}
		return
	case l.value.Instrumental:
		s.miniNote(locales.MiniPanelInstrumental())
		return
	}
	ly := l.value
	// The lyrics' own size, side and spacing, as the panel's (lyricslook.go);
	// their background vocals stay in their lines, in parentheses.
	scale, spacing, dir := s.lyricsTextScale(), s.lyricsSpacing(), c.Direction()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !ly.Synced || len(ly.Lines) == 0 {
		// TODO(mygo 1.0): .Gap(6 * (spacing - 1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Gap(6*(spacing-1))).Padding(4, 12, 12).Children(func() {
			for _, line := range ly.Lines {
				text := cmp.Or(line.Text, "♪")
				// TODO(mygo 1.0): .FontSize(k.smallSize() * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textAlign(ui.Text(text).Style(style.FontSize(k.smallSize()*scale)), s.lineSide(ly, line, text, dir))
			}
			s.miniCredit(ly)
		})
		return
	}
	lines := ly.Lines
	at := s.sungAt(t, ly)
	latin, how := s.latinLines(t, ly)
	line := func(i int) string { return notchLine(lines, latin, how, i) }
	// TODO(mygo 1.0): .Gap(6 * spacing) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(6*spacing), style.Justify(style.Center)).Padding(4, 12, 8).Children(func() {
		text := line(at)
		var words []lyrics.Word
		var sung lyrics.Line
		if at >= 0 {
			sung = lines[at]
		}
		if at >= 0 && text == lines[at].Text {
			words = lines[at].Words
		}
		side := s.lineSide(ly, sung, text, dir)
		s.lyricsTextWith(text, words, lyricsTextOptions{size: k.size(1.25) * scale, ink: k.lyricsLitInk(), shift: s.lyricsShift(t, ly), side: side}).Style(style.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if under := notchUnder(latin, how, at); under != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize() * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.lyricsDimInk()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textAlign(ui.Text(under).Style(style.FontSize(k.smallSize()*scale), style.TextColor(k.lyricsDimInk()), style.MinWidth(0)), side)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if at+1 < len(lines) {
			next := line(at + 1)
			// TODO(mygo 1.0): .FontSize(k.bodySize() * scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.lyricsDimInk()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textAlign(ui.Text(next).Style(style.FontSize(k.bodySize()*scale), style.TextColor(k.lyricsDimInk()), style.MaxLines(2), style.MinWidth(0)), s.lineSide(ly, lines[at+1], next, dir))
		}
	})
	s.miniCredit(ly)
}

// miniCredit names where the lyrics come from, and who gave them to it,
// as the lyrics panel does, smaller.
func (s *shell) miniCredit(ly lyrics.Lyrics) {
	k := &s.lk
	if ly.Source == "" {
		return
	}
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.RichText(func() {
		s.creditParts(ly)
	}).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.NoShrink(true)).Padding(0, 12, 8)
}

// miniChapters shows the chapter of the episode t that plays now, and the
// one after it, as the lyrics show the line sung now.
func (s *shell) miniChapters(t media.Track) {
	k := &s.lk
	key, l := s.episodeDetailsOf(t)
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !l.done:
		s.miniNote(locales.MiniPanelDetailsLooking())
		return
	case l.err != nil:
		s.miniNote(errorText(l.err))
		if !errors.Is(l.err, app.ErrNoEpisodeDetails) {
			ui.Row().Style(style.Padding(0, 12)).Children(func() {
				if s.link("mini-details-retry", locales.WidgetsTryAgain()) {
					s.forget(key)
				}
			})
		}
		return
	}
	chapters, limit := l.value.Chapters, s.seekLimit(t, l.value)
	in := chapterAt(chapters, max(limit, 0), limit) + 1
	if in == 0 {
		s.miniNote(locales.MiniPanelNoChapters())
		return
	}
	at := max(chapterAt(chapters[:in], s.st.Position+lyricsLead(s.st.Speed), limit), 0)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(6), style.Justify(style.Center)).Padding(4, 12, 8).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.size(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(chapters[at].Title).Style(style.FontSize(k.size(1.25)), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.accent), style.MaxLines(2), style.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if at+1 < in {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(chapters[at+1].Title).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxLines(2), style.MinWidth(0))
		}
	})
}

// miniOutput lists where what plays can play: the output devices of this
// computer, then the cast devices on the network and the Spotify Connect
// devices, as the player bar's buttons list them where it shows them.
func (s *shell) miniOutput() {
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Padding(0, 4, 8).Children(func() {
		shown := false
		if settings.NativeAudio && !onPhone {
			shown = true
			s.miniOutputDevices()
		}
		if s.castShown() {
			shown = true
			s.miniCastDevices()
		}
		if s.set.SpotifyPlays() == settings.SpotifyPlaybackConnect {
			shown = true
			s.miniConnectDevices()
		}
		if !shown {
			s.miniNote(locales.MiniPanelSystemDevice())
		}
	})
}

// miniSection is a group of the output panel's choices, titled.
func (s *shell) miniSection(key, title string, choices func()) {
	k := &s.lk
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Key(key).Role(ui.RoleRadioGroup).Label(title).Padding(6, 0, 0).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(title)).Style(style.FontSize(k.captionSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.muted), style.Padding(2, 8))
		choices()
	})
}

// miniChoice is a choice of the output panel, which a click chooses: its
// label, what tells more of it, and a check while it's the one chosen.
func (s *shell) miniChoice(key, label, detail string, on, disabled bool) bool {
	k := &s.lk
	name := label
	if detail != "" {
		name += ", " + detail
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Justify(style.Start), style.Gap(8), style.Padding(5, 8), style.MinHeight(34), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Role(ui.RoleRadio).Checked(on).Label(name).Disabled(disabled)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !disabled {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.5))
	}
	b.Children(func() {
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if on {
				// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ink := k.text
			if on {
				ink = k.accent
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			if detail != "" {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(detail).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			}
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// miniOutputDevices are the output devices MixMusic's own player can play
// on (outputChoices), the ASIO driver chosen, and why what plays now
// doesn't play there, if it doesn't.
func (s *shell) miniOutputDevices() {
	devices := s.outputDevices()
	s.miniSection("mini-output-devices", locales.MiniPanelOnComputer(), func() {
		if aside := s.outputAside(); aside != "" {
			s.miniNote(aside)
		}
		for _, o := range s.placesToPlay(devices) {
			if s.miniChoice("mini-output-"+o.Device.ID, o.Label, o.Detail, o.Chosen, false) {
				s.chooseOutput(o.Device)
			}
		}
		switch {
		case !devices.done:
			s.miniNote(locales.PlayerLooking())
		case devices.err != nil:
			s.miniNote(errorText(devices.err))
		}
	})
}

// miniCastDevices are the cast devices on the network, beside this
// computer (or this device on a tablet), as the cast button lists them.
func (s *shell) miniCastDevices() {
	casting, on := s.svc.Player.CastingTo()
	starting, connecting := s.svc.Player.CastStarting()
	s.miniSection("mini-cast", locales.MiniPanelCast(), func() {
		if s.miniChoice("mini-cast-here", castHere(), "", !on, connecting) && on {
			go s.svc.Player.StopCasting()
		}
		for _, d := range s.svc.Player.CastDevices() {
			detail := app.ModelOf(d)
			if connecting && starting.ID == d.ID {
				detail = strings.TrimPrefix(detail+" · "+locales.CastConnecting(), " · ")
			}
			if s.miniChoice("mini-cast-"+d.ID, d.Name, detail, on && casting.ID == d.ID, connecting) {
				s.castTo(d)
			}
		}
	})
}

// miniConnectDevices are the Spotify Connect devices that can play Spotify
// tracks, as the player bar's devices button lists them.
func (s *shell) miniConnectDevices() {
	chosen := s.set.SpotifyDevice
	devices := fetch(s, "devices", s.svc.Player.Devices)
	s.miniSection("mini-connect", "Spotify Connect", func() {
		if s.miniChoice("mini-connect-active", locales.PlayerDeviceDefault(), "", chosen == "", false) {
			s.setDevice("")
		}
		switch {
		case !devices.done:
			s.miniNote(locales.PlayerLooking())
		case devices.err != nil:
			s.miniNote(errorText(devices.err))
		case len(devices.value) == 0:
			s.miniNote(locales.PlayerNoDevices())
		}
		for _, d := range devices.value {
			detail := ""
			if d.Active {
				detail = locales.MiniPanelActive()
			}
			if s.miniChoice("mini-connect-"+d.ID, d.Name, detail, chosen == d.ID, d.Restricted) {
				s.setDevice(d.ID)
			}
		}
	})
}

// miniErrorPanel shows the details of the latest track that couldn't
// play, with Copy (failureDetails).
func (s *shell) miniErrorPanel() {
	f := s.p.Failures()
	if len(f) == 0 {
		s.miniNote(locales.MiniPanelNoFailure())
		return
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Padding(4, 12, 12).Children(func() { s.failureDetails(f[0]) })
}
