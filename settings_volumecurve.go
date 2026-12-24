package main

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"

	"github.com/egoist/mygo/ui"
)

func init() { addSettings("playback", 55, (*shell).volumeSettings) }

// volumeSettings choose the volume's curve (#383), and whether the music
// pauses at volume 0 (#1568), in Settings › Playback › Volume.
func (s *shell) volumeSettings() {
	s.group(locales.VolumeCurveGroup(), func() {
		s.row(locales.VolumeCurveTitle(), volumeCurveDescription(), func() {
			curve := ui.NewSignal(max(slices.Index(volume.Curves, s.set.VolumeCurve), 0))
			s.segmented("volume-curve", locales.VolumeCurveTitle(), curve, func() {
				s.set.VolumeCurve = volume.Curves[curve.Peek()]
				s.save()
			}, locales.VolumeCurveNatural(), locales.VolumeCurveLinear())

		}, "loudness", "decibel", "slider")
		// A phone's, a tablet's or a TV's own buttons set its volume, which
		// MixMusic doesn't hear of.
		if !onPhone {
			s.row(locales.VolumePauseAtZero(), locales.VolumePauseAtZeroDescription(), func() {
				s.toggle(func(st *settings.Settings) *bool { return &st.PauseAtZero }, locales.VolumePauseAtZero()).Key("pause-at-zero")
			}, "silent stop resume zero 0% mute")
		}
	})
}

// volumeCurveDescription tells what the curves do.
func volumeCurveDescription() string { return locales.VolumeCurveDescription() }
