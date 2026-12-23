package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// Hide from suggestions, in the menu of a song autoplay added or a shelf
// of Home suggested (#593): the song stays out of autoplay and of the
// shelves without a dislike on YouTube Music. A notice says so, and Undo
// takes it back; Settings › Playback › Sound brings every hidden song back.

// hideSuggestionItem is the menu item that hides t from suggestions.
func (s *shell) hideSuggestionItem(m *ui.Menu, t media.Track) {
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !m.Item(locales.PanelHideSuggestion()).Chosen() || !s.svc.Collection.HideSuggestion(t) {
		return
	}
	s.notes = append(s.notes, player.Notice{Message: locales.PanelSuggestionHidden(t.Title), Undo: func() { s.svc.Collection.ShowSuggestion(t) }})
}
