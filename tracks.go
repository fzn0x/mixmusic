package main

import (
	"cmp"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	// beside tells of a list beside one of songs, as a search's videos: Enter in
	// the search box goes to it only with no song (searchfound.go).
	beside bool
	// name is the list's for screen readers, as its page or its heading
	// names it.
	name string
	// of, if set, is how many tracks a screen reader hears of where a list
	// holds some of them alone, after before others: the suggestions under a
	// playlist, each a list of its own.
	before, of int
	// move, if set, moves the track at from to to, as the user drags it
	// onto another, presses Alt+Up or Alt+Down on it (movable) or chooses it
	// in its menu (shiftIn), and reports whether it did.
	move func(from, to int) bool
	// menu adds items to a track's menu, as removing it from a playlist.
	menu func(m *ui.Menu, i int, t media.Track)
	// where tells, beside a row's title, where the track is kept: a search
	// of the library (#922), or the quality it is kept in (#1618).
	where func(t media.Track) string
	empty string
	// markRoom reserves the offline-mark column when any row of the list
	// shows a mark.
	markRoom func() bool
	// at is the path of the list's page and the list's key, by which what
	// moved last in it is told (rowMoves).
	at string
}

// trackItem is a track of a list, and where it is in it: the same track
// may be in a list twice.
type trackItem struct {
	i   int
	t   media.Track
	key string
}

// trackList lists tracks: number or art, title and artists, album, source,
// like and duration. Playing a track plays the list from it; the playing
// row floods with the accent. The list makes the rows in view only, as
// the page scrolls it; what a row shows of the player, the selection and
// the downloads follows their signals, so that the list isn't made again
// for them.
func (s *shell) trackList(key string, tracks []media.Track, o trackListOptions) {
	if len(tracks) == 0 {
		empty := o.empty
		if empty == "" {
			empty = locales.TracksEmpty()
		}
		s.emptyLine(empty)
		return
	}
	o.markRoom, o.at = s.markRoomNow(key, tracks), s.pagePath+" "+key
	items := make([]trackItem, len(tracks))
	for i, t := range tracks {
		items[i] = trackItem{i: i, t: t, key: key + "-" + count(i) + "-" + t.ID}
	}
	k := &s.lk
	// How many tracks a screen reader hears of, in each part of a list.
	of := max(o.of, len(items))
	n := s.rowStops(o.at, trackKeys(tracks), k.row)
	if o.beside {
		s.foundOthers(n)
	} else {
		s.foundSongs(n)
	}
	if s.moves.focus != rowNone && s.moves.list == o.at {
		n.moved(s.moves.index)
	}
	var lists []func(rows func() []int)
	fill := func() {
		for from := 0; from < len(items); from += listChunk {
			part := items[from:min(from+listChunk, len(items))]
			list := ui.List(part, func(it trackItem) string { return it.key }, func(it trackItem, r ui.ListRow) {
				s.nameTrackRow(r.Element(), it.t, o)
				if of > len(part) {
					r.Element().PositionInSet(o.before+it.i+1, of)
				}
				placeRow(r.Element(), func() (int, int) { return o.before + it.i + 1, of })
				n.row(r.Element(), it.t.ID, func() int { return it.i })
				s.trackRow(r.Element(), key, it.i, it.t, tracks, o)
			}).RowHeight(k.row).MadeWhileShown(func(trackItem) bool { return true }).Label(cmp.Or(o.name, locales.DownloadsTracks()))
			if of > len(part) {
				list.PositionInSet(0, of)
			}
			list.Style(s.pickList(key, tracks))
			if to := s.moves.index - from; s.moves.focus != rowNone && s.moves.list == o.at && to >= 0 && to < len(part) {
				// The row of a track just moved out of view is made there, to take
				// the focus and be scrolled to (movedHere).
				list.Keep(func() []int { return []int{to} })
			}
			if len(items) <= listChunk {
				n.hold(list.Element, func(i int) { list.Keep(func() []int { return []int{i} }) })
				return
			}
			lists = append(lists, func(rows func() []int) { list.Keep(rows) })
		}
	}
	if len(items) <= listChunk {
		fill()
		return
	}
	n.hold(ui.Column().Children(fill), func(i int) {
		lists[i/listChunk](func() []int { return []int{i % listChunk} })
	})
}

// listChunk is how many rows a list of a page holds at most (trackList).
const listChunk = 4000

func (s *shell) trackRow(line ui.Element, key string, i int, t media.Track, tracks []media.Track, o trackListOptions) {
	// A finger swipes a phone's row aside to like the track, or to queue
	// it (#912), but while tracks are picked, when a tap picks.
	if !onPhone {
		s.trackRowBody(line, key, i, t, tracks, o)
		return
	}
	ui.DynamicOn(func() bool { return s.picking(key) }, func(picking bool) {
		if picking {
			s.trackRowBody(line, key, i, t, tracks, o)
			return
		}
		phoneRow(s.trackSwipes(t), func(aside *rowAside) {
			s.trackRowBody(line, key, i, t, tracks, o)
			// Over its buttons, a tap anywhere on it puts it back, and does
			// nothing else (#1573): phoneRow does so itself, but for what
			// takes the tap in the row, which plays the track.
			ui.Show(aside.open, func() {
				ui.Box().Key("shut").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0)).
					OnClick(aside.close).TabStop(false).AccessHidden(true)
			})
		}).Key(key + "-swipe-" + count(i) + "-" + t.ID)
	})
}

// trackSwipes are the actions a finger reveals behind a track's row: going
// right, like it, or no longer; going left, play it next, or add it to the
// queue.
func (s *shell) trackSwipes(t media.Track) asideActs {
	// Short words, for buttons 80 points wide.
	like := locales.PlayerLike()
	if s.a.IsLiked(t.ID) {
		like = locales.SwipeUnlike()
	}
	return asideActs{
		lead: []asideAct{{like, func() { s.setLiked(t, !s.a.IsLiked(t.ID)) }}},
		trail: []asideAct{
			{locales.PanelPlayNext(), func() { s.playNextTrack(t) }},
			{locales.PanelAddToQueue(), func() { s.queueTrack(t) }},
		},
	}
}

// trackRowBody is the row of a track itself, as trackRow shows it. What the
// player and the pointer do to it are bound: the row is made once.
func (s *shell) trackRowBody(line ui.Element, key string, i int, t media.Track, tracks []media.Track, o trackListOptions) {
	k := &s.lk
	s.seeTrack(t)
	rowKey := key + "-" + count(i) + "-" + t.ID
	current := func() bool { return s.isCur.Is(t.ID) }
	playing := func() bool { return current() && s.playing.Get() }
	hov := ui.NewSignal(false)
	hovered := func() bool { return hov.Get() }
	disliked := s.a.IsDisliked(t.ID)
	missing := s.missingFile(t)
	// The ink of the words, and of what is under them: the playing track
	// floods with the accent.
	dimmed := disliked || missing || ui.Untrack(func() bool { return s.hides(t) })
	ink := func() style.Color {
		switch {
		case current():
			return k.selectedText
		case dimmed:
			return k.muted
		}
		return k.text
	}
	sub := func() style.Color {
		if current() {
			return k.selectedSub
		}
		return k.muted
	}
	row := ui.Row().Key(rowKey).Style(style.Height(k.row), style.Padding(0, 8), style.Gap(16), style.Radius(k.radiusSm),
		style.Background(func() style.Color {
			if current() {
				return k.selected
			}
			if tint, ok := s.pickTint(key, t.ID, hovered); ok {
				return tint
			}
			return style.Transparent
		}),
		s.hoverWhile(func() bool { return !current() && !s.pickedRow(key, t.ID) }, style.Background(k.hover)))
	s.rowHover(row, hov)
	play := func() {
		if s.curTrack.Peek() == t.ID {
			s.p.Toggle()
		} else {
			s.p.PlayTracks(tracks, i)
		}
	}
	// While the list has tracks selected, a click selects, and a double
	// click is two of them. On a phone or a tablet a tap plays, as a
	// finger has no double click (#891); held, it opens the menu, and
	// lifted then, it taps nothing.
	swiped := func() bool { return s.swipe.swiped(rowKey) }
	tap := func() {
		switch {
		case swiped():
			// A press that swiped the row is no click (rowswipe.go).
		case onPhone && !s.picking(key):
			play()
		default:
			s.pickClick(key, i, t, tracks, ui.Current().Modifiers())
		}
	}
	row.OnClick(tap)
	pressRow(line, tap)
	enterPlays(line, play)
	s.rowRing(line, row, current)
	if !onPhone {
		row.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks == 2 && !s.picking(key) && !swiped() {
				play()
			}
		})
	}
	menu := func(m *ui.Menu) {
		var moves func(m *ui.Menu)
		if o.move != nil && len(tracks) > 1 {
			// On a computer, the page goes with the track only where the focus
			// is in its row: a right click elsewhere leaves it for the next one.
			to := rowNone
			if onPhone {
				to = rowMenu
			} else if line.FocusVisible() || row.FocusWithin() {
				to = rowLine
			}
			moves = func(m *ui.Menu) {
				moveItems(m, i, len(tracks), func(by int) { s.shiftIn(o.at, i, tracks, by, to, o.move) })
			}
		}
		s.trackMenuOf(m, t, -1, false, moves)
		if o.menu != nil {
			o.menu(m, i, t)
		}
		s.pickItem(m, key, t)
	}
	s.rowMenu(line, row, menu)
	s.queueKeys(line, t)
	slid := s.slideOf(row, rowKey, t)
	row.Style(style.X(slid))
	// A phone's row has no room for a computer's columns of the album and
	// the plays: with them, the title's column, which starts from nothing,
	// got none, and only the "e" of an explicit song showed. The plays go
	// after the artists instead.
	// So it does as large text leaves it a phone's: view makes the rows again as
	// that changes.
	narrow := s.phone.on || ui.Untrack(s.crowded)
	album, plays := o.album && !narrow, o.plays && !narrow
	playsAfter := ""
	if o.plays && narrow {
		playsAfter = playsLabel(t)
	}
	// Large text on a phone leaves the title no room beside the heart and the
	// length, which the row's menu and Track info have too.
	tight := s.phone.on && k.large()
	where := ""
	if o.where != nil {
		where = o.where(t)
		// A phone's row has no room for another column: it follows the
		// artists, as the plays do.
		if narrow {
			playsAfter = where
		}
	}
	// A row of 60px or more shows larger artwork.
	art := float32(40)
	if k.row >= 60 {
		art = 48
	}
	row.Children(func() {
		ui.Show(func() bool { return slid() != 0 }, func() {
			s.swipeStrip(rowKey, slid, s.trackSwipeActs(t))
		})
		s.rowButton(line, songSays(t), func() string { return rowSays(s.rowPlays(current()), s.rowNote(t)) }, play).
			PositionInSet(o.before+i+1, max(o.of, len(tracks)))
		s.pickBox(key, i, t, tracks)
		lead := s.rowPlay(key+"-lead-"+count(i)).Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer))
		lead.Label(func() string {
			if playing() {
				return locales.TracksPause(t.Title)
			}
			return locales.TracksPlay(t.Title)
		})
		lead.OnClick(play)
		if o.move != nil {
			s.movable(line, row, key, o.at, i, tracks, o.move)
		}
		// The play or pause glyph, where the pointer is or the track plays.
		glyph := func() *ui.SVG {
			if playing() {
				return icon("pause")
			}
			return icon("play")
		}
		lead.Children(func() {
			if o.art {
				s.cover(key+"-cover-"+count(i), t.Artwork, art, false)
				ui.Show(func() bool { return hov.Get() || current() }, func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(art), style.Height(art), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(glyph).Style(style.FontSize(16), style.TextColor(k.text))
					})
				})
				return
			}
			ui.Show(func() bool { return hov.Get() || current() }, func() {
				ui.Icon(glyph).Style(style.FontSize(16), style.TextColor(ink))
			}, func() {
				ui.Text(count(i+1)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"))
			})
		})
		// While the list is ordered by hand, its rows drag: on a phone the
		// words take the tap, so that a swipe from them scrolls (#1257).
		// Screen readers read them in the row's name (nameTrackRow), and meet
		// the artists' links alone here.
		words := func() {
			ui.Column().Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.Gap(2)).AccessHidden(!linksInRows()).Children(func() {
				ui.Row().Style(style.Gap(6), style.MinWidth(0)).AccessHidden(true).Children(func() {
					ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), k.rowName(), style.MinWidth(0))
					s.explicitMarkLive(t, sub)
				})
				switch {
				case missing:
					ui.Text(locales.TracksFileNotFound()).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true)).AccessHidden(true)
				case playsAfter != "":
					// The artists give way; the plays keep their width.
					ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4)).Children(func() {
						s.artistLineLive(key+"-artists-"+count(i), t, sub)
						ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.NoShrink(true)).AccessHidden(true)
						ui.Text(playsAfter).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)).AccessHidden(true)
					})
				default:
					s.artistLineLive(key+"-artists-"+count(i), t, sub)
				}
			})
		}
		if o.move == nil || linksInRows() {
			// A TV's remote drags nothing, and goes to the links in them.
			words()
		} else {
			s.dragFace(key+"-face-"+count(i), t.Title, func(face ui.Element) {
				// The play button does the same, and is read.
				face.Style(style.Grow(2), style.Basis(0)).AccessHidden(true).TabStop(false)
			}, func() {
				if swiped() {
					return
				}
				if s.picking(key) {
					s.pickClick(key, i, t, tracks, 0)
				} else {
					play()
				}
			}, words)
		}
		if where != "" && !narrow {
			// Where the track is kept, in a column of its own, as the
			// album's.
			ui.Text(where).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0)).AccessHidden(true)
		}
		if album {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if t.Album == nil {
					return
				}
				if t.Album.ID == "" {
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
					return
				}
				// A button keeps its width; the link gives way, as its name.
				link := s.buttonBase().Key(key+"-album-"+count(i)).Style(style.Shrink(1), style.MinWidth(0), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(t.Album.Name)
				link.OnClick(func() {
					s.navigate(albumPath(t.Album.ID))
				})
				link.Children(func() {
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
				})
			})
		}
		if plays {
			// Its column stays where none is said, to keep the others in
			// line.
			ui.Text(playsLabel(t)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(k.wide(88)), style.TextAlign(style.End), style.NoShrink(true)).AccessHidden(true)
		}
		ui.Dynamic(func() { s.sourceMark(t.Source, current()).AccessHidden(true) })
		ui.Dynamic(func() {
			s.downloadMarkWith(key+"-dl-"+count(i), t, current(), offlineMarkOptions{reserve: o.markRoom})
		})
		// The thumb takes the heart's place on a disliked song. A phone
		// keeps no room for a heart it doesn't show: a finger likes with a
		// swipe (#912), and the title needs the room.
		switch {
		case disliked:
			s.dislikeButtonNamed(key+"-dislike-"+count(i), locales.TracksDislike(t.Title), t, 16)
		case !s.phone.on:
			ui.Show(func() bool { s.viewVer.Get(); return hov.Get() || s.a.IsLiked(t.ID) }, func() {
				s.likeButtonNamed(key+"-like-"+count(i), locales.TracksLike(t.Title), t, 16)
			}, func() {
				ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true))
			})
		case !tight:
			ui.Show(func() bool { s.viewVer.Get(); return hov.Get() || s.a.IsLiked(t.ID) }, func() {
				s.likeButtonNamed(key+"-like-"+count(i), locales.TracksLike(t.Title), t, 16)
			})
		}
		// Under the pointer, the queue's button takes the length's place
		// (queuebutton.go).
		ui.Show(func() bool { return s.queueButtonShows(key, hov.Get()) }, func() {
			s.rowQueueButton(key+"-queue-"+count(i), t, k.wide(48), k.row)
		}, func() {
			if tight {
				return
			}
			ui.Text(rowLength(t)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(k.wide(48)), style.TextAlign(style.End)).AccessHidden(true)
		})
		// The menu, without a right click: shown on the row the pointer is
		// on, or while its focus shows a ring, as Tab's does, and kept in
		// its place on the others. The focus a click leaves on it shows
		// none, and it goes with the pointer.
		// A finger has no pointer to show it: on a phone it always shows.
		more := s.rowMenuOn(s.iconButton(key+"-more-"+count(i), "more", locales.TracksMoreFor(t.Title), false, 18), menu)
		if !onPhone {
			more.Style(style.Opacity(func() float32 {
				if hov.Get() || more.FocusVisible() {
					return 1
				}
				return 0
			}))
		}
		s.movedHere(line, more, o.at, i)
	})
}

// artistLinks writes artists, each a link to its page when it has one.
func (s *shell) artistLinks(key string, artists []media.Ref, ink style.Color) {
	s.artistLinksLive(key, artists, func() style.Color { return ink }, false)
}

// artistLinksLive is artistLinks for ink that changes, as the playing
// row's. In a row the names that link nowhere are hidden from screen
// readers, as the row's name tells them (nameTrackRow), and the others are
// no stop of Tab where they are hidden too (linksInRows).
func (s *shell) artistLinksLive(key string, artists []media.Ref, ink func() style.Color, inRow bool) {
	k := &s.lk
	// A text drops the space it ends with: the gap spaces the names.
	ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4), style.Overflow(style.Clip)).Children(func() {
		// Names cut at the edge end so: large text cuts more of them.
		whole := style.Of(style.NoShrink(!k.large()), style.MinWidth(0))
		for j, a := range artists {
			name := a.Name
			if j < len(artists)-1 {
				name += ","
			}
			if a.ID == "" {
				ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), whole).AccessHidden(inRow)
				continue
			}
			link := s.buttonBase().Key(key+"-"+count(j)).Style(whole, style.Cursor(style.CursorPointer)).Label(a.Name)
			if inRow && !linksInRows() {
				link.TabStop(false)
			}
			link.OnClick(func() {
				s.navigate(artistPath(a.ID))
			})
			link.Children(func() {
				ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0), s.hover(style.Underline(true)))
			})
		}
	})
}

// slideOf is how far the row of the track t, keyed rowKey, is swiped aside,
// as a function a binding follows (swipeTrack, rowswipe.go).
func (s *shell) slideOf(row ui.Element, rowKey string, t media.Track) func() float32 {
	return s.swipeTrack(row, rowKey, t)
}
