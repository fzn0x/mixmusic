package main

// The queue of a computer controlled, on its page (remote control, #353):
// the tracks after the one that plays there, which play, move and go as
// those of this computer's queue do (panel.go), by the entries its states
// name.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteDrag is an entry of another computer's queue dragged, by its name
// there.
type remoteDrag struct{ entry string }

// remoteQueue lists the tracks after the one that plays on the computer
// id: a click on one's cover, or a double click on it, plays it there; its
// cross, or its menu, takes it out; dragging it onto another moves it to
// that one's place; and Clear empties the queue there. Those of a
// computer whose MixMusic is older only show.
func (s *shell) remoteQueue(id string, v app.RemoteView) {
	k := &s.lk
	name := v.Computer.Name
	if len(v.State.Next) == 0 {
		return
	}
	s.sectionHead(locales.RemoteQueueNext(name), func() {
		if !v.CanQueue {
			return
		}
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		clear := s.buttonBase().Label(locales.RemoteQueueClearLabel(name)).Style(style.Cursor(style.CursorPointer))
		clear.OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpClear})
		})
		clear.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RemoteQueueClear())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
		})
	})
	ui.Column().Style(style.Gap(2), style.MaxWidth(640)).Children(func() {
		for _, t := range v.State.Next {
			if v.CanQueue && t.Entry != "" {
				s.remoteQueueRow(id, name, t)
				continue
			}
			line := t.Title
			if len(t.Artists) > 0 {
				line = locales.RemoteQueueLine(t.Title, strings.Join(t.Artists, ", "))
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0))
		}
	})
}

// remoteQueueRow is the track t of the queue of the computer id, named
// name, which the user plays, moves and takes out as an entry of this
// computer's queue.
func (s *shell) remoteQueueRow(id, name string, t remote.Track) {
	k := &s.lk
	play := func() { s.remoteDo(id, remote.Command{Op: remote.OpPlayEntry, Entry: t.Entry}) }
	remove := func() { s.remoteDo(id, remote.Command{Op: remote.OpRemove, Entry: t.Entry}) }
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key("rq-"+t.Entry).Style(style.Height(queueRowHeight), style.Padding(0, 8), style.Gap(10), style.Radius(k.radiusSm), style.Cursor(style.CursorDefault))
	if hovers(row) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	menu := func(m *ui.Menu) {
		m.Item(locales.PlayerPlay()).OnClick(func() {
			play()
		})
		m.Item(locales.RemoteQueueRemove()).OnClick(func() {
			remove()
		})
	}
	row.ContextMenu(menu)
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if row.DoubleClicked() {
		play()
	}
	row.Drag(remoteDrag{t.Entry})
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if row.Dragging() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(0.4))
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[remoteDrag](row); over {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		row.InsetShadow(0, 2, 0, 0, k.accent)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, ok := ui.Drop[remoteDrag](row); ok && d.entry != t.Entry {
		s.remoteDo(id, remote.Command{Op: remote.OpMove, Entry: d.entry, To: t.Entry})
	}
	hovered := hovers(row)
	row.Children(func() {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		art := s.buttonBase().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.RemoteQueuePlayOn(t.Title, name))

		art.OnClick(func() {
			play()
		})
		art.Children(func() {
			var images []media.Image
			if t.Artwork != "" {
				images = []media.Image{{URL: t.Artwork}}
			}
			s.cover("rq-cover-"+t.Entry, images, 40, false)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hovered {
				// TODO(mygo 1.0): .Background(k.scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(k.scrimRadius()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(40), style.Height(40), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("play")).Style(style.FontSize(14), style.TextColor(k.text))
				})
			}
		})
		// The row drags: on a phone its words take the tap, which plays the
		// entry as a double click does, so that a swipe from them scrolls
		// (#1257).
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.dragFace("rq-face-"+t.Entry, t.Title, nil, func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
				if len(t.Artists) > 0 {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strings.Join(t.Artists, ", ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				}
			})
		}) {
			play()
		}
		if hovered {
			s.iconButton("rq-remove-"+t.Entry, "close", locales.RemoteQueueRemoveOn(t.Title, name), false, 14).OnClick(func() {
				remove()
			})
		}
		// A finger has no right click, and holding a row drags it: on a
		// phone or a tablet the menu has a button, as the queue's rows
		// here have (panel.go).
		if onPhone {
			s.rowMenu(s.iconButton("rq-more-"+t.Entry, "more", locales.TracksMoreFor(t.Title), false, 18), "rq-more-"+t.Entry, menu)
		}
	})
}

// remoteOlder tells what the computer of v can't do from here, as its
// MixMusic is older.
func (s *shell) remoteOlder(v app.RemoteView) {
	text := remoteOlderText(v)
	if text == "" {
		return
	}
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.MaxWidth(640))
}

// remoteOlderText is what remoteOlder says of v, none when its MixMusic
// does all of it.
func remoteOlderText(v app.RemoteView) string {
	name := v.Computer.Name
	switch {
	case v.CanQueue && v.CanHandOver && v.CanBring && v.CanModes && v.CanOutputs:
		return ""
	case v.CanQueue && v.CanHandOver:
		return deviceWords(func() string { return locales.RemoteOlderModes(name) }, func() string { return locales.RemoteOlderModesDevice(name) })
	}
	return locales.RemoteQueueOlder(name)
}
