package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dragPastSwipe is how far, in DIPs, a finger moves before it drags a row
// that lies in what it also swipes aside, as a track's row or the pages of
// the now playing sheet: farther than MyGo takes to tell a swipe, twice its
// slop across and once down, about 18. Before it could tell, MyGo had the
// finger's moves drag the row, up to its beta.17, and the drag took the finger
// from the swipe, which then never heard it lift and stayed where it was (#1573). No
// farther than that: a row held still and lifted goes by it too, and one
// let go of before it stays, and opens its menu.
const dragPastSwipe = 20

// swipesFirst has a finger going sideways on row, which drags to reorder,
// swipe what the row lies in; one held still on it lifts it as before.
func swipesFirst(row ui.Element) {
	if onPhone {
		row.DragStartDistance(dragPastSwipe)
	}
}

// dragFace builds body, the words of a row or a tile that drags to reorder,
// and runs tapped on a tap on them. On a phone or a tablet they are its face
// (#1257): a button keyed key and labeled label, which look styles and
// which takes the tap. A swipe from it scrolls the list, as one from a button
// does, and a finger held still on it lifts the row, as Android's lists do. Up
// to MyGo's beta.17 the row itself dragged at once under a finger. On a computer body is built as it is, and a mouse drags the
// row as before.
func (s *shell) dragFace(key, label string, look func(face ui.Element), tapped func(), body func()) {
	if !onPhone {
		body()
		return
	}
	face := s.buttonBase().Key(key).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.AlignSelf(style.Stretch), style.Justify(style.Start)).Label(label)
	if look != nil {
		look(face)
	}
	face.OnClick(tapped)
	face.Children(body)
}
