package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 30, (*shell).loudnessRow) }

// loudnessRow brings tracks to one level, loud ones down and quiet ones up
// (#656), in Settings › Playback › Sound.
func (s *shell) loudnessRow(c *ui.Context) {
	even := locales.LoudnessEvenDesc()
	if mode := s.set.SpotifyPlays(); mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere && spotifyPlaysHere {
		even = locales.LoudnessEvenDescSpotify()
	}
	s.row(c, locales.LoudnessEven(), even, func() {
		if s.switchOf(c.Key("loudness"), &s.set.Loudness).Label(locales.LoudnessEven()).Changed() {
			s.save()
		}
	})
}

func init() { addSettings(soundRows, 35, (*shell).loudnessLevelRow) }

// loudnessLevelRow chooses the level Even loudness brings tracks to, in
// LKFS, right under Even loudness while it's on (#655).
func (s *shell) loudnessLevelRow(c *ui.Context) {
	if !s.set.Loudness {
		return
	}
	s.row(c, locales.LoudnessLevel(), locales.LoudnessLevelDesc(), func() { s.loudnessLevel(c) })
}

// loudnessLevel chooses the level Even loudness brings tracks to, in
// LKFS.
func (s *shell) loudnessLevel(c *ui.Context) {
	choices := settings.LoudnessLevels
	labels := make([]string, len(choices))
	for i, level := range choices {
		labels[i] = lkfsLevel(level)
	}
	at := slices.Index(choices, s.set.LoudnessLevel)
	if s.segmented(c, "loudness-level", locales.LoudnessLevel(), &at, labels...) && at >= 0 {
		s.set.LoudnessLevel = choices[at]
		s.save()
	}
}

// lkfsLevel writes a level of Even loudness as "−14 LKFS", with a minus
// sign, as Track info writes loudness.
func lkfsLevel(level int) string {
	return strings.Replace(strconv.Itoa(level), "-", "−", 1) + " LKFS"
}

func init() { addSettings(soundRows, 40, (*shell).levellingRow) }

// levellingRow squeezes loud and quiet moments closer together, in
// Settings › Playback › Sound.
func (s *shell) levellingRow(c *ui.Context) {
	s.row(c, locales.LoudnessLevelling(), locales.LoudnessLevellingDesc(), func() {
		if s.switchOf(c.Key("normalize"), &s.set.Normalize).Label(locales.LoudnessLevelling()).Changed() {
			s.save()
		}
	}, "normalize loudness")
}
