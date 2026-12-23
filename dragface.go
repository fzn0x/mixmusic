package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// dragFace builds body, the words of a row or a tile that drags to reorder,
	// and reports a tap on them. On a phone or a tablet they are its face
	// (#1257): a button keyed key and labeled label, which look styles and
	// which takes the tap. The row drags at once under a finger, so a swipe
	// from it couldn't scroll the list; from its face it does, as a swipe from
	// a button does, and a finger held still on it lifts the row, as Android's
	// lists do. On a computer body is built as it is, and a mouse drags the
	// row as before.
)

func (s *shell) dragFace(key, label string, look func(face ui.Element), body func()) (tapped bool) {
	if !onPhone {
		body()
		return false
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	face := s.buttonBase().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.AlignSelf(style.Stretch), style.Justify(style.Start)).Label(label)
	if look != nil {
		look(face)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	tapped = face.Clicked()
	face.Children(body)
	return tapped
}
