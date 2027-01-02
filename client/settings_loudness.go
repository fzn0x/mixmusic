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
func (s *shell) loudnessRow() {
	even := locales.LoudnessEvenDesc()
	// Spotify's players play its tracks at their own loudness, but Soloist,
	// which MixMusic tells the level (#1635).
	if mode := s.spotifyPlays(); mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere && spotifyPlaysHere {
		even = locales.LoudnessEvenDescSpotify()
	}
	s.row(locales.LoudnessEven(), even, func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Loudness }, locales.LoudnessEven()).Key("loudness")
	}, "disable normalize normalization loudness volume louder quiet drc")
}

func init() { addSettings(soundRows, 35, (*shell).loudnessLevelRow) }

// loudnessLevelRow chooses the level Even loudness brings tracks to, in
// LKFS, right under Even loudness while it's on (#655).
func (s *shell) loudnessLevelRow() {
	if !s.set.Loudness {
		return
	}
	s.row(locales.LoudnessLevel(), locales.LoudnessLevelDesc(), func() { s.loudnessLevel() })
}

// loudnessLevel chooses the level Even loudness brings tracks to, in
// LKFS.
func (s *shell) loudnessLevel() {
	choices := settings.LoudnessLevels
	labels := make([]string, len(choices))
	for i, level := range choices {
		labels[i] = lkfsLevel(level)
	}
	at := ui.NewSignal(slices.Index(choices, s.set.LoudnessLevel))
	s.segmented("loudness-level", locales.LoudnessLevel(), at, func() {
		if i := at.Peek(); i >= 0 {
			s.set.LoudnessLevel = choices[i]
			s.save()
		}
	}, labels...)
}

// lkfsLevel writes a level of Even loudness as "−14 LKFS", with a minus
// sign, as Track info writes loudness.
func lkfsLevel(level int) string {
	return strings.Replace(strconv.Itoa(level), "-", "−", 1) + " LKFS"
}

func init() { addSettings(soundRows, 40, (*shell).levellingRow) }

// levellingRow squeezes loud and quiet moments closer together, in
// Settings › Playback › Sound.
func (s *shell) levellingRow() {
	s.row(locales.LoudnessLevelling(), locales.LoudnessLevellingDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Normalize }, locales.LoudnessLevelling()).Key("normalize")
	}, "normalize loudness")
}
