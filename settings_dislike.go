package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 80, (*shell).skipDislikedRow) }

// skipDislikedRow skips the songs the user dislikes, in Settings ›
// Playback › Sound, and tells where dislikes go.
func (s *shell) skipDislikedRow() {
	k := &s.lk
	s.row(locales.DislikeSkip(), locales.DislikeSkipDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SkipDisliked).Label(locales.DislikeSkip()).Changed() {
			s.save()
		}
	})
	// Where dislikes go, and, once there are any, a link to them.
	note, see := dislikesNote(), len(s.svc.Collection.Disliked()) > 0
	if see {
		note = locales.DislikeNoteSee(locales.DislikeSee())
	}
	s.found("", note, func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.RichText(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !see {
				ui.Text(dislikesNote())
				return
			}
			inlineMessage(locales.DislikeNoteSee(mark(0, locales.DislikeSee())), func(text string) { s.linkOf(text, "/library/disliked") })
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// dislikesNote is what the note under Skip songs you dislike says of where
// dislikes go.
func dislikesNote() string { return locales.DislikeNote() }
