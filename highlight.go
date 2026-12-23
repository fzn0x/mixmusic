package main

// Jump to the highlight (#548): the moment SponsorBlock tells a video is
// best seen from, which its seek bars mark with a dot (seekparts.go), is a
// button on the now playing page and a command away.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// highlightButton jumps to the highlight of the track that plays, once it
// has one: SponsorBlock tells it a while after the track started.
func (s *shell) highlightButton() {
	ui.Show(func() bool { return s.play.Get().Highlight > 0 }, func() {
		s.iconButton("now-highlight", "highlight", locales.PlayerJumpToHighlight(), false, 18).OnClick(func() {
			s.jumpToHighlight()
		})
	})
}

// jumpToHighlight plays the track that plays from its highlight, or tells
// that it has none.
func (s *shell) jumpToHighlight() {
	if s.st.Highlight <= 0 {
		s.tell(notice(locales.PlayerNoHighlight()))
		return
	}
	s.p.JumpToHighlight()
}
