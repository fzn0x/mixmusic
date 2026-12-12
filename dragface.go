package main

import "github.com/egoist/mygo/ui"

// dragFace builds body, the words of a row or a tile that drags to reorder,
// and reports a tap on them. On a phone or a tablet they are its face
// (#1257): a button keyed key and labeled label, which look styles and
// which takes the tap. The row drags at once under a finger, so a swipe
// from it couldn't scroll the list; from its face it does, as a swipe from
// a button does, and a finger held still on it lifts the row, as Android's
// lists do. On a computer body is built as it is, and a mouse drags the
// row as before.
func (s *shell) dragFace(c *ui.Context, key, label string, look func(face ui.Element), body func()) (tapped bool) {
	if !onPhone {
		body()
		return false
	}
	face := s.buttonBase(c.Key(key)).Grow(1).Shrink(1).MinWidth(0).AlignSelf(ui.Stretch).Justify(ui.Start).Label(label)
	if look != nil {
		look(face)
	}
	tapped = face.Clicked()
	face.Children(body)
	return tapped
}
