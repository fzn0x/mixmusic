package main

// Selecting entries of Up next (#640), as track lists select tracks
// (trackselect.go, #341): Ctrl-click (⌘-click on macOS) an entry to select
// it or let it go, Shift-click another to select those from the one
// clicked last to it, or choose Select in an entry's menu, which the menu
// key opens from the keyboard and a finger by holding the entry. Once
// some are, the entries show check boxes, which Tab reaches and Space
// ticks, and a click or a tap selects. A bar over the foot of the queue
// tells how many, with Select all, Add to mix, Add to playlist and Remove
// from the queue; Escape and its close button let them go. The queue can
// hold a track twice: the selection holds entries, by their UIDs, in
// MyGo's ui.Selection, so that it follows an entry the queue moves.

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queuePicks are the entries of the queue selected, by their UIDs, and the
// one Shift-click selects from: the one clicked last.
type queuePicks struct {
	sel    *ui.Set[string]
	anchor string
}

// queuePickSet is the set of the entries selected, made as the first is.
func (s *shell) queuePickSet() *ui.Set[string] {
	if s.queuePicks.sel == nil {
		s.queuePicks.sel = ui.NewSet[string]()
	}
	return s.queuePicks.sel
}

// queuePicking reports whether entries of the queue are selected: a binding
// that reads it follows the selection.
func (s *shell) queuePicking() bool { return s.queuePickSet().Len() > 0 }

// queuePick selects the entry uid, or lets it go, and makes it the anchor.
func (s *shell) queuePick(uid string, on bool) {
	s.queuePickSet().Set(uid, on)
	s.queuePicks.anchor = uid
}

// clearQueuePicks lets the entries selected go.
func (s *shell) clearQueuePicks() {
	s.queuePickSet().Clear()
	s.queuePicks.anchor = ""
}

// queuePickClick does what a click on the entry uid, at i of the queue,
// does with mods held: Cmd, or Ctrl, selects it or lets it go, and Shift
// selects the entries from the anchor to it. Without either, it selects
// or lets go once some are, and does nothing otherwise.
func (s *shell) queuePickClick(i int, uid string, mods ui.Modifiers) {
	if i < s.st.Index {
		// A played entry isn't selected: the queue moved on from it.
		return
	}
	switch {
	case mods&ui.Shift != 0:
		s.queuePickRange(i)
	case mods&ui.Cmd != 0, s.queuePicking():
		s.queuePick(uid, !s.queuePickSet().Has(uid))
	}
}

// queuePickRange selects the entries from the anchor to the one at i, or
// that one alone when the queue no longer holds the anchor; the anchor
// stays, so that another Shift-click ranges from it again.
func (s *shell) queuePickRange(i int) {
	p := &s.queuePicks
	q := s.st.Queue
	if i < 0 || i >= len(q) {
		return
	}
	from := slices.IndexFunc(q, func(it player.Item) bool { return it.UID == p.anchor })
	if from < 0 {
		from, p.anchor = i, q[i].UID
	}
	for _, it := range q[min(from, i) : max(from, i)+1] {
		s.queuePickSet().Add(it.UID)
	}
}

// queuePickRow makes row, the entry uid, keyed rowKey, select as
// queuePickClick tells, and shows it selected: tinted, but the current
// one, which the accent floods.
func (s *shell) queuePickRow(row ui.Element, uid, rowKey string, current bool) {
	k := &s.lk
	row.OnClick(func() {
		// A press that swiped the row is no click (rowswipe.go).
		if s.swipe.swiped(rowKey) {
			return
		}
		i := slices.IndexFunc(s.st.Queue, func(it player.Item) bool { return it.UID == uid })
		s.queuePickClick(i, uid, ui.Current().Modifiers())
	})
	if current {
		return
	}
	picked := func() bool { return s.queuePickSet().Has(uid) }
	row.Style(style.When(picked, style.Background(k.accent.Alpha(0.16))), s.hoverWhile(picked, style.Background(k.accent.Alpha(0.24))))
}

// queuePickBox is the check box at the start of the entry it, while
// entries are selected: checked when it is. A click selects it or lets it
// go, and with Shift selects those from the anchor to it.
func (s *shell) queuePickBox(uid string, it player.Item) {
	ui.Show(s.queuePicking, func() {
		on := ui.NewSignal(ui.Untrack(func() bool { return s.queuePickSet().Has(uid) }))
		ui.Watch(func() bool { return s.queuePickSet().Has(uid) }, func(v, _ bool) { on.Set(v) })
		box := s.pointerKeys(ui.CheckboxBase(on).Key("q-pick-"+uid)).Label(locales.TrackSelectRow(it.Track.Title)).
			Style(style.Width(24), style.Height(24), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
		box.OnChange(func() {
			if ui.Current().Modifiers()&ui.Shift != 0 {
				s.queuePickRange(slices.IndexFunc(s.st.Queue, func(x player.Item) bool { return x.UID == uid }))
			} else {
				s.queuePick(uid, on.Peek())
			}
		})
		s.queuePickFace(box, on.Get)
	})
}

// queuePickFace draws the check box box of an entry that can be selected:
// ticked when on, and ringed while the keyboard's focus is on it, as the
// rows of tracks have it (pickFace).
func (s *shell) queuePickFace(box ui.Element, on func() bool) {
	k := &s.lk
	box.Children(func() {
		ui.Box().Style(style.Width(18), style.Height(18), style.Radius(4), style.Align(style.Center), style.Justify(style.Center),
			style.When(on, style.Background(k.accent)),
			style.When(func() bool { return !on() }, style.BorderWidth(2), style.BorderColor(k.outline)),
			style.When(box.FocusVisible, style.Shadow(style.BoxShadow{Spread: 2, Color: k.accent}))).Children(func() {
			ui.Show(on, func() {
				ui.Icon(icon("check")).Style(style.FontSize(14), style.TextColor(k.accentText))
			})
		})
	})
}

// queuePickItem is the item of an entry's menu that selects it, or lets
// it go: the way to start a selection without the keys, and with a
// finger.
func (s *shell) queuePickItem(m *ui.Menu, it player.Item) {
	m.Separator()
	if s.queuePickSet().PeekHas(it.UID) {
		m.Item(locales.TrackSelectDeselect()).OnClick(func() {
			s.queuePick(it.UID, false)
		})
		return
	}
	m.Item(locales.TrackSelectItem()).OnClick(func() {
		s.queuePick(it.UID, true)
	})
}

// queueSelected are the entries selected that the queue still holds, in its
// order, as a binding follows them.
func (s *shell) queueSelected() []player.Item {
	var out []player.Item
	for _, it := range s.play.Get().Queue {
		if s.queuePickSet().Has(it.UID) {
			out = append(out, it)
		}
	}
	return out
}

// queuePickBar is the bar of the entries selected, over the foot of the
// queue's panel or page, while there are any: how many, Select all while
// the queue holds more, Add to mix, Add to playlist while the user is
// signed in to YouTube Music or Spotify, Remove from the queue, and a
// button that lets them go, as Escape does.
func (s *shell) queuePickBar() {
	ui.Show(s.queuePicking, func() {
		ui.Shortcut(0, ui.KeyEscape, s.clearQueuePicks)
		// Entries the queue no longer holds are let go with the rest.
		ui.Watch(func() bool { return len(s.queueSelected()) == 0 }, func(none, _ bool) {
			if none {
				s.clearQueuePicks()
			}
		})
		ui.Dynamic(func() {
			picked := s.queueSelected()
			if len(picked) == 0 {
				return
			}
			queue := s.play.Get().Queue
			uids := make([]string, len(picked))
			var tracks []media.Track
			seen := map[string]bool{}
			for i, it := range picked {
				uids[i] = it.UID
				// A track selected twice goes in once.
				if !seen[it.Track.ID] {
					seen[it.Track.ID] = true
					tracks = append(tracks, it.Track)
				}
			}
			ui.Row().Key("queue-picks").Style(style.Position(style.Absolute), style.InsetStart(0), style.InsetEnd(0), style.Bottom(pickGap), style.Padding(0, 12), style.Justify(style.Center)).PassThrough(true).Children(func() {
				s.pickBarRow("queue-picks-bar", len(picked), func() {
					if len(picked) < len(queue) {
						s.link("queue-picks-all", locales.TrackSelectAll(), func() {
							for _, it := range s.st.Queue {
								s.queuePickSet().Add(it.UID)
							}
						})
					}
					s.button("queue-picks-mix", locales.TrackSelectAddMix(), false).Label(locales.TrackSelectAddMixLabel()).
						Menu(func(m *ui.Menu) { s.mixItems(m, tracks) })
					if s.signedIn(media.SourceYouTube) || s.signedIn(media.SourceSpotify) {
						s.button("queue-picks-playlist", locales.QueueSelectAddPlaylist(), false).Label(locales.QueueSelectAddPlaylistLabel()).
							Menu(func(m *ui.Menu) { s.servicePlaylistMenus(m, tracks) })
					}
					s.button("queue-picks-remove", locales.QueueSelectRemove(), false).Label(locales.QueueSelectRemoveLabel()).OnClick(func() {
						s.p.RemoveEntries(uids)
						s.clearQueuePicks()
					})
					s.iconButton("queue-picks-clear", "close", locales.TrackSelectClear(), false, 16).OnClick(func() {
						s.clearQueuePicks()
					})
				})
			})
		})
	})
}
