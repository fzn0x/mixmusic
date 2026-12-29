package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() {
	addSettings("playback", 42, (*shell).movingCoverSettings)
	addSettings(movingRows, 10, (*shell).movingCoversRow)
}

// movingRows are the rows of Settings › Playback › Moving covers, which
// register as soundRows' do.
const movingRows = "playback › Moving covers"

// movingCoverSettings play the covers that move, in Settings › Playback,
// beside the picture of music videos (movingcover.go).
func (s *shell) movingCoverSettings() {
	s.group(locales.MovingCoversGroup(), func() { s.settingsOf(movingRows) })
}

// movingCoversRow is Show moving covers.
func (s *shell) movingCoversRow() {
	s.row(locales.MovingCoversShow(), deviceWords(locales.MovingCoversDesc, locales.MovingCoversDescDevice), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.MovingCovers }, locales.MovingCoversShow()).Key("moving-covers")
	}, "gif animated animation")
}

// toggleMovingCovers turns the covers that move on or off.
func (s *shell) toggleMovingCovers() {
	s.set.MovingCovers = !s.set.MovingCovers
	s.save()
	s.touch()

}
