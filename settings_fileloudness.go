package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 36, (*shell).loudnessAlbumsRow) }

// loudnessAlbumsRow brings the songs of an album played in order to the
// level from their album's loudness, right under Even loudness while it's
// on (#923).
func (s *shell) loudnessAlbumsRow(c *ui.Context) {
	if !s.set.Loudness {
		return
	}
	s.row(c, locales.LoudnessAlbums(), locales.LoudnessAlbumsDesc(), func() {
		if s.switchOf(c.Key("loudness-albums"), &s.set.LoudnessAlbums).Label(locales.LoudnessAlbums()).Changed() {
			s.save()
		}
	}, "replaygain album gain")
}

func init() { addSettings(soundRows, 37, (*shell).measureLoudnessRow) }

// measureLoudnessRow measures, in the background, how loud the files on
// this computer are whose tags tell no loudness, for Even loudness, under
// it while it's on (#923). A phone or a tablet says this device (#1267).
func (s *shell) measureLoudnessRow(c *ui.Context) {
	if !s.set.Loudness {
		return
	}
	desc := locales.LoudnessMeasureDesc()
	if onPhone {
		desc = locales.LoudnessMeasureDescDevice()
	}
	s.row(c, locales.LoudnessMeasure(), desc, func() {
		if s.switchOf(c.Key("measure-loudness"), &s.set.MeasureLoudness).Label(locales.LoudnessMeasure()).Changed() {
			s.save()
		}
	}, "replaygain ebu r128 lufs")
}
