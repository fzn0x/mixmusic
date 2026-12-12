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

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queuePicks are the entries of the queue selected, by their UIDs, and the
// one Shift-click selects from: the one clicked last.
type queuePicks struct {
	sel    ui.Selection[string]
	anchor string
}

// queuePicking reports whether entries of the queue are selected.
func (s *shell) queuePicking() bool { return s.queuePicks.sel.Len() > 0 }

// queuePick selects the entry uid, or lets it go, and makes it the anchor.
func (s *shell) queuePick(uid string, on bool) {
	p := &s.queuePicks
	if on {
		p.sel.Add(uid)
	} else {
		p.sel.Remove(uid)
	}
	p.anchor = uid
}

// clearQueuePicks lets the entries selected go.
func (s *shell) clearQueuePicks() { s.queuePicks = queuePicks{} }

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
		s.queuePick(uid, !s.queuePicks.sel.Has(uid))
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
		p.sel.Add(it.UID)
	}
}

// queuePickRow makes row, the entry it at i of the queue, select as
// queuePickClick tells, and shows it selected: tinted, but the current
// one, which the accent floods.
func (s *shell) queuePickRow(c *ui.Context, row ui.Element, i int, it player.Item, current, swiped bool) {
	// A press that swiped the row is no click (rowswipe.go).
	if row.Clicked() && !swiped {
		s.queuePickClick(i, it.UID, row.ClickModifiers())
	}
	if current || !s.queuePicks.sel.Has(it.UID) {
		return
	}
	k := &s.lk
	if hovers(c, row) {
		row.Background(k.accent.Alpha(0.24))
	} else {
		row.Background(k.accent.Alpha(0.16))
	}
}

// queuePickBox is the check box at the start of the entry it, at i of the
// queue, while entries are selected: checked when it is. A click selects
// it or lets it go, and with Shift selects those from the anchor to it.
func (s *shell) queuePickBox(c *ui.Context, i int, it player.Item) {
	if !s.queuePicking() {
		return
	}
	on := s.queuePicks.sel.Has(it.UID)
	box := s.pointerKeys(ui.CheckboxBase(c.Key("q-pick-"+it.UID), &on)).Label(locales.TrackSelectRow(it.Track.Title)).
		Size(24, 24).Shrink(0).Center().Cursor(ui.CursorPointer)
	if box.Changed() {
		if box.ClickModifiers()&ui.Shift != 0 {
			s.queuePickRange(i)
		} else {
			s.queuePick(it.UID, on)
		}
	}
	s.pickFace(c, box, s.queuePicks.sel.Has(it.UID))
}

// queuePickItem is the item of an entry's menu that selects it, or lets
// it go: the way to start a selection without the keys, and with a
// finger.
func (s *shell) queuePickItem(m *ui.Menu, it player.Item) {
	m.Separator()
	if s.queuePicks.sel.Has(it.UID) {
		if m.Item(locales.TrackSelectDeselect()).Chosen() {
			s.queuePick(it.UID, false)
		}
		return
	}
	if m.Item(locales.TrackSelectItem()).Chosen() {
		s.queuePick(it.UID, true)
	}
}

// queueSelected are the entries selected that the queue still holds, in its
// order.
func (s *shell) queueSelected() []player.Item {
	var out []player.Item
	for _, it := range s.st.Queue {
		if s.queuePicks.sel.Has(it.UID) {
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
func (s *shell) queuePickBar(c *ui.Context) {
	if !s.queuePicking() {
		return
	}
	picked := s.queueSelected()
	if len(picked) == 0 || c.Shortcut(0, ui.KeyEscape) {
		s.clearQueuePicks()
		return
	}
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
	ui.Row(c.Key("queue-picks")).Absolute().Start(0).End(0).Bottom(pickGap).Padding(0, 12).Justify(ui.Center).PassThrough().Children(func() {
		s.pickBarRow(c, "queue-picks-bar", len(picked), func() {
			if len(picked) < len(s.st.Queue) && s.link(c, "queue-picks-all", locales.TrackSelectAll()) {
				for _, it := range s.st.Queue {
					s.queuePicks.sel.Add(it.UID)
				}
			}
			s.button(c, "queue-picks-mix", locales.TrackSelectAddMix(), false).Label(locales.TrackSelectAddMixLabel()).
				Menu(func(m *ui.Menu) { s.mixItems(m, tracks) })
			if s.signedIn(media.SourceYouTube) || s.signedIn(media.SourceSpotify) {
				s.button(c, "queue-picks-playlist", locales.QueueSelectAddPlaylist(), false).Label(locales.QueueSelectAddPlaylistLabel()).
					Menu(func(m *ui.Menu) { s.servicePlaylistMenus(m, tracks) })
			}
			if s.button(c, "queue-picks-remove", locales.QueueSelectRemove(), false).Label(locales.QueueSelectRemoveLabel()).Clicked() {
				s.p.RemoveEntries(uids)
				s.clearQueuePicks()
			}
			if s.iconButton(c, "queue-picks-clear", "close", locales.TrackSelectClear(), false, 16).Clicked() {
				s.clearQueuePicks()
			}
		})
	})
}
