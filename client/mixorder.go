package main

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Putting a mix in order: the user drags a track of it onto another, which
// it takes the place of, or moves it a place up or down with Alt+Up and
// Alt+Down, as the queue's entries are dragged (reorderable). The mix is
// saved at once. A playlist of the user's on YouTube Music moves there too,
// and one on Spotify they may change, there (collab.go).

// rowDrag is a track of a list dragged, by the list's key and its place
// in the list.
type rowDrag struct {
	list  string
	index int
}

// rowMoves is what the keys or a menu moved last: the row of the list it went
// to, whose part focus names takes the focus once it shows (movedHere). last
// ends once the move a service was asked for last ended, which the next waits
// for.
type rowMoves struct {
	list  string // the page's path and the list's key
	index int
	focus rowPart
	last  chan struct{}
}

// rowPart is the part of a track's row that takes the focus as the track moves.
type rowPart int

const (
	rowNone rowPart = iota
	rowLine         // the row itself
	rowMenu         // the menu's button
)

// orderLine is where the accent's line shows on an item that a dragged one
// would take the place of.
type orderLine int

const (
	lineNone   orderLine = iota
	lineBottom           // the dragged one comes from above
	lineTop              // the dragged one comes from below
	lineAround           // a tile: the line goes around it
)

// dragOrder makes el take the values of type T dragged onto it, as the
// items of a list the user puts in order do: line says where the accent's
// line shows while one is over it, none where the one dragged may not go
// there, and drop moves it. While el itself is dragged it looks lifted.
func dragOrder[T any](s *shell, el ui.Element, line func(d T) orderLine, drop func(d T)) {
	dragging := ui.NewSignal(false)
	over := ui.NewSignal(lineNone)
	el.OnDragging(func(on bool) {
		dragging.Set(on)
		s.dragged(on)
	})
	el.OnDragOver(func(d T, in bool) {
		if in {
			over.Set(line(d))
		} else {
			over.Set(lineNone)
		}
	})
	el.OnDrop(func(d T, at ui.Point) {
		over.Set(lineNone)
		if line(d) != lineNone {
			drop(d)
		}
	})
	el.Style(s.lifted(dragging.Get), orderLook(s.lk.accent, over.Get))
	s.liftCopy(el)
}

// orderLook is the look of an item that shows the accent's line that over tells.
func orderLook(accent style.Color, over func() orderLine) style.Attr {
	is := func(l orderLine) func() bool { return func() bool { return over() == l } }
	return style.Of(
		style.When(is(lineBottom), style.Shadow(style.BoxShadow{Y: -2, Color: accent, Inset: true})),
		style.When(is(lineTop), style.Shadow(style.BoxShadow{Y: 2, Color: accent, Inset: true})),
		style.When(is(lineAround), style.Shadow(style.BoxShadow{Spread: 3, Color: accent, Inset: true})))
}

// movable lets the user move the track at i of the list of key, of n
// tracks, as the package's comment tells: move moves it from its place to
// another's. A line of the accent on the row the pointer drags it over
// shows where it goes: above, from below it, and below, from above. The keys
// move the track of the list at at (trackListOptions).
func (s *shell) movable(line, row ui.Element, key, at string, i int, tracks []media.Track, move func(from, to int) bool) {
	// With Shift held as the drag starts the row slides instead
	// (rowswipe.go), and nothing is dragged.
	c := ui.Current()
	row.DragFrom(func() any {
		if c.Modifiers()&ui.Shift != 0 {
			return nil
		}
		return rowDrag{key, i}
	})
	swipesFirst(row)
	dragOrder(s, row, func(d rowDrag) orderLine {
		switch {
		case d.list != key || d.index == i:
			return lineNone
		case d.index > i:
			return lineTop
		}
		return lineBottom
	}, func(d rowDrag) { move(d.index, i) })
	line.OnShortcut(ui.Alt, ui.KeyUp, func() { s.shiftIn(at, i, tracks, -1, rowLine, move) })
	line.OnShortcut(ui.Alt, ui.KeyDown, func() { s.shiftIn(at, i, tracks, 1, rowLine, move) })
}

// playlistMove is how the page of key moves the tracks of p, as read in
// r: a mix's, and those of a playlist of the user's on YouTube Music, or
// one on Spotify they may change, once it's read whole, while the list
// shows them in their own order. It's nil for the others, which don't
// move. It reports whether the track moved.
func (s *shell) playlistMove(key string, r *playlistRead, p media.Playlist) func(from, to int) bool {
	switch {
	case r.reading || !s.inOwnOrder(key):
		return nil
	case p.Source == media.SourceLocal:
		return func(from, to int) bool { return s.moveInMix(r, p.ID, from, to) }
	case s.spotifyMovable(r, p):
		return func(from, to int) bool { return s.moveOnSpotifyPlaylist(key, r, p, from, to) }
	case p.Source == media.SourceYouTube && p.Editable && s.signedIn(media.SourceYouTube) && placed(r.p.Tracks):
		return func(from, to int) bool { return s.moveOnYouTubePlaylist(key, r, p, from, to) }
	}
	return nil
}

// inOwnOrder reports whether the list of key shows all its tracks, in
// their own order: sorted or searched, a track has no place to move to.
func (s *shell) inOwnOrder(key string) bool {
	tool := s.tools[key]
	return tool == nil || tool.sort == "order" && strings.TrimSpace(tool.query) == ""
}

// movedTo returns tracks with the one at from moved to to, in a new slice.
func movedTo(tracks []media.Track, from, to int) []media.Track {
	t := tracks[from]
	return slices.Insert(slices.Delete(slices.Clone(tracks), from, from+1), to, t)
}

// moveInMix moves the track at from of the mix id to to, and the page,
// whose reading of it is r, shows it there at once. It reports whether it
// moved.
func (s *shell) moveInMix(r *playlistRead, id string, from, to int) bool {
	defer s.touch()
	if from < 0 || from >= len(r.p.Tracks) || to < 0 || to >= len(r.p.Tracks) {
		return false
	}
	if err := s.svc.Collection.MoveInPlaylist(id, from, to); err != nil {
		s.tell(noticeOf(err))
		return false
	}
	r.p.Tracks = movedTo(r.p.Tracks, from, to)
	return true
}

// moveOnYouTube moves a track of a playlist of the user's on YouTube
// Music, before another of it, or to its end before the zero track; tests
// answer for YouTube.
var moveOnYouTube = func(s *shell, ctx context.Context, playlistID string, t, before media.Track) error {
	return s.svc.Collection.MoveInYouTubePlaylist(ctx, playlistID, t, before)
}

// moveOnYouTubePlaylist moves the track at from of p, a playlist of the
// user's on YouTube Music the page of key shows, as read in r, to to: the
// page shows it there at once, and YouTube hears of it after the moves
// before. Refused, the page reads the playlist again, as YouTube keeps it.
// It reports whether the page moved it.
func (s *shell) moveOnYouTubePlaylist(key string, r *playlistRead, p media.Playlist, from, to int) bool {
	if from < 0 || from >= len(r.p.Tracks) || to < 0 || to >= len(r.p.Tracks) {
		return false
	}
	tracks := movedTo(r.p.Tracks, from, to)
	r.p.Tracks = tracks
	s.touch()
	t, before := tracks[to], media.Track{}
	if to+1 < len(tracks) {
		before = tracks[to+1]
	}
	prev, done := s.moves.last, make(chan struct{})
	s.moves.last = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := moveOnYouTube(s, ctx, p.ID, t, before); err != nil {
			s.update(func() {
				s.tell(noticeOf(err))
				s.refetch(key)
			})
		}
	}()
	return true
}

// placed reports whether each of tracks has its place in the playlist it
// was read from, which a move on YouTube Music names it by.
func placed(tracks []media.Track) bool {
	return !slices.ContainsFunc(tracks, func(t media.Track) bool { return t.EntryID == "" })
}
