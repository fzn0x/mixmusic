package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 80, (*shell).skipDislikedRow) }

// skipDislikedRow skips the songs the user dislikes, in Settings ›
// Playback › Sound, and tells where dislikes go.
func (s *shell) skipDislikedRow() {
	k := &s.lk
	s.row(locales.DislikeSkip(), locales.DislikeSkipDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.SkipDisliked }, locales.DislikeSkip()).Key("skip-disliked")
	})
	// Where dislikes go, and, once there are any, a link to them.
	note, see := dislikesNote(), len(s.svc.Collection.Disliked()) > 0
	if see {
		note = locales.DislikeNoteSee(locales.DislikeSee())
	}
	s.found("", note, func() {
		s.linkedText(func() {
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
