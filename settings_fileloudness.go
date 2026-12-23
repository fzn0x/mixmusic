package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 36, (*shell).loudnessAlbumsRow) }

// loudnessAlbumsRow brings the songs of an album played in order to the
// level from their album's loudness, right under Even loudness while it's
// on (#923).
func (s *shell) loudnessAlbumsRow() {
	if !s.set.Loudness {
		return
	}
	s.row(locales.LoudnessAlbums(), locales.LoudnessAlbumsDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LoudnessAlbums }, locales.LoudnessAlbums()).Key("loudness-albums")
	}, "replaygain album gain")
}

func init() { addSettings(soundRows, 37, (*shell).measureLoudnessRow) }

// measureLoudnessRow measures, in the background, how loud the files on
// this computer are whose tags tell no loudness, for Even loudness, under
// it while it's on (#923). A phone or a tablet says this device (#1267).
func (s *shell) measureLoudnessRow() {
	if !s.set.Loudness {
		return
	}
	desc := locales.LoudnessMeasureDesc()
	if onPhone {
		desc = locales.LoudnessMeasureDescDevice()
	}
	s.row(locales.LoudnessMeasure(), desc, func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.MeasureLoudness }, locales.LoudnessMeasure()).Key("measure-loudness")
	}, "replaygain ebu r128 lufs")
}
