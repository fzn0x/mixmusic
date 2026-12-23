package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// trackListOptions say what a track list shows.
type trackListOptions struct {
	// art shows each track's artwork; else its number.
	art bool
	// album shows the album column.
	album bool
	// plays shows how many times each track played, where its service
	// says: in a search, to tell the original from the covers.
	plays bool
	// move, if set, moves the track at from to to, as the user drags it
	// onto another or presses Alt+Up or Alt+Down on it (movable).
	move func(from, to int)
	// menu adds items to a track's menu, as removing it from a playlist.
	menu func(m *ui.Menu, i int, t media.Track)
	// where tells, under a row's artists, where the track is kept: a
	// search of the library (#922).
	where func(t media.Track) string
	empty string
	// markRoom reserves the offline-mark column when any row of the list
	// shows a mark.
	markRoom bool
}

// trackList lists tracks: number or art, title and artists, album, source,
// like and duration. Playing a track plays the list from it; the playing
// row floods with the accent.
func (s *shell) trackList(key string, tracks []media.Track, o trackListOptions) {
	if len(tracks) == 0 {
		empty := o.empty
		if empty == "" {
			empty = locales.TracksEmpty()
		}
		s.emptyLine(empty)
		return
	}
	cur, hasCur := s.st.Current()
	list := ui.Column().Key(key)
	s.pickList(list, key, tracks)
	from, to := s.nearRows(key, list, len(tracks), s.lk.row)
	o.markRoom = s.downloadMarkRoom(key, tracks, cur.Track.ID, hasCur)
	list.Children(func() {
		// The rows far from the view take their room, and build nothing.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Height(float32(from) * s.lk.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(from) * s.lk.row))
		}
		for i := from; i < to; i++ {
			t := tracks[i]
			s.trackRow(key, i, t, tracks, hasCur && cur.Track.ID == t.ID, o)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < len(tracks) {
			// TODO(mygo 1.0): .Height(float32(len(tracks)-to) * s.lk.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(len(tracks)-to) * s.lk.row))
		}
	})
}

func (s *shell) trackRow(key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
	// A finger swipes a phone's row aside to like the track, or to queue
	// it (#912), but while tracks are picked, when a tap picks.
	c := ui.Current()
	if onPhone && !s.picking(key) {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		mobile.SwipeRow(c.Key(key+"-swipe-"+count(i)+"-"+t.ID), nil, s.trackSwipes(t), func() {
			s.trackRowBody(key, i, t, tracks, current, o)
		})
		return
	}
	s.trackRowBody(key, i, t, tracks, current, o)
}

// trackSwipes are the actions a finger reveals behind a track's row: going
// right, like it, or no longer; going left, play it next, or add it to the
// queue. A long swipe takes the first of its side.
func (s *shell) trackSwipes(t media.Track) mobile.SwipeOptions {
	// Short words, for buttons 80 points wide.
	like := locales.PlayerLike()
	if s.a.IsLiked(t.ID) {
		like = locales.SwipeUnlike()
	}
	return mobile.SwipeOptions{
		Leading: []mobile.SwipeAction{{Label: like, OnTap: func() { s.setLiked(t, !s.a.IsLiked(t.ID)) }}},
		Trailing: []mobile.SwipeAction{
			{Label: locales.PanelPlayNext(), OnTap: func() { s.playNextTrack(t) }},
			{Label: locales.PanelAddToQueue(), OnTap: func() { s.queueTrack(t) }},
		},
	}
}

// trackRowBody is the row of a track itself, as trackRow shows it.
func (s *shell) trackRowBody(key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
	k := &s.lk
	s.seeTrack(t)
	rowKey := key + "-" + count(i) + "-" + t.ID
	// TODO(mygo 1.0): .Height(k.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(rowKey).Style(style.Height(k.row), style.Padding(0, 8), style.Gap(16), style.Radius(k.radiusSm))
	ink, sub := k.text, k.muted
	disliked := s.a.IsDisliked(t.ID)
	missing := s.missingFile(t)
	if disliked || missing || s.hides(t) {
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
	play := func() {
		if current {
			s.p.Toggle()
		} else {
			s.p.PlayTracks(tracks, i)
		}
	}
	// While the list has tracks selected, a click selects, and a double
	// click is two of them. On a phone or a tablet a tap plays, as a
	// finger has no double click (#891); held, it opens the menu, and
	// lifted then, it taps nothing.
	swiped := s.swipe.swiped(rowKey)
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if (row.DoubleClicked() || onPhone && row.Clicked()) && !s.picking(key) && !swiped {
		play()
	}
	s.pickRow(row, key, i, t, tracks, current, swiped)
	menu := func(m *ui.Menu) {
		s.trackMenu(m, t)
		if o.menu != nil {
			o.menu(m, i, t)
		}
		s.pickItem(m, key, t)
	}
	row.ContextMenu(menu)
	s.queueKeys(row, t)
	slid := s.swipeTrack(row, rowKey, t)
	if slid != 0 {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		row.Translate(slid, 0)
	}
	hovered := hovers(row)
	// A phone's row has no room for a computer's columns of the album and
	// the plays: with them, the title's column, which starts from nothing,
	// got none, and only the "e" of an explicit song showed. The plays go
	// after the artists instead.
	album, plays := o.album && !s.phone.on, o.plays && !s.phone.on
	playsAfter := ""
	if o.plays && s.phone.on {
		playsAfter = playsLabel(t)
	}
	where := ""
	if o.where != nil {
		where = o.where(t)
		// A phone's row has no room for another column: it follows the
		// artists, as the plays do.
		if s.phone.on {
			playsAfter = where
		}
	}
	// A row of 60px or more shows larger artwork.
	art := float32(40)
	if k.row >= 60 {
		art = 48
	}
	row.Children(func() {
		if slid != 0 {
			s.swipeStrip(rowKey, slid, s.trackSwipeActs(t))
		}
		s.pickBox(key, i, t, tracks)
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		lead := s.buttonBase().Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer))
		label := locales.TracksPlay(t.Title)
		if current && s.st.Playing {
			label = locales.TracksPause(t.Title)
		}
		lead.Label(label)
		lead.OnClick(func() {
			play()
		})
		if o.move != nil {
			s.movable(row, lead, key, i, len(tracks), o.move)
		}
		lead.Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case o.art:
				s.cover(key+"-cover-"+count(i), t.Artwork, art, false)
				if hovered || current {
					name := "play"
					if current && s.st.Playing {
						name = "pause"
					}
					// TODO(mygo 1.0): .Background(k.scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(k.scrimRadius()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(art), style.Height(art), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon(name)).Style(style.FontSize(16), style.TextColor(k.text))
					})
				}
			case hovered || current:
				name := "play"
				if current && s.st.Playing {
					name = "pause"
				}
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon(name)).Style(style.FontSize(16), style.TextColor(ink))
			default:
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(count(i+1)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"))
			}
		})
		// While the list is ordered by hand, its rows drag: on a phone the
		// words take the tap, so that a swipe from them scrolls (#1257).
		words := func() {
			ui.Column().Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
					s.explicitMark(t, sub)
				})
				switch {
				case missing:
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.TracksFileNotFound()).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true))
				case playsAfter != "":
					// The artists give way; the plays keep their width.
					// TODO(mygo 1.0): .Gap(k.smallSize() / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4)).Children(func() {
						s.artistLine(key+"-artists-"+count(i), t, sub)
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(playsAfter).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					})
				default:
					s.artistLine(key+"-artists-"+count(i), t, sub)
				}
			})
		}
		if o.move == nil {
			words()
		} else if s.dragFace(key+"-face-"+count(i), t.Title, func(face ui.Element) {
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			face.Grow(2).Basis(0)
		}, words) && !swiped {
			if s.picking(key) {
				s.pickClick(key, i, t, tracks, 0)
			} else {
				play()
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if where != "" && !s.phone.on {
			// Where the track is kept, in a column of its own, as the
			// album's.
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(where).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if album {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if t.Album == nil {
					return
				}
				if t.Album.ID == "" {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
					return
				}
				// A button keeps its width; the link gives way, as its name.
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				link := s.buttonBase().Style(style.Shrink(1), style.MinWidth(0), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(t.Album.Name)
				link.OnClick(func() {
					s.navigate(albumPath(t.Album.ID))
				})
				link.Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
				})
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if plays {
			// Its column stays where none is said, to keep the others in
			// line.
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(playsLabel(t)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(88), style.TextAlign(style.End), style.NoShrink(true))
		}
		s.sourceMark(t.Source, current)
		s.downloadMarkWith(key+"-dl-"+count(i), t, current, offlineMarkOptions{reserve: o.markRoom})
		// The thumb takes the heart's place on a disliked song. A phone
		// keeps no room for a heart it doesn't show: a finger likes with a
		// swipe (#912), and the title needs the room.
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case disliked:
			s.dislikeButton(key+"-dislike-"+count(i), t, 16)
		case hovered || s.a.IsLiked(t.ID):
			s.likeButton(key+"-like-"+count(i), t, 16)
		case !s.phone.on:
			ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true))
		}
		duration := ""
		if t.DurationMs > 0 {
			duration = clockLength(ms(t.DurationMs))
		}
		// Under the pointer, the queue's button takes the length's place
		// (queuebutton.go).
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.queueButtonShows(key, hovered) {
			s.rowQueueButton(key+"-queue-"+count(i), t, 48, k.row)
		} else {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(duration).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(48), style.TextAlign(style.End))
		}
		// The menu, without a right click: shown on the row the pointer is
		// on, or while its focus shows a ring, as Tab's does, and kept in
		// its place on the others. The focus a click leaves on it shows
		// none, and it goes with the pointer.
		// A finger has no pointer to show it: on a phone it always shows.
		more := s.rowMenu(s.iconButton(key+"-more-"+count(i), "more", locales.TracksMoreFor(t.Title), false, 18), key+"-more-"+count(i), menu)
		if !hovered && !more.FocusVisible() && !onPhone {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			more.Style(ui.LiveOpacity(0))
		}
	})
}

// artistLinks writes artists, each a link to its page when it has one.
func (s *shell) artistLinks(key string, artists []media.Ref, ink style.Color) {
	k := &s.lk
	// A text drops the space it ends with: the gap spaces the names.
	// TODO(mygo 1.0): .Gap(k.smallSize() / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4), style.Overflow(style.Clip)).Children(func() {
		for j, a := range artists {
			name := a.Name
			if j < len(artists)-1 {
				name += ","
			}
			if a.ID == "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
				continue
			}
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			link := s.buttonBase().Style(style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(a.Name)
			link.OnClick(func() {
				s.navigate(artistPath(a.ID))
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := link.Hovered()
			link.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				t := ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true))
				if hovered {
					// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
					t.Underline()
				}
			})
		}
	})
}
