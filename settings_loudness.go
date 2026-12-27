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
	mode := s.spotifyPlays()
	spotify := mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere && spotifyPlaysHere
	s.row(locales.LoudnessEven(), evenDescription(spotify), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Loudness }, locales.LoudnessEven()).Key("loudness")
	}, "disable normalize normalization loudness volume louder quiet drc")
}

// evenDescription tells what Even loudness does, and what turning it off
// does, before what Spotify does of the tracks it plays itself, spotify:
// after it, the words would read as turning Spotify off.
func evenDescription(spotify bool) string {
	even, off := locales.LoudnessEvenDesc(), locales.LoudnessEvenOff()
	if !spotify {
		return even + off
	}
	// Every language's words for Spotify go on from those without
	// (TestEvenLoudnessGoesOn); a translation of the user's may not.
	with := locales.LoudnessEvenDescSpotify()
	if plays, ok := strings.CutPrefix(with, even); ok {
		return even + off + plays
	}
	return with + off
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
