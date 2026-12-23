package main

// Adding to the queue in one step (#618): the rows of song lists and of
// episodes show a queue button in the length's slot while the pointer is
// over them, Shift+Enter and Alt+Enter queue a row or play it next while
// the keyboard's focus is in it, and song tiles have Add to queue and Play
// next beside their play circle. Every Add to queue of the window plays
// what it adds when no track is current (Player.AddToQueue).

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// addToQueue is the window's Add to queue, of a track, the tracks selected
// or a collection: tracks go at the end of the queue, before the radio's,
// or play when no track is current. The toast says queued, or playing when
// they play.
func (s *shell) addToQueue(tracks []media.Track, queued, playing string) {
	if len(tracks) == 0 {
		return
	}
	msg := queued
	if s.playsAdded(tracks) {
		msg = playing
	}
	s.p.AddToQueue(tracks)
	s.tell(notice(msg))
}

// playsAdded reports whether Add to queue plays tracks, as the player
// decides: no track is current, nor one loading, and the settings hide not
// all of them. One track queued by itself is chosen, and plays unless the
// settings keep it from playing at all, as a music video does.
func (s *shell) playsAdded(tracks []media.Track) bool {
	_, ok := s.st.Current()
	plays := func(t media.Track) bool { return !s.hides(t) }
	if len(tracks) == 1 {
		plays = func(t media.Track) bool { return !s.neverPlays(t) }
	}
	return !ok && !s.st.Loading && slices.ContainsFunc(tracks, plays)
}

// queueTrack is a track's Add to queue: its menu's item, its row's button
// and Shift+Enter, and its tile's button.
func (s *shell) queueTrack(t media.Track) {
	s.addToQueue([]media.Track{t}, locales.PanelAddedToQueue(t.Title), locales.QueueButtonPlaying(t.Title))
}

// playNextTrack is a track's Play next: its menu's item, Alt+Enter on its
// row and its tile's button.
func (s *shell) playNextTrack(t media.Track) {
	s.p.PlayNext([]media.Track{t})
	s.tell(notice(locales.PanelPlaysNext(t.Title)))
}

// queueKeys are the keys of the row of t while the keyboard's focus is in
// it: Shift+Enter adds t to the queue, and Alt+Enter (Option+Enter on
// macOS) plays it next. They are the row's own, which go before the
// window's shortcuts.
func (s *shell) queueKeys(row ui.Element, t media.Track) {
	row.OnShortcut(ui.Shift, ui.KeyEnter, func() { s.queueTrack(t) })
	row.OnShortcut(ui.Alt, ui.KeyEnter, func() { s.playNextTrack(t) })
}

// queueButtonShows reports whether a row of the list of key, hovered or
// not, shows its queue button in place of its length: while the pointer is
// over it, and the list has no tracks selected, whose bar has Add to queue.
func (s *shell) queueButtonShows(key string, hovered bool) bool {
	return hovered && !s.picking(key)
}

// rowQueueButton is the button of a row, rowHeight tall, that adds t to
// the queue, in the length's slot, slot wide: a 32px icon, as the other
// icon buttons are, whose pointer target is 48px square, or as tall as a
// shorter row. Built only while it shows, it adds no Tab stop.
func (s *shell) rowQueueButton(key string, t media.Track, slot, rowHeight float32) {
	k := &s.lk
	label := locales.QueueButtonAdd(t.Title)
	ui.Row().Style(style.Width(slot), style.NoShrink(true), style.Justify(style.End)).Children(func() {
		b := s.buttonBase().Key(key).Style(style.Width(48), style.Height(min(48, rowHeight)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
			style.Cursor(style.CursorPointer), style.TextColor(k.muted), s.hover(style.TextColor(k.text)), s.pressLook(0.9, 0)).Label(label).Tooltip(label)
		b.OnClick(func() {
			s.queueTrack(t)
		})
		b.Children(func() {
			face := ui.Box().Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Align(style.Center), style.Justify(style.Center),
				style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover)))
			face.Children(func() {
				ui.Icon(lineIcon("queueAdd")).Style(style.FontSize(18))
			})
		})
	})
}

// songTileButtons are the buttons that rise beside the play circle of the
// tile of the song t, keyed key, as the circle rises (rise, from 0 to 1,
// which they follow), or while the keyboard's focus in the tile shows its
// ring: Add to queue and Play next. A click on either neither opens the
// tile nor plays it.
func (s *shell) songTileButtons(tile ui.Element, key string, t media.Track, rise func() float32) {
	// The focus Tab gives the tile, then its buttons, keeps them; the one a
	// click leaves shows no ring, and they go with the pointer.
	ring := ui.NewSignal(false)
	ui.Watch(func() int {
		switch {
		case tile.FocusVisible():
			return 1
		case tile.FocusWithin():
			return 2
		}
		return 0
	}, func(v, _ int) {
		switch v {
		case 1:
			ring.Set(true)
		case 0:
			ring.Set(false)
		}
	})
	shown := func() float32 {
		if tile.FocusVisible() || ring.Get() && tile.FocusWithin() {
			return 1
		}
		return rise()
	}
	ui.Show(func() bool { return shown() > 0.01 }, func() {
		// Beside the circle, 42px wide and 8px from the artwork's end and
		// foot, and centred on it.
		row := ui.Row().Style(style.Position(style.Absolute), style.InsetEnd(8+42+6), style.Bottom(8+5), style.Gap(6),
			style.Y(func() float32 { return 12 * (1 - min(1, shown())) }), style.Opacity(func() float32 { return min(1, shown()) }))
		row.Children(func() {
			add := s.tileButton(key+"-queue", "queueAdd", locales.QueueButtonAdd(t.Title))
			next := s.tileButton(key+"-next", "queueNext", locales.QueueButtonPlayNext(t.Title))
			add.OnClick(func() {
				s.queueTrack(t)
			})
			next.OnClick(func() {
				s.playNextTrack(t)
			})
			// A button the keyboard's focus came to keeps the buttons.
			add.OnFocus(func(in bool) {
				if in && add.FocusVisible() {
					ring.Set(true)
				}
			})
			next.OnFocus(func(in bool) {
				if in && next.FocusVisible() {
					ring.Set(true)
				}
			})
		})
	})
}

// tileButton is a 32px round button over a tile's artwork, of the icon
// name: ink on the scrim, which turns raised while hovered.
func (s *shell) tileButton(key, name, label string) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(style.Width(32), style.Height(32), style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Background(k.scrim), style.Hover(style.Background(k.raised)), style.Pressed(style.Background(k.raised)), s.pressLook(0.9, 0)).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(lineIcon(name)).Style(style.FontSize(16), style.TextColor(k.text))
	})
	return b
}
