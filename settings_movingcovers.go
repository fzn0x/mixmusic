package main

import (
	"github.com/egoist/mygo/ui"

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
func (s *shell) movingCoverSettings(c *ui.Context) {
	s.group(c, locales.MovingCoversGroup(), func() { s.settingsOf(c, movingRows) })
}

// movingCoversRow is Show moving covers.
func (s *shell) movingCoversRow(c *ui.Context) {
	s.row(c, locales.MovingCoversShow(), deviceWords(locales.MovingCoversDesc, locales.MovingCoversDescDevice), func() {
		if s.switchOf(c.Key("moving-covers"), &s.set.MovingCovers).Label(locales.MovingCoversShow()).Changed() {
			s.save()
		}
	}, "gif animated animation")
}

// toggleMovingCovers turns the covers that move on or off.
func (s *shell) toggleMovingCovers() {
	s.set.MovingCovers = !s.set.MovingCovers
	s.save()
}
