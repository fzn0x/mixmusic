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
		clear := s.buttonBase().Key("remote-queue-clear").Label(locales.RemoteQueueClearLabel(name)).Style(style.Cursor(style.CursorPointer))
		clear.OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpClear})
		})
		clear.Children(func() {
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
	hov, dragging, over := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	row := ui.Row().Key("rq-"+t.Entry).Style(style.Height(queueRowHeight), style.Padding(0, 8), style.Gap(10), style.Radius(k.radiusSm), style.Cursor(style.CursorDefault),
		s.hover(style.Background(k.hover)),
		style.Opacity(func() float32 {
			if dragging.Get() {
				return 0.4
			}
			return 1
		}),
		style.When(over.Get, style.Shadow(style.BoxShadow{Y: 2, Color: k.accent, Inset: true})))
	row.OnHover(func(in bool) { hov.Set(in) })
	menu := func(m *ui.Menu) {
		m.Item(locales.PlayerPlay()).OnClick(func() {
			play()
		})
		m.Item(locales.RemoteQueueRemove()).OnClick(func() {
			remove()
		})
	}
	row.ContextMenu(menu)
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
			play()
		}
	})
	row.Drag(remoteDrag{t.Entry})
	row.OnDragging(func(on bool) { dragging.Set(on) })
	row.OnDragOver(func(_ remoteDrag, in bool) { over.Set(in) })
	row.OnDrop(func(d remoteDrag, _ ui.Point) {
		if d.entry != t.Entry {
			s.remoteDo(id, remote.Command{Op: remote.OpMove, Entry: d.entry, To: t.Entry})
		}
	})
	row.Children(func() {
		art := s.buttonBase().Key("rq-art-"+t.Entry).Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.RemoteQueuePlayOn(t.Title, name))

		art.OnClick(func() {
			play()
		})
		art.Children(func() {
			var images []media.Image
			if t.Artwork != "" {
				images = []media.Image{{URL: t.Artwork}}
			}
			s.cover("rq-cover-"+t.Entry, images, 40, false)
			ui.Show(hov, func() {
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(40), style.Height(40), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(icon("play")).Style(style.FontSize(14), style.TextColor(k.text))
				})
			})
		})
		// The row drags: on a phone its words take the tap, which plays the
		// entry as a double click does, so that a swipe from them scrolls
		// (#1257).
		s.dragFace("rq-face-"+t.Entry, t.Title, nil, play, func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
				if len(t.Artists) > 0 {
					ui.Text(strings.Join(t.Artists, ", ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				}
			})
		})
		ui.Show(hov, func() {
			s.iconButton("rq-remove-"+t.Entry, "close", locales.RemoteQueueRemoveOn(t.Title, name), false, 14).OnClick(func() {
				remove()
			})
		})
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
