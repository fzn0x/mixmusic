package main

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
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
func (s *shell) sidePanel() {
	k, pg := &s.lk, s.cur
	panel := ui.Column().Style(mygostyle.Width(s.panelWidth), mygostyle.NoShrink(true),
		mygostyle.Background(func() mygostyle.Color { s.prefs.Get(); return s.panelFill(k.surface) }))
	// Swapped, the panel is at the start of the window: its room and its
	// line are on the other side.
	swapped := func() bool { return s.prefs.Get().SwapSides }
	room := func(on bool) func() float32 {
		return func() float32 {
			if swapped() == on {
				return k.margin
			}
			return 0
		}
	}
	switch {
	case k.floating:
		// In the Glass layout, between the top bar and the player bar, which
		// lie over the pane.
		foot := func() float32 { return s.footRoom() + floatMargin }
		panel.Style(mygostyle.MarginTop(s.topRoom), mygostyle.MarginBottom(foot), mygostyle.MarginStart(room(true)), mygostyle.MarginEnd(room(false)),
			mygostyle.Radius(k.radius), mygostyle.Overflow(mygostyle.Clip))
		k.outlined(panel)
	default:
		// A border's width of each side is a constant, not a function's.
		panel.Style(mygostyle.BorderWidth(mygostyle.Pad(0, 0, 0, k.line).Logical()),
			mygostyle.When(swapped, mygostyle.BorderWidth(mygostyle.Pad(0, k.line, 0, 0).Logical())), mygostyle.BorderColor(k.border))
	}
	s.heads.panel = panel
	landmark(panel, ui.RoleComplementary, func() string {
		switch s.panel.Get() {
		case panelQueue:
			return locales.PanelUpNext()
		case panelComments:
			return locales.CommentsTitle()
		}
		return s.lyricsTitle()
	})
	panel.Children(func() {
		ui.DynamicOn(s.panel.Get, func(p string) {
			s.inPage(pg, func() {
				switch p {
				case panelQueue:
					s.queuePanel()
				case panelComments:
					s.commentsPanel()
				default:
					s.lyricsPanel()
				}
			})
		})
	})
}

// panelHead titles the panel, with its actions and a close button.
func (s *shell) panelHead(title string, actions func()) {
	k := &s.lk
	title = k.words(title)
	size := k.pivotSize()
	if k.headings != headingsLight {
		size = 22 * k.heads()
	}
	// The actions go under a large title, which keeps a line.
	under := actions != nil && k.large()
	ui.Row().Style(mygostyle.Padding(16, 16, 12), mygostyle.PaddingStart(24), mygostyle.Gap(8), mygostyle.NoShrink(true)).Children(func() {
		heading(ui.Text(title).Style(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(k.titleWeight())), mygostyle.Font(k.display), mygostyle.LetterSpacing(k.tracking(-0.02, size)), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0)), headTitle)
		if actions != nil && !under {
			actions()
		}
		s.iconButton("close-panel", "close", locales.PanelClose(title), false, 16).OnClick(func() {
			s.showPanel("")
		})
	})
	if under {
		ui.Row().Style(mygostyle.Padding(0, 16, 12), mygostyle.PaddingStart(24), mygostyle.Gap(8), mygostyle.Wrap(true), mygostyle.NoShrink(true)).Children(actions)
	}
}

// queuePanel lists the track playing, and what plays next, with the bar
// of the entries selected over its foot (queueselect.go). Save saves the
// queue (savequeue.go).
func (s *shell) queuePanel() {
	s.panelHead(locales.PanelUpNext(), func() {
		s.queuesButton("queues")
		s.saveQueueButton("save-queue")
		s.clearQueueButton()
	})
	s.queueEntries()
	s.queuePickBar()
}

// upcoming is how many entries of the queue come after the one playing.
func (s *shell) upcoming() int {
	return upcomingOf(s.st)
}

// upcomingOf is how many entries of the queue of st come after the one
// playing.
func upcomingOf(st player.State) int {
	if q, at := st.Queue, st.Index; at+1 < len(q) {
		return len(q) - at - 1
	}
	return 0
}

// clearQueueButton clears what plays next, while something does.
func (s *shell) clearQueueButton() {
	k := &s.lk
	ui.Show(func() bool { return upcomingOf(s.play.Get()) > 0 }, func() {
		clear := s.buttonBase().Key("clear-queue").Label(locales.PanelClearQueue()).Style(mygostyle.Cursor(mygostyle.CursorPointer))
		clear.OnClick(func() {
			s.p.ClearUpcoming()
		})
		clear.Children(func() {
			ui.Text(k.words(locales.PanelClear())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.accent))
		})
	})
}

// A line of the queue's list: a heading, an entry played, the one playing
// or one to come, or the words of an empty queue.
const (
	qlPlayedHead = iota + 1
	qlPlayed
	qlNowHead
	qlCurrent
	qlUpcoming
	qlEmpty
)

// queueLine is a line of the queue's list: its kind, and the entry's UID,
// and why the queue passes over it, if it does. A row is made again as its
// line changes, which its place in the queue doesn't make it do: a row that
// moves keeps the focus that is in it.
type queueLine struct {
	kind int
	uid  string
	skip string
	// radio is set for an entry a radio added, suggested for one Smart
	// Shuffle mixed in, and tags counts the changes of the tags of its
	// file.
	radio, suggested bool
	tags             int
	// gap leaves room under the entry: the last one played, and the one
	// playing while more come.
	gap bool
}

// queueLines are the lines of the queue of st, after the entries played
// before the one playing, which have a heading of their own.
func queueLines(st player.State) []queueLine {
	q, at := st.Queue, st.Index
	var out []queueLine
	if at > 0 && at <= len(q) {
		out = append(out, queueLine{kind: qlPlayedHead})
		for i := 0; i < at; i++ {
			out = append(out, queueLine{kind: qlPlayed, uid: q[i].UID, skip: q[i].Skip, radio: q[i].Radio, suggested: q[i].Suggested, tags: q[i].Tags, gap: i == at-1})
		}
	}
	if cur, ok := st.Current(); ok {
		out = append(out, queueLine{kind: qlNowHead}, queueLine{kind: qlCurrent, uid: cur.UID, radio: cur.Radio, suggested: cur.Suggested, tags: cur.Tags, gap: upcomingOf(st) > 0})
	}
	if upcomingOf(st) == 0 {
		return append(out, queueLine{kind: qlEmpty})
	}
	for i := at + 1; i < len(q); i++ {
		out = append(out, queueLine{kind: qlUpcoming, uid: q[i].UID, skip: q[i].Skip, radio: q[i].Radio, suggested: q[i].Suggested, tags: q[i].Tags})
	}
	return out
}

// queueKey is the key of a line of the queue's list.
func queueKey(l queueLine) string {
	switch l.kind {
	case qlPlayedHead:
		return "head-played"
	case qlNowHead:
		return "queue-now"
	case qlEmpty:
		return "empty"
	}
	return "q-" + l.uid
}

// queueEntries is the track playing and what plays next, as the queue panel
// and the phone's now playing sheet list them, after the entries played
// before it (#1256): the list shows Now playing at its top as it opens and
// as the next entry plays, the played ones a scroll up away. The queue of a
// long playlist holds thousands of entries: the list builds those near the
// view, and the others take their room.
func (s *shell) queueEntries() {
	k := &s.lk
	lines := func() []queueLine { return queueLines(s.play.Get()) }
	// The sheet has a chip for the queue, and no title over it.
	level := headSection
	if s.phone.sheetSig().Peek() {
		level = headTitle
	}
	// While entries are selected, the last can be scrolled out from under
	// their bar.
	foot := func() float32 {
		if s.queuePicking() {
			return 24 + pickBar + pickGap
		}
		return 24
	}
	n := s.rowStops("queue", func() []string {
		ls := lines()
		uids := make([]string, len(ls))
		for i, l := range ls {
			uids[i] = l.uid
		}
		return uids
	}, queueRowHeight)
	// The remove button shows under the pointer alone.
	n.bare = func() bool { return !onPhone && !s.queuePicking() }
	list := ui.List(lines, queueKey, func(l queueLine, r ui.ListRow) {
		if l.uid == "" {
			// A heading, or the words of an empty queue, is no item of the
			// list to screen readers, which read it as what it is.
			r.Element().Role(ui.RoleNone)
		}
		switch l.kind {
		case qlPlayedHead:
			heading(ui.Text(k.words(locales.PanelPlayed())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Padding(0, 8, 6)), level)
		case qlNowHead:
			heading(ui.Text(k.words(locales.NowPlayingTitle())).Key("queue-now").Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.accent), mygostyle.Padding(0, 8, 6)), level)
		case qlEmpty:
			text := locales.PanelQueueEmpty()
			if s.play.Peek().Index < 0 {
				text = locales.PanelQueueStart()
			}
			ui.Text(text).Style(mygostyle.FontSize(k.bodySize()), mygostyle.TextColor(k.muted), mygostyle.Padding(16, 8))
		default:
			q := s.play.Peek().Queue
			i := slices.IndexFunc(q, func(it player.Item) bool { return it.UID == l.uid })
			if i < 0 {
				return
			}
			place := func() (at, of int) { return s.queuePlace(l.uid) }
			ui.Effect(func() { r.Element().PositionInSet(place()) })
			placeRow(r.Element(), place)
			n.row(r.Element(), l.uid, r.Index)
			if !l.gap {
				s.queueRow(r.Element(), q[i], l.kind)
				return
			}
			ui.Column().Style(mygostyle.Padding(0, 0, 12)).Children(func() { s.queueRow(r.Element(), q[i], l.kind) })
		}
	}).EstimatedRowHeight(k.queueRow()).Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Padding(func() mygostyle.Edges { return mygostyle.Pad(0, 12, foot(), 12) })).Label(locales.PanelUpNext())
	n.own, n.reveal = &list.Element, list.Reveal
	s.readsIn(list.Element)
	n.hold(list.Element, func(i int) { list.Keep(func() []int { return []int{i} }) })
	// The headings are lines of the list, and no entries of it.
	ui.Effect(func() { list.PositionInSet(0, len(s.play.Get().Queue)) })
	// The entry Now playing is at the top, as the queue opens and as the next
	// entry plays.
	ui.Watch(s.curUID.Get, func(uid, _ string) {
		if uid == "" {
			return
		}
		ls := lines()
		if ls[0].kind != qlPlayedHead {
			return
		}
		at := slices.IndexFunc(ls, func(l queueLine) bool { return l.kind == qlNowHead })
		ui.Current().Post(func() { list.ScrollTo(at, mygostyle.Start) })
	})
}

// queuePlace is the place of the entry uid in the queue, from 1, at of of: by its
// UID, as MyGo doesn't tell a row with the focus of its index.
func (s *shell) queuePlace(uid string) (at, of int) {
	q := s.play.Get().Queue
	return slices.IndexFunc(q, func(it player.Item) bool { return it.UID == uid }) + 1, len(q)
}

// queueDrag is an entry of the queue dragged, by its UID: what plays may
// move it meanwhile.
type queueDrag struct{ uid string }

// queueDraggable lets the user drag row, the upcoming entry of uid, onto
// another, which takes it in its place, as the web interface's queue does:
// a line of the accent on an entry shows where it would go. With Shift held
// as the drag starts the row slides instead (rowswipe.go).
func (s *shell) queueDraggable(row ui.Element, uid string) {
	at := func(uid string) int {
		return slices.IndexFunc(s.st.Queue, func(it player.Item) bool { return it.UID == uid })
	}
	c := ui.Current()
	row.DragFrom(func() any {
		if c.Modifiers()&ui.Shift != 0 {
			return nil
		}
		return queueDrag{uid}
	})
	swipesFirst(row)
	dragOrder(s, row, func(d queueDrag) orderLine {
		switch from := at(d.uid); {
		case from < 0 || d.uid == uid:
			return lineNone
		case from > at(uid):
			return lineTop
		}
		return lineBottom
	}, func(d queueDrag) {
		s.p.Move(at(d.uid), at(uid))
		tick(feelSelection)
	})
}

// queueRowHeight is the height of an entry of the queue, at the usual size of
// the text, and queueRow at the user's.
const queueRowHeight = 56

func (k *look) queueRow() float32 { return k.tall(queueRowHeight, k.rowText()...) }

// queueRow is an entry of the queue, of kind qlPlayed, qlCurrent or
// qlUpcoming; the current one floods with the accent, and one the queue
// passes over, or one played, is muted. A played entry plays again and has
// its menu, but doesn't drag, swipe or select: the queue moved on from it.
// Its line in the list, line, is named by all it shows (nameRow).
func (s *shell) queueRow(line ui.Element, it player.Item, kind int) {
	k := &s.lk
	t := it.Track
	uid := it.UID
	current, played := kind == qlCurrent, kind == qlPlayed
	rowKey := "q-" + uid
	// The place of the entry in the queue, as it is now: the queue moves
	// entries.
	at := func() int { return slices.IndexFunc(s.st.Queue, func(x player.Item) bool { return x.UID == uid }) }
	// What a tap on a phone's entry does, but for the current one's words.
	tap := func() {
		switch {
		case s.queuePicking():
			s.queuePickClick(at(), uid, ui.Current().Modifiers())
		case current:
			s.p.Toggle()
		default:
			s.p.PlayAt(at())
		}
	}
	pressRow(line, tap)
	under := s.queueUnder(it, current)
	s.nameRow(line, t, func() bool { return current }, is(rowSays(t.Title, under, rowLength(t))), "")
	hov := ui.NewSignal(false)
	row := ui.Row().Key(rowKey).Style(mygostyle.Height(k.queueRow()), mygostyle.Padding(0, 8), mygostyle.Gap(10), mygostyle.Radius(k.radiusSm), mygostyle.Cursor(mygostyle.CursorDefault))
	s.rowHover(row, hov)
	ink, sub := k.text, k.muted
	skipped := it.Skip != "" && !current
	missing := s.missingFile(t)
	if skipped || missing || played {
		ink = k.muted
	}
	switch {
	case current:
		row.Style(mygostyle.Background(k.selected))
		ink, sub = k.selectedText, k.selectedSub
	default:
		row.Style(s.hover(mygostyle.Background(k.hover)))
	}
	menu := func(m *ui.Menu) {
		s.trackMenuAt(m, t, at())
		if !played {
			s.queuePickItem(m, it)
		}
	}
	s.rowMenu(line, row, menu)
	s.rowRing(line, row, func() bool { return current })
	play := func() {
		if current {
			s.p.Toggle()
		} else {
			s.p.PlayAt(at())
		}
	}
	enterPlays(line, play)
	// While entries are selected, a click selects, and a double click is
	// two of them.
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 && !current && !s.queuePicking() && !s.swipe.swiped(rowKey) {
			s.p.PlayAt(at())
		}
	})
	if !played {
		s.queuePickRow(row, uid, rowKey, current)
	}
	if kind == qlUpcoming {
		s.queueDraggable(row, uid)
		s.queueMoveKeys(line, uid, t)
	}
	// What the entry does as it swipes (rowswipe.go).
	slid := s.swipeEntry(row, rowKey, it, current || played)
	row.Style(mygostyle.X(slid))
	row.Children(func() {
		ui.Show(func() bool { return slid() != 0 }, func() {
			s.swipeStrip(rowKey, slid, s.queueSwipeActs(it, current))
		})
		says := s.rowButton(line, songSays(t), func() string { return rowSays(s.rowPlays(current), s.queueNote(it, current)) }, play)
		if says.Valid() {
			ui.Effect(func() { says.PositionInSet(s.queuePlace(uid)) })
		}
		if !played {
			s.queuePickBox(uid, it)
		}
		art := s.rowPlay("q-art-"+uid).Style(mygostyle.Width(40), mygostyle.Height(40), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).Label(func() string {
			if current && s.playing.Get() {
				return locales.TracksPause(t.Title)
			}
			return locales.PanelPlayTrack(t.Title)
		})
		art.OnClick(play)
		art.Children(func() {
			s.cover("q-cover-"+uid, t.Artwork, 40, false)
			if !current {
				ui.Show(hov, func() {
					ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(40), mygostyle.Height(40), mygostyle.Background(k.scrim), mygostyle.Radius(k.scrimRadius()), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
						ui.Icon(icon("play")).Style(mygostyle.FontSize(14), mygostyle.TextColor(k.text))
					})
				})
			}
		})
		s.queueWords(tap, it, current, func() {
			s.queueTitle(rowKey, t, skipped && it.Skip == player.SkipExplicit, ink, sub, hov.Get)
			ui.Row().Style(mygostyle.Gap(6), mygostyle.MinWidth(0)).Children(func() {
				s.sourceMark(t.Source, current)
				ui.Dynamic(func() { s.downloadMark("q-dl-"+uid, t, current) })
				s.hoverScrollText(rowKey+"-sub", under, k.smallSize(), 0, sub, hov.Get)
			})
		}, func() {
			if length := rowLength(t); length != "" {
				ui.Text(length).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(sub), mygostyle.FontFeatures("tnum")).AccessHidden(true)
			}
		})
		if !current && !played {
			// A played entry has none: the queue moved on from it.
			ui.Show(func() bool { return hov.Get() && !s.queuePicking() }, func() {
				s.iconButton("q-remove-"+uid, "close", locales.PanelRemoveTrack(t.Title), false, 14).OnClick(func() {
					s.takeFromQueue(uid, t.Title)
				})
			})
		}
		// A finger has no right click, and holding an entry drags it: on a
		// phone or a tablet the menu has a button, as a track's row has.
		if onPhone {
			s.rowMenuOn(s.iconButton("q-more-"+uid, "more", locales.TracksMoreFor(t.Title), false, 18), menu)
		}
	})
}

// queueUnder is what the entry it says under its title: its artists, that a
// radio added it or Smart Shuffle mixed it in, and why the queue passes
// over it, if it does.
func (s *shell) queueUnder(it player.Item, current bool) string {
	line := names(it.Track.Artists)
	switch {
	case it.Radio:
		line = locales.PanelRadioLine(line)
	case it.Suggested:
		line = locales.PanelSuggestedLine(line)
	}
	if gone := s.queueGone(it.Track); gone != "" {
		return gone
	}
	if it.Skip == "" || current {
		return line
	}
	switch it.Skip {
	case player.SkipMadeWithAI:
		// A click still plays it.
		return locales.PanelMadeWithAI(line)
	case player.SkipExplicit:
		return locales.PanelHiddenNote(line)
	case player.SkipBlocked:
		// A click still plays it.
		return locales.PanelBlockedArtist(line)
	case player.SkipMusicVideo:
		// The settings hide music videos: a click still plays it.
		return locales.PanelMusicVideo(line)
	}
	return locales.PanelSkipped(line)
}

// queueGone is what the entry of t says in place of its artists while its file
// can't be found: "" for one that can.
func (s *shell) queueGone(t media.Track) string {
	if !s.missingFile(t) {
		return ""
	}
	if problem := s.svc.LocalFiles.ShareProblem(t.ID); problem != "" {
		// Plain http's words start as a toast's, in lowercase.
		return s.lk.sentence(problem)
	}
	return locales.PanelFileNotFound()
}

// queueNote is why the entry it doesn't play as the queue comes to it, without
// its artists (queueUnder): "" for one that plays.
func (s *shell) queueNote(it player.Item, current bool) string {
	if gone := s.queueGone(it.Track); gone != "" || current {
		return gone
	}
	switch it.Skip {
	case "":
		return ""
	case player.SkipMadeWithAI:
		return locales.AiHiddenNote()
	case player.SkipExplicit:
		return locales.ExplicitTagHidden()
	case player.SkipBlocked:
		return locales.BlockedNote()
	case player.SkipMusicVideo:
		return locales.VideosHiddenNote()
	}
	return locales.TracksDisliked()
}

// queueWords is an entry's words, its title and artists as lines fills
// them and its length as tail does, which screen readers read in its line's
// name. On a phone or a tablet they are an upcoming entry's face (#1253): a
// button that does tap, which plays the entry, or selects it while entries
// are selected. A swipe from it scrolls the list, as one from a button does,
// and a finger held still on it lifts the row to reorder it, as Android's lists
// do. Up to MyGo's beta.17 the row itself dragged at once under a finger.
func (s *shell) queueWords(tap func(), it player.Item, current bool, lines, tail func()) {
	words := func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).AccessHidden(true).Children(lines)
		tail()
	}
	if !onPhone || current {
		words()
		return
	}
	face := s.buttonBase().Key("q-face-"+it.UID).Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.Justify(mygostyle.Start), mygostyle.Gap(10)).Label(it.Track.Title)
	// The cover's button does the same, and is read.
	face.AccessHidden(true).TabStop(false)
	face.OnClick(tap)
	face.Children(words)
}

// lyricsPanel shows the lyrics of the track playing, or the details of an
// episode.
func (s *shell) lyricsPanel() {
	pg := s.cur
	// Made again as the track changes: what it fetches is the panel's.
	ui.DynamicOn(s.curEntry.Get, func(entryNow) {
		// An episode has details, not lyrics: nothing to show full screen.
		var actions func()
		if cur, ok := s.play.Peek().Current(); ok && !cur.Track.IsEpisode() {
			t := cur.Track
			actions = func() {
				s.iconButton("lyrics-stage", "expand", locales.LyricsFullScreen(), false, 16).OnClick(func() {
					s.toggleStage()
				})
				// The floating lyrics, shown or hidden (floatinglyrics.go).
				s.floatingLyricsButton()
				// Find in the lyrics, beside Close, once they came (lyricsfind.go).
				ui.Show(func() bool {
					s.loadsVer.Get()
					return s.findableLyrics(t)
				}, func() { s.lyricsFindButton("panel", 16) })
			}
		}
		s.panelHead(ui.Untrack(s.lyricsTitle), actions)
		s.inPage(pg, func() { s.lyrics(false) })
	})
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
	// (lyricspreview.go), previewBall what its line tells its ball, and
	// previewGround the cover moving behind it.
	previewAt     time.Time
	previewBall   ballRig
	previewGround movingGround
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

// lyricLine is a line of a lyrics view's list, by its place: the last is the
// credit.
type lyricLine struct{ i int }

// lyricsScroll is the line a lyrics view last scrolled to, when the user
// last scrolled it (lyricsNow), the list as it was last made, and its box
// that finds lines, which the full-screen lyrics have none of
// (lyricsfind.go).
type lyricsScroll struct {
	list     *ui.ListElement[lyricLine, int]
	scrolled int
	userAt   time.Time
	// reading is set as the user scrolls the lyrics to read them, until
	// lyricsPause passed since, which stopRead waits for: the full-screen
	// lyrics' lines follow it (read).
	reading  *ui.Signal[bool]
	stopRead func()
	find     lyricsFind
	// keys is where the keyboard is in them, nil for none (lyricskeys.go), and
	// rest what has the focus in a full-screen view while nothing of it does.
	keys *lyricsKeys
	rest ui.Element
}

// read tells that the user scrolled view now, to read in it: it stops
// following the song, and the full-screen lyrics' lines all read, until
// lyricsPause passes without another scroll (readingLyrics).
func (view *lyricsScroll) read() {
	view.userAt = lyricsNow()
	view.reading.Set(true)
	if view.stopRead != nil {
		view.stopRead()
	}
	view.stopRead = ui.Current().After(lyricsPause(), func() {
		view.stopRead = nil
		view.reading.Set(view.keysAway())
	})
}

// stopReading has view follow the song again at once.
func (view *lyricsScroll) stopReading() {
	view.userAt = time.Time{}
	view.reading.Set(false)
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

// readingLyrics tells whether the user scrolled view to read in it, or went
// to a line of it by a key, and it doesn't follow the song yet.
func readingLyrics(view *lyricsScroll) bool {
	return view.keysAway() || lyricsNow().Sub(view.userAt) <= lyricsPause()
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
func (s *shell) lyrics(large bool) { s.lyricsWith(lyricsOptions{large: large}) }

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

// lyricState is what the rows of the lyrics follow of the song: the line
// sung, whether a break in the singing is under way, and the line it comes
// before.
type lyricState struct {
	active  int
	resting bool
	before  int
	// finding is whether the box of Find in the lyrics holds words, and
	// found counts the changes of the lines it found (lyricsfind.go).
	finding bool
	found   int
	// ink is the ink of the line sung, which follows the accent.
	ink mygostyle.Color
	// flat has no line of the full-screen lyrics blur (stageState.flat).
	flat bool
}

// lyricsWith is lyrics for the options o. It is made again as the track,
// the lyrics or the settings change; the line sung moves within, as the
// rows follow it.
func (s *shell) lyricsWith(o lyricsOptions) {
	s.island(func() {
		s.curEntry.Get()
		s.prefs.Get()
		s.lyricsBody(o)
	})
}

// lyricsBody builds the lyrics of the track playing, for lyricsWith.
func (s *shell) lyricsBody(o lyricsOptions) {
	c := ui.Current()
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
	view.remakeKeys(s.visitMade())
	cur, ok := s.st.Current()
	if !ok {
		s.lyricsEmpty(o, locales.LyricsPlayToSee())
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		// An episode has its details in their place (episodedetails.go); the
		// full-screen lyrics close for it (lyricsstage.go).
		if o.stage == nil {
			s.episodeDetails(t, o.large)
		}
		return
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	switch {
	case !l.done:
		s.lyricsEmpty(o, locales.LyricsLooking())
		return
	case l.err != nil:
		s.lyricsEmpty(o, errorText(l.err))
		// A track without lyrics stays so; a failure may pass. The
		// full-screen lyrics refresh with the page (F5) instead. Another
		// source may have them (lyricspick.go).
		if o.stage == nil {
			ui.Row().Style(mygostyle.Padding(0, 24, 8), mygostyle.GapX(16), mygostyle.GapY(8), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center)).Children(func() {
				if !errors.Is(l.err, lyrics.ErrNotFound) {
					s.button("lyrics-retry-"+where, locales.WidgetsTryAgain(), false).OnClick(func() {
						s.forget(lyricsKey(t))
					})
				}
				s.lyricsSourceButton(t, nil, where)
			})
		}
		return
	case l.value.Instrumental:
		s.lyricsEmpty(o, locales.LyricsInstrumental())
		if o.stage == nil {
			ui.Row().Style(mygostyle.Padding(0, 24, 8)).Children(func() { s.lyricsSourceButton(t, nil, where) })
		}
		return
	}
	ly := l.value
	if ls.track != lyricsTrackKey(t) {
		ls.track, ls.panel.scrolled, ls.page.scrolled, ls.stage.scrolled = lyricsTrackKey(t), -1, -1, -1
		ls.full.scrolled = -1
	}
	picking := s.lyricPick.picking(t.ID)
	var keys *lyricsKeys
	if picking {
		view.dropKeys(nil)
	} else {
		keys = s.makeKeys(view, ly, ls.track)
	}
	synced := ly.Synced && !s.set.LyricsPlain
	quiet := o.stage != nil || o.full
	x := s.lyricsChoicesWith(t, ly, where, lyricsChoiceOptions{quiet: quiet})
	if !quiet {
		s.lyricsShareBar(t, ly, where)
		if ly.Note != "" {
			s.lyricsNote(ly.Note)
		}
	}
	// The lyrics' time is the song's, moved by their timing (lyricsoffset.go).
	shift := s.lyricsShift(t, ly)
	// The line sung, and a break in the singing under way: its dots show
	// under the line sung, or over the first line, before it, and the line
	// sung goes out, as one sung (lyricsbreaks.go). The full-screen lyrics
	// keep it lit, as the ball waits on its last word. Find in the lyrics:
	// its box, and the lines it found (lyricsfind.go).
	f := &view.find
	f.ready()
	if view.reading == nil {
		view.reading = ui.NewSignal(false)
	}
	finding := func() bool { return false }
	if !quiet {
		finding = s.lyricsFindOn(view, lyricsFindIn{where: where, t: t, ly: ly, x: x, synced: synced, shift: shift})
	}
	state := ui.NewMemo(func() lyricState {
		st := lyricState{active: -1, finding: finding(), found: f.steps.Get(), ink: s.look.Get().lyricsLitInk()}
		if !synced {
			return st
		}
		st.flat = o.stage != nil && s.stage.flatLines().Get()
		s.pos.Get()
		st.active = s.sungAt(t, ly)
		if !st.finding {
			brk, resting := s.breakNow(t, ly, st.active)
			st.resting, st.before = resting, brk.before
		}
		return st
	})
	size, sub := k.bodySize(), k.smallSize()
	if o.large {
		size, sub = k.headSize(2), k.bodySize()
	}
	// The lyrics' own size, over Text size and Zoom, and the room between
	// their lines (lyricslook.go).
	scale := s.lyricsTextScale()
	size, sub = size*scale, sub*scale
	if o.full {
		// The full-screen player's own, which steps with the window's width.
		size = float32(fullLyricsSize(c.Size().Get().Width, s.set.FullPlayerLyricsMove))
		sub = size / 2
	}
	padY := 4 * s.lyricsSpacing()
	// The ball, and the room each line keeps for it, are for synced lyrics with
	// words timed: the others have no ball to keep room for.
	ball := o.stage != nil && s.set.LyricsBall && synced && slices.ContainsFunc(ly.Lines, func(l lyrics.Line) bool { return len(l.Words) > 0 })
	still := c.Preferences().ReduceMotion
	lines := make([]lyricLine, len(ly.Lines)+1)
	for i := range lines {
		lines[i] = lyricLine{i}
	}
	// Lyrics the user scrolls, to read back say, stop following the song
	// for a while, and never pull the page they're on. The wheel tells the
	// box around the list, and a finger the lines it is on: a handler of the
	// list's own would take the place of its scrolling.
	scrolled := func(ev ui.ScrollEvent) bool {
		view.read()
		return s.scrolledInside(ev)
	}
	// The lines of the full-screen lyrics ripple into place.
	var rip *stageRipple
	if o.stage != nil && !still {
		rip = newStageRipple()
	}
	var list *ui.ListElement[lyricLine, int]
	column := ui.Column().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).OnScroll(scrolled)
	column.Children(func() {
		list = ui.List(lines, func(l lyricLine) int { return l.i }, func(l lyricLine, r ui.ListRow) {
			if !picking {
				var sung func() bool
				if synced {
					sung = func() bool { return state.Get().active == l.i }
				}
				s.lyricsKeysRow(keys, r.Element(), l.i, o.stage != nil, sung)
			}
			// On a phone the line's row tells its words and is pressed, and what is
			// in it is out of a screen reader's way: that is made again as the song
			// goes on, and a reader in it lost its place in the lyrics.
			told := onPhone && lyricsRowsTell && !television() && !picking && l.i < len(ly.Lines)
			if told {
				text, roman, meaning := x.line(l.i, ly.Lines[l.i].Text)
				lyricsRowTold(r.Element(), text, roman, meaning)
				if synced {
					readerPresses(r.Element(), func() {
						if !s.st.Loading {
							s.seekLine(ly.Lines[l.i], shift)
						}
					})
				}
			}
			row := ui.Column().OnScroll(scrolled)
			if rip != nil {
				rip.add(l.i, row)
			}
			row.Children(func() {
				i := l.i
				if i == len(ly.Lines) {
					if o.stage != nil {
						s.stageCredit(ly)
					} else {
						s.lyricsCredit(ly)
					}
					return
				}
				// The line follows the song: it is made again as the line sung, or a
				// break, changes, and moves from the look it had to its new one.
				was := &lineWas{}
				// Its menu is on a box around it, the same in every view (lyricscopy.go).
				s.contextMenu(ui.Column(), func(m *ui.Menu) { s.lyricsCopyItems(m, ly, x, i) }).AccessHidden(told).Children(func() {
					ui.DynamicOn(state.Get, func(st lyricState) {
						s.lyricLineBody(lyricLineOf{
							was: was, o: o, t: t, ly: ly, x: x, f: f, i: i, st: st, synced: synced, finding: st.finding, picking: picking, ball: ball,
							shift: shift, size: size, sub: sub, padY: padY, litInk: st.ink, still: still, reading: readingLyrics(view), where: where,
							readingNow: view.reading.Get,
						})
					})
				})
			})
		})
		list.Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
	})
	list.Key("lyrics-" + where + "-" + t.ID).Label(locales.EpisodeLyrics())
	view.list = list
	s.innerScroller(column, list.Element)
	s.readRoom(readRoom{box: list.Element, over: o.stage != nil, went: view.read})
	// A list made anew scrolls to the line sung, wherever the one before
	// was (a translation that lands makes it again).
	view.scrolled = -1
	if o.stage != nil || o.full {
		// Room above the first line and below the last, so that the line sung
		// can sit in its place even at the song's ends.
		size := c.Size()
		pad := func() mygostyle.Edges {
			h := 0.38 * size.Get().Height
			return mygostyle.Pad(h, 0, h, 0)
		}
		if o.stage != nil {
			column.Mask(stageEdges).Draw(func(p *ui.Painter, r ui.Rect) { s.stage.seeLines(c, p, r.H) })
			text, over, under := s.stageLineRoom(*o.stage, s.stage.lineScale(), s.lyricsSpacing(), ball)
			list.Overscan(stageRows(size.Peek().Height, over+text*o.stage.leading+under))
			// The strip the list shows makes a scroll bar that tells nothing.
			list.Scrollbars(false)
			pad = func() mygostyle.Edges { return stageRoom(cmp.Or(s.stage.linesHeight().Get(), size.Get().Height)) }
			// In a column of another height, the line sung goes to its place again.
			ui.Watch(s.stage.linesHeight().Get, func(_, _ float32) {
				if active := view.scrolled; active >= 0 && !readingLyrics(view) {
					c.Post(func() { list.ScrollTo(active, mygostyle.Center) })
				}
			})
		}
		list.Style(mygostyle.Padding(pad))
	}
	// The lyrics follow the song to the line sung: they glide to it, or ripple,
	// when the song goes on to it from a line near, and from afar, or at first,
	// they jump. While words are found, they hold the line found in view, and
	// don't follow the song; once none are, they go back to it at once.
	type follow struct {
		active, found int
		finding       bool
	}
	if !picking {
		s.lyricsKeys(view, keys, list, lyricsKeysIn{ly: ly, synced: synced, shift: shift,
			active: func() int { return state.Get().active },
			holds:  func() bool { return state.Get().finding },
			found: func() int {
				// As another of the lines found is the current one.
				state.Get()
				if line, ok := f.current(); ok {
					return line
				}
				return -1
			}})
	}
	ui.Watch(func() follow {
		st := state.Get()
		return follow{active: st.active, found: st.found, finding: st.finding}
	}, func(v, prev follow) {
		defer func() {
			if line, ok := f.current(); ok && f.moved {
				list.ScrollTo(line, mygostyle.Center)
			}
			f.moved = false
		}()
		if prev.finding && !v.finding {
			view.scrolled = -1
		}
		active := v.active
		if !synced || active < 0 || active == view.scrolled || readingLyrics(view) || v.finding {
			return
		}
		was := view.scrolled
		view.scrolled = active
		if glides(was, active, s.steadyLyrics()) {
			ui.Current().Post(func() {
				if rip != nil && rip.to(list.Element, active) {
					list.ScrollTo(active, mygostyle.Center)
					return
				}
				list.ScrollTo(active, mygostyle.Center, lyricsGlide)
			})
			return
		}
		ui.Current().Post(func() {
			if rip != nil {
				rip.stop()
			}
			list.ScrollTo(active, mygostyle.Center)
		})
	})
}

// lyricsRowsTell is off in tests that look for a line as it is drawn, whose row
// has its name.
var lyricsRowsTell = true

// lyricsRowTold has row tell a screen reader what its line of the lyrics shows:
// text, that in Latin letters, and its translation, "" for one it has none of.
func lyricsRowTold(row ui.Element, text, roman, meaning string) {
	if text == "" {
		text = "♪"
	}
	row.Label(strings.Join(slices.DeleteFunc([]string{text, roman, meaning}, func(part string) bool { return part == "" }), ", "))
}

// readerPresses runs press as a screen reader presses e. A finger presses what
// is in e, where it takes one.
func readerPresses(e ui.Element, press func()) {
	c, finger := ui.Current(), false
	e.OnPress(func(down bool) {
		if down {
			finger = true
			return
		}
		// Its click comes right after.
		c.Post(func() { finger = false })
	}).OnClick(func() {
		if !finger {
			press()
		}
	})
}

// lyricLineOf is what a line of the lyrics is made of: the view's, the
// song's, and how the line sits among the others.
type lyricLineOf struct {
	// was is the look the line had as it was made last, which it moves
	// from as it is made again.
	was     *lineWas
	o       lyricsOptions
	t       media.Track
	ly      lyrics.Lyrics
	x       lyricsExtra
	f       *lyricsFind
	i       int
	st      lyricState
	synced  bool
	finding bool
	picking bool
	ball    bool
	shift   time.Duration
	size    float32
	sub     float32
	padY    float32
	litInk  mygostyle.Color
	still   bool
	reading bool
	where   string
	// readingNow follows whether the user reads in the lyrics they
	// scrolled, which the full-screen lyrics' lines fade with.
	readingNow func() bool
}

// lyricLineBody makes line l.i of the lyrics, as the line sung and the
// break under way are now.
func (s *shell) lyricLineBody(l lyricLineOf) {
	k := &s.lk
	o, t, ly, x, f, i, st := l.o, l.t, l.ly, l.x, l.f, l.i, l.st
	synced, finding, picking, size, sub, shift, litInk := l.synced, l.finding, l.picking, l.size, l.sub, l.shift, l.litInk
	active, resting := st.active, st.resting
	lit := active
	if resting && o.stage == nil {
		lit = -1
	}
	look := lineLook{on: synced && active >= 0 && !finding && !picking, focus: active, way: s.set.LyricsOthers,
		still: l.still, reading: l.reading, sheet: o.sheet, strong: k.strong}
	var brk lyricsBreak
	if resting {
		brk, _ = s.breakNow(t, ly, active)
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
	shows := func(i int) string {
		text, _, _ := x.line(i, ly.Lines[i].Text)
		return text
	}
	side := s.lineSide(ly, line, text, shows, lineWay())
	dots := resting && (brk.before == i+1 || brk.before == 0 && i == 0)
	if o.stage != nil {
		// The ball goes on from the line sung to the next, if its words have
		// times.
		var next ballNext
		if l.ball && synced && i == active && i+1 < len(ly.Lines) {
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
				next = ballNext{ok: true, text: ntext, word: first, side: s.lineSide(ly, nl, ntext, shows, lineWay())}
			}
		}
		stl := stageLine{style: *o.stage, index: i, active: active, line: line, text: text, roman: roman, meaning: meaning,
			words: words, synced: synced, flat: st.flat, reading: l.readingNow, ball: l.ball, next: next, shift: shift,
			side: side, vocal: vocal, voice: s.lineVoice(ly, line)}
		if dots {
			stl.rest = &brk
		}
		s.stageLine(stl)
		return
	}
	var p ui.Element
	if roman == "" && meaning == "" && vocal == nil && !dots {
		p = s.lyricsTextWith(text, words, lyricsTextOptions{size: size, ink: ink, shift: shift, padX: 24, padY: l.padY, side: side})
	} else {
		// The dots of a break before it, the line, its background vocals,
		// then the line in Latin letters, then its translation, which
		// screen readers read in this order too.
		p = ui.Column().Style(mygostyle.Padding(l.padY, 24), mygostyle.Gap(2)).Children(func() {
			above := dots && brk.before == i
			if above {
				s.breakDots(brk, shift, 0.4*size, litInk, side, 0).Style(mygostyle.Padding(0, 0, 0.3*size, 0))
			}
			s.lyricsTextWith(text, words, lyricsTextOptions{size: size, ink: ink, shift: shift, side: side})
			if vocal != nil {
				vocalDim := subInk
				if synced && i == lit && len(vocal.words) > 0 {
					vocalDim = k.lyricsDimInk()
				}
				s.vocalRow(vocal, size, synced && i == lit, litInk, vocalDim, k.lyricsFace(), shift, side, motionLift)
			}
			if roman != "" {
				romanDim := subInk
				if synced && i == lit && len(romanWords) > 0 {
					romanDim = k.lyricsDimInk()
				}
				s.lyricsRoman(roman, sub, romanWords, romanDim, shift, side)
			}
			if meaning != "" {
				textAlign(ui.Text(meaning).Style(mygostyle.Font(k.lyricsFace()), mygostyle.FontSize(sub), mygostyle.TextColor(subInk)), meaning, side)
			}
			if dots && !above {
				s.breakDots(brk, shift, 0.4*size, litInk, side, 0).Style(mygostyle.Padding(0.3*size, 0, 0, 0))
			}
		})
	}
	// The lines away from the line sung show as Other lines says, and, in
	// the phone's now playing sheet, the line sung stands out by its size
	// too (#1057) (lyricslook.go).
	d := look.draw(i)
	from := l.was.from()
	if s.steadyLyrics() {
		from = nil
	}
	drawLineFrom(p, d, from, side, 24)
	l.was.d, l.was.drawn = d, true
	// A line found shows the accent behind it, the current one more.
	if finding {
		if a := f.tint(i); a > 0 {
			p.Style(mygostyle.Background(k.tint(a)), mygostyle.Radius(k.radiusSm))
		}
	}
	// A line plays the song from there, once it plays: a song that
	// loads isn't moved, and one paused stays paused. While lines are
	// chosen to share, it is chosen.
	if picking {
		s.pickLine(p, i, text)
	} else if synced && !s.st.Loading {
		p.Style(mygostyle.Cursor(mygostyle.CursorPointer))
		p.OnClick(func() {
			s.seekLine(line, shift)
		})
	}
}

// lyricsLead is how far ahead of the position synced lyrics light up, at
// the speed the track plays at: the position comes every 250 ms, in which
// the track moves on 250 ms at its speed, so a line lights up no later
// than it starts.
func lyricsLead(speed float64) time.Duration { return app.LyricsLead(speed) }

// lyricsCredit names where lyrics come from, and who gave them to it, as
// creditParts says.
func (s *shell) lyricsCredit(ly lyrics.Lyrics) {
	k := &s.lk
	// Lyrics written from nothing in Edit lyrics… have no source.
	if ly.Source == "" {
		return
	}
	ui.RichText(func() {
		s.creditParts(ly)
	}).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(k.muted), mygostyle.Padding(16, 24))
}

// creditParts writes the credit of the lyrics ly into a rich text: where
// they come from, linked to it for sources whose licence asks for the
// link, and who gave them to it, linked to their page, for sources that
// ask for that too, as Unison does: "lyrics from Unison · submitted by
// <name>".
func (s *shell) creditParts(ly lyrics.Lyrics) {
	k := &s.lk
	source := app.LyricsSourceName(ly.Source)
	credit := locales.LyricsCreditFrom(mark(0, source))
	if ly.By != "" {
		credit = locales.LyricsCreditFromBy(mark(0, source), mark(1, ly.By))
	}
	// The source and the one who gave them link to their pages, where the
	// source asks for it.
	linked := func(url string) func(text string) {
		return func(text string) {
			if url == "" {
				ui.Text(text)
			} else {
				s.linkOf(text, url)
			}
		}
	}
	inlineMessage(k.sentence(credit), linked(ly.SourceURL), linked(ly.ByURL))
}

func (s *shell) emptyIn(text string) {
	ui.Text(text).Style(mygostyle.FontSize(s.lk.bodySize()), mygostyle.TextColor(s.lk.muted), mygostyle.Padding(8, 24))
}

// trackMenu is the menu of a track: play it, queue it, start its radio,
// like it, keep it in a mix, go to its artist or album, open it on its
// service.
func (s *shell) trackMenu(m *ui.Menu, t media.Track) { s.trackMenuAt(m, t, -1) }

// trackMenuAt is the menu of a track of the queue, the entry at queued, or
// of another track when queued is -1: in the queue, Play plays that entry,
// and the entry can be taken out, but the current one.
func (s *shell) trackMenuAt(m *ui.Menu, t media.Track, queued int) {
	s.trackMenuOf(m, t, queued, false, nil)
}

// entryAt returns where the entry at i of the queue is when it is called,
// -1 once it left: a menu of it may show while the queue changes.
func (s *shell) entryAt(i int) func() int {
	if i < 0 || i >= len(s.st.Queue) {
		return func() int { return -1 }
	}
	uid := s.st.Queue[i].UID
	return func() int {
		return slices.IndexFunc(s.st.Queue, func(it player.Item) bool { return it.UID == uid })
	}
}

// trackMenuOf is trackMenuAt, with suggested set for a song of Picked for
// you: it can be hidden from suggestions (suggestions.go). moves, if set, adds
// the items that move the track in the list it is of (moveItems).
func (s *shell) trackMenuOf(m *ui.Menu, t media.Track, queued int, suggested bool, moves func(m *ui.Menu)) {
	s.menuHead(m, t.Title, names(t.Artists))
	if t.Source == media.SourceRadio {
		s.radioTrackMenu(m, t, queued)
		if moves != nil {
			m.Separator()
			moves(m)
		}
		return
	}
	one := []media.Track{t}
	entry := s.entryAt(queued)
	// Read now: More opens later, over a queue that may have changed.
	autoplayed := queued >= 0 && queued < len(s.st.Queue) && (s.st.Queue[queued].Radio || s.st.Queue[queued].Suggested)
	var rest menuRest
	switch {
	case queued >= 0:
		m.Item(locales.PlayerPlay()).OnClick(func() {
			if at := entry(); at >= 0 {
				s.p.PlayAt(at)
			}
		})
		if queued != s.st.Index {
			m.Item(locales.PanelPlayNext()).OnClick(func() {
				if at := entry(); at >= 0 {
					s.p.PlayNextAt(at)
					s.tell(notice(locales.PanelPlaysNext(t.Title)))
				}
			})
		}
		rest.add(s, m, func(m *ui.Menu) { s.queueMoveItems(m, t, entry()) })
		// A played entry stays: the queue moved on from it.
		if queued > s.st.Index {
			m.Item(locales.PanelRemoveFromQueue()).OnClick(func() {
				s.takeFromQueueAt(entry())
			})
		}
	default:
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.p.PlayTracks(one, 0)
		})
		rest.add(s, m, func(m *ui.Menu) {
			m.Item(locales.QueuesPlayInNew()).OnClick(func() {
				s.p.PlayTracksInNewQueue("", one, 0)
			})
		})
		m.Item(locales.PanelPlayNext()).OnClick(func() {
			s.playNextTrack(t)
		})
		m.Item(locales.PanelAddToQueue()).OnClick(func() {
			s.queueTrack(t)
		})
		rest.add(s, m, func(m *ui.Menu) { s.roomSongItem(m, t) })
	}
	if !t.IsEpisode() && !media.Owned(t.Source) {
		m.Item(locales.PanelStartRadio()).OnClick(func() {
			s.startRadio(t)
		})
	}
	m.Separator()
	liked := s.a.IsLiked(t.ID)
	label := locales.PanelLike()
	if liked {
		label = locales.PanelUnlike()
	}
	m.Item(label).OnClick(func() {
		s.setLiked(t, !liked)
	})
	rest.add(s, m, func(m *ui.Menu) {
		disliked := s.a.IsDisliked(t.ID)
		label := locales.PlayerDislike()
		if disliked {
			label = locales.PanelRemoveDislike()
		}
		m.Item(label).OnClick(func() {
			s.setDisliked(t, !disliked)
		})
		s.blockArtistMenu(m, t)
		// A song autoplay added, or a shelf suggested, can be kept out of
		// both.
		if suggested || autoplayed {
			s.hideSuggestionItem(m, t)
		}
		s.librarySongItem(m, t)
	})
	s.addToMenus(m, one)
	rest.add(s, m, func(m *ui.Menu) { s.addToSpotifyMenu(m, one) })
	s.downloadItems(m, t)
	rest.add(s, m, func(m *ui.Menu) {
		s.localItems(m, t)
		s.copyItems(m, t)
		s.ownFileItems(m, t)
		s.exportItem(m, t)
		s.audioTrackItems(m, t)
		s.trackInfoItem(m, t)
	})
	m.Separator()
	for _, a := range t.Artists {
		if a.ID != "" {
			m.Item(locales.PanelGoToArtist(a.Name)).OnClick(func() {
				s.navigate(artistPath(a.ID))
			})
			if linksInRows() {
				break // the track's row links to the others
			}
		}
	}
	if t.Album != nil && t.Album.ID != "" {
		m.Item(locales.PanelGoToAlbum()).OnClick(func() {
			s.navigate(albumPath(t.Album.ID))
		})
	}
	s.episodeItems(m, t)
	rest.add(s, m, func(m *ui.Menu) {
		if t.URL != "" {
			u := t.URL
			m.Item(locales.PanelOpenIn(sourceName(t.Source))).OnClick(func() {
				s.openExternal(u)
			})
		}
		s.copySongItems(m, t)
	})
	s.shareItem(m, s.songShare(t))
	rest.add(s, m, func(m *ui.Menu) {
		if t.Source == media.SourceSpotify && !t.IsEpisode() {
			m.Item(locales.PanelFindMatch()).OnClick(func() {
				if err := s.svc.Player.ForgetMatch(t.ID); err != nil {
					s.tell(noticeOf(err))
				} else {
					s.tell(notice(locales.PanelMatchForgotten()))
				}
			})
		}
		s.movingCoverItem(m, t)
		// What plugins add to the menu of every track.
		if actions := s.plugins.TrackActions(); len(actions) > 0 {
			m.Separator()
			for _, a := range actions {
				m.Item(a.Label).OnClick(func() {
					a.Run(t)
				})
			}
		}
	})
	if moves != nil {
		rest.add(s, m, func(m *ui.Menu) {
			m.Separator()
			moves(m)
		})
	}
	if len(rest) > 0 {
		s.submenu(m, locales.CollectionMore(), func(m *ui.Menu) {
			for _, fill := range rest {
				fill(m)
			}
		})
	}
}

// copyLinkItem is a menu's way to share what has a page on its service, at
// rawURL: it copies that link, which anyone can open. Without a link, the
// menu has no such item.
func (s *shell) copyLinkItem(m *ui.Menu, rawURL string) {
	if rawURL != "" {
		m.Item(locales.PanelCopyLink()).OnClick(func() {
			copyText(rawURL)
			s.tell(notice(locales.PanelLinkCopied()))
		})
	}
}

// startRadio plays track, then tracks like it.
func (s *shell) startRadio(t media.Track) {
	if media.Owned(t.Source) {
		s.tell(notice(locales.PanelRadioSources()))
		return
	}
	s.tell(notice(locales.PanelStartingRadio(t.Title)))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found, err := s.svc.Catalog.Radio(ctx, t)
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			s.p.PlayRadioAs(locales.QueuesRadio(t.Title), t, found)
		})
	}()
}

// lineWas is the look a line of lyrics had as it was made last.
type lineWas struct {
	d     lineDraw
	drawn bool
}

// from is the look the line moves from as it is made again, nil the first
// time.
func (w *lineWas) from() *lineDraw {
	if !w.drawn {
		return nil
	}
	d := w.d
	return &d
}
