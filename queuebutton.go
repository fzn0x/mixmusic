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
	s.notes = append(s.notes, notice(msg))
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
	s.notes = append(s.notes, notice(locales.PanelPlaysNext(t.Title)))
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
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		b := s.buttonBase().Style(style.Width(48), style.Height(min(48, rowHeight)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)

		b.OnClick(func() {
			s.queueTrack(t)
		})
		s.pressMotion(b, 0.9)
		ink := k.muted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = k.text
		}
		b.Children(func() {
			// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			face := ui.Box().Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Align(style.Center), style.Justify(style.Center))
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case b.Pressed():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				face.Background(k.press)
			case b.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				face.Background(k.hover)
			}
			face.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lineIcon("queueAdd")).Style(style.FontSize(18), style.TextColor(ink))
			})
		})
	})
}

// songTileButtons are the buttons that rise beside the play circle of the
// tile of the song t, keyed key, as the circle rises (rise), or while the
// keyboard's focus in the tile shows its ring: Add to queue and Play next.
// A click on either neither opens the tile nor plays it.
func (s *shell) songTileButtons(tile ui.Element, key string, t media.Track, rise float32) {
	// The focus Tab gives the tile, then its buttons, keeps them; the one a
	// click leaves shows no ring, and they go with the pointer.
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	ring := ui.Local(tile, "queue-ring", func() bool { return false })
	if tile.FocusVisible() || *ring && tile.FocusWithin() {
		rise = 1
	}
	*ring = tile.FocusVisible()
	if rise <= 0.01 {
		return
	}
	// Beside the circle, 42px wide and 8px from the artwork's end and
	// foot, and centred on it.
	row := ui.Row().Style(style.Position(style.Absolute), style.InsetEnd(8+42+6), style.Bottom(8+5), style.Gap(6))
	if rise < 1 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		row.Translate(0, 12*(1-rise)).Style(ui.LiveOpacity(min(1, rise)))
	}
	row.Children(func() {
		add := s.tileButton(key+"-queue", "queueAdd", locales.QueueButtonAdd(t.Title))
		next := s.tileButton(key+"-next", "queueNext", locales.QueueButtonPlayNext(t.Title))
		add.OnClick(func() {
			s.queueTrack(t)
		})
		next.OnClick(func() {
			s.playNextTrack(t)
		})
		*ring = *ring || add.FocusVisible() || next.FocusVisible()
	})
}

// tileButton is a 32px round button over a tile's artwork, of the icon
// name: ink on the scrim, which turns raised while hovered.
func (s *shell) tileButton(key, name, label string) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.Width(32), style.Height(32), style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Hovered() || b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.raised)
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.scrim)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lineIcon(name)).Style(style.FontSize(16), style.TextColor(k.text))
	})
	return b
}
