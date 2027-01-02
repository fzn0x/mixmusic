package main

// Smart Shuffle (#1873): its switch under Autoplay in Settings › Playback
// › Sound, which has a shuffled queue mix in songs like its own. The
// queue's rows mark the songs it mixed in (queueUnder). The shuffle buttons
// keep their name: one named as the switch would be two controls of one
// name that do two things.

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 64, (*shell).smartShuffleRow) }

// smartShuffleRow turns Smart Shuffle on and off.
func (s *shell) smartShuffleRow() {
	s.row(locales.PlaybackSmartShuffle(), locales.PlaybackSmartShuffleDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.SmartShuffle }, locales.PlaybackSmartShuffle()).Key("smart-shuffle")
	}, "shuffle", "suggestions", "recommendations", "discover", "mix")
}
