package main

import (
	"context"
	"errors"
	"slices"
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
	k := &s.lk
	// TODO(mygo 1.0): .Width(s.panelWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(s.panelFill(k.surface)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Style(mygostyle.Width(s.panelWidth()), mygostyle.NoShrink(true), mygostyle.Background(s.panelFill(k.surface)))
	// Swapped, the panel is at the start of the window: its room and its
	// line are on the other side.
	swapped := s.set.SwapSides
	switch {
	case k.floating && swapped:
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MarginStart is an attribute now: put s.MarginStart(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		panel.Margin(0, 0, floatMargin).MarginStart(floatMargin).Radius(k.radius).Clip()
	case k.floating:
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MarginEnd is an attribute now: put s.MarginEnd(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		panel.Margin(0, 0, floatMargin).MarginEnd(floatMargin).Radius(k.radius).Clip()
	case swapped:
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): a border's sides are an attribute in 1.0: s.BorderWidth(s.Pad(top, end, bottom, start).Logical()) for sides that swap right to left
		panel.BorderEndWidth(1).BorderColor(k.border)
	default:
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		panel.BorderStartWidth(1).BorderColor(k.border)
	}
	panel.Children(func() {
		switch s.panel {
		case panelQueue:
			s.queuePanel()
		case panelComments:
			s.commentsPanel()
		default:
			s.lyricsPanel()
		}
	})
}

// panelHead titles the panel, with its actions and a close button.
func (s *shell) panelHead(title string, actions func()) {
	k := &s.lk
	title = k.words(title)
	size := k.pivotSize()
	if k.headings != headingsLight {
		size = 22 * k.scale
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Padding(16, 16, 12).Style(mygostyle.PaddingStart(24), mygostyle.Gap(8), mygostyle.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(k.titleWeight())), mygostyle.Font(k.display), mygostyle.LetterSpacing(k.tracking(-0.02, size)), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0))
		if actions != nil {
			actions()
		}
		s.iconButton("close-panel", "close", locales.PanelClose(title), false, 16).OnClick(func() {
			s.showPanel("")
		})
	})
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
	if q, at := s.st.Queue, s.st.Index; at+1 < len(q) {
		return len(q) - at - 1
	}
	return 0
}

// clearQueueButton clears what plays next, while something does.
func (s *shell) clearQueueButton() {
	k := &s.lk
	if s.upcoming() == 0 {
		return
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	clear := s.buttonBase().Label(locales.PanelClearQueue()).Style(mygostyle.Cursor(mygostyle.CursorPointer))
	clear.OnClick(func() {
		s.p.ClearUpcoming()
	})
	clear.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.PanelClear())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.accent))
	})
}

// queueEntries is the track playing and what plays next, as the queue panel
// and the phone's now playing sheet list them, after the entries played
// before it (#1256): the list shows Now playing at its top as it opens and
// as the next entry plays, the played ones a scroll up away.
func (s *shell) queueEntries() {
	c := ui.Current()
	k := &s.lk
	q, at := s.st.Queue, s.st.Index
	upcoming := s.upcoming()
	// While entries are selected, the last can be scrolled out from under
	// their bar.
	foot := float32(24)
	if s.queuePicking() {
		foot += pickBar + pickGap
	}
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	scroll := ui.ScrollView().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Padding(0, 12, foot).HandleInput(s.swipe.fingersLeft)
	// The entry Now playing was last put at the top for.
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	placed := ui.Local(scroll, "placed", func() string { return "" })
	scroll.Children(func() {
		s.playedEntries(q, at)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cur, ok := s.st.Current(); ok {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			now := ui.Text(k.words(locales.NowPlayingTitle())).Key("queue-now").Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.accent)).Padding(0, 8, 6)
			switch {
			case *placed == cur.UID:
			case now.Bounds() == (ui.Rect{}):
				// Not laid out yet, in the list's first frame: in the next.
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			default:
				*placed = cur.UID
				if at > 0 {
					now.ScrollIntoView(ui.ScrollIntoViewOptions{Align: mygostyle.Start})
				}
			}
			s.queueRow(at, cur, true)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if upcoming == 0 {
			text := locales.PanelQueueEmpty()
			if at < 0 {
				text = locales.PanelQueueStart()
			}
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(mygostyle.FontSize(k.bodySize()), mygostyle.TextColor(k.muted), mygostyle.Padding(16, 8))
			return
		}
		// The queue of a long playlist holds thousands of entries: those
		// near the view are built, and the others take their room.
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		list := ui.Column().Key("queue-upcoming").Margin(12, 0, 0)
		from, to := s.nearRows("queue-upcoming", list, upcoming, queueRowHeight)
		list.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if from > 0 {
				// TODO(mygo 1.0): .Height(float32(from) * queueRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Height(float32(from) * queueRowHeight))
			}
			for i := at + 1 + from; i < at+1+to; i++ {
				s.queueRow(i, q[i], false)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if to < upcoming {
				// TODO(mygo 1.0): .Height(float32(upcoming-to) * queueRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Height(float32(upcoming-to) * queueRowHeight))
			}
		})
	})
}

// playedEntries are the entries of the queue q played before the one at
// at, muted under a heading of their own, as comparable players list them.
// A long queue builds those near the view alone, as the upcoming ones.
func (s *shell) playedEntries(q []player.Item, at int) {
	if at <= 0 || at > len(q) {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(k.words(locales.PanelPlayed())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted)).Padding(0, 8, 6)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	list := ui.Column().Key("queue-played").Margin(0, 0, 12)
	from, to := s.nearRows("queue-played", list, at, queueRowHeight)
	list.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Height(float32(from) * queueRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Height(float32(from) * queueRowHeight))
		}
		for i := from; i < to; i++ {
			s.queueRow(i, q[i], false)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < at {
			// TODO(mygo 1.0): .Height(float32(at-to) * queueRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Height(float32(at-to) * queueRowHeight))
		}
	})
}

// queueRowHeight is the height of an entry of the queue.
const queueRowHeight = 56

// queueRow is an entry of the queue; the current one floods with the
// accent, and one the queue passes over, or one played, is muted. A played
// entry plays again and has its menu, but doesn't drag, swipe or select:
// the queue moved on from it.
func (s *shell) queueRow(i int, it player.Item, current bool) {
	k := &s.lk
	t := it.Track
	rowKey := "q-" + it.UID
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(rowKey).Style(mygostyle.Height(queueRowHeight), mygostyle.Padding(0, 8), mygostyle.Gap(10), mygostyle.Radius(k.radiusSm), mygostyle.Cursor(mygostyle.CursorDefault))
	ink, sub := k.text, k.muted
	skipped := it.Skip != "" && !current
	missing := s.missingFile(t)
	played := !current && i < s.st.Index
	if skipped || missing || played {
		ink = k.muted
	}
	switch {
	case current:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case hovers(row):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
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
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if row.DoubleClicked() && !current && !s.queuePicking() && !swiped {
		s.p.PlayAt(i)
	}
	if !played {
		s.queuePickRow(row, i, it, current, swiped)
	}
	if !current && !played {
		s.reorderable(row, it.UID, i)
	}
	slid := s.swipeEntry(row, rowKey, it, current || played)
	if slid != 0 {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		row.Translate(slid, 0)
	}
	hovered := hovers(row)
	row.Children(func() {
		if slid != 0 {
			s.swipeStrip(rowKey, slid, s.queueSwipeActs(it, current))
		}
		if !played {
			s.queuePickBox(i, it)
		}
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		art := s.buttonBase().Style(mygostyle.Width(40), mygostyle.Height(40), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PanelPlayTrack(t.Title))
		art.OnClick(func() {
			if current {
				s.p.Toggle()
			} else {
				s.p.PlayAt(i)
			}
		})
		art.Children(func() {
			s.cover("q-cover-"+it.UID, t.Artwork, 40, false)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hovered && !current {
				// TODO(mygo 1.0): .Background(k.scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(k.scrimRadius()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(40), mygostyle.Height(40), mygostyle.Background(k.scrim), mygostyle.Radius(k.scrimRadius()), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("play")).Style(mygostyle.FontSize(14), mygostyle.TextColor(k.text))
				})
			}
		})
		s.queueWords(i, it, current, func() {
			s.queueTitle(rowKey, t, skipped && it.Skip == player.SkipExplicit, ink, sub, hovered)
			ui.Row().Style(mygostyle.Gap(6), mygostyle.MinWidth(0)).Children(func() {
				s.sourceMark(t.Source, current)
				s.downloadMark("q-dl-"+it.UID, t, current)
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
				s.hoverScrollText(rowKey+"-sub", line, k.smallSize(), 0, sub, hovered)
			})
		}, func() {
			if t.DurationMs > 0 {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clockLength(ms(t.DurationMs))).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(sub), mygostyle.FontFeatures("tnum"))
			}
		})
		if !current && hovered && !s.queuePicking() {
			// A played entry has none: the queue moved on from it.
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !played && s.iconButton("q-remove-"+it.UID, "close", locales.PanelRemoveTrack(t.Title), false, 14).Clicked() {
				s.takeFromQueue(it.UID, t.Title)
			}
		}
		// A finger has no right click, and holding an entry drags it: on a
		// phone or a tablet the menu has a button, as a track's row has.
		if onPhone {
			s.rowMenu(s.iconButton("q-more-"+it.UID, "more", locales.TracksMoreFor(t.Title), false, 18), "q-more-"+it.UID, menu)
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
func (s *shell) queueWords(i int, it player.Item, current bool, lines, tail func()) {
	words := func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(lines)
		tail()
	}
	if !onPhone || current {
		words()
		return
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	face := s.buttonBase().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.Justify(mygostyle.Start), mygostyle.Gap(10)).Label(it.Track.Title)
	face.OnClick(func() {
		if s.queuePicking() {
			// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
			s.queuePickClick(i, it.UID, face.ClickModifiers())
		} else {
			s.p.PlayAt(i)
		}
	})
	face.Children(words)
}

// queueDrag is an entry of the queue dragged, by its UID: what plays may
// move it meanwhile.
type queueDrag struct{ uid string }

// reorderable lets the user drag the upcoming entry of uid, at i, onto
// another, which takes it in its place, as the web interface's queue does:
// a line of the accent over an entry shows where it would go.
func (s *shell) reorderable(row ui.Element, uid string, i int) {
	// With Shift held at the press the row slides instead (rowswipe.go).
	if dragsRow(row) {
		row.Drag(queueDrag{uid})
	}
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if row.Dragging() {
		// The copy that follows the pointer is the row, painted faded: a
		// ground of its own, as a lifted card's, hides the rows it passes
		// over, whose titles would show through its own (#1255).
		k := &s.lk
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(0.4)).Background(col(over(nrgba(k.surface), nrgba(k.bg)))).Radius(k.radiusSm)
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[queueDrag](row); over {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		row.InsetShadow(0, 2, 0, 0, s.lk.accent)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
func (s *shell) lyricsPanel() {
	// An episode has details, not lyrics: nothing to show full screen.
	var actions func()
	if cur, ok := s.st.Current(); ok && !cur.Track.IsEpisode() {
		actions = func() {
			s.iconButton("lyrics-stage", "expand", locales.LyricsFullScreen(), false, 16).OnClick(func() {
				s.toggleStage()
			})
			// The floating lyrics, shown or hidden (floatinglyrics.go).
			s.floatingLyricsButton()
			// Find in the lyrics, beside Close, once they came (lyricsfind.go).
			if s.findableLyrics(cur.Track) {
				s.lyricsFindButton("panel", 16)
			}
		}
	}
	s.panelHead(s.lyricsTitle(), actions)
	s.lyrics(false)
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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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

// lyricsWith is lyrics for the options o.
func (s *shell) lyricsWith(o lyricsOptions) {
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
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Row().Padding(0, 24, 8).Style(mygostyle.GapX(16), mygostyle.GapY(8), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if !errors.Is(l.err, lyrics.ErrNotFound) && s.button("lyrics-retry-"+where, locales.WidgetsTryAgain(), false).Clicked() {
					s.forget(lyricsKey(t))
				}
				s.lyricsSourceButton(t, nil, where)
			})
		}
		return
	case l.value.Instrumental:
		s.lyricsEmpty(o, locales.LyricsInstrumental())
		if o.stage == nil {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Row().Padding(0, 24, 8).Children(func() { s.lyricsSourceButton(t, nil, where) })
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
	x := s.lyricsChoicesWith(t, ly, where, lyricsChoiceOptions{quiet: quiet})
	if !quiet {
		s.lyricsShareBar(t, ly, where)
		if ly.Note != "" {
			s.lyricsNote(ly.Note)
		}
	}
	// The lyrics' time is the song's, moved by their timing (lyricsoffset.go).
	shift := s.lyricsShift(t, ly)
	active := -1
	if synced {
		active = s.sungAt(t, ly)
	}
	// Find in the lyrics: its box, and the lines it found (lyricsfind.go).
	f := &view.find
	finding := !quiet && s.lyricsFindOn(view, lyricsFindIn{where: where, t: t, ly: ly, x: x, synced: synced, active: active, shift: shift})
	// A break in the singing under way: its dots show under the line sung,
	// or over the first line, before it, and the line sung goes out, as one
	// sung (lyricsbreaks.go). The full-screen lyrics keep it lit, as the
	// ball waits on its last word.
	lit := active
	brk, resting := lyricsBreak{}, false
	if synced && !finding {
		if brk, resting = s.breakNow(t, ly, active); resting && o.stage == nil {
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
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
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
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := ui.List(&view.list, n, func(i int) {
		if i == len(ly.Lines) {
			if o.stage != nil {
				s.stageCredit(ly)
			} else {
				s.lyricsCredit(ly)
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
			s.stageLine(st)
			return
		}
		var p ui.Element
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if roman == "" && meaning == "" && vocal == nil && !dots {
			p = s.lyricsTextWith(text, words, lyricsTextOptions{size: size, ink: ink, shift: shift, padX: 24, padY: padY, side: side})
		} else {
			// The dots of a break before it, the line, its background vocals,
			// then the line in Latin letters, then its translation, which
			// screen readers read in this order too.
			// TODO(mygo 1.0): .Padding(padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p = ui.Column().Style(mygostyle.Padding(padY, 24), mygostyle.Gap(2)).Children(func() {
				above := dots && brk.before == i
				if above {
					// TODO(mygo 1.0): .PaddingBottom(0.3 * size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					s.breakDots(brk, shift, 0.4*size, litInk, side, 0).Style(mygostyle.Padding(0, 0, 0.3*size, 0))
				}
				s.lyricsTextWith(text, words, lyricsTextOptions{size: size, ink: ink, shift: shift, side: side})
				if vocal != nil {
					vocalDim := subInk
					if synced && i == lit && len(vocal.words) > 0 {
						vocalDim = k.lyricsDimInk()
					}
					s.vocalRow(vocal, size, synced && i == lit, litInk, vocalDim, k.body, shift, side)
				}
				if roman != "" {
					romanDim := subInk
					if synced && i == lit && len(romanWords) > 0 {
						romanDim = k.lyricsDimInk()
					}
					s.lyricsRoman(roman, sub, romanWords, romanDim, shift, side)
				}
				if meaning != "" {
					// TODO(mygo 1.0): .FontSize(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(subInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textAlign(ui.Text(meaning).Style(mygostyle.FontSize(sub), mygostyle.TextColor(subInk)), side)
				}
				if dots && !above {
					// TODO(mygo 1.0): .PaddingTop(0.3 * size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					s.breakDots(brk, shift, 0.4*size, litInk, side, 0).Style(mygostyle.Padding(0.3*size, 0, 0, 0))
				}
			})
		}
		// The lines away from the line sung show as Other lines says, and, in
		// the phone's now playing sheet, the line sung stands out by its size
		// too (#1057) (lyricslook.go).
		drawLine(p, look.draw(i), side, 24)
		// The lyrics glide to the line sung as the song goes on to it, once
		// the list is built (glideTo).
		if glide && i == active {
			glideRow, gliding = p, true
		}
		// A line found shows the accent behind it, the current one more.
		if finding {
			if a := f.tint(i); a > 0 {
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				p.Background(k.accent.Alpha(a)).Radius(k.radiusSm)
			}
		}
		// A line plays the song from there, once it plays: a song that
		// loads isn't moved, and one paused stays paused. While lines are
		// chosen to share, it is chosen.
		if s.lyricPick.picking(t.ID) {
			s.pickLine(p, i, text)
		} else if synced && !s.st.Loading {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			p.Cursor(mygostyle.CursorPointer)
			p.OnClick(func() {
				s.seekLine(line, shift)
			})
		}
	}).Key("lyrics-"+where+"-"+t.ID).
		Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).TrackScroll(&view.scroll)
	if gliding {
		glided = glideTo(&view.scroll, list, glideRow)
	}
	if o.stage != nil || o.full {
		// Room above the first line and below the last, so that the line sung
		// can sit in the middle of the window even at the song's ends.
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, wh := c.Size()
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		list.Padding(0.38*wh, 0)
	}
	// Lyrics the user scrolls, to read back say, stop following the song
	// for a while, and never pull the page they're on.
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	list.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
			view.list.ScrollTo(active, mygostyle.Center)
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
func (s *shell) lyricsCredit(ly lyrics.Lyrics) {
	k := &s.lk
	// Lyrics written from nothing in Edit lyrics… have no source.
	if ly.Source == "" {
		return
	}
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				ui.Text(text)
			} else {
				s.linkOf(text, url)
			}
		}
	}
	inlineMessage(k.sentence(credit), linked(ly.SourceURL), linked(ly.ByURL))
}

func (s *shell) emptyIn(text string) {
	// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.p.PlayAt(queued)
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if queued != s.st.Index && m.Item(locales.PanelPlayNext()).Chosen() {
			s.p.PlayNextAt(queued)
			s.notes = append(s.notes, notice(locales.PanelPlaysNext(t.Title)))
		}
		// A played entry stays: the queue moved on from it.
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if queued > s.st.Index && m.Item(locales.PanelRemoveFromQueue()).Chosen() {
			s.takeFromQueueAt(queued)
		}
	default:
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.p.PlayTracks(one, 0)
		})
		m.Item(locales.QueuesPlayInNew()).OnClick(func() {
			s.p.PlayTracksInNewQueue("", one, 0)
		})
		m.Item(locales.PanelPlayNext()).OnClick(func() {
			s.playNextTrack(t)
		})
		m.Item(locales.PanelAddToQueue()).OnClick(func() {
			s.queueTrack(t)
		})
		s.roomSongItem(m, t)
	}
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !t.IsEpisode() && !media.Owned(t.Source) && m.Item(locales.PanelStartRadio()).Chosen() {
		s.startRadio(t)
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
	disliked := s.a.IsDisliked(t.ID)
	label = locales.PlayerDislike()
	if disliked {
		label = locales.PanelRemoveDislike()
	}
	m.Item(label).OnClick(func() {
		s.setDisliked(t, !disliked)
	})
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
			m.Item(locales.PanelGoToArtist(a.Name)).OnClick(func() {
				s.navigate(artistPath(a.ID))
			})
			break
		}
	}
	if t.Album != nil && t.Album.ID != "" {
		m.Item(locales.PanelGoToAlbum()).OnClick(func() {
			s.navigate(albumPath(t.Album.ID))
		})
	}
	s.episodeItems(m, t)
	if t.URL != "" {
		u := t.URL
		m.Item(locales.PanelOpenIn(sourceName(t.Source))).OnClick(func() {
			s.openExternal(u)
		})
	}
	s.copySongItems(m, t)
	s.shareItem(m, s.songShare(t))
	if t.Source == media.SourceSpotify && !t.IsEpisode() {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.PanelFindMatch()).OnClick(func() {
			if err := s.svc.Player.ForgetMatch(t.ID); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			} else {
				s.notes = append(s.notes, notice(locales.PanelMatchForgotten()))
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
}

// copyLinkItem is a menu's way to share what has a page on its service, at
// rawURL: it copies that link, which anyone can open. Without a link, the
// menu has no such item.
func (s *shell) copyLinkItem(m *ui.Menu, rawURL string) {
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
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
