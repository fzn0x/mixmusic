package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// sidePanel is the panel at the end of the main pane, its right or, right to
// left, its left: the queue, the lyrics, or the comments (comments.go).
func (s *shell) sidePanel(c *ui.Context) {
	k := &s.lk
	panel := ui.Column(c).Width(s.panelWidth(c)).Shrink(0).Background(s.panelFill(k.surface))
	// Swapped, the panel is at the start of the window: its room and its
	// line are on the other side.
	swapped := s.set.SwapSides
	switch {
	case k.floating && swapped:
		panel.Margin(0, 0, floatMargin).MarginStart(floatMargin).Radius(k.radius).Clip()
	case k.floating:
		panel.Margin(0, 0, floatMargin).MarginEnd(floatMargin).Radius(k.radius).Clip()
	case swapped:
		panel.BorderEndWidth(1).BorderColor(k.border)
	default:
		panel.BorderStartWidth(1).BorderColor(k.border)
	}
	panel.Children(func() {
		switch s.panel {
		case panelQueue:
			s.queuePanel(c)
		case panelComments:
			s.commentsPanel(c)
		default:
			s.lyricsPanel(c)
		}
	})
}

// panelHead titles the panel, with its actions and a close button.
func (s *shell) panelHead(c *ui.Context, title string, actions func()) {
	k := &s.lk
	title = k.words(title)
	size := k.pivotSize()
	if k.headings != headingsLight {
		size = 22 * k.scale
	}
	ui.Row(c).Padding(16, 16, 12).PaddingStart(24).Gap(8).Shrink(0).Children(func() {
		ui.Text(c, title).FontSize(size).FontWeight(k.titleWeight()).Font(k.display).LetterSpacing(k.tracking(-0.02, size)).
			SingleLine().Grow(1).MinWidth(0)
		if actions != nil {
			actions()
		}
		if s.iconButton(c, "close-panel", "close", locales.PanelClose(title), false, 16).Clicked() {
			s.showPanel("")
		}
	})
}

// queuePanel lists the track playing, and what plays next, with the bar
// of the entries selected over its foot (queueselect.go). Save saves the
// queue (savequeue.go).
func (s *shell) queuePanel(c *ui.Context) {
	s.panelHead(c, locales.PanelUpNext(), func() {
		s.queuesButton(c, "queues")
		s.saveQueueButton(c, "save-queue")
		s.clearQueueButton(c)
	})
	s.queueEntries(c)
	s.queuePickBar(c)
}

// upcoming is how many entries of the queue come after the one playing.
func (s *shell) upcoming() int {
	if q, at := s.st.Queue, s.st.Index; at+1 < len(q) {
		return len(q) - at - 1
	}
	return 0
}

// clearQueueButton clears what plays next, while something does.
func (s *shell) clearQueueButton(c *ui.Context) {
	k := &s.lk
	if s.upcoming() == 0 {
		return
	}
	clear := s.buttonBase(c.Key("clear-queue")).Label(locales.PanelClearQueue()).Cursor(ui.CursorPointer)
	if clear.Clicked() {
		s.p.ClearUpcoming()
	}
	clear.Children(func() { ui.Text(c, k.words(locales.PanelClear())).FontSize(k.smallSize()).TextColor(k.accent) })
}

// queueEntries is the track playing and what plays next, as the queue panel
// and the phone's now playing sheet list them, after the entries played
// before it (#1256): the list shows Now playing at its top as it opens and
// as the next entry plays, the played ones a scroll up away.
func (s *shell) queueEntries(c *ui.Context) {
	k := &s.lk
	q, at := s.st.Queue, s.st.Index
	upcoming := s.upcoming()
	// While entries are selected, the last can be scrolled out from under
	// their bar.
	foot := float32(24)
	if s.queuePicking() {
		foot += pickBar + pickGap
	}
	scroll := ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, 12, foot).HandleInput(s.swipe.fingersLeft)
	// The entry Now playing was last put at the top for.
	placed := ui.Local(scroll, "placed", func() string { return "" })
	scroll.Children(func() {
		s.playedEntries(c, q, at)
		if cur, ok := s.st.Current(); ok {
			now := ui.Text(c.Key("queue-now"), k.words(locales.NowPlayingTitle())).FontSize(k.smallSize()).TextColor(k.accent).Padding(0, 8, 6)
			switch {
			case *placed == cur.UID:
			case now.Bounds() == (ui.Rect{}):
				// Not laid out yet, in the list's first frame: in the next.
				c.Invalidate()
			default:
				*placed = cur.UID
				if at > 0 {
					now.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
				}
			}
			s.queueRow(c, at, cur, true)
		}
		if upcoming == 0 {
			text := locales.PanelQueueEmpty()
			if at < 0 {
				text = locales.PanelQueueStart()
			}
			ui.Text(c, text).FontSize(k.bodySize()).TextColor(k.muted).Padding(16, 8)
			return
		}
		// The queue of a long playlist holds thousands of entries: those
		// near the view are built, and the others take their room.
		list := ui.Column(c.Key("queue-upcoming")).Margin(12, 0, 0)
		from, to := s.nearRows(c, "queue-upcoming", list, upcoming, queueRowHeight)
		list.Children(func() {
			if from > 0 {
				ui.Box(c).Height(float32(from) * queueRowHeight)
			}
			for i := at + 1 + from; i < at+1+to; i++ {
				s.queueRow(c, i, q[i], false)
			}
			if to < upcoming {
				ui.Box(c).Height(float32(upcoming-to) * queueRowHeight)
			}
		})
	})
}

// playedEntries are the entries of the queue q played before the one at
// at, muted under a heading of their own, as comparable players list them.
// A long queue builds those near the view alone, as the upcoming ones.
func (s *shell) playedEntries(c *ui.Context, q []player.Item, at int) {
	if at <= 0 || at > len(q) {
		return
	}
	k := &s.lk
	ui.Text(c, k.words(locales.PanelPlayed())).FontSize(k.smallSize()).TextColor(k.muted).Padding(0, 8, 6)
	list := ui.Column(c.Key("queue-played")).Margin(0, 0, 12)
	from, to := s.nearRows(c, "queue-played", list, at, queueRowHeight)
	list.Children(func() {
		if from > 0 {
			ui.Box(c).Height(float32(from) * queueRowHeight)
		}
		for i := from; i < to; i++ {
			s.queueRow(c, i, q[i], false)
		}
		if to < at {
			ui.Box(c).Height(float32(at-to) * queueRowHeight)
		}
	})
}

// queueRowHeight is the height of an entry of the queue.
const queueRowHeight = 56

// queueRow is an entry of the queue; the current one floods with the
// accent, and one the queue passes over, or one played, is muted. A played
// entry plays again and has its menu, but doesn't drag, swipe or select:
// the queue moved on from it.
func (s *shell) queueRow(c *ui.Context, i int, it player.Item, current bool) {
	k := &s.lk
	t := it.Track
	rowKey := "q-" + it.UID
	row := ui.Row(c.Key(rowKey)).Height(queueRowHeight).Padding(0, 8).Gap(10).Radius(k.radiusSm).Cursor(ui.CursorDefault)
	ink, sub := k.text, k.muted
	skipped := it.Skip != "" && !current
	missing := s.missingFile(t)
	played := !current && i < s.st.Index
	if skipped || missing || played {
		ink = k.muted
	}
	switch {
	case current:
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case hovers(c, row):
		row.Background(k.hover)
	}
	menu := func(m *ui.Menu) {
		s.trackMenuAt(m, t, i)
		if !played {
			s.queuePickItem(m, it)
		}
	}
	row.ContextMenu(menu)
	// While entries are selected, a click selects, and a double click is
	// two of them.
	swiped := s.swipe.swiped(rowKey)
	if row.DoubleClicked() && !current && !s.queuePicking() && !swiped {
		s.p.PlayAt(i)
	}
	if !played {
		s.queuePickRow(c, row, i, it, current, swiped)
	}
	if !current && !played {
		s.reorderable(c, row, it.UID, i)
	}
	slid := s.swipeEntry(c, row, rowKey, it, current || played)
	if slid != 0 {
		row.Translate(slid, 0)
	}
	hovered := hovers(c, row)
	row.Children(func() {
		if slid != 0 {
			s.swipeStrip(c, rowKey, slid, s.queueSwipeActs(it, current))
		}
		if !played {
			s.queuePickBox(c, i, it)
		}
		art := s.buttonBase(c.Key("q-art-"+it.UID)).Size(40, 40).Shrink(0).Label(locales.PanelPlayTrack(t.Title)).Cursor(ui.CursorPointer)
		if art.Clicked() {
			if current {
				s.p.Toggle()
			} else {
				s.p.PlayAt(i)
			}
		}
		art.Children(func() {
			s.cover(c, "q-cover-"+it.UID, t.Artwork, 40, false)
			if hovered && !current {
				ui.Box(c).Absolute().Top(0).Left(0).Size(40, 40).Background(k.scrim).Radius(k.scrimRadius()).Center().Children(func() {
					ui.Icon(c, icon("play")).FontSize(14).TextColor(k.text)
				})
			}
		})
		s.queueWords(c, i, it, current, func() {
			s.queueTitle(c, rowKey, t, skipped && it.Skip == player.SkipExplicit, ink, sub, hovered)
			ui.Row(c).Gap(6).MinWidth(0).Children(func() {
				s.sourceMark(c, t.Source, current)
				s.downloadMark(c, "q-dl-"+it.UID, t, current)
				line := names(t.Artists)
				if it.Radio {
					line = locales.PanelRadioLine(line)
				}
				switch {
				case missing && s.svc.LocalFiles.ShareProblem(t.ID) != "":
					// Plain http's words start as a toast's, in lowercase.
					line = k.sentence(s.svc.LocalFiles.ShareProblem(t.ID))
				case missing:
					line = locales.PanelFileNotFound()
				case skipped && it.Skip == player.SkipMadeWithAI:
					// A click still plays it.
					line = locales.PanelMadeWithAI(line)
				case skipped && it.Skip == player.SkipExplicit:
					line = locales.PanelHiddenNote(line)
				case skipped && it.Skip == player.SkipBlocked:
					// A click still plays it.
					line = locales.PanelBlockedArtist(line)
				case skipped && it.Skip == player.SkipMusicVideo:
					// The settings hide music videos: a click still plays it.
					line = locales.PanelMusicVideo(line)
				case skipped:
					line = locales.PanelSkipped(line)
				}
				s.hoverScrollText(c, rowKey+"-sub", line, k.smallSize(), 0, sub, hovered)
			})
		}, func() {
			if t.DurationMs > 0 {
				ui.Text(c, clockLength(ms(t.DurationMs))).FontSize(k.captionSize()).TextColor(sub).FontFeatures("tnum")
			}
		})
		if !current && hovered && !s.queuePicking() {
			// A played entry has none: the queue moved on from it.
			if !played && s.iconButton(c, "q-remove-"+it.UID, "close", locales.PanelRemoveTrack(t.Title), false, 14).Clicked() {
				s.takeFromQueue(it.UID, t.Title)
			}
		}
		// A finger has no right click, and holding an entry drags it: on a
		// phone or a tablet the menu has a button, as a track's row has.
		if onPhone {
			s.rowMenu(c, s.iconButton(c, "q-more-"+it.UID, "more", locales.TracksMoreFor(t.Title), false, 18), "q-more-"+it.UID, menu)
		}
	})
}

// queueWords is an entry's words, its title and artists as lines fills
// them and its length as tail does. On a phone or a tablet they are an
// upcoming entry's face (#1253): a button a tap plays the entry with, or
// selects it while entries are selected. The row drags at once under a
// finger, so a swipe from it couldn't scroll the list; from its face it
// does, as a swipe from a button does, and a finger held still on it lifts
// the row to reorder it, as Android's lists do.
func (s *shell) queueWords(c *ui.Context, i int, it player.Item, current bool, lines, tail func()) {
	words := func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(lines)
		tail()
	}
	if !onPhone || current {
		words()
		return
	}
	face := s.buttonBase(c.Key("q-face-" + it.UID)).Grow(1).Shrink(1).MinWidth(0).AlignSelf(ui.Stretch).Justify(ui.Start).
		Gap(10).Label(it.Track.Title)
	if face.Clicked() {
		if s.queuePicking() {
			s.queuePickClick(i, it.UID, face.ClickModifiers())
		} else {
			s.p.PlayAt(i)
		}
	}
	face.Children(words)
}

// queueDrag is an entry of the queue dragged, by its UID: what plays may
// move it meanwhile.
type queueDrag struct{ uid string }

// reorderable lets the user drag the upcoming entry of uid, at i, onto
// another, which takes it in its place, as the web interface's queue does:
// a line of the accent over an entry shows where it would go.
func (s *shell) reorderable(c *ui.Context, row ui.Element, uid string, i int) {
	// With Shift held at the press the row slides instead (rowswipe.go).
	if dragsRow(c, row) {
		row.Drag(queueDrag{uid})
	}
	if row.Dragging() {
		// The copy that follows the pointer is the row, painted faded: a
		// ground of its own, as a lifted card's, hides the rows it passes
		// over, whose titles would show through its own (#1255).
		k := &s.lk
		row.Opacity(0.4).Background(col(over(nrgba(k.surface), nrgba(k.bg)))).Radius(k.radiusSm)
	}
	if _, over := ui.DragOver[queueDrag](row); over {
		row.InsetShadow(0, 2, 0, 0, s.lk.accent)
	}
	if d, ok := ui.Drop[queueDrag](row); ok {
		from := slices.IndexFunc(s.st.Queue, func(it player.Item) bool { return it.UID == d.uid })
		if from >= 0 && from != i {
			s.p.Move(from, i)
			tick(feelSelection)
		}
	}
}

// lyricsPanel shows the lyrics of the track playing, or the details of an
// episode.
func (s *shell) lyricsPanel(c *ui.Context) {
	// An episode has details, not lyrics: nothing to show full screen.
	var actions func()
	if cur, ok := s.st.Current(); ok && !cur.Track.IsEpisode() {
		actions = func() {
			if s.iconButton(c, "lyrics-stage", "expand", locales.LyricsFullScreen(), false, 16).Clicked() {
				s.toggleStage()
			}
			// The floating lyrics, shown or hidden (floatinglyrics.go).
			s.floatingLyricsButton(c)
			// Find in the lyrics, beside Close, once they came (lyricsfind.go).
			if s.findableLyrics(cur.Track) {
				s.lyricsFindButton(c, "panel", 16)
			}
		}
	}
	s.panelHead(c, s.lyricsTitle(), actions)
	s.lyrics(c, false)
}

// lyricsState is the lyrics views' own: the track they show, and where
// the panel's and the now playing page's lyrics scrolled, which show at
// once. Whether synced lyrics show as plain text is a setting, as are
// their translation and romanization.
type lyricsState struct {
	track       string
	panel, page lyricsScroll
	// sheet is the phone's now playing sheet's (nowsheet.go).
	sheet lyricsScroll
	// stage is the full-screen lyrics' (lyricsstage.go).
	stage lyricsScroll
	// full is the full-screen player's column's (fullplayer.go).
	full lyricsScroll
	// previewAt is when the preview's made-up song started, in Settings
	// (lyricspreview.go), and previewBall what its line tells its ball.
	previewAt   time.Time
	previewBall ballRig
	// system is the system's language, and languages the choices of the
	// language lyrics translate to, once asked for.
	system    string
	languages []string
	// romaji is what they know of the romaji of Japanese lyrics.
	romaji romajiView
	// local is what they know of the lyrics romanized on the computer.
	local romanizeView
	// embeddedOff records tracks whose embedded translation the listener hid.
	embeddedOff map[string]bool
	// pick is what the dialogs of the lyrics' sources show (lyricspick.go).
	pick lyricsPickView
}

// lyricsScroll is where a lyrics view scrolled, the line it last scrolled
// to, and when the user last scrolled it (lyricsNow); and its box that
// finds lines, which the full-screen lyrics have none of (lyricsfind.go).
type lyricsScroll struct {
	list     ui.ListState
	scrolled int
	userAt   time.Time
	find     lyricsFind
	// scroll keeps where the list scrolled, which the lyrics glide by
	// (glideTo).
	scroll ui.ScrollState
}

// lyricsNow is the clock of the user's scrolling of lyrics; tests set the
// Tester's.
var lyricsNow = time.Now

// lyricsPause is how long lyrics the user scrolled don't follow the song:
// longer on a phone or a tablet, whose finger scrolls ahead to read the
// lines to come, then rests as its user reads them, which tells nothing.
// Four seconds there pulled the lyrics back to the line sung while they
// were still read (#1053).
func lyricsPause() time.Duration {
	if onPhone {
		return 10 * time.Second
	}
	return 4 * time.Second
}

// readingLyrics tells whether the user scrolled view to read in it, and
// it doesn't follow the song yet.
func readingLyrics(view *lyricsScroll) bool {
	return lyricsNow().Sub(view.userAt) <= lyricsPause()
}

// In the phone's now playing sheet, the lines of synced lyrics other than
// the line sung are drawn at restScale of their size, and those still to
// come at restOpacity too (rankAt), each moving there over rankMotion as
// the song goes from line to line, as the lines Other lines dims or blurs
// do (drawLine).
const (
	restScale   = 0.9
	restOpacity = 0.85
	rankMotion  = 300 * time.Millisecond
)

// lyrics follows the track playing: synchronized lines light up as they
// are sung. large sets them at the size of the now playing page.
func (s *shell) lyrics(c *ui.Context, large bool) { s.lyricsWith(c, lyricsOptions{large: large}) }

// lyricsOptions say how lyricsWith shows the lyrics. Its zero value is the
// panel's.
type lyricsOptions struct {
	// large sets them at the size of the now playing page.
	large bool
	// sheet shows them in the phone's now playing sheet, which keeps
	// where they scrolled apart from the page's (nowsheet.go).
	sheet bool
	// stage, when set, shows them as the full-screen lyrics do
	// (lyricsstage.go), each line drawn in the style: with no switches,
	// share bar or note above them, and no way to choose lines to share.
	stage *lyricStyle
	// full shows them in the full-screen player's column (fullplayer.go),
	// at its own size, as the panel draws them, with no switches, share
	// bar, note or find box above them.
	full bool
}

// lyricsWith is lyrics for the options o.
func (s *shell) lyricsWith(c *ui.Context, o lyricsOptions) {
	k := &s.lk
	ls := &s.lyricsView
	view, where := &ls.panel, "panel"
	switch {
	case o.stage != nil:
		view, where = &ls.stage, "stage"
	case o.sheet:
		view, where = &ls.sheet, "sheet"
	case o.full:
		view, where = &ls.full, "full"
	case o.large:
		view, where = &ls.page, "page"
	}
	cur, ok := s.st.Current()
	if !ok {
		s.lyricsEmpty(c, o, locales.LyricsPlayToSee())
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		// An episode has its details in their place (episodedetails.go); the
		// full-screen lyrics close for it (lyricsstage.go).
		if o.stage == nil {
			s.episodeDetails(c, t, o.large)
		}
		return
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	switch {
	case !l.done:
		s.lyricsEmpty(c, o, locales.LyricsLooking())
		return
	case l.err != nil:
		s.lyricsEmpty(c, o, errorText(l.err))
		// A track without lyrics stays so; a failure may pass. The
		// full-screen lyrics refresh with the page (F5) instead. Another
		// source may have them (lyricspick.go).
		if o.stage == nil {
			ui.Row(c).Padding(0, 24, 8).GapX(16).GapY(8).Wrap().AlignItems(ui.Center).Children(func() {
				if !errors.Is(l.err, lyrics.ErrNotFound) && s.button(c, "lyrics-retry-"+where, locales.WidgetsTryAgain(), false).Clicked() {
					s.forget(lyricsKey(t))
				}
				s.lyricsSourceButton(c, t, nil, where)
			})
		}
		return
	case l.value.Instrumental:
		s.lyricsEmpty(c, o, locales.LyricsInstrumental())
		if o.stage == nil {
			ui.Row(c).Padding(0, 24, 8).Children(func() { s.lyricsSourceButton(c, t, nil, where) })
		}
		return
	}
	ly := l.value
	if ls.track != lyricsTrackKey(t) {
		ls.track, ls.panel.scrolled, ls.page.scrolled, ls.stage.scrolled = lyricsTrackKey(t), -1, -1, -1
		ls.full.scrolled = -1
	}
	synced := ly.Synced && !s.set.LyricsPlain
	quiet := o.stage != nil || o.full
	x := s.lyricsChoicesWith(c, t, ly, where, lyricsChoiceOptions{quiet: quiet})
	if !quiet {
		s.lyricsShareBar(c, t, ly, where)
		if ly.Note != "" {
			s.lyricsNote(c, ly.Note)
		}
	}
	// The lyrics' time is the song's, moved by their timing (lyricsoffset.go).
	shift := s.lyricsShift(t, ly)
	active := -1
	if synced {
		active = s.sungAt(c, t, ly)
	}
	// Find in the lyrics: its box, and the lines it found (lyricsfind.go).
	f := &view.find
	finding := !quiet && s.lyricsFindOn(c, view, lyricsFindIn{where: where, t: t, ly: ly, x: x, synced: synced, active: active, shift: shift})
	// A break in the singing under way: its dots show under the line sung,
	// or over the first line, before it, and the line sung goes out, as one
	// sung (lyricsbreaks.go). The full-screen lyrics keep it lit, as the
	// ball waits on its last word.
	lit := active
	brk, resting := lyricsBreak{}, false
	if synced && !finding {
		if brk, resting = s.breakNow(c, t, ly, active); resting && o.stage == nil {
			lit = -1
		}
	}
	size, sub := k.bodySize(), k.smallSize()
	if o.large {
		size, sub = k.size(2), k.bodySize()
	}
	// The lyrics' own size, over Text size and Zoom, and the room between
	// their lines (lyricslook.go).
	scale := s.lyricsTextScale()
	size, sub = size*scale, sub*scale
	if o.full {
		// The full-screen player's own, which steps with the window's width.
		w, _ := c.Size()
		size = float32(fullLyricsSize(w, s.set.FullPlayerLyricsMove))
		sub = size / 2
	}
	padY := 4 * s.lyricsSpacing()
	// The lyrics glide to the line sung when the song goes on to it from a
	// line near; from afar, or at first, they jump (lyricslook.go).
	reading := readingLyrics(view)
	glide, glided := !finding && glides(view.scrolled, active, reading), false
	var glideRow ui.Element
	gliding := false
	picking := s.lyricPick.picking(t.ID)
	look := lineLook{on: synced && active >= 0 && !finding && !picking, focus: active, way: s.set.LyricsOthers,
		still: c.Preferences().ReduceMotion, reading: reading, sheet: o.sheet}
	// The ball, and the room each line keeps for it, are for synced lyrics with
	// words timed: the others have no ball to keep room for.
	ball := o.stage != nil && s.set.LyricsBall && synced && slices.ContainsFunc(ly.Lines, func(l lyrics.Line) bool { return len(l.Words) > 0 })
	litInk := k.lyricsLitInk()
	n := len(ly.Lines) + 1
	list := ui.List(c.Key("lyrics-"+where+"-"+t.ID), &view.list, n, func(i int) {
		if i == len(ly.Lines) {
			if o.stage != nil {
				s.stageCredit(c, ly)
			} else {
				s.lyricsCredit(c, ly)
			}
			return
		}
		line := ly.Lines[i]
		text, roman, meaning := x.line(i, line.Text)
		if text == "" {
			text = "♪"
		}
		ink := k.text
		subInk := k.muted
		switch {
		case synced && i == lit:
			ink = litInk
			if !finding && !picking {
				subInk = k.lyricsDimInk()
			}
		case synced && active >= 0 && !finding && !picking:
			// Inactive synced lines stay softer than the sung line so they
			// never invert its contrast (#1245). Under Dim, othersAt fades
			// their opacity by distance, so muted ink avoids double-fading.
			if s.set.LyricsOthers == settings.LyricOthersDim {
				ink = k.muted
			} else if i < active || resting && i == active {
				ink, subInk = k.lyricsPastInk(), k.lyricsPastInk()
			} else {
				ink, subInk = k.lyricsDimInk(), k.lyricsDimInk()
			}
		}
		// The line sung now lights word by word, when its words have times
		// (lyricswords.go), and so does its romanization made on the
		// computer (lyricsromanize.go), and its romaji.
		var words, romanWords []lyrics.Word
		if synced && i == lit {
			words, romanWords = x.words(i, line, text, roman)
		}
		// Its background vocals go in a row of their own, under it
		// (lyricsvocals.go), and it lines up on its side (lyricslook.go).
		text, words, vocal := leadOf(line, text, words)
		side := s.lineSide(ly, line, text, c.Direction())
		dots := resting && (brk.before == i+1 || brk.before == 0 && i == 0)
		if o.stage != nil {
			// The ball goes on from the line sung to the next, if its words have
			// times.
			var next ballNext
			if ball && synced && i == active && i+1 < len(ly.Lines) {
				nl := ly.Lines[i+1]
				ntext, nroman, _ := x.line(i+1, nl.Text)
				if ntext == "" {
					ntext = "♪"
				}
				shown, _ := x.words(i+1, nl, ntext, nroman)
				if ntext, shown, _ = leadOf(nl, ntext, shown); len(shown) > 0 {
					// The ball lands on the word that starts first: a second voice
					// may be listed after the main one's words, and start before them.
					first := shown[0]
					for _, w := range shown[1:] {
						if w.StartMs < first.StartMs {
							first = w
						}
					}
					next = ballNext{ok: true, text: ntext, word: first}
				}
			}
			st := stageLine{style: *o.stage, index: i, active: active, line: line, text: text, roman: roman, meaning: meaning,
				words: words, synced: synced, reading: reading, glide: glide, ball: ball, next: next, shift: shift,
				side: side, vocal: vocal}
			if dots {
				st.rest = &brk
			}
			s.stageLine(c, st)
			return
		}
		var p ui.Element
		if roman == "" && meaning == "" && vocal == nil && !dots {
			p = s.lyricsTextWith(c, text, words, lyricsTextOptions{size: size, ink: ink, shift: shift, padX: 24, padY: padY, side: side})
		} else {
			// The dots of a break before it, the line, its background vocals,
			// then the line in Latin letters, then its translation, which
			// screen readers read in this order too.
			p = ui.Column(c).Padding(padY, 24).Gap(2).Children(func() {
				above := dots && brk.before == i
				if above {
					s.breakDots(c, brk, shift, 0.4*size, litInk, side, 0).PaddingBottom(0.3 * size)
				}
				s.lyricsTextWith(c, text, words, lyricsTextOptions{size: size, ink: ink, shift: shift, side: side})
				if vocal != nil {
					vocalDim := subInk
					if synced && i == lit && len(vocal.words) > 0 {
						vocalDim = k.lyricsDimInk()
					}
					s.vocalRow(c, vocal, size, synced && i == lit, litInk, vocalDim, k.body, shift, side)
				}
				if roman != "" {
					romanDim := subInk
					if synced && i == lit && len(romanWords) > 0 {
						romanDim = k.lyricsDimInk()
					}
					s.lyricsRoman(c, roman, sub, romanWords, romanDim, shift, side)
				}
				if meaning != "" {
					textAlign(ui.Text(c, meaning).FontSize(sub).TextColor(subInk), side)
				}
				if dots && !above {
					s.breakDots(c, brk, shift, 0.4*size, litInk, side, 0).PaddingTop(0.3 * size)
				}
			})
		}
		// The lines away from the line sung show as Other lines says, and, in
		// the phone's now playing sheet, the line sung stands out by its size
		// too (#1057) (lyricslook.go).
		drawLine(c, p, look.draw(i), side, 24)
		// The lyrics glide to the line sung as the song goes on to it, once
		// the list is built (glideTo).
		if glide && i == active {
			glideRow, gliding = p, true
		}
		// A line found shows the accent behind it, the current one more.
		if finding {
			if a := f.tint(i); a > 0 {
				p.Background(k.accent.Alpha(a)).Radius(k.radiusSm)
			}
		}
		// A line plays the song from there, once it plays: a song that
		// loads isn't moved, and one paused stays paused. While lines are
		// chosen to share, it is chosen.
		if s.lyricPick.picking(t.ID) {
			s.pickLine(p, i, text)
		} else if synced && !s.st.Loading {
			p.Cursor(ui.CursorPointer)
			if p.Clicked() {
				s.seekLine(line, shift)
			}
		}
	}).Grow(1).MinHeight(0).TrackScroll(&view.scroll)
	if gliding {
		glided = glideTo(&view.scroll, list, glideRow)
	}
	if o.stage != nil || o.full {
		// Room above the first line and below the last, so that the line sung
		// can sit in the middle of the window even at the song's ends.
		_, wh := c.Size()
		list.Padding(0.38*wh, 0)
	}
	// Lyrics the user scrolls, to read back say, stop following the song
	// for a while, and never pull the page they're on.
	list.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputScroll || ev.Kind == ui.InputPointerMove && ev.Button >= 0 {
			view.userAt = lyricsNow()
		}
		return s.scrollsInside(ev)
	})
	// While words are found, the lyrics hold the line found in view, and
	// don't follow the song.
	if synced && active >= 0 && active != view.scrolled && !readingLyrics(view) && !finding {
		view.scrolled = active
		// The line sung asked the lyrics to glide to it: they don't jump
		// there too.
		if !s.stage.glided && !glided {
			view.list.ScrollTo(active, ui.Center)
		}
	}
	f.scroll(&view.list)
	s.stage.glided = false
}

// lyricsLead is how far ahead of the position synced lyrics light up, at
// the speed the track plays at: the position comes every 250 ms, in which
// the track moves on 250 ms at its speed, so a line lights up no later
// than it starts.
func lyricsLead(speed float64) time.Duration { return app.LyricsLead(speed) }

// lyricsCredit names where lyrics come from, and who gave them to it, as
// creditParts says.
func (s *shell) lyricsCredit(c *ui.Context, ly lyrics.Lyrics) {
	k := &s.lk
	// Lyrics written from nothing in Edit lyrics… have no source.
	if ly.Source == "" {
		return
	}
	ui.RichText(c).FontSize(k.captionSize()).TextColor(k.muted).Padding(16, 24).Children(func() {
		s.creditParts(c, ly)
	})
}

// creditParts writes the credit of the lyrics ly into a rich text: where
// they come from, linked to it for sources whose licence asks for the
// link, and who gave them to it, linked to their page, for sources that
// ask for that too, as Unison does: "lyrics from Unison · submitted by
// <name>".
func (s *shell) creditParts(c *ui.Context, ly lyrics.Lyrics) {
	k := &s.lk
	source := lyricsSourceName(ly.Source)
	credit := locales.LyricsCreditFrom(mark(0, source))
	if ly.By != "" {
		credit = locales.LyricsCreditFromBy(mark(0, source), mark(1, ly.By))
	}
	// The source and the one who gave them link to their pages, where the
	// source asks for it.
	linked := func(url string) func(text string) {
		return func(text string) {
			if url == "" {
				ui.Text(c, text)
			} else {
				s.linkOf(c, text, url)
			}
		}
	}
	inlineMessage(c, k.sentence(credit), linked(ly.SourceURL), linked(ly.ByURL))
}

func (s *shell) emptyIn(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(s.lk.bodySize()).TextColor(s.lk.muted).Padding(8, 24)
}

// trackMenu is the menu of a track: play it, queue it, start its radio,
// like it, keep it in a mix, go to its artist or album, open it on its
// service.
func (s *shell) trackMenu(m *ui.Menu, t media.Track) { s.trackMenuAt(m, t, -1) }

// trackMenuAt is the menu of a track of the queue, the entry at queued, or
// of another track when queued is -1: in the queue, Play plays that entry,
// and the entry can be taken out, but the current one.
func (s *shell) trackMenuAt(m *ui.Menu, t media.Track, queued int) {
	s.trackMenuOf(m, t, queued, false)
}

// trackMenuOf is trackMenuAt, with suggested set for a song of Picked for
// you: it can be hidden from suggestions (suggestions.go).
func (s *shell) trackMenuOf(m *ui.Menu, t media.Track, queued int, suggested bool) {
	if t.Source == media.SourceRadio {
		s.radioTrackMenu(m, t, queued)
		return
	}
	one := []media.Track{t}
	switch {
	case queued >= 0:
		if m.Item(locales.PlayerPlay()).Chosen() {
			s.p.PlayAt(queued)
		}
		if queued != s.st.Index && m.Item(locales.PanelPlayNext()).Chosen() {
			s.p.PlayNextAt(queued)
			s.notes = append(s.notes, notice(locales.PanelPlaysNext(t.Title)))
		}
		// A played entry stays: the queue moved on from it.
		if queued > s.st.Index && m.Item(locales.PanelRemoveFromQueue()).Chosen() {
			s.takeFromQueueAt(queued)
		}
	default:
		if m.Item(locales.PlayerPlay()).Chosen() {
			s.p.PlayTracks(one, 0)
		}
		if m.Item(locales.QueuesPlayInNew()).Chosen() {
			s.p.PlayTracksInNewQueue("", one, 0)
		}
		if m.Item(locales.PanelPlayNext()).Chosen() {
			s.playNextTrack(t)
		}
		if m.Item(locales.PanelAddToQueue()).Chosen() {
			s.queueTrack(t)
		}
		s.roomSongItem(m, t)
	}
	if !t.IsEpisode() && !media.Owned(t.Source) && m.Item(locales.PanelStartRadio()).Chosen() {
		s.startRadio(t)
	}
	m.Separator()
	liked := s.a.IsLiked(t.ID)
	label := locales.PanelLike()
	if liked {
		label = locales.PanelUnlike()
	}
	if m.Item(label).Chosen() {
		s.setLiked(t, !liked)
	}
	disliked := s.a.IsDisliked(t.ID)
	label = locales.PlayerDislike()
	if disliked {
		label = locales.PanelRemoveDislike()
	}
	if m.Item(label).Chosen() {
		s.setDisliked(t, !disliked)
	}
	s.blockArtistMenu(m, t)
	// A song autoplay added, or a shelf suggested, can be kept out of both.
	if suggested || queued >= 0 && queued < len(s.st.Queue) && s.st.Queue[queued].Radio {
		s.hideSuggestionItem(m, t)
	}
	s.librarySongItem(m, t)
	s.addToMenus(m, one)
	s.addToSpotifyMenu(m, one)
	s.downloadItems(m, t)
	s.localItems(m, t)
	s.copyItems(m, t)
	s.ownFileItems(m, t)
	s.exportItem(m, t)
	s.audioTrackItems(m, t)
	s.trackInfoItem(m, t)
	m.Separator()
	for _, a := range t.Artists {
		if a.ID != "" {
			if m.Item(locales.PanelGoToArtist(a.Name)).Chosen() {
				s.navigate(artistPath(a.ID))
			}
			break
		}
	}
	if t.Album != nil && t.Album.ID != "" {
		if m.Item(locales.PanelGoToAlbum()).Chosen() {
			s.navigate(albumPath(t.Album.ID))
		}
	}
	s.episodeItems(m, t)
	if t.URL != "" {
		u := t.URL
		if m.Item(locales.PanelOpenIn(sourceName(t.Source))).Chosen() {
			s.openExternal(u)
		}
	}
	s.copySongItems(m, t)
	s.shareItem(m, s.songShare(t))
	if t.Source == media.SourceSpotify && !t.IsEpisode() {
		if m.Item(locales.PanelFindMatch()).Chosen() {
			if err := s.svc.Player.ForgetMatch(t.ID); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			} else {
				s.notes = append(s.notes, notice(locales.PanelMatchForgotten()))
			}
		}
	}
	s.movingCoverItem(m, t)
	// What plugins add to the menu of every track.
	if actions := s.plugins.TrackActions(); len(actions) > 0 {
		m.Separator()
		for _, a := range actions {
			if m.Item(a.Label).Chosen() {
				a.Run(t)
			}
		}
	}
}

// copyLinkItem is a menu's way to share what has a page on its service, at
// rawURL: it copies that link, which anyone can open. Without a link, the
// menu has no such item.
func (s *shell) copyLinkItem(m *ui.Menu, rawURL string) {
	if rawURL != "" && m.Item(locales.PanelCopyLink()).Chosen() {
		copyText(rawURL)
		s.notes = append(s.notes, notice(locales.PanelLinkCopied()))
	}
}

// startRadio plays track, then tracks like it.
func (s *shell) startRadio(t media.Track) {
	if media.Owned(t.Source) {
		s.notes = append(s.notes, notice(locales.PanelRadioSources()))
		return
	}
	s.notes = append(s.notes, notice(locales.PanelStartingRadio(t.Title)))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found, err := s.svc.Catalog.Radio(ctx, t)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.p.PlayRadioAs(locales.QueuesRadio(t.Title), t, found)
		})
	}()
}

// lyricsSourceName is the name of where lyrics came from, as the window
// says it: the services' own names, and YouTube's captions in its
// language.
func lyricsSourceName(source string) string {
	switch source {
	case app.CaptionsSource:
		return locales.LyricsSourceCaptionsName()
	case app.YouTubePageSource:
		return locales.LyricsSourceYouTubePageName()
	}
	return source
}
