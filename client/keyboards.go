package main

// The keyboard each text field brings on a phone or a tablet (#903): the
// kind of text it takes says the keyboard, its Return key, its capitals
// and whether the system corrects what the user types. Computers' text
// fields take no keyboard of the system, and keep them as they were.

import "github.com/egoist/mygo/ui"

// fieldKind is the kind of text a field takes.
type fieldKind int

const (
	// fieldFind is a search: the Search key, nothing corrected.
	fieldFind fieldKind = iota
	// fieldCode is a key, a token, an ID or a path: as typed, nothing
	// corrected, no capitals added.
	fieldCode
	// fieldLetters is a code of capitals and digits, as a room's: capitals,
	// nothing corrected.
	fieldLetters
	// fieldDigits is a code or an ID of digits, as a pairing code's.
	fieldDigits
	// fieldURL is an address: the keyboard of addresses, nothing corrected,
	// no capitals added.
	fieldURL
	// fieldName is a name the user gives, as a playlist's: a capital to
	// start.
	fieldName
)

// keyboard gives the text field in the keyboard of kind, and returns it,
// for its own methods (OnSubmit, Placeholder) before those of an element.
func keyboard(in *ui.TextInputElement, kind fieldKind) *ui.TextInputElement {
	switch kind {
	case fieldFind:
		in.ReturnKey(ui.ReturnSearch).Autocorrect(false)
	case fieldCode:
		in.Capitalize(ui.CapitalizeNone).Autocorrect(false)
	case fieldLetters:
		in.Capitalize(ui.CapitalizeCharacters).Autocorrect(false)
	case fieldDigits:
		in.Keyboard(ui.KeyboardNumber)
	case fieldURL:
		in.Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false)
	case fieldName:
		in.Capitalize(ui.CapitalizeSentences)
	}
	unhovered(in.Element)
	return in
}

// keyboardArea is keyboard for a text area.
func keyboardArea(in *ui.TextAreaElement, kind fieldKind) *ui.TextAreaElement {
	switch kind {
	case fieldFind:
		in.ReturnKey(ui.ReturnSearch).Autocorrect(false)
	case fieldCode:
		in.Capitalize(ui.CapitalizeNone).Autocorrect(false)
	case fieldLetters:
		in.Capitalize(ui.CapitalizeCharacters).Autocorrect(false)
	case fieldDigits:
		in.Keyboard(ui.KeyboardNumber)
	case fieldURL:
		in.Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false)
	case fieldName:
		in.Capitalize(ui.CapitalizeSentences)
	}
	unhovered(in.Element)
	return remoteLeavesText(in)
}

// keyboard is keyboard for a field of a page, which comes out from under the
// bars as it takes the focus (keepsClear).
func (s *shell) keyboard(in *ui.TextInputElement, kind fieldKind) *ui.TextInputElement {
	s.field(in.Element)
	return keyboard(in, kind)
}

// field makes e, a text field of a page or a dialog, come out from under the bars
// as it takes the focus, and gives it the high contrast form's edge.
func (s *shell) field(e ui.Element) ui.Element {
	s.lk.fieldEdge(e, e.Focused, s.lk.radiusSm)
	return s.keepsClear(e)
}

// keyboardIn is keyboard for a field in a box that has the border.
func (s *shell) keyboardIn(in *ui.TextInputElement, kind fieldKind) *ui.TextInputElement {
	s.keepsClear(in.Element)
	return keyboard(in, kind)
}

// keyboardArea is keyboardArea for a text area of a page, likewise.
func (s *shell) keyboardArea(in *ui.TextAreaElement, kind fieldKind) *ui.TextAreaElement {
	s.field(in.Element)
	return keyboardArea(in, kind)
}

// settingKeyboards are the keyboards of the settings' text fields
// (settingInput), by their keys. The size of the cache, which takes its
// unit, keeps the default one.
var settingKeyboards = map[string]fieldKind{
	"client-id":    fieldCode,
	"discord-app":  fieldDigits,
	"color-file":   fieldCode,
	"overlay-port": fieldDigits,
	"room-name":    fieldName,
	"room-port":    fieldDigits,
	"room-address": fieldURL,
	"part-server":  fieldURL,
	"ytdlp-path":   fieldCode,
	"ffmpeg-path":  fieldCode,
}
