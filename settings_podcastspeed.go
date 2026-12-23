package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(speedRows, 20, (*shell).podcastSpeedRow) }

// podcastSpeedRow sets the speed of podcasts' episodes, beside the songs'.
func (s *shell) podcastSpeedRow() {
	s.speedRow("podcast-speed", locales.SpeedPodcasts(), locales.SpeedOfPodcasts(), &s.set.PodcastSpeed, "episodes spoken word")
}
